package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// 和 Windows 的 COM 接口打交道的最小工具：按序号调用，以及用 Go 实现回调对象

var (
	ole32       = syscall.NewLazyDLL("ole32.dll")
	pCoInit     = ole32.NewProc("CoInitializeEx")
	pCoUninit   = ole32.NewProc("CoUninitialize")
	pCoCreate   = ole32.NewProc("CoCreateInstance")
	pCoFree     = ole32.NewProc("CoTaskMemFree")
	pItemFrom   = shell32.NewProc("SHCreateItemFromParsingName")
	eNoIface    = uintptr(0x80004002)
	eAbort      = uintptr(0x80004004)
	iidUnknown  = guid(0x00000000, 0, 0, 0xC000000000000046)
	iidShItem   = guid(0x43826d1e, 0xe718, 0x42ee, 0xbc55a1e261c37bfe)
	iidFileOp   = guid(0x947aab5f, 0x0a5c, 0x4c13, 0xb4d64bf7836fc9f8)
	iidOpSink   = guid(0x04b0f1a7, 0x9490, 0x44bc, 0x96e14296a31252e2)
	clsidFileOp = guid(0x3ad05575, 0x8857, 0x4850, 0x927711b85bdb8e09)
)

func guid(a uint32, b, c uint16, d uint64) syscall.GUID {
	g := syscall.GUID{Data1: a, Data2: b, Data3: c}
	for i := range g.Data4 {
		g.Data4[i] = byte(d >> (56 - 8*i))
	}
	return g
}

type com struct{ vt *[96]uintptr }

//go:uintptrescapes
func (o *com) call(n int, args ...uintptr) uintptr {
	a := make([]uintptr, 0, 12)
	a = append(append(a, uintptr(unsafe.Pointer(o))), args...)
	r, _, _ := syscall.SyscallN(o.vt[n], a...)
	return r
}

func (o *com) release() {
	if o != nil {
		o.call(2)
	}
}

func (o *com) query(iid syscall.GUID) *com {
	var out *com
	if o.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out))) != 0 {
		return nil
	}
	return out
}

func bad(hr uintptr) bool { return int32(hr) < 0 }

// 交给系统的回调对象
type sink struct {
	vt  *[24]uintptr
	iid syscall.GUID
	f   func(a, b uintptr) uintptr // 普通事件
	pre func(flags uint32) uintptr // 删除之前
	del func(hr uintptr, made *com)
}

var (
	sinkQI = syscall.NewCallback(func(s *sink, iid *syscall.GUID, out **sink) uintptr {
		if *iid == s.iid || *iid == iidUnknown {
			*out = s
			return 0
		}
		*out = nil
		return eNoIface
	})
	sinkRef  = syscall.NewCallback(func(*sink) uintptr { return 1 })
	sinkOK   = syscall.NewCallback(func(*sink) uintptr { return 0 })
	sinkCall = syscall.NewCallback(func(s *sink, a, b uintptr) uintptr { return s.f(a, b) })
	sinkPre  = syscall.NewCallback(func(s *sink, flags, _ uintptr) uintptr { return s.pre(uint32(flags)) })
	sinkPost = syscall.NewCallback(func(s *sink, _, _, hr uintptr, made *com) uintptr { s.del(hr, made); return 0 })
	eventVT  = &[24]uintptr{0: sinkQI, 1: sinkRef, 2: sinkRef, 3: sinkCall}
	opVT     = func() *[24]uintptr {
		v := &[24]uintptr{0: sinkQI, 1: sinkRef, 2: sinkRef, 11: sinkPre, 12: sinkPost}
		for i := 3; i < 19; i++ {
			if v[i] == 0 {
				v[i] = sinkOK
			}
		}
		return v
	}()
	sinks []*sink // 系统那边还拿着，不能被回收
)

func onEvent(iid syscall.GUID, f func(a, b uintptr) uintptr) uintptr {
	s := &sink{vt: eventVT, iid: iid, f: f}
	sinks = append(sinks, s)
	return uintptr(unsafe.Pointer(s))
}

// 有些系统功能必须在单独的线程上用
func onSTA(f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pCoInit.Call(0, 2|4)
		defer pCoUninit.Call()
		f()
	}()
	<-done
}

func takeStr(p *uint16) string { // 系统分配的字符串，读完要还
	if p == nil {
		return ""
	}
	s := syscall.UTF16ToString(unsafe.Slice(p, 1<<15)[:wlen(p)])
	pCoFree.Call(uintptr(unsafe.Pointer(p)))
	return s
}

func wlen(p *uint16) int {
	n := 0
	for ; n < 1<<15-1 && *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0; n++ {
	}
	return n
}
