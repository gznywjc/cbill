package main

import (
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 账本启动之前就开着的文件，收不到“打开”事件，写入时也就认不出是谁。
// 这时借系统的“重启管理器”查询谁正开着它。只查询，不会关闭任何程序。

var (
	rm          = syscall.NewLazyDLL("rstrtmgr.dll")
	pRmStart    = rm.NewProc("RmStartSession")
	pRmRegister = rm.NewProc("RmRegisterResources")
	pRmList     = rm.NewProc("RmGetList")
	pRmEnd      = rm.NewProc("RmEndSession")
)

func newHolder(t *Trace) func(string) string {
	type hit struct {
		who string
		at  time.Time
	}
	cache := map[string]hit{}
	return func(path string) string {
		k := strings.ToLower(path)
		if h, ok := cache[k]; ok && time.Since(h.at) < 10*time.Minute {
			return h.who
		}
		if len(cache) > 2000 {
			clear(cache)
		}
		who := ""
		for _, pid := range holders(path) {
			if pid != t.self {
				who = t.whoMain(pid)
				break
			}
		}
		cache[k] = hit{who, time.Now()}
		return who
	}
}

func holders(path string) []uint32 {
	var s uint32
	var key [33]uint16
	if r, _, _ := pRmStart.Call(uintptr(unsafe.Pointer(&s)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return nil
	}
	defer pRmEnd.Call(uintptr(s))
	f := [1]*uint16{u16(path)}
	if r, _, _ := pRmRegister.Call(uintptr(s), 1, uintptr(unsafe.Pointer(&f[0])), 0, 0, 0, 0); r != 0 {
		return nil
	}
	const size = 668 // RM_PROCESS_INFO
	var need, reason uint32
	n := uint32(8)
	buf := make([]uint32, 8*size/4)
	if r, _, _ := pRmList.Call(uintptr(s), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&reason))); r != 0 {
		return nil
	}
	var out []uint32
	for i := 0; i < int(n); i++ {
		out = append(out, buf[i*size/4])
	}
	return out
}
