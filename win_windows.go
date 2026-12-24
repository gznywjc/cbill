package main

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	k32     = syscall.NewLazyDLL("kernel32.dll")
	adv     = syscall.NewLazyDLL("advapi32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	pGetByHandleEx = k32.NewProc("GetFileInformationByHandleEx")
	pOpenByID      = k32.NewProc("OpenFileById")
	pFreeSpace     = k32.NewProc("GetDiskFreeSpaceExW")
	pLongPath      = k32.NewProc("GetLongPathNameW")
	pDosDevice     = k32.NewProc("QueryDosDeviceW")
	pLookupPriv    = adv.NewProc("LookupPrivilegeValueW")
	pAdjust        = adv.NewProc("AdjustTokenPrivileges")
	pIsAdmin       = shell32.NewProc("IsUserAnAdmin")
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func isAdmin() bool { r, _, _ := pIsAdmin.Call(); return r != 0 }

func enablePrivileges(names ...string) {
	var tok syscall.Token
	p, _ := syscall.GetCurrentProcess()
	if syscall.OpenProcessToken(p, 0x28, &tok) != nil {
		return
	}
	defer tok.Close()
	for _, n := range names {
		var tp struct {
			count  uint32
			luidLo uint32
			luidHi int32
			attr   uint32
		}
		tp.count, tp.attr = 1, 2
		if r, _, _ := pLookupPriv.Call(0, uintptr(unsafe.Pointer(u16(n))), uintptr(unsafe.Pointer(&tp.luidLo))); r != 0 {
			pAdjust.Call(uintptr(tok), 0, uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
		}
	}
}

func freeBytes(root string) (int64, error) {
	var avail, total, free uint64
	r, _, e := pFreeSpace.Call(uintptr(unsafe.Pointer(u16(root))), uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0, e
	}
	return int64(free), nil
}

func totalBytes(root string) int64 {
	var avail, total, free uint64
	pFreeSpace.Call(uintptr(unsafe.Pointer(u16(root))), uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	return int64(total)
}

var pMemInfo = k32.NewProc("K32GetProcessMemoryInfo")

// 自己占了多少内存：now 是此刻真正占着的内存条空间（和任务管理器显示的一致），all 是一共申请过的
func memUse() (now, all int64) {
	var m [12]uint64 // PROCESS_MEMORY_COUNTERS_EX2
	p, _ := syscall.GetCurrentProcess()
	if r, _, _ := pMemInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&m[0])), 96); r != 0 {
		return int64(m[10]), int64(m[9])
	}
	pMemInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&m[0])), 80) // 旧版 Windows 没有前一个数
	return int64(m[2]), int64(m[9])
}

var pEmptyWS = k32.NewProc("K32EmptyWorkingSet")

// 账本绝大部分时间用不到，让系统把内存条腾给别的程序；要查的时候会自动调回来
func yield() {
	debug.FreeOSMemory()
	p, _ := syscall.GetCurrentProcess()
	pEmptyWS.Call(uintptr(p))
}

func cpuTime() time.Duration {
	var c, e, k, u syscall.Filetime
	p, _ := syscall.GetCurrentProcess()
	syscall.GetProcessTimes(p, &c, &e, &k, &u)
	f := func(t syscall.Filetime) int64 { return int64(t.HighDateTime)<<32 | int64(t.LowDateTime) }
	return time.Duration((f(k) + f(u)) * 100)
}

func openDir(path string) (syscall.Handle, error) {
	return syscall.CreateFile(u16(path), 1 /*LIST_DIRECTORY*/, 7, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

// ---------- 期初余额：并行遍历一遍，每个文件只算一次（硬链接按文件编号去重） ----------

type scanStat struct {
	files  atomic.Int64
	bytes  int64
	denied int
}

type job struct {
	path, bucket string
	frn          uint64
	depth        int
}

func scan(root, drive string, st *scanStat) (*Ledger, error) {
	if root[len(root)-1] != '\\' {
		root += `\`
	}
	h, err := openDir(root)
	if err != nil {
		return nil, err
	}
	var bi syscall.ByHandleFileInformation
	err = syscall.GetFileInformationByHandle(h, &bi)
	syscall.CloseHandle(h)
	if err != nil {
		return nil, err
	}
	led := NewLedger(drive, uint64(bi.FileIndexHigh)<<32|uint64(bi.FileIndexLow))
	led.intern = map[string]uint32{}

	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	stack := []job{{path: root, frn: led.root}}
	busy := 0
	var wg sync.WaitGroup
	for i := 0; i < min(4, runtime.NumCPU()); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]uint64, 8192) // 64 KB，8 字节对齐
			for {
				mu.Lock()
				for len(stack) == 0 && busy > 0 {
					cond.Wait()
				}
				if len(stack) == 0 {
					mu.Unlock()
					cond.Broadcast()
					return
				}
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				busy++
				mu.Unlock()

				fs, ds, bad := readDir(`\\?\`+j.path, buf, j.depth == 0)
				if j.depth > 0 && (j.depth <= 7 || hasDeeper(j.bucket)) { // 再深的，归类和上一层一样；除非里面还有要单独记的缓存
					j.bucket = Bucket(j.path + "x")
				}
				mu.Lock()
				if bad {
					st.denied++
				}
				for _, f := range fs {
					if led.Get(f.id) != 0 { // 硬链接，算过了
						continue
					}
					led.Set(f.id, f.size)
					if n := led.Get(f.id); n > 0 {
						b := j.bucket
						if j.depth == 0 {
							b = Bucket(j.path + f.name)
						}
						led.totals[b] += n
						st.bytes += n
					}
				}
				st.files.Add(int64(len(fs)))
				for _, d := range ds {
					led.SetDir(d.id, j.frn, d.name)
					if d.walk {
						stack = append(stack, job{j.path + d.name + `\`, j.bucket, d.id, j.depth + 1})
					}
				}
				busy--
				mu.Unlock()
				cond.Broadcast()
			}
		}()
	}
	wg.Wait()
	led.files = int(st.files.Load())
	led.Trim()
	return led, nil
}

type fe struct {
	id   uint64
	size int64
	name string
	link bool
}

type de struct {
	id   uint64
	name string
	walk bool
}

func readDir(path string, buf []uint64, names bool) (fs []fe, ds []de, bad bool) {
	h, err := openDir(path)
	if err != nil {
		return nil, nil, true
	}
	defer syscall.CloseHandle(h)
	for {
		r, _, e := pGetByHandleEx.Call(uintptr(h), 10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8))
		if r == 0 {
			return fs, ds, e != syscall.Errno(18) // ERROR_NO_MORE_FILES
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
		for {
			next := le32(b, 0)
			attrs := le32(b, 56)
			n := int(le32(b, 60))
			id := le64(b, 96)
			raw := b[104 : 104+n]
			if attrs&attrDir != 0 {
				if name := utf16At(raw); name != "." && name != ".." {
					// 目录联接、符号链接指向别处，不跟进，避免重复计算
					link := attrs&0x400 != 0 && le32(b, 64)&0x20000000 != 0
					ds = append(ds, de{id, name, !link})
				}
			} else {
				f := fe{id: id, size: int64(le64(b, 48))}
				f.link = attrs&0x400 != 0 && le32(b, 64)&0x20000000 != 0
				if names { // 平时用不到文件名，省掉
					f.name = utf16At(raw)
				}
				fs = append(fs, f)
			}
			if next == 0 {
				break
			}
			b = b[next:]
		}
	}
}

// 文件夹搬家时，算出它下面每个子文件夹的占用
func walkSizes(dir string, known func(uint64) int64) map[string]int64 {
	out := map[string]int64{}
	buf := make([]uint64, 8192)
	stack := []string{""}
	for len(stack) > 0 && len(out) < 200000 {
		sub := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		fs, ds, _ := readDir(`\\?\`+dir+sub+`\`, buf, false)
		var sum int64
		for _, f := range fs {
			sum += known(f.id) // 只转移已经入过账的部分
		}
		if sum != 0 {
			out[sub] = sum
		}
		for _, d := range ds {
			if d.walk {
				stack = append(stack, sub+`\`+d.name)
			}
		}
	}
	return out
}

// 虚拟内存、休眠文件、系统还原点：系统不为它们写变更日志
func (j *Journal) SystemFiles(drive string) []SysFile {
	var out []SysFile
	buf := make([]uint64, 8192)
	page := pageFiles()
	for _, dir := range []string{drive + `\`, drive + `\System Volume Information\`} {
		fs, _, _ := readDir(`\\?\`+dir, buf, true)
		for _, f := range fs {
			low := strings.ToLower(f.name)
			if len(dir) == 3 && low != "pagefile.sys" && low != "swapfile.sys" && low != "hiberfil.sys" {
				continue
			}
			size := f.size // 目录里的大小可能滞后，能直接问到就用直接的
			if s, ok := page[strings.ToLower(dir)+low]; ok {
				size = s
			} else if s, exists, ok := j.Stat(f.id); ok && exists {
				size = s
			}
			out = append(out, SysFile{f.id, dir + f.name, size})
		}
	}
	return out
}

var (
	pageMap map[string]int64
	pageCB  = syscall.NewCallback(func(_ uintptr, info unsafe.Pointer, name *uint16) uintptr {
		b := unsafe.Slice((*byte)(info), 32)
		pageMap[strings.ToLower(strings.TrimPrefix(syscall.UTF16ToString(unsafe.Slice(name, 260)), `\??\`))] = int64(le64(b, 8)) * 4096
		return 1
	})
	pEnumPage = k32.NewProc("K32EnumPageFilesW")
)

func pageFiles() map[string]int64 {
	pageMap = map[string]int64{}
	if pEnumPage.Find() == nil {
		pEnumPage.Call(pageCB, 0)
	}
	return pageMap
}

func le16(b []byte, o int) uint16 { return *(*uint16)(unsafe.Pointer(&b[o])) }
func le32(b []byte, o int) uint32 { return *(*uint32)(unsafe.Pointer(&b[o])) }
func le64(b []byte, o int) uint64 { return *(*uint64)(unsafe.Pointer(&b[o])) }

func utf16At(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	return string(utf16.Decode(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)))
}

// ---------- USN 变更日志：哪些文件变了，一个不漏 ----------

type Journal struct {
	vol, root syscall.Handle
	id        uint64
	next      int64
	first     int64
	buf       []uint64
}

func openJournal(drive string) (*Journal, error) {
	vol, err := syscall.CreateFile(u16(`\\.\`+drive), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	root, err := openDir(drive + `\`)
	if err != nil {
		return nil, err
	}
	var q [7]uint64
	var n uint32
	if err := syscall.DeviceIoControl(vol, 0x900f4, nil, 0, (*byte)(unsafe.Pointer(&q[0])), 56, &n, nil); err != nil {
		if errors.Is(err, syscall.Errno(1179)) {
			return nil, errors.New(tr("这个盘没有启用变更日志"))
		}
		return nil, fmt.Errorf(tr("%v（需要 NTFS 格式的盘）"), err)
	}
	return &Journal{vol: vol, root: root, id: q[0], first: int64(q[1]), next: int64(q[2]), buf: make([]uint64, 16384)}, nil
}

func (j *Journal) Read() ([]Rec, error) { return j.read(1 << 30) }

func (j *Journal) read(rounds int) ([]Rec, error) {
	var out []Rec
	size := uint32(len(j.buf) * 8)
	for ; rounds > 0; rounds-- {
		in := struct {
			start       int64
			mask, close uint32
			timeout     uint64
			wait        uint64
			id          uint64
		}{start: j.next, mask: 0xffffffff, id: j.id}
		var n uint32
		err := syscall.DeviceIoControl(j.vol, 0x900bb, (*byte)(unsafe.Pointer(&in)), 40, (*byte)(unsafe.Pointer(&j.buf[0])), size, &n, nil)
		if err != nil {
			// 日志被覆盖或重建：跳到最新位置继续
			var q [7]uint64
			var m uint32
			if syscall.DeviceIoControl(j.vol, 0x900f4, nil, 0, (*byte)(unsafe.Pointer(&q[0])), 56, &m, nil) == nil {
				j.id, j.next = q[0], int64(q[2])
			}
			return out, err
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&j.buf[0])), int(n))
		if n <= 8 {
			return out, nil
		}
		j.next = int64(le64(b, 0))
		for b = b[8:]; len(b) >= 60; {
			l := int(le32(b, 0))
			if l < 60 || l > len(b) {
				break
			}
			if le16(b, 4) == 2 {
				o, nl := int(le16(b, 58)), int(le16(b, 56))
				out = append(out, Rec{frn: le64(b, 8), parent: le64(b, 16), reason: le32(b, 40), attrs: le32(b, 52), name: utf16At(b[o : o+nl])})
			}
			b = b[l:]
		}
	}
	return out, nil
}

// 翻一遍已有的日志，找出“改过大小但还没关闭”的文件，也就是此刻正开着在写的
func (j *Journal) StillOpen() []Rec {
	end := j.next
	if end-j.first > 256<<20 { // 日志特别大时只翻最近一段
		return nil
	}
	open := map[uint64]Rec{}
	h := &Journal{vol: j.vol, id: j.id, next: j.first, buf: j.buf}
	for h.next < end {
		at := h.next
		recs, err := h.read(1)
		for _, r := range recs {
			if r.reason&rClose != 0 {
				delete(open, r.frn)
			} else if r.reason&rSizeMask != 0 {
				open[r.frn] = r
			}
		}
		if err != nil || h.next <= at {
			break
		}
	}
	out := make([]Rec, 0, len(open))
	for _, r := range open {
		out = append(out, r)
	}
	return out
}

func (j *Journal) Stat(frn uint64) (int64, bool, bool) {
	d := struct {
		size, typ uint32
		id        [2]uint64
	}{24, 0, [2]uint64{frn, 0}}
	r, _, e := pOpenByID.Call(uintptr(j.root), uintptr(unsafe.Pointer(&d)), 0x80, 7, 0, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT)
	h := syscall.Handle(r)
	if h == syscall.InvalidHandle {
		if e == syscall.Errno(87) || e == syscall.Errno(2) || e == syscall.Errno(3) {
			return 0, false, true
		}
		return 0, true, false
	}
	defer syscall.CloseHandle(h)
	var fi [3]uint64
	if r, _, _ := pGetByHandleEx.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&fi[0])), 24); r == 0 {
		return 0, true, false
	}
	return int64(fi[0]), true, true
}
