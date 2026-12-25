package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// 帮手是管理员，但谁都能启动它、谁都能往它的标准输入里写，所以不能让别的程序借它的眼睛。
// 位置一律先用你的身份走到，走得到才算；往里量时从手里这个文件夹一层一层往下，不跟链接，中途被调包也骗不过去

// 换成你的身份打开一个文件夹。打不开的，说明你本来就看不到
func (e *eyes) openAs(dir string) int {
	open := func() int {
		fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
		if err != nil {
			return -1
		}
		return fd
	}
	if e.uid == 0 {
		return open()
	}
	done := make(chan int)
	go func() {
		runtime.LockOSThread() // 不解锁：这个线程换过身份，用完就扔
		gid, uid := uintptr(e.gids[0]), uintptr(e.uid)
		_, _, a := syscall.RawSyscall(syscall.SYS_SETGROUPS, uintptr(len(e.gids)), uintptr(unsafe.Pointer(&e.gids[0])), 0)
		_, _, b := syscall.RawSyscall(syscall.SYS_SETRESGID, gid, gid, gid)
		_, _, c := syscall.RawSyscall(syscall.SYS_SETRESUID, uid, uid, uid)
		if a != 0 || b != 0 || c != 0 { // 有一步没换成，就还带着管理员的本事，不能算数
			done <- -1
			return
		}
		done <- open()
	}()
	return <-done
}

func (e *eyes) canSee(dir string) bool {
	fd := e.openAs(dir)
	if fd >= 0 {
		syscall.Close(fd)
	}
	return fd >= 0
}

// 一个你进不去的文件夹，整个占多大。它所在的那一层你得看得到，不然连它在不在都不说
func (e *eyes) weigh(dir string) int64 {
	if !strings.HasPrefix(dir, "/") || dir == "/" || filepath.Clean(dir) != dir {
		return 0
	}
	fd := e.openAs(filepath.Dir(dir))
	if fd < 0 {
		return 0
	}
	up, err := os.OpenRoot("/proc/self/fd/" + strconv.Itoa(fd))
	syscall.Close(fd)
	if err != nil {
		return 0
	}
	defer up.Close()
	return weighIn(up, filepath.Base(dir), dir)
}

// 不出这块硬盘
func weighIn(up *os.Root, name, path string) (n int64) {
	was, err := up.Lstat(name)
	if err != nil || !was.IsDir() || skipDir(path) || !ourDisk(uint64(was.Sys().(*syscall.Stat_t).Dev)) {
		return
	}
	r, err := up.OpenRoot(name)
	if err != nil {
		return
	}
	defer r.Close()
	if now, err := r.Stat("."); err != nil || !os.SameFile(was, now) { // 刚看是文件夹，打开时换成了链接
		return
	}
	f, err := r.Open(".")
	if err != nil {
		return
	}
	defer f.Close()
	for {
		l, err := f.ReadDir(1024)
		for _, x := range l {
			if x.IsDir() {
				n += weighIn(r, x.Name(), under(path, x.Name()))
			} else if x.Type().IsRegular() {
				if fi, err := r.Lstat(x.Name()); err == nil {
					n += sizeOnDisk(fi)
				}
			}
		}
		if err != nil { // 看完了，或者看不下去了
			return
		}
	}
}
