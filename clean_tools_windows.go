package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// 清理时要和系统打交道的部分：看软件是不是开着，暂停和恢复更新服务，以及调用微软自己的清理工具。
//   传递优化缓存    Delete-DeliveryOptimizationCache
//   系统旧部件      DISM /StartComponentCleanup（WinSxS 绝不能自己删）
//   旧系统、缩略图  磁盘清理 cleanmgr /sagerun
//   更新下载残留    按微软的办法：停 bits 和 wuauserv，清空 Download，再启动

// ---------- 软件是不是开着 ----------

var (
	pEnumWin = user32.NewProc("EnumWindows")
	pVisible = user32.NewProc("IsWindowVisible")
	winSeen  map[uint32]bool
	winCB    = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := pVisible.Call(h); v != 0 {
			var pid uint32
			pWinPid.Call(h, uintptr(unsafe.Pointer(&pid)))
			winSeen[pid] = true
		}
		return 1
	})
	procMu sync.Mutex
	procAt time.Time
	procs  map[string]bool
)

// 正在运行的程序，名字小写；值是它有没有看得见的窗口
func running() map[string]bool {
	procMu.Lock()
	defer procMu.Unlock()
	if procs != nil && time.Since(procAt) < time.Second { // 一次要问二十来条规则，不用每条都重新看
		return procs
	}
	s, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return procs
	}
	defer syscall.CloseHandle(s)
	winSeen = map[uint32]bool{}
	pEnumWin.Call(winCB, 0)
	m := map[string]bool{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(s, &e); err == nil; err = syscall.Process32Next(s, &e) {
		n := strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))
		m[n] = m[n] || winSeen[e.ProcessID]
	}
	procs, procAt = m, time.Now()
	return m
}

func (winCleaner) Busy(r CleanRule) string {
	if len(r.Procs) == 0 {
		return ""
	}
	on, seen := false, false
	ps := running()
	for _, p := range r.Procs {
		if w, ok := ps[p]; ok {
			on, seen = true, seen || w
		}
	}
	switch {
	case !on:
		return ""
	case !seen: // 缩在右下角，或者像 Edge 那样关了窗口还留在后台
		return trf("%s（窗口关了，但还在后台）", tr(r.App))
	}
	return tr(r.App)
}

// ---------- Windows 更新 ----------

// 更新装到一半时不能动它的东西。返回空表示可以动
func updating() string {
	if _, ok := running()["tiworker.exe"]; ok {
		return tr("Windows 正在装更新，过一会儿再清")
	}
	for _, p := range []string{`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`, `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`} {
		if k := regOpen(syscall.HKEY_LOCAL_MACHINE, p, 0x100); k != 0 {
			k.close()
			return tr("有更新等着重启才能装完，先重启电脑再清")
		}
	}
	return ""
}

var (
	pScmOpen  = adv.NewProc("OpenSCManagerW")
	pSvcOpen  = adv.NewProc("OpenServiceW")
	pSvcAsk   = adv.NewProc("QueryServiceStatus")
	pSvcCtl   = adv.NewProc("ControlService")
	pSvcStart = adv.NewProc("StartServiceW")
	pSvcClose = adv.NewProc("CloseServiceHandle")
)

const (
	svcStopped  = 1
	svcStarting = 2
	svcStopping = 3
	svcRunning  = 4
)

func svcState(h uintptr) uint32 {
	var st [7]uint32
	pSvcAsk.Call(h, uintptr(unsafe.Pointer(&st[0])))
	return st[1]
}

func svcStop(h uintptr) bool {
	for t0 := time.Now(); time.Since(t0) < 30*time.Second; time.Sleep(300 * time.Millisecond) {
		switch svcState(h) {
		case svcStopped:
			return true
		case svcRunning:
			var st [7]uint32
			pSvcCtl.Call(h, 1, uintptr(unsafe.Pointer(&st[0])))
		}
	}
	return false
}

func svcResume(h uintptr) bool {
	for t0 := time.Now(); time.Since(t0) < 30*time.Second; time.Sleep(300 * time.Millisecond) {
		switch svcState(h) {
		case svcRunning, svcStarting:
			return true
		case svcStopped:
			pSvcStart.Call(h, 0, 0)
		}
	}
	return false
}

// 停下几个服务，做完 f 再恢复原样：原来开着的一定重新启动，中途出错也一样；原来没开的不动。
// 不改它们的启动方式，所以就算这时候突然断电，系统下次检查更新时也会自己把它们叫起来。
func paused(names []string, f func()) (note string) {
	scm, _, _ := pScmOpen.Call(0, 0, 1)
	if scm == 0 {
		return tr("Windows 更新正忙，没有清")
	}
	defer pSvcClose.Call(scm)
	var was []uintptr
	defer func() {
		for i := len(was) - 1; i >= 0; i-- {
			if !svcResume(was[i]) {
				note = tr("Windows 更新的服务没有自己恢复，重启一下电脑就好")
			}
			pSvcClose.Call(was[i])
		}
	}()
	for _, n := range names {
		h, _, e := pSvcOpen.Call(scm, uintptr(unsafe.Pointer(u16(n))), 0x4|0x10|0x20) // 查询、启动、停止
		if h == 0 {
			if e == syscall.Errno(1060) { // 这台电脑上没有这个服务
				continue
			}
			return tr("Windows 更新正忙，没有清")
		}
		if svcState(h) == svcStopped {
			pSvcClose.Call(h)
			continue
		}
		was = append(was, h) // 先记下再停：没停下来也要负责恢复
		if !svcStop(h) {
			return tr("Windows 更新正忙，没有清")
		}
	}
	f()
	return ""
}

// ---------- 微软自己的清理工具 ----------

func system32(p string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", p) }

var sxsAt atomic.Int64 // 上次清旧部件的时间，刚清过就不再列出来

func sxsReady() bool { return time.Since(time.Unix(sxsAt.Load(), 0)) > 7*day }

func (c winCleaner) useTool(r CleanRule, res *CleanResult) {
	size := func() int64 { n, _ := c.Measure(r, time.Now().Add(20*time.Second)); return n }
	free0, _ := freeBytes(`C:\`)
	gained := func() int64 { n, _ := freeBytes(`C:\`); return max(0, n-free0) }
	switch r.Tool {
	case "recycle":
		n := recycleSize(r.root())
		if e, _, _ := pRecycleDel.Call(0, uintptr(unsafe.Pointer(u16(r.root()))), 7); e != 0 { // 不弹窗、无进度、无声音
			res.Note = tr("没能清空")
			return
		}
		res.Freed = n - recycleSize(r.root())
	case "update":
		if res.Note = updating(); res.Note != "" {
			return
		}
		roots, note := rootsOf(r)
		if len(roots) == 0 {
			res.Note = note
			return
		}
		res.Note = paused([]string{"bits", "wuauserv"}, func() {
			for _, root := range roots {
				newSweep(root, r, res).top(root)
			}
		})
	case "delivery":
		n := size()
		_, err := hidden(system32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; Delete-DeliveryOptimizationCache -Force")
		if res.Freed = max(0, n-size()); err != nil && res.Freed == 0 {
			res.Note = tr("系统的工具没有清成")
		}
	case "winsxs":
		if res.Note = updating(); res.Note != "" {
			return
		}
		_, err := hidden(system32("Dism.exe"), "/Online", "/Cleanup-Image", "/StartComponentCleanup", "/NoRestart")
		var x *exec.ExitError
		if err != nil && !(errors.As(err, &x) && x.ExitCode() == 3010) { // 3010：清好了，重启后生效
			res.Note = tr("系统的工具没有清成，重启一次电脑再试")
			return
		}
		sxsAt.Store(time.Now().Unix())
		res.Freed = gained()
	case "oldwin":
		err := diskCleanup("Previous Installations", time.Hour, func() bool { _, e := os.Lstat(expand(r.Dirs[0])); return e != nil })
		res.Freed = gained()
		if _, e := os.Lstat(expand(r.Dirs[0])); e == nil && (err != nil || size() > 100<<20) {
			res.Note = tr("没有清掉，可以到 Windows 设置里的“存储”，点“临时文件”去删")
		}
	case "thumb":
		n := size()
		if err := diskCleanup("Thumbnail Cache", 4*time.Minute, func() bool { return size() < 1<<20 }); err != nil {
			res.Note = tr("系统的工具没有清成")
		}
		res.Freed = max(0, n-size())
	}
}

const volumeCaches = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\VolumeCaches`

var (
	pRegSet = adv.NewProc("RegSetValueExW")
	pRegDel = adv.NewProc("RegDeleteValueW")
)

// 系统自带的“磁盘清理”，只勾一项让它去做。勾选的办法是微软写明的：
// 在那一项下面记一个 StateFlags 加编号，再用 /sagerun:编号 运行。跑完就把记号去掉
//
// 它清完以后常常不自己退出，停在一个看不见的“清理完成”上。所以要清的东西已经没了（gone），
// 它又歇着没在干活，就当它做完了，把它关掉
func diskCleanup(item string, most time.Duration, gone func() bool) error {
	top := regOpen(syscall.HKEY_LOCAL_MACHINE, volumeCaches, 0x100)
	items := top.keys()
	top.close()
	has := false
	used := map[string]bool{}
	for _, x := range items {
		has = has || strings.EqualFold(x, item)
		k := regOpen(syscall.HKEY_LOCAL_MACHINE, volumeCaches+`\`+x, 0x100)
		k.values(func(name string, _ []byte) { used[strings.ToLower(name)] = true })
		k.close()
	}
	if !has {
		return errors.New("no such handler")
	}
	no := 7431
	for used[strings.ToLower(fmt.Sprintf("StateFlags%04d", no))] { // 别的工具用过的编号不碰，免得连带清了别的
		no++
	}
	flag := fmt.Sprintf("StateFlags%04d", no)
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, u16(volumeCaches+`\`+item), 0, 0x2|0x100, &k); err != nil {
		return err
	}
	defer syscall.RegCloseKey(k)
	two := uint32(2)
	if e, _, _ := pRegSet.Call(uintptr(k), uintptr(unsafe.Pointer(u16(flag))), 0, 4, uintptr(unsafe.Pointer(&two)), 4); e != 0 {
		return syscall.Errno(e)
	}
	defer pRegDel.Call(uintptr(k), uintptr(unsafe.Pointer(u16(flag))))
	c := exec.Command(system32("cleanmgr.exe"), fmt.Sprintf("/sagerun:%d", no)) // 不藏它的窗口：有进度，也可以取消
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	h, _ := syscall.OpenProcess(0x1000, false, uint32(c.Process.Pid))
	defer syscall.CloseHandle(h)
	idle, last := 0, int64(-1)
	for t0 := time.Now(); time.Since(t0) < most; {
		select {
		case err := <-done:
			return err
		case <-time.After(2 * time.Second):
		}
		var made, end, kernel, user syscall.Filetime
		syscall.GetProcessTimes(h, &made, &end, &kernel, &user)
		if used := kernel.Nanoseconds() + user.Nanoseconds(); used != last {
			idle, last = 0, used
		} else if idle++; idle >= 4 && gone() {
			c.Process.Kill()
			return nil
		}
	}
	return errors.New("timed out") // 不再等它，也不去动它
}
