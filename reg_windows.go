package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// 读注册表。只读，不改。

type regKey syscall.Handle

func regOpen(root syscall.Handle, path string, flags ...uint32) regKey {
	acc := uint32(syscall.KEY_READ)
	for _, f := range flags {
		acc |= f
	}
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, acc, &h) != nil {
		return 0
	}
	return regKey(h)
}

func (k regKey) close() {
	if k != 0 {
		syscall.RegCloseKey(syscall.Handle(k))
	}
}

func (k regKey) raw(name string) ([]byte, uint32) {
	if k == 0 {
		return nil, 0
	}
	var typ, n uint32
	if syscall.RegQueryValueEx(syscall.Handle(k), u16(name), nil, &typ, nil, &n) != nil || n == 0 || n > 1<<20 {
		return nil, 0
	}
	b := make([]byte, n+2)
	if syscall.RegQueryValueEx(syscall.Handle(k), u16(name), nil, &typ, &b[0], &n) != nil {
		return nil, 0
	}
	return b[:n], typ
}

func (k regKey) str(name string) string {
	b, typ := k.raw(name)
	if typ != 1 && typ != 2 || len(b) < 2 {
		return ""
	}
	s := utf16At(b[:len(b)&^1])
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	if typ == 2 {
		s = expandEnv(s)
	}
	return strings.TrimSpace(s)
}

func (k regKey) num(name string) (uint32, bool) {
	b, typ := k.raw(name)
	if typ != 4 || len(b) < 4 {
		return 0, false
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24, true
}

func (k regKey) keys() []string {
	var out []string
	if k == 0 {
		return nil
	}
	for i := uint32(0); ; i++ {
		var b [512]uint16
		n := uint32(len(b))
		if syscall.RegEnumKeyEx(syscall.Handle(k), i, &b[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		out = append(out, syscall.UTF16ToString(b[:n]))
	}
}

var pRegEnumVal = adv.NewProc("RegEnumValueW")

// 每个值的名字和内容
func (k regKey) values(f func(name string, b []byte)) {
	if k == 0 {
		return
	}
	data := make([]byte, 4096)
	for i := 0; ; i++ {
		var b [2048]uint16
		n, m := uint32(len(b)), uint32(len(data))
		r, _, _ := pRegEnumVal.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&m)))
		if r == 234 {
			continue
		}
		if r != 0 {
			return
		}
		f(syscall.UTF16ToString(b[:n]), data[:m])
	}
}

var pExpand = k32.NewProc("ExpandEnvironmentStringsW")

func expandEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b [4096]uint16
	if n, _, _ := pExpand.Call(uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(&b[0])), 4096); n == 0 || n > 4096 {
		return s
	}
	return syscall.UTF16ToString(b[:])
}
