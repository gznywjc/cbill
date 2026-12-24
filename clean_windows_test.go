package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestCleanDirSafety(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	mk := func(size int, p ...string) string {
		f := filepath.Join(append([]string{dir}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, make([]byte, size), 0o644)
		return f
	}
	has := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	a, b := mk(1<<20, "c", "x", "1"), mk(1<<20, "c", "x", "y", "2")
	busy, other := mk(1<<20, "c", "busy", "u"), mk(1<<20, "c", "busy", "o")
	old, fresh := mk(1<<20, "c", "old.tmp"), mk(1<<20, "c", "new.tmp")
	h, err := syscall.CreateFile(u16(busy), 0xC0000000, 1, nil, 3, 0x80, 0)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{old, fresh} {
		if p == old {
			setTimes(p, past)
		}
	}
	var r CleanResult
	cleanDir(filepath.Join(dir, "c"), 72*time.Hour, true, &r) // 只有 old.tmp 够旧
	if has(old) || !has(fresh) || !has(a) || r.Files != 1 {
		t.Fatalf("按时间清：%+v", r)
	}
	r = CleanResult{}
	cleanDir(filepath.Join(dir, "c"), 0, true, &r)
	if has(a) || has(b) || has(filepath.Join(dir, "c", "x")) || !has(busy) || !has(other) || r.Skipped == 0 {
		t.Fatalf("正在用的要跳过：%+v", r)
	}
	syscall.CloseHandle(h)
	if root, _ := realRoot(filepath.Join(dir, "没有这个文件夹")); root != "" {
		t.Fatal(root)
	}
}

func setTimes(p string, at time.Time) {
	h, _ := syscall.CreateFile(u16(p), 0x100, 7, nil, 3, 0x80, 0)
	ftm := syscall.NsecToFiletime(at.UnixNano())
	k32.NewProc("SetFileTime").Call(uintptr(h), uintptr(unsafe.Pointer(&ftm)), 0, uintptr(unsafe.Pointer(&ftm)))
	syscall.CloseHandle(h)
}

func TestStructSizes(t *testing.T) {
	if n := unsafe.Sizeof(notifyData{}); n != 976 {
		t.Fatal("NOTIFYICONDATAW", n)
	}
}
