package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 自己占了多少内存，花在哪

var (
	pMemInfo   = k32.NewProc("K32GetProcessMemoryInfo")
	pEmptyWS   = k32.NewProc("K32EmptyWorkingSet")
	pQueryWS   = k32.NewProc("K32QueryWorkingSetEx")
	pVirtQuery = k32.NewProc("VirtualQuery")
	pHeaps     = k32.NewProc("GetProcessHeaps")
	pModList   = k32.NewProc("K32EnumProcessModules")
	pModName   = k32.NewProc("GetModuleFileNameW")
	pSetPrio   = k32.NewProc("SetThreadPriority")
	pThisTh    = k32.NewProc("GetCurrentThread")
)

type memory struct {
	Now    int64  // 此刻自己独占的内存条空间（和任务管理器显示的一致）
	Shared int64  // 和别的程序共用的（系统的 DLL 这些），不算在自己头上
	All    int64  // 一共申请过的，包括申请了还没用的
	Faults uint32 // 启动以来，用到的内容不在手边、要现取的次数
}

var walked struct { // 旧版 Windows 不直接给独占的数，只能自己数，半分钟数一次
	sync.Mutex
	at  time.Time
	own int64
}

func memNow() memory {
	var m [12]uint64 // PROCESS_MEMORY_COUNTERS_EX2
	p, _ := syscall.GetCurrentProcess()
	if r, _, _ := pMemInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&m[0])), 96); r != 0 && m[10] > 0 {
		return memory{int64(m[10]), max(0, int64(m[2])-int64(m[10])), int64(m[9]), uint32(m[0] >> 32)}
	}
	pMemInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&m[0])), 80)
	walked.Lock()
	defer walked.Unlock()
	if time.Since(walked.at) > 30*time.Second {
		walked.at, walked.own = time.Now(), 0
		for _, x := range memParts() {
			walked.own += x.used
		}
	}
	own := min(walked.own, int64(m[2]))
	return memory{own, int64(m[2]) - own, int64(m[9]), uint32(m[0] >> 32)}
}

func memUse() (now, all int64) { m := memNow(); return m.Now, m.All }

// 平时：把 Go 自己攒着不用的还给系统
func tidyUp() { debug.FreeOSMemory() }

// 刚忙完一件大事（扫描完、窗口关了、存了盘）：刚才用过的大片内容，接下来几个小时都用不到，一起放手。
// 只在这种时候做。隔几分钟就做一次的话，显示的数字好看，可用到的东西每次都要重新取回来，不划算，也不老实
func yield() {
	debug.FreeOSMemory()
	p, _ := syscall.GetCurrentProcess()
	pEmptyWS.Call(uintptr(p))
}

type memKind struct {
	name       string
	n          int
	have, used int64 // 申请了多少；此刻真正占着多少
}

type memPart struct {
	base, size, all uintptr // all 连同只占了地址、没申请的
	used            int64
	kind            int
}

// 把自己的内存从头到尾走一遍，每一块多大、多少真在内存条里
func memParts() []memPart {
	const page = 4096
	proc, _ := syscall.GetCurrentProcess()
	ws := make([]struct{ at, attr uintptr }, 1024)
	resident := func(at, size uintptr) (sum int64) { // 只数自己独占、此刻真在内存条里的页
		for size > 0 {
			k := min(int(size/page), len(ws))
			for i := range ws[:k] {
				ws[i].at, ws[i].attr = at+uintptr(i)*page, 0
			}
			if r, _, _ := pQueryWS.Call(uintptr(proc), uintptr(unsafe.Pointer(&ws[0])), uintptr(k)*16); r == 0 {
				return sum
			}
			for _, w := range ws[:k] {
				if w.attr&1 != 0 && w.attr>>15&1 == 0 {
					sum += page
				}
			}
			at, size = at+uintptr(k)*page, size-uintptr(k)*page
		}
		return sum
	}
	var parts []memPart
	var x struct { // MEMORY_BASIC_INFORMATION
		base, alloc     uintptr
		allocProt, part uint32
		size            uintptr
		state, prot     uint32
		typ, _          uint32
	}
	for at := uintptr(0); ; at = x.base + x.size {
		if r, _, _ := pVirtQuery.Call(at, uintptr(unsafe.Pointer(&x)), unsafe.Sizeof(x)); r == 0 || x.size == 0 {
			return parts
		}
		if x.state == 0x10000 { // 空着的地址
			continue
		}
		if len(parts) == 0 || parts[len(parts)-1].base != x.alloc {
			parts = append(parts, memPart{base: x.alloc, kind: -1})
		}
		p := &parts[len(parts)-1]
		p.all += x.size
		switch {
		case x.state != 0x1000: // 只占了地址
		case x.prot&0x100 != 0: // 带警戒页的是栈
			p.kind = 1
		default:
			p.size += x.size
			p.used += resident(x.base, x.size)
			if x.typ == 0x1000000 {
				p.kind = 3
			} else if x.typ == 0x40000 {
				p.kind = 5
			}
		}
	}
}

// 说清每一类占了多少。只在自测时用
func memDetail() string {
	kinds := []memKind{{name: "Go 的堆"}, {name: "线程的栈"}, {name: "系统库用的堆"}, {name: "程序和 DLL 里自己改过的"}, {name: "其余私有的（事件跟踪的缓冲、Go 的登记表等）"}, {name: "映射的文件"}}
	heaps := map[uintptr]bool{}
	var hs [256]uintptr
	n, _, _ := pHeaps.Call(256, uintptr(unsafe.Pointer(&hs[0])))
	for _, h := range hs[:min(int(n), 256)] {
		heaps[h] = true
	}
	var rest []memPart
	for _, p := range memParts() {
		if p.kind < 0 {
			switch {
			case heaps[p.base]:
				p.kind = 2
			case p.base%(4<<20) == 0 && p.all >= 4<<20: // Go 总是按 4 MB 对齐，一次要一大片
				p.kind = 0
			case p.size > 0:
				p.kind = 4
				rest = append(rest, p)
			default:
				continue
			}
		}
		k := &kinds[p.kind]
		k.n++
		k.used += p.used
		if p.kind != 3 && p.kind != 5 {
			k.have += int64(p.size)
		}
	}
	var b strings.Builder
	m := memNow()
	fmt.Fprintf(&b, "此刻独占 %s（另外和别的程序共用 %s），一共申请 %s，启动以来现取 %d 次\n", Plain(m.Now), Plain(m.Shared), Plain(m.All), m.Faults)
	for _, k := range kinds {
		fmt.Fprintf(&b, "　　%-10s 占着 %-9s 申请 %-9s %d 块\n", k.name, Plain(k.used), Plain(k.have), k.n)
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].used > rest[j].used })
	b.WriteString("　　其余里最大的几块：")
	for i, p := range rest {
		if i == 8 || p.used < 256<<10 {
			break
		}
		fmt.Fprintf(&b, "%s/%s ", Plain(p.used), Plain(int64(p.size)))
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Fprintf(&b, "\n　　Go 自己说：用着 %s，占着没用 %s，已还给系统 %s；栈 %s，回收器 %s，登记表 %s，其他 %s；回收过 %d 次；协程 %d 个\n",
		Plain(int64(ms.HeapAlloc)), Plain(int64(ms.HeapInuse-ms.HeapAlloc+ms.HeapIdle-ms.HeapReleased)), Plain(int64(ms.HeapReleased)), Plain(int64(ms.StackSys)), Plain(int64(ms.GCSys)), Plain(int64(ms.MSpanSys+ms.MCacheSys+ms.BuckHashSys)), Plain(int64(ms.OtherSys)), ms.NumGC, runtime.NumGoroutine())
	all, other := modules()
	fmt.Fprintf(&b, "　　装进来的 DLL %d 个，其中不是 Windows 自带的：%s\n", all, strings.Join(other, " "))
	return b.String()
}

// 装进自己进程里的 DLL。正常情况下，除了自己，应该全是 Windows 自带的
func modules() (all int, other []string) {
	var h [1024]uintptr
	var need uint32
	p, _ := syscall.GetCurrentProcess()
	pModList.Call(uintptr(p), uintptr(unsafe.Pointer(&h[0])), unsafe.Sizeof(h), uintptr(unsafe.Pointer(&need)))
	all = min(int(need/8), len(h))
	for _, m := range h[:all] {
		var b [1024]uint16
		pModName.Call(m, uintptr(unsafe.Pointer(&b[0])), 1024)
		if s := syscall.UTF16ToString(b[:]); !strings.HasPrefix(strings.ToLower(s), `c:\windows\`) {
			other = append(other, filepath.Base(s))
		}
	}
	return
}
