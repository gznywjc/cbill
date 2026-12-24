package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// 右下角的小图标。平时这里没有任何动静。

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	pRegClass   = user32.NewProc("RegisterClassExW")
	pCreateWin  = user32.NewProc("CreateWindowExW")
	pDefProc    = user32.NewProc("DefWindowProcW")
	pGetMsg     = user32.NewProc("GetMessageW")
	pDispatch   = user32.NewProc("DispatchMessageW")
	pPostMsg    = user32.NewProc("PostMessageW")
	pPostQuit   = user32.NewProc("PostQuitMessage")
	pFindWin    = user32.NewProc("FindWindowW")
	pLoadImage  = user32.NewProc("LoadImageW")
	pMsgBox     = user32.NewProc("MessageBoxW")
	pRegMsg     = user32.NewProc("RegisterWindowMessageW")
	pNewMenu    = user32.NewProc("CreatePopupMenu")
	pAddMenu    = user32.NewProc("AppendMenuW")
	pTrackMenu  = user32.NewProc("TrackPopupMenu")
	pDelMenu    = user32.NewProc("DestroyMenu")
	pSetFront   = user32.NewProc("SetForegroundWindow")
	pCursor     = user32.NewProc("GetCursorPos")
	pMetrics    = user32.NewProc("GetSystemMetrics")
	pNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	pShellExec  = shell32.NewProc("ShellExecuteW")
	pModule     = k32.NewProc("GetModuleHandleW")
	pMutex      = k32.NewProc("CreateMutexW")
)

const (
	className = "CBillTrayWindow"
	msgTray   = 0x8001
	msgOpen   = 0x8002
	msgQuit   = 0x8003
)

type notifyData struct {
	size        uint32
	hwnd        uintptr
	id          uint32
	flags       uint32
	callback    uint32
	icon        uintptr
	tip         [128]uint16
	state       uint32
	stateMask   uint32
	info        [256]uint16
	version     uint32
	infoTitle   [64]uint16
	infoFlags   uint32
	guid        syscall.GUID
	balloonIcon uintptr
}

type Tray struct {
	hwnd    uintptr
	icon    uintptr
	taskbar uintptr
	tip     string
	onOpen  func()
	onAuto  func() bool // 切换开机启动，返回切换后的状态
	isAuto  func() bool
	onNote  func() // 点了通知
	onEnd   func() // 关机或退出前存盘
}

func msgBox(text string) {
	pMsgBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(tr("C 盘账本")))), 0x40)
}

var (
	pWinText  = user32.NewProc("GetWindowTextW")
	pCloseHnd = k32.NewProc("CloseHandle")
)

func trayTitle() string { return "C 盘账本 " + version }

const (
	seatFree = iota // 没有别的在跑，位子已经占住
	seatSame        // 同一个版本在跑
	seatHeld        // 别的一直不肯退
)

// 同一个版本已经在运行：让它把窗口打开，自己退出。
// 在运行的是别的版本：请它存好盘退出，由这一个接手。更新时直接双击新版就行，不用先去关旧的。
// take 为真时，同一个版本也要接手：刚装好的那一份，来替换下载文件夹里的那一份。
func waitSeat(take bool) int {
	for t0 := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		m, _, e := pMutex.Call(0, 0, uintptr(unsafe.Pointer(u16("Local\\CBillSingle"))))
		if e != syscall.Errno(183) {
			return seatFree
		}
		pCloseHnd.Call(m) // 不放手的话，旧版退出了这里也看不出来
		if h, _, _ := pFindWin.Call(uintptr(unsafe.Pointer(u16(className))), 0); h != 0 {
			var b [64]uint16
			pWinText.Call(h, uintptr(unsafe.Pointer(&b[0])), 64)
			if !take && syscall.UTF16ToString(b[:]) == trayTitle() {
				pSetFront.Call(h)
				pPostMsg.Call(h, msgOpen, 0, 0)
				return seatSame
			}
			pPostMsg.Call(h, msgQuit, 0, 0)
			// 0.7 以前的窗口是借 Edge 开的，不会自己关
			if w, _, _ := pFindWin.Call(uintptr(unsafe.Pointer(u16("Chrome_WidgetWin_1"))), uintptr(unsafe.Pointer(u16("C 盘账本")))); w != 0 {
				pPostMsg.Call(w, 0x10, 0, 0)
			}
		}
		if time.Since(t0) > 30*time.Second {
			return seatHeld
		}
	}
}

func alreadyRunning(take bool) bool {
	s := waitSeat(take)
	if s == seatHeld {
		msgBox(tr("旧版的 C 盘账本一直没有退出。\n\n请右键点右下角的小图标，选“退出，停止记账”，再打开这个。"))
	}
	return s != seatFree
}

func takeSeat() bool { return waitSeat(true) == seatFree }

func (t *Tray) data(flags uint32) *notifyData {
	d := &notifyData{hwnd: t.hwnd, id: 1, flags: flags, callback: msgTray, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(*d))
	put(d.tip[:], t.tip)
	return d
}

func put(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (t *Tray) add() { pNotifyIcon.Call(0, uintptr(unsafe.Pointer(t.data(1|2|4)))) }

func (t *Tray) Tip(s string) {
	if t.hwnd != 0 && s != t.tip {
		t.tip = s
		pNotifyIcon.Call(1, uintptr(unsafe.Pointer(t.data(4))))
	}
}

func (t *Tray) Balloon(title, text string) {
	d := t.data(0x10)
	put(d.infoTitle[:], title)
	put(d.info[:], text)
	d.infoFlags = 0x10 // 不出声
	pNotifyIcon.Call(1, uintptr(unsafe.Pointer(d)))
}

func (t *Tray) Quit() { pPostMsg.Call(t.hwnd, msgQuit, 0, 0) }

func (t *Tray) menu() {
	m, _, _ := pNewMenu.Call()
	item := func(id uintptr, s string, flags uintptr) {
		pAddMenu.Call(m, flags, id, uintptr(unsafe.Pointer(u16(s))))
	}
	item(1, tr("打开账本"), 0)
	check := uintptr(0)
	if t.isAuto() {
		check = 8
	}
	item(2, tr("开机自动开始记"), check)
	pAddMenu.Call(m, 0x800, 0, 0)
	item(3, tr("退出，停止记账"), 0)
	var pt struct{ x, y int32 }
	pCursor.Call(uintptr(unsafe.Pointer(&pt)))
	pSetFront.Call(t.hwnd)
	r, _, _ := pTrackMenu.Call(m, 0x100|0x20, uintptr(pt.x), uintptr(pt.y), 0, t.hwnd, 0)
	pDelMenu.Call(m)
	switch r {
	case 1:
		go t.onOpen()
	case 2:
		go t.onAuto()
	case 3:
		t.Quit()
	}
}

func (t *Tray) proc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch {
	case msg == msgTray && l&0xffff == 0x202: // 左键
		go t.onOpen()
	case msg == msgTray && (l&0xffff == 0x205 || l&0xffff == 0x7b): // 右键
		t.menu()
	case msg == msgOpen: // 第二次双击程序
		go t.onOpen()
	case msg == msgTray && l&0xffff == 0x405:
		go t.onNote()
	case msg == msgQuit:
		pPostQuit.Call(0)
	case msg == 0x11: // 系统要关机了
		return 1
	case msg == 0x16 && w != 0:
		t.onEnd()
	case t.taskbar != 0 && uintptr(msg) == t.taskbar: // 资源管理器重启后图标要重新放
		t.add()
	default:
		r, _, _ := pDefProc.Call(hwnd, uintptr(msg), w, l)
		return r
	}
	return 0
}

// Run 必须在主线程上跑，直到退出
func (t *Tray) Run(ready func()) error {
	runtime.LockOSThread()
	inst, _, _ := pModule.Call(0)
	wc := struct {
		size, style        uint32
		proc               uintptr
		clsExtra, wndExtra int32
		inst, icon, cursor uintptr
		brush              uintptr
		menu, name         *uint16
		small              uintptr
	}{proc: syscall.NewCallback(t.proc), inst: inst, name: u16(className)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, e := pRegClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return e
	}
	h, _, e := pCreateWin.Call(0, uintptr(unsafe.Pointer(u16(className))), uintptr(unsafe.Pointer(u16(trayTitle()))), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		return e
	}
	t.hwnd = h
	t.taskbar, _, _ = pRegMsg.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	cx, _, _ := pMetrics.Call(49)
	t.icon, _, _ = pLoadImage.Call(inst, 1, 1, cx, cx, 0)
	t.add()
	ready()
	var m [6]uint64
	for {
		if r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0); int32(r) <= 0 {
			break
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m[0])))
	}
	pNotifyIcon.Call(2, uintptr(unsafe.Pointer(t.data(0))))
	return nil
}
