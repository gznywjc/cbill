package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ETW：谁在写。用系统自带的两个事件源，不装驱动。

var (
	tdh            = syscall.NewLazyDLL("tdh.dll")
	pStartTrace    = adv.NewProc("StartTraceW")
	pControlTrace  = adv.NewProc("ControlTraceW")
	pEnableTrace   = adv.NewProc("EnableTraceEx2")
	pOpenTrace     = adv.NewProc("OpenTraceW")
	pProcessTrace  = adv.NewProc("ProcessTrace")
	pCloseTrace    = adv.NewProc("CloseTrace")
	pEventInfo     = tdh.NewProc("TdhGetEventInformation")
	guidFile       = syscall.GUID{Data1: 0xedd08927, Data2: 0x9cc4, Data3: 0x4e65, Data4: [8]byte{0xb9, 0x70, 0xc2, 0x56, 0x0f, 0xb5, 0xc2, 0x89}}
	guidProc       = syscall.GUID{Data1: 0x22fb2cd6, Data2: 0x0e7a, Data3: 0x422b, Data4: [8]byte{0xa0, 0xc7, 0x2f, 0xad, 0x1f, 0xd0, 0xe7, 0x16}}
	guidClassic    = syscall.GUID{Data1: 0x3d6fa8d0}
	sessionName, _ = syscall.UTF16FromString("CBill-Realtime")
	procSession, _ = syscall.UTF16FromString("CBill-Process")
	pProcImage     = k32.NewProc("QueryFullProcessImageNameW")
)

type field struct {
	name string
	in   uint16
}

type schemaKey struct {
	proc bool
	id   uint16
	ver  uint8
}

type fobj struct {
	path string
	done bool
	rel  bool // 只有相对路径
}

type Trace struct {
	attr    *Attr
	ntRoot  string // \Device\HarddiskVolumeN
	drive   string
	self    uint32
	pmu     sync.Mutex
	procs   map[uint32]string
	ended   map[uint32]time.Time // 已经退出的；名字留着备查，但不能再算到它头上
	aux     uint64               // 第二个会话：只收程序启动
	auxH    uintptr
	auxErr  error
	pdiag   string // 首个程序启动事件的字段，排查用
	pevents atomic.Uint64
	watch   atomic.Bool // 测试时记下 cmd.exe 的事件样本
	samples []string
	named   [3]atomic.Uint64   // 新程序名字的三个来源各认出多少
	objs    [2]map[uint64]fobj // 正开着的文件，分新旧两代，旧的一代整批丢掉
	longs   map[string]string
	schemas map[schemaKey][]field
	session uint64
	handle  uintptr
	props   []uint64
	events  atomic.Uint64
	lost    atomic.Uint64
	kinds   [64]atomic.Uint64
	badSch  atomic.Uint64
	noPath  atomic.Uint64
	stopped atomic.Bool
}

func (t *Trace) Events() uint64 { return t.events.Load() }

func newProps() []uint64 {
	p := make([]uint64, 64) // 120 字节结构 + 名称空间
	b := unsafe.Slice((*byte)(unsafe.Pointer(&p[0])), 512)
	put := func(o int, v uint32) { *(*uint32)(unsafe.Pointer(&b[o])) = v }
	put(0, 512)
	put(40, 1)       // 时间戳用 QPC
	put(44, 0x20000) // WNODE_FLAG_TRACED_GUID
	put(48, 64)      // 每块缓冲 64 KB
	put(52, 64)
	put(56, 256)   // 忙的时候最多 16 MB
	put(64, 0x100) // 实时模式
	put(68, 1)     // 每秒送达
	put(116, 120)
	return p
}

func (t *Trace) control(code uintptr) {
	t.props = newProps()
	r, _, _ := pControlTrace.Call(uintptr(t.session), uintptr(unsafe.Pointer(&sessionName[0])), uintptr(unsafe.Pointer(&t.props[0])), code)
	if r == 0 {
		b := unsafe.Slice((*byte)(unsafe.Pointer(&t.props[0])), 512)
		t.lost.Store(uint64(le32(b, 88)) + uint64(le32(b, 100)))
	}
}

func (t *Trace) Lost() uint64 {
	if !t.stopped.Load() {
		t.control(0)
	}
	return t.lost.Load()
}

func (t *Trace) Stop() {
	if t.stopped.Swap(true) {
		return
	}
	t.control(1)
	pCloseTrace.Call(t.handle)
	if t.aux != 0 {
		stopSession(t.aux, procSession)
		pCloseTrace.Call(t.auxH)
	}
}

func stopSession(h uint64, name []uint16) {
	p := newProps()
	pControlTrace.Call(uintptr(h), uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&p[0])), 1)
}

func (t *Trace) Sources() string {
	s := fmt.Sprintf("新程序名字来源 %d/%d/%d", t.named[0].Load(), t.named[1].Load(), t.named[2].Load())
	if t.auxErr != nil {
		s += "，备用来源没启动：" + t.auxErr.Error()
	}
	return s
}

// 一切正常时不输出；有问题时给出能定位原因的数字
func (t *Trace) Diag() string {
	var parts []string
	if t.events.Load() == 0 {
		parts = append(parts, "没有收到任何跟踪事件")
	}
	if n := t.badSch.Load(); n > 0 {
		parts = append(parts, fmt.Sprintf("有 %d 个事件无法解析", n))
	}
	if t.kinds[12].Load()+t.kinds[30].Load() == 0 || t.kinds[16].Load() == 0 {
		var ids []string
		for i := range t.kinds {
			if n := t.kinds[i].Load(); n > 0 {
				ids = append(ids, fmt.Sprintf("%d:%d", i, n))
			}
		}
		sort.Strings(ids)
		parts = append(parts, "缺少打开或写入事件 ["+strings.Join(ids, " ")+"]")
	}
	return strings.Join(parts, "；")
}

func startTrace(drive string, a *Attr) (*Trace, error) {
	t := &Trace{attr: a, drive: drive, self: uint32(os.Getpid()), procs: map[uint32]string{4: "System", 0: "System"}, ended: map[uint32]time.Time{},
		objs: [2]map[uint64]fobj{{}, {}}, longs: map[string]string{}, schemas: map[schemaKey][]field{}}
	var dev [512]uint16
	if r, _, e := pDosDevice.Call(uintptr(unsafe.Pointer(u16(drive))), uintptr(unsafe.Pointer(&dev[0])), 512); r == 0 {
		return nil, e
	}
	t.ntRoot = syscall.UTF16ToString(dev[:])
	t.listProcs()

	t.control(1) // 清掉上次没正常退出留下的会话
	t.props = newProps()
	if r, _, _ := pStartTrace.Call(uintptr(unsafe.Pointer(&t.session)), uintptr(unsafe.Pointer(&sessionName[0])), uintptr(unsafe.Pointer(&t.props[0]))); r != 0 {
		return nil, fmt.Errorf("StartTrace: %v", syscall.Errno(r))
	}
	// 文件：打开、写入、关闭、删除、改名、新建；不订阅读取，省资源
	const fileKW = 0x20 | 0x80 | 0x200 | 0x400 | 0x800 | 0x1000
	for _, p := range []struct {
		g  *syscall.GUID
		kw uint64
	}{{&guidProc, 0x10}, {&guidFile, fileKW}} {
		if r, _, _ := pEnableTrace.Call(uintptr(t.session), uintptr(unsafe.Pointer(p.g)), 1, 5, uintptr(p.kw), 0, 0, 0); r != 0 {
			t.control(1)
			return nil, fmt.Errorf("EnableTrace: %v", syscall.Errno(r))
		}
	}
	h, err := consume(sessionName, t.onEvent)
	if err != nil {
		t.control(1)
		return nil, err
	}
	t.handle = h
	a.Name = t.name
	t.startAux()
	return t, nil
}

func consume(name []uint16, cb func(unsafe.Pointer) uintptr) (uintptr, error) {
	log := make([]uint64, 56) // EVENT_TRACE_LOGFILEW，448 字节
	b := unsafe.Slice((*byte)(unsafe.Pointer(&log[0])), 448)
	*(*uintptr)(unsafe.Pointer(&b[8])) = uintptr(unsafe.Pointer(&name[0]))
	*(*uint32)(unsafe.Pointer(&b[28])) = 0x100 | 0x10000000 // 实时 + EVENT_RECORD
	*(*uintptr)(unsafe.Pointer(&b[424])) = syscall.NewCallback(cb)
	h, _, e := pOpenTrace.Call(uintptr(unsafe.Pointer(&log[0])))
	if h == ^uintptr(0) {
		return 0, fmt.Errorf("OpenTrace: %v", e)
	}
	go func() {
		runtime.LockOSThread()
		hs := []uintptr{h}
		pProcessTrace.Call(uintptr(unsafe.Pointer(&hs[0])), 1, 0, 0)
		runtime.KeepAlive(log)
	}()
	return h, nil
}

// 备用来源：系统内核自己的“程序启动”事件。失败不影响记账。
func (t *Trace) startAux() {
	stopSession(0, procSession)
	p := newProps()
	b := unsafe.Slice((*byte)(unsafe.Pointer(&p[0])), 512)
	*(*uint32)(unsafe.Pointer(&b[24])) = 0xcb111001 // 会话自己的编号
	*(*uint32)(unsafe.Pointer(&b[28])) = uint32(os.Getpid())
	*(*uint32)(unsafe.Pointer(&b[48])) = 8 // 这个会话事件很少，缓冲给最小
	*(*uint32)(unsafe.Pointer(&b[52])) = 4
	*(*uint32)(unsafe.Pointer(&b[56])) = 64
	*(*uint32)(unsafe.Pointer(&b[64])) = 0x100 | 0x02000000 // 实时 + 系统记录器
	*(*uint32)(unsafe.Pointer(&b[72])) = 1                  // 只要进程启动/退出
	var s uint64
	if r, _, _ := pStartTrace.Call(uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&procSession[0])), uintptr(unsafe.Pointer(&p[0]))); r != 0 {
		t.auxErr = syscall.Errno(r)
		return
	}
	h, err := consume(procSession, t.onClassic)
	if err != nil {
		stopSession(s, procSession)
		t.auxErr = err
		return
	}
	t.aux, t.auxH = s, h
}

func (t *Trace) onClassic(rec unsafe.Pointer) uintptr {
	h := unsafe.Slice((*byte)(rec), 112)
	if le32(h, 24) != guidClassic.Data1 || h[45] != 1 && h[45] != 2 { // 1 启动，2 退出
		return 0
	}
	n := int(le16(h, 86))
	if n == 0 {
		return 0
	}
	if pid, name := classicProc(unsafe.Slice(*(**byte)(unsafe.Pointer(&h[96])), n), h[42]); name != "" {
		if h[45] == 2 {
			t.exited(pid, time.Now())
		} else {
			t.learn(pid, name, 1)
		}
	}
	return 0
}

// 旧式 Process_TypeGroup1 事件（64 位，第 3 版起）
func classicProc(d []byte, ver uint8) (uint32, string) {
	o := 32 // 进程键 8 + 进程号、父进程、会话、退出码各 4 + 页表 8
	if ver < 3 || len(d) < o+8 {
		return 0, ""
	}
	pid := le32(d, 8)
	if ver >= 4 {
		o += 4 // Flags
	}
	if len(d) < o+4 {
		return 0, ""
	}
	if le32(d, o) == 0 {
		o += 4 // 没有用户信息
	} else {
		o += 16 // TOKEN_USER，后面跟 SID
		if len(d) < o+2 {
			return 0, ""
		}
		o += 8 + 4*int(d[o+1])
	}
	e := o
	for e < len(d) && d[e] != 0 {
		if d[e] < 0x20 {
			return 0, ""
		}
		e++
	}
	if e >= len(d) || e == o {
		return 0, ""
	}
	return pid, string(d[o:e])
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

func (t *Trace) learn(pid uint32, name string, src int) {
	t.pmu.Lock()
	if _, gone := t.ended[pid]; gone { // 编号给了新程序，旧名字作废
		delete(t.ended, pid)
		delete(t.procs, pid)
	}
	// 备用来源的名字可能被截短，不能覆盖完整的
	if old := t.procs[pid]; src != 1 || !strings.HasPrefix(strings.ToLower(old), strings.ToLower(name)) {
		t.procs[pid] = name
	}
	t.pmu.Unlock()
	t.named[src].Add(1)
}

func (t *Trace) ProcDiag() string {
	t.pmu.Lock()
	defer t.pmu.Unlock()
	return fmt.Sprintf("程序启动事件 %d 个；%s", t.pevents.Load(), t.pdiag)
}

func (t *Trace) Samples() string {
	t.pmu.Lock()
	defer t.pmu.Unlock()
	return strings.Join(t.samples, "\n")
}

const objCap = 6000

func (t *Trace) opened(obj uint64, f fobj) {
	if len(t.objs[0]) >= objCap {
		t.objs[1], t.objs[0] = t.objs[0], make(map[uint64]fobj, objCap/2)
	}
	t.objs[0][obj] = f
}

func (t *Trace) obj(obj uint64) (fobj, bool) {
	if f, ok := t.objs[0][obj]; ok {
		return f, true
	}
	f, ok := t.objs[1][obj]
	if ok { // 还在用，挪到新的一代
		delete(t.objs[1], obj)
		t.opened(obj, f)
	}
	return f, ok
}

func (t *Trace) closed(obj uint64) {
	delete(t.objs[0], obj)
	delete(t.objs[1], obj)
}

// 只是打开来读或运行的程序文件，不会从这次打开里写入，不用记
func readOnlyKind(raw []byte) bool {
	n := len(raw)
	if n < 8 {
		return false
	}
	e := string([]byte{raw[n-8], raw[n-6] | 0x20, raw[n-4] | 0x20, raw[n-2] | 0x20})
	return e == ".dll" || e == ".exe" || e == ".mui" || e == ".ttf" || e == ".ttc" || e == ".nls" || e == ".pyd" || e == ".pyc" || e == ".sys"
}

func (t *Trace) lookup(pid uint32) string {
	t.pmu.Lock()
	defer t.pmu.Unlock()
	return t.procs[pid]
}

const pidPrefix = "进程 "

// 入账时再查一次名字：名字可能比写入事件晚到一会儿
func (t *Trace) name(who string) string {
	if s, ok := strings.CutPrefix(who, pidPrefix); ok {
		if n, err := strconv.Atoi(s); err == nil {
			if x := t.lookup(uint32(n)); x != "" {
				return x
			}
		}
	}
	return who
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
			t.procs[e.ProcessID] = syscall.UTF16ToString(e.ExeFile[:])
		}
	}
}

// 事件字段的排列随 Windows 版本变化，所以向系统查询，不写死
func (t *Trace) schema(rec unsafe.Pointer, k schemaKey) []field {
	if f, ok := t.schemas[k]; ok {
		return f
	}
	var n uint32
	pEventInfo.Call(uintptr(rec), 0, 0, 0, uintptr(unsafe.Pointer(&n)))
	var fs []field
	if n >= 112 {
		buf := make([]uint64, n/8+1)
		if r, _, _ := pEventInfo.Call(uintptr(rec), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
			b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
			for i := 0; i < int(le32(b, 104)); i++ {
				o := 112 + i*24
				no := int(le32(b, o+4))
				fs = append(fs, field{syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[no])), (len(b)-no)/2)), le16(b, o+8)})
			}
		}
	}
	t.schemas[k] = fs
	return fs
}

func parse(d []byte, fs []field, want func(name string, num uint64, str []byte)) bool {
	o := 0
	for _, f := range fs {
		n := 0
		switch f.in {
		case 3, 4:
			n = 1
		case 5, 6:
			n = 2
		case 7, 8, 11, 13, 20:
			n = 4
		case 9, 10, 12, 16, 17, 21:
			n = 8
		case 15, 18:
			n = 16
		case 19: // SID
			if o+2 > len(d) {
				return false
			}
			n = 8 + 4*int(d[o+1])
		case 1: // UTF-16 字符串
			e := o
			for e+1 < len(d) && (d[e] != 0 || d[e+1] != 0) {
				e += 2
			}
			if o > len(d) {
				return false
			}
			want(f.name, 0, d[o:min(e, len(d))])
			o = e + 2
			continue
		case 2:
			e := o
			for e < len(d) && d[e] != 0 {
				e++
			}
			o = e + 1
			continue
		default:
			return false
		}
		if o+n > len(d) {
			return false
		}
		var v uint64
		for i := min(n, 8) - 1; i >= 0; i-- {
			v = v<<8 | uint64(d[o+i])
		}
		want(f.name, v, nil)
		o += n
	}
	return true
}

func decode(b []byte) string {
	r := make([]uint16, len(b)/2)
	for i := range r {
		r[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return syscall.UTF16ToString(r)
}

// 内核路径换成 C:\ 开头；其他盘返回空
func (t *Trace) dos(p string) string {
	n := len(t.ntRoot)
	if len(p) > n && p[n] == '\\' && strings.EqualFold(p[:n], t.ntRoot) {
		p = t.drive + p[n:]
	} else if len(p) < 3 || !strings.EqualFold(p[:2], t.drive) {
		return ""
	}
	if strings.IndexByte(p, '~') < 0 {
		return p
	}
	i := strings.LastIndexByte(p, '\\')
	return t.long(p[:i]) + p[i:]
}

// ADMINI~1 这类短文件名还原成长名，不然和变更日志对不上
func (t *Trace) long(dir string) string {
	if strings.IndexByte(dir, '~') < 0 {
		return dir
	}
	if l, ok := t.longs[dir]; ok {
		return l
	}
	var buf [1024]uint16
	r, _, _ := pLongPath.Call(uintptr(unsafe.Pointer(u16(dir))), uintptr(unsafe.Pointer(&buf[0])), 1024)
	out := dir
	if r > 0 && r < 1024 {
		out = syscall.UTF16ToString(buf[:])
	} else if i := strings.LastIndexByte(dir, '\\'); i > 2 {
		return t.long(dir[:i]) + dir[i:]
	}
	if len(t.longs) > 1000 {
		clear(t.longs)
	}
	t.longs[dir] = out
	return out
}

func (t *Trace) who(pid uint32) string {
	if pid == t.self {
		return whoSelf
	}
	t.pmu.Lock()
	n, at := t.procs[pid], t.ended[pid]
	t.pmu.Unlock()
	if n != "" && (at.IsZero() || time.Since(at) < 3*time.Second) { // 刚退出的，可能还有几条事件在路上
		return n
	}
	// 还活着就直接问系统
	const limited = 0x1000
	if h, err := syscall.OpenProcess(limited, false, pid); err == nil {
		defer syscall.CloseHandle(h)
		var buf [1024]uint16
		n := uint32(1024)
		if r, _, _ := pProcImage.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
			name := filepath.Base(syscall.UTF16ToString(buf[:n]))
			t.learn(pid, name, 2)
			return name
		}
	}
	return fmt.Sprintf("%s%d", pidPrefix, pid)
}

// 供主循环调用；查不到名字就返回空
func (t *Trace) whoMain(pid uint32) string {
	if n := t.who(pid); !strings.HasPrefix(n, pidPrefix) {
		return n
	}
	return ""
}

func (t *Trace) onEvent(rec unsafe.Pointer) uintptr {
	h := unsafe.Slice((*byte)(rec), 112)
	pid, id := le32(h, 12), le16(h, 40)
	isProc := le32(h, 24) == guidProc.Data1
	if !isProc && le32(h, 24) != guidFile.Data1 || id >= 64 {
		return 0
	}
	t.events.Add(1)
	if pid == t.self && id != 18 && id != 26 { // 自己只关心清理时的删除
		return 0
	}
	if isProc && id != 1 {
		return 0
	}
	if !isProc {
		t.kinds[id].Add(1)
		switch id {
		case 12, 14, 16, 18, 26, 27, 30:
		default:
			return 0
		}
	}
	data := unsafe.Slice(*(**byte)(unsafe.Pointer(&h[96])), int(le16(h, 86)))
	fs := t.schema(rec, schemaKey{isProc, id, h[42]})
	if isProc && t.pevents.Add(1) == 1 {
		d := fmt.Sprintf("版本 %d，%d 字节：", h[42], len(data))
		for _, f := range fs {
			d += fmt.Sprintf("%s:%d ", f.name, f.in)
		}
		t.pmu.Lock()
		t.pdiag = d
		t.pmu.Unlock()
	}
	var obj, npid, opts uint64
	var raw []byte
	ok := len(fs) > 0 && parse(data, fs, func(name string, num uint64, str []byte) {
		switch name {
		case "FileObject":
			obj = num
		case "CreateOptions":
			opts = num
		case "ProcessID":
			npid = num
		case "FileName", "FilePath", "ImageName":
			raw = str
		}
	})
	// 需要的字段已经拿到，后面有不认识的类型也没关系
	if !ok && obj == 0 && raw == nil {
		t.badSch.Add(1)
		return 0
	}
	now := time.Now()
	if isProc {
		if s := decode(raw); s != "" {
			t.learn(uint32(npid), filepath.Base(s), 0)
		}
		return 0
	}
	if t.watch.Load() && id != 14 && id != 16 && t.who(pid) == "cmd.exe" {
		t.pmu.Lock()
		if len(t.samples) < 14 {
			t.samples = append(t.samples, fmt.Sprintf("%d %x %s", id, opts, decode(raw)))
		}
		t.pmu.Unlock()
	}
	switch id {
	case 14: // 关闭
		t.closed(obj)
	case 12: // 打开
		// 低位是选项：1 是文件夹；高位是方式：1 是“只打开已有的”
		if opts&0x1000 == 0 && (opts&1 != 0 || opts>>24 == 1 && readOnlyKind(raw)) {
			t.closed(obj)
			return 0
		}
		if p := t.dos(decode(raw)); p != "" {
			t.opened(obj, fobj{path: p})
			if opts&0x1000 != 0 { // 打开时就约定“关闭即删除”
				t.attr.Deleted(p, t.who(pid), now)
			}
		} else {
			t.closed(obj)
			if s := decode(raw); s != "" && s[0] != '\\' { // 相对路径
				t.opened(obj, fobj{path: s, rel: true})
				if opts&0x1000 != 0 {
					t.attr.DeletedName(s, t.who(pid), now)
				}
			}
		}
	case 30: // 新建
		if p := t.dos(decode(raw)); p != "" {
			t.opened(obj, fobj{path: p})
			t.attr.Wrote(p, t.who(pid), prNew, now)
		}
	case 16: // 写入：同一次打开只登记一次
		if f, ok := t.obj(obj); !ok {
			t.noPath.Add(1)
		} else if !f.done && !f.rel {
			f.done = true
			t.opened(obj, f)
			t.attr.Wrote(f.path, t.who(pid), prWrite, now)
		}
	case 18, 26: // 删除：18 只给文件对象，26 给路径
		s := decode(raw)
		if p := t.dos(s); p != "" {
			t.attr.Deleted(p, t.who(pid), now)
		} else if f, ok := t.obj(obj); ok && !f.rel {
			t.attr.Deleted(f.path, t.who(pid), now)
		} else if ok {
			t.attr.DeletedName(f.path, t.who(pid), now)
		} else if s != "" && s[0] != '\\' {
			t.attr.DeletedName(s, t.who(pid), now)
		}
	case 27: // 改名后的新路径也归同一个程序
		if p := t.dos(decode(raw)); p != "" {
			t.attr.Wrote(p, t.who(pid), prOpen, now)
		}
	}
	return 0
}
