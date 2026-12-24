package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 进程号换成名字。规则在 who.go，这里只管向系统打听。
// 每个程序只在启动时、或第一次见到时问一次，之后都用记住的；写入事件再多也不增加开销。

var (
	ntdll        = syscall.NewLazyDLL("ntdll.dll")
	pNtProc      = ntdll.NewProc("NtQueryInformationProcess")
	pProcImage   = k32.NewProc("QueryFullProcessImageNameW")
	pOpenSCM     = adv.NewProc("OpenSCManagerW")
	pEnumSvc     = adv.NewProc("EnumServicesStatusExW")
	pSvcTitle    = adv.NewProc("GetServiceDisplayNameW")
	pCloseSvc    = adv.NewProc("CloseServiceHandle")
	pidPrefix    = "进程 "
	limitedQuery = uint32(0x1000) // 只问基本情况，受保护的程序也允许
)

// 一个程序。key 是记进账本的名字；空着表示它是个壳，还没弄清在替谁干活
type proc struct {
	name, key string
	up        uint32 // 谁启动的
	at        int64  // 什么时候知道的，秒
	old       bool   // 账本启动前就在了。启动它的那个可能早就退出，编号给了别的程序，用之前要核对
	tries     uint8
}

func init() { serviceTitle = svcTitle }

// 有三个来源会报告同一个程序启动了：先到先记，后到的只补缺的
func (t *Trace) learn(pid, up uint32, name, line string, src int) {
	p := proc{name: name, up: up, at: time.Now().Unix()}
	if !isHost(name) {
		p.key = name
	}
	t.pmu.Lock()
	if _, gone := t.ended[pid]; gone { // 编号给了新程序，旧名字作废
		delete(t.ended, pid)
		delete(t.procs, pid)
	}
	was := t.procs[pid]
	if was.name != "" && p.at-was.at < 30 && (samePrefix(was.name, name) || samePrefix(name, was.name)) {
		if len(was.name) > len(name) { // 备用来源的名字可能被截短，不能覆盖完整的
			p.name, p.key = was.name, was.key
		} else if was.key != "" && p.key == "" {
			p.key = was.key
		}
		if p.up == 0 {
			p.up = was.up
		}
	}
	t.procs[pid] = p
	t.pmu.Unlock()
	if line != "" && isHost(p.name) {
		if k := identify(p.name, line, t.launch(pid, p)); !strings.EqualFold(k, hostSvc) { // 几个服务合住一个进程，等它写东西时再查
			t.keep(pid, k)
		}
	}
	t.named[src].Add(1)
}

func (t *Trace) exited(pid uint32, now time.Time) {
	t.pmu.Lock()
	t.ended[pid] = now
	if len(t.ended) > 500 {
		for p, at := range t.ended {
			if now.Sub(at) > 5*time.Minute {
				delete(t.ended, p)
				delete(t.procs, p)
			}
		}
	}
	t.pmu.Unlock()
}

func samePrefix(long, short string) bool {
	return len(long) >= len(short) && strings.EqualFold(long[:len(short)], short)
}

func (t *Trace) keep(pid uint32, key string) {
	t.pmu.Lock()
	if p, ok := t.procs[pid]; ok {
		p.key = key
		t.procs[pid] = p
	}
	t.pmu.Unlock()
}

func (t *Trace) proc(pid uint32) (proc, time.Time) {
	t.pmu.Lock()
	defer t.pmu.Unlock()
	return t.procs[pid], t.ended[pid]
}

// 是哪个软件启动的它
func (t *Trace) launch(pid uint32, p proc) func() string {
	return func() string {
		kid, old := pid, p.old
		return launcher(p.up, func(id uint32) (string, string, uint32) {
			if old && !older(id, kid) {
				return "", "", 0
			}
			q, _ := t.proc(id)
			if q.key == "" && q.name != "" { // 它也是个壳，看看能不能直接认出来
				_, line, _, _ := ask(id)
				q.key = identify(q.name, line, func() string { return "" })
			}
			kid, old = id, q.old
			return q.name, q.key, q.up
		})
	}
}

func (t *Trace) who(pid uint32) string {
	if pid == t.self {
		return whoSelf
	}
	p, at := t.proc(pid)
	if p.name != "" && (at.IsZero() || time.Since(at) < 3*time.Second) { // 刚退出的，可能还有几条事件在路上
		if p.key != "" {
			return p.key
		}
		if k := t.settle(pid, p); k != "" {
			return k
		}
	} else if name, line, up, ok := ask(pid); ok { // 还活着就直接问系统
		t.learn(pid, up, name, line, 2)
		if p, _ = t.proc(pid); p.key == "" {
			return t.settle(pid, p)
		}
		return p.key
	}
	return fmt.Sprintf("%s%d", pidPrefix, pid) // 名字还没送到，入账时再查一次
}

// 弄清一个壳在替谁干活，记住
func (t *Trace) settle(pid uint32, p proc) string {
	name, line, up, ok := ask(pid)
	if !ok || !strings.EqualFold(name, p.name) { // 已经退出了；命令行可能还在另一个来源的路上
		if p.tries++; p.tries < 4 {
			t.pmu.Lock()
			if q, ok := t.procs[pid]; ok && q.key == "" {
				t.procs[pid] = p
			}
			t.pmu.Unlock()
			return ""
		}
		t.keep(pid, p.name)
		return p.name
	}
	if p.up == 0 {
		p.up, p.old = up, true
	}
	k := identify(p.name, line, t.launch(pid, p))
	if strings.EqualFold(k, hostSvc) {
		if l := servicesIn(pid); len(l) == 1 { // 只住着一个服务才说得准
			k = hostSvc + ":" + l[0]
		}
	}
	t.keep(pid, k)
	return k
}

// 入账时再查一次名字：名字可能比写入事件晚到一会儿
func (t *Trace) name(who string) string {
	if s, ok := strings.CutPrefix(who, pidPrefix); ok {
		if n, err := strconv.Atoi(s); err == nil {
			if p, _ := t.proc(uint32(n)); p.key != "" {
				return p.key
			} else if p.name != "" {
				return p.name
			}
		}
	}
	return who
}

// 供主循环调用；查不到名字就返回空
func (t *Trace) whoMain(pid uint32) string {
	if n := t.who(pid); !strings.HasPrefix(n, pidPrefix) {
		return n
	}
	return ""
}

func (t *Trace) listProcs() {
	s, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(s)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(s, &e); err == nil; err = syscall.Process32Next(s, &e) {
		if e.ProcessID > 4 {
			p := proc{name: syscall.UTF16ToString(e.ExeFile[:]), up: e.ParentProcessID, old: true}
			if !isHost(p.name) {
				p.key = p.name
			}
			t.procs[e.ProcessID] = p
		}
	}
}

// 直接问系统：程序名、命令行（只有壳才问）、谁启动的
func ask(pid uint32) (name, line string, up uint32, ok bool) {
	h, err := syscall.OpenProcess(limitedQuery, false, pid)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	var buf [1024]uint16
	n := uint32(len(buf))
	if r, _, _ := pProcImage.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return
	}
	name = filepath.Base(syscall.UTF16ToString(buf[:n]))
	var bi [6]uint64 // PROCESS_BASIC_INFORMATION，最后一项是父进程
	if r, _, _ := pNtProc.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&bi[0])), 48, 0); r == 0 {
		up = uint32(bi[5])
	}
	if isHost(name) {
		line = cmdLine(h)
	}
	return name, line, up, true
}

// 命令行只在内存里看一眼，用来判断是谁，不存
func cmdLine(h syscall.Handle) string {
	for size := uint32(4096); size <= 1<<17; {
		b := make([]uint64, size/8)
		var need uint32
		r, _, _ := pNtProc.Call(uintptr(h), 60, uintptr(unsafe.Pointer(&b[0])), uintptr(size), uintptr(unsafe.Pointer(&need)))
		if uint32(r) == 0xc0000004 || uint32(r) == 0xc0000023 || uint32(r) == 0x80000005 { // 放不下
			size = max(size*4, need+64) &^ 7
			continue
		}
		if r != 0 {
			return ""
		}
		return unicodeIn(b)
	}
	return ""
}

// 系统填好的 UNICODE_STRING：长度、地址，内容就在同一块内存里跟着
func unicodeIn(b []uint64) string {
	all := unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), len(b)*8)
	n, at := int(le16(all, 0)), uintptr(b[1])-uintptr(unsafe.Pointer(&b[0]))
	if n == 0 || at > uintptr(len(all)) || int(at)+n > len(all) {
		return ""
	}
	return utf16At(all[at : int(at)+n])
}

// a 是不是比 b 更早启动。编号会重复利用，启动时间不会骗人
func older(a, b uint32) bool {
	x, y := bornAt(a), bornAt(b)
	return x != 0 && y != 0 && x <= y
}

func bornAt(pid uint32) int64 {
	h, err := syscall.OpenProcess(limitedQuery, false, pid)
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var c, e, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	return int64(c.HighDateTime)<<32 | int64(c.LowDateTime)
}

func scm(access uintptr) (uintptr, func()) {
	h, _, _ := pOpenSCM.Call(0, 0, access)
	return h, func() {
		if h != 0 {
			pCloseSvc.Call(h)
		}
	}
}

// 正在这个进程里跑的服务
func servicesIn(pid uint32) []string {
	h, done := scm(0x1 | 0x4)
	defer done()
	if h == 0 {
		return nil
	}
	var need, count, next uint32
	const row = 56 // ENUM_SERVICE_STATUS_PROCESSW
	var out []string
	b := make([]uint64, 32768)
	for {
		r, _, e := pEnumSvc.Call(h, 0, 0x30, 1, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*8), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&next)), 0)
		all := unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), len(b)*8)
		for i := 0; i < int(count) && (i+1)*row <= len(all); i++ {
			if le32(all, i*row+44) == pid {
				p := *(**uint16)(unsafe.Pointer(&all[i*row]))
				if s := serviceName(syscall.UTF16ToString(unsafe.Slice(p, 1<<15)[:wlen(p)])); s != "" {
					out = append(out, s)
				}
			}
		}
		if r != 0 || e != syscall.Errno(234) || next == 0 {
			return out
		}
	}
}

func svcTitle(name string) string {
	h, done := scm(0x1)
	defer done()
	var b [256]uint16
	n := uint32(len(b))
	if h == 0 {
		return ""
	}
	if r, _, _ := pSvcTitle.Call(h, uintptr(unsafe.Pointer(u16(name))), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(b[:]))
}
