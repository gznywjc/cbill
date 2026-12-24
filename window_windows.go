package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 窗口。单独一个进程：关掉窗口它就整个退出，内存全部还回去；它出了问题也不影响后台记账。
// 里面的内容由系统自带的 WebView2 画，Windows 11 和更新过的 Windows 10 都有。

const winClass = "CBillMainWindow"

var (
	dwm         = syscall.NewLazyDLL("dwmapi.dll")
	gdi32       = syscall.NewLazyDLL("gdi32.dll")
	pDwmSet     = dwm.NewProc("DwmSetWindowAttribute")
	pBrush      = gdi32.NewProc("CreateSolidBrush")
	pDelObj     = gdi32.NewProc("DeleteObject")
	pShow       = user32.NewProc("ShowWindow")
	pClientRect = user32.NewProc("GetClientRect")
	pSetPos     = user32.NewProc("SetWindowPos")
	pTranslate  = user32.NewProc("TranslateMessage")
	pDestroy    = user32.NewProc("DestroyWindow")
	pSetTimer   = user32.NewProc("SetTimer")
	pDpiSys     = user32.NewProc("GetDpiForSystem")
	pDpiWin     = user32.NewProc("GetDpiForWindow")
	pLoadCursor = user32.NewProc("LoadCursorW")
	pSysParam   = user32.NewProc("SystemParametersInfoW")
	pGetPlace   = user32.NewProc("GetWindowPlacement")
	pSetPlace   = user32.NewProc("SetWindowPlacement")
	pFillRect   = user32.NewProc("FillRect")
	pInvalidate = user32.NewProc("InvalidateRect")
	pIsIconic   = user32.NewProc("IsIconic")
	pAllowFront = user32.NewProc("AllowSetForegroundWindow")
	pMonitor    = user32.NewProc("MonitorFromRect")
	pSetText    = user32.NewProc("SetWindowTextW")

	iidEnv         = guid(0xb96d755e, 0x0319, 0x4e92, 0xa29623436f46a1fc)
	iidEnvDone     = guid(0x4e8a3389, 0xc9d8, 0x4bd2, 0xb6b5124fee6cc14d)
	iidCtlDone     = guid(0x6c4819f3, 0xc9b7, 0x4260, 0x8127c9f5bde7f68c)
	iidNavStart    = guid(0x9adbe429, 0xf36d, 0x432b, 0x9ddcf8881fbd76e3)
	iidNavDone     = guid(0xd33a35bf, 0x1c49, 0x4f98, 0x93ab006e0533fe1c)
	iidMessage     = guid(0x57213f19, 0x00e6, 0x49fa, 0x8e07898ea01ecbd2)
	iidFailed      = guid(0x79e0aea4, 0x990b, 0x42d9, 0xaa1d0fcc2e5bc7f1)
	iidNewWin      = guid(0xd4c185fe, 0xc81c, 0x4989, 0x97af2d3fa7ab5651)
	iidSettings3   = guid(0xfdb5ab74, 0xaf33, 0x4854, 0x84f00a631deb5eba)
	iidController2 = guid(0xc979903e, 0xd4ca, 0x4228, 0x92eb47ee3fa96eab)
)

type rect struct{ l, t, r, b int32 }

var evToken int64 // 登记事件时系统要往里写东西，用不上，但地址不能变

type mainWin struct {
	hwnd  uintptr
	brush uintptr
	ctl   *com
	view  *com
	place string // 记住窗口上次的位置和大小
	log   func(string, ...any)
}

// 后台进程这边：打开窗口，已经开着就提到前面来
func (a *App) window() error {
	a.openMu.Lock()
	defer a.openMu.Unlock()
	for t0 := time.Now(); time.Since(t0) < 10*time.Second; time.Sleep(100 * time.Millisecond) {
		h, _, _ := pFindWin.Call(uintptr(unsafe.Pointer(u16(winClass))), 0)
		if h == 0 {
			break
		}
		var pid uint32
		if pWinPid.Call(h, uintptr(unsafe.Pointer(&pid))); pid == a.winPid && pid != 0 {
			pPostMsg.Call(h, msgOpen, 0, 0)
			pSetFront.Call(h)
			return nil
		}
		pPostMsg.Call(h, 0x10, 0, 0) // 刚接手时，上一份程序的窗口还没来得及关。请它关掉，等它走了再开自己的
	}
	if time.Since(a.opened) < 10*time.Second { // 刚启动，窗口还没画出来：连着点两下也只开一个
		return nil
	}
	url, err := a.web.Open("127.0.0.1:0")
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, "-window")
	var wrong bytes.Buffer
	c.Stderr = &wrong
	in, err := c.StdinPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		return err
	}
	a.opened, a.winPid = time.Now(), uint32(c.Process.Pid)
	pAllowFront.Call(uintptr(c.Process.Pid))
	fmt.Fprintf(in, "%s\n%s\n", url, a.look()) // 管道一直开着；后台退出时管道断开，窗口跟着关
	t0 := time.Now()
	go func() {
		c.Wait()
		in.Close()
		a.openMu.Lock()
		a.opened, a.winPid = time.Time{}, 0
		a.openMu.Unlock()
		a.web.Closed()
		if code := c.ProcessState.ExitCode(); code != 0 {
			if a.test != "" {
				write(filepath.Join(a.test, "窗口出错.txt"), fmt.Sprintf("退出码 %x\n%s", uint32(code), wrong.String()))
			}
			if code == 3 || time.Since(t0) < 30*time.Second { // 这台电脑没有 WebView2，或者它起不来
				a.browser()
			}
		}
	}()
	return nil
}

func findWebView() string {
	const id = `Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, k := range []struct {
		root syscall.Handle
		path string
	}{{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + id}, {syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\` + id}, {syscall.HKEY_CURRENT_USER, `Software\` + id}} {
		if d := regOpen(k.root, k.path).str("EBWebView"); d != "" {
			p := filepath.Join(d, "EBWebView", map[string]string{"amd64": "x64", "arm64": "arm64", "386": "x86"}[runtime.GOARCH], "EmbeddedBrowserWebView.dll")
			if _, err := os.Stat(p); err == nil && filepath.IsAbs(p) {
				return p
			}
		}
	}
	return ""
}

func systemDark() bool {
	k := regOpen(syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	v, ok := k.num("AppsUseLightTheme")
	return ok && v == 0
}

func rgb(hex string) uint32 { // #rrggbb → 0x00bbggrr
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil || len(hex) != 7 {
		return 0
	}
	return uint32(n>>16&255 | n&0xff00 | n&255<<16)
}

// 标题栏和界面同一个颜色，看起来是一体的（Windows 11 起支持，旧系统只跟随深浅）
func (w *mainWin) paint(dark bool, back, ink string) {
	set := func(attr uintptr, v uint32) { pDwmSet.Call(w.hwnd, attr, uintptr(unsafe.Pointer(&v)), 4) }
	d := uint32(0)
	if dark {
		d = 1
	}
	set(20, d)
	set(35, rgb(back))
	set(36, rgb(ink))
	old := w.brush
	w.brush, _, _ = pBrush.Call(uintptr(rgb(back)))
	if old != 0 {
		pDelObj.Call(old)
	}
	pInvalidate.Call(w.hwnd, 0, 1)
	if w.ctl != nil {
		if c2 := w.ctl.query(iidController2); c2 != nil {
			c := rgb(back)
			c2.call(27, uintptr(0xff|c&255<<8|c>>8&255<<16|c>>16&255<<24))
			c2.release()
		}
	}
}

func (w *mainWin) fit() {
	if w.ctl != nil {
		var r rect
		pClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		w.ctl.call(6, uintptr(unsafe.Pointer(&r)))
	}
}

func (w *mainWin) proc(h uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case 0x05: // 大小变了
		if w.ctl != nil && wp != 1 {
			w.fit()
		}
		if w.ctl != nil {
			show := uintptr(1)
			if wp == 1 { // 最小化时让里面停下来，不费电
				show = 0
			}
			w.ctl.call(4, show)
		}
		return 0
	case 0x03:
		if w.ctl != nil {
			w.ctl.call(23)
		}
	case 0x07:
		if w.ctl != nil {
			w.ctl.call(12, 0)
		}
		return 0
	case 0x14: // 擦背景
		var r rect
		pClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
		pFillRect.Call(wp, uintptr(unsafe.Pointer(&r)), w.brush)
		return 1
	case 0x24: // 最小能缩到多小
		dpi := w.dpi(h)
		m := (*[10]int32)(msgPtr(lp))
		m[6], m[7] = int32(880*dpi/96), int32(580*dpi/96)
		return 0
	case 0x2e0: // 换到缩放比例不同的屏幕
		r := (*rect)(msgPtr(lp))
		pSetPos.Call(h, 0, uintptr(r.l), uintptr(r.t), uintptr(r.r-r.l), uintptr(r.b-r.t), 0x14)
		return 0
	case 0x113: // 太久没起来
		if w.view == nil {
			w.log("等了 20 秒还没起来")
			os.Exit(3)
		}
		return 0
	case msgOpen:
		if r, _, _ := pIsIconic.Call(h); r != 0 {
			pShow.Call(h, 9)
		}
		pSetFront.Call(h)
		return 0
	case 0x10:
		w.savePlace()
		if w.ctl != nil {
			w.ctl.call(24)
			w.ctl = nil
		}
		pDestroy.Call(h)
		return 0
	case 0x02:
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefProc.Call(h, uintptr(msg), wp, lp)
	return r
}

// 消息里带的地址，指向系统自己的内存
func msgPtr(lp uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&lp)) }

func (w *mainWin) dpi(h uintptr) uintptr {
	if pDpiWin.Find() == nil {
		if d, _, _ := pDpiWin.Call(h); d >= 96 {
			return d
		}
	}
	return 96
}

func (w *mainWin) savePlace() {
	var p [11]int32
	p[0] = 44
	if r, _, _ := pGetPlace.Call(w.hwnd, uintptr(unsafe.Pointer(&p[0]))); r != 0 {
		os.WriteFile(w.place, []byte(fmt.Sprint(p[2], p[7], p[8], p[9], p[10])), 0o600)
	}
}

func (w *mainWin) loadPlace() bool {
	b, err := os.ReadFile(w.place)
	if err != nil {
		return false
	}
	var show int32
	var r rect
	if n, _ := fmt.Sscan(string(b), &show, &r.l, &r.t, &r.r, &r.b); n != 5 || r.r-r.l < 400 || r.b-r.t < 300 {
		return false
	}
	if m, _, _ := pMonitor.Call(uintptr(unsafe.Pointer(&r)), 0); m == 0 { // 那块屏幕已经不在了
		return false
	}
	if show != 3 {
		show = 1
	}
	p := [11]int32{44, 0, show, -1, -1, -1, -1, r.l, r.t, r.r, r.b}
	ok, _, _ := pSetPlace.Call(w.hwnd, uintptr(unsafe.Pointer(&p[0])))
	return ok != 0
}

func runWindow() {
	runtime.LockOSThread()
	in := bufio.NewReader(os.Stdin)
	url, _ := in.ReadString('\n')
	look, err := in.ReadString('\n')
	url, look = strings.TrimSpace(url), strings.TrimSpace(look)
	if err != nil || !strings.HasPrefix(url, "http://127.0.0.1:") {
		return
	}
	setLang(langNow())
	exe, _ := os.Executable()
	dir := dataDir()
	w := &mainWin{place: filepath.Join(dir, "window.txt"), log: func(string, ...any) {}}
	t0 := time.Now()
	if strings.Contains(strings.ToLower(filepath.Base(exe)), "test") {
		var all strings.Builder
		w.log = func(f string, v ...any) {
			fmt.Fprintf(&all, "%6d ms  %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(f, v...))
			write(filepath.Join(filepath.Dir(exe), "窗口日志.txt"), all.String())
		}
	}
	fail := func(f string, v ...any) { w.log(f, v...); os.Exit(3) }
	pCoInit.Call(0, 2)

	inst, _, _ := pModule.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	icon, _, _ := pLoadImage.Call(inst, 1, 1, 0, 0, 0x40)
	wc := struct {
		size, style        uint32
		proc               uintptr
		clsExtra, wndExtra int32
		inst, icon, cursor uintptr
		brush              uintptr
		menu, name         *uint16
		small              uintptr
	}{proc: syscall.NewCallback(w.proc), inst: inst, icon: icon, cursor: cursor, name: u16(winClass), small: icon}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, e := pRegClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fail("登记窗口失败：%v", e)
	}
	dpi := uintptr(96)
	if pDpiSys.Find() == nil {
		dpi, _, _ = pDpiSys.Call()
	}
	var work rect
	pSysParam.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	cw, ch := min(int32(1200*dpi/96), work.r-work.l-40), min(int32(790*dpi/96), work.b-work.t-40)
	x, y := work.l+(work.r-work.l-cw)/2, work.t+(work.b-work.t-ch)/2
	h, _, e := pCreateWin.Call(0, uintptr(unsafe.Pointer(u16(winClass))), uintptr(unsafe.Pointer(u16(tr("C 盘账本")))), 0xcf0000, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 0, 0, inst, 0)
	if h == 0 {
		fail("建窗口失败：%v", e)
	}
	w.hwnd = h
	if look == "dark" || look != "light" && systemDark() {
		w.paint(true, "#19201d", "#e4eae6")
	} else {
		w.paint(false, "#e2e6e2", "#1c2421")
	}
	if !w.loadPlace() {
		pShow.Call(h, 5)
	}
	pSetFront.Call(h)
	w.log("窗口已经显示，缩放 %d%%", dpi*100/96)

	dll := findWebView()
	if dll == "" {
		fail("没有找到 WebView2")
	}
	create := syscall.NewLazyDLL(dll).NewProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err := create.Find(); err != nil {
		fail("WebView2 打不开：%v", err)
	}
	for _, v := range []string{"PIPE_FOR_SCRIPT_DEBUGGER", "ADDITIONAL_BROWSER_ARGUMENTS", "BROWSER_EXECUTABLE_FOLDER", "USER_DATA_FOLDER"} {
		os.Setenv("WEBVIEW2_"+v, "") // 不让外面的设置改动这个窗口
	}
	site := strings.Join(strings.SplitN(url, "/", 4)[:3], "/") + "/"
	onEnv := onEvent(iidEnvDone, func(hr, p uintptr) uintptr {
		if bad(hr) || p == 0 {
			fail("WebView2 环境没建成：%x", uint32(hr))
		}
		env := (*com)(msgPtr(p))
		if q := env.query(iidEnv); q != nil {
			env = q
		}
		w.log("WebView2 环境好了")
		if hr := env.call(3, h, onEvent(iidCtlDone, func(hr, p uintptr) uintptr { w.ready(hr, p, site, url, fail); return 0 })); bad(hr) {
			fail("WebView2 控件没建成：%x", uint32(hr))
		}
		return 0
	})
	data := filepath.Join(dir, "window")
	os.MkdirAll(data, 0o700)
	if hr, _, _ := create.Call(1, 0, uintptr(unsafe.Pointer(u16(data))), 0, onEnv); bad(hr) {
		fail("WebView2 没有启动：%x", uint32(hr))
	}
	pSetTimer.Call(h, 1, 20000, 0)
	go func() { // 后台退出了，窗口也跟着关
		in.ReadByte()
		pPostMsg.Call(h, 0x10, 0, 0)
	}()
	var m [6]uint64
	for {
		if r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0); int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m[0])))
		pDispatch.Call(uintptr(unsafe.Pointer(&m[0])))
	}
	w.log("窗口关了")
}

func (w *mainWin) ready(hr, p uintptr, site, url string, fail func(string, ...any)) {
	if bad(hr) || p == 0 {
		fail("WebView2 控件没建成：%x", uint32(hr))
	}
	w.ctl = (*com)(msgPtr(p))
	w.ctl.call(1)
	var v, set *com
	if w.ctl.call(25, uintptr(unsafe.Pointer(&v))); v == nil {
		fail("拿不到 WebView2")
	}
	w.view = v
	if v.call(3, uintptr(unsafe.Pointer(&set))); set != nil {
		for _, n := range []int{8, 10, 12, 14, 16, 18, 20} { // 对话框、状态栏、开发者工具、右键菜单、宿主对象、缩放、错误页：都关掉
			set.call(n, 0)
		}
		if s3 := set.query(iidSettings3); s3 != nil {
			s3.call(24, 0) // 刷新、查找、打印这些浏览器快捷键
			s3.release()
		}
		set.release()
	}
	t := uintptr(unsafe.Pointer(&evToken))
	v.call(7, onEvent(iidNavStart, func(_, a uintptr) uintptr { // 只许显示自己的界面；拖文件进来也不会跳走
		args := (*com)(msgPtr(a))
		var s *uint16
		args.call(3, uintptr(unsafe.Pointer(&s)))
		if !strings.HasPrefix(takeStr(s), site) {
			args.call(8, 1)
		}
		return 0
	}), t)
	v.call(44, onEvent(iidNewWin, func(_, a uintptr) uintptr { (*com)(msgPtr(a)).call(6, 1); return 0 }), t)
	v.call(15, onEvent(iidNavDone, func(_, a uintptr) uintptr {
		var ok, code int32
		(*com)(msgPtr(a)).call(3, uintptr(unsafe.Pointer(&ok)))
		(*com)(msgPtr(a)).call(4, uintptr(unsafe.Pointer(&code)))
		w.log("界面载入：%v %d", ok != 0, code)
		w.ctl.call(12, 0)
		return 0
	}), t)
	v.call(34, onEvent(iidMessage, func(_, a uintptr) uintptr {
		var s *uint16
		(*com)(msgPtr(a)).call(5, uintptr(unsafe.Pointer(&s)))
		switch f := strings.Fields(takeStr(s)); {
		case len(f) == 4 && f[0] == "look":
			w.paint(f[1] == "1", f[2], f[3])
		case len(f) == 2 && f[0] == "lang": // 换了语言，标题也跟着换
			english.Store(f[1] == "en")
			pSetText.Call(w.hwnd, uintptr(unsafe.Pointer(u16(tr("C 盘账本")))))
		}
		return 0
	}), t)
	v.call(25, onEvent(iidFailed, func(_, a uintptr) uintptr {
		var kind int32
		(*com)(msgPtr(a)).call(3, uintptr(unsafe.Pointer(&kind)))
		w.log("WebView2 出了问题：%d", kind)
		if kind == 0 {
			os.Exit(4)
		}
		if kind == 1 {
			w.view.call(31)
		}
		return 0
	}), t)
	w.fit()
	w.ctl.call(4, 1)
	v.call(5, uintptr(unsafe.Pointer(u16(url))))
	w.log("开始载入界面")
}
