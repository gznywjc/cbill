package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// 窗口开在单独的进程里：窗口一关，那个进程就没了，后台只剩记账

var ui struct {
	mu   sync.Mutex
	in   io.WriteCloser // 窗口开着时，往这里写一句就会来到前面
	done chan struct{}
	app  *App
}

func uiRun(a *App, start func()) {
	ui.app, ui.done = a, make(chan struct{})
	start()
	<-ui.done
}

func uiWords() {} // 窗口自己会听页面说换了语言

func uiQuit() {
	ui.mu.Lock()
	if ui.in != nil {
		ui.in.Close()
	}
	ui.mu.Unlock()
	time.Sleep(100 * time.Millisecond)
	close(ui.done)
}

func uiNotify(title, text string) { go notify(title, text, func() { ui.app.follow() }) }

func uiOpen(u string, closed func()) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if ui.in != nil {
		if _, err := io.WriteString(ui.in, "show\n"); err == nil {
			return
		}
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		fmt.Fprintln(os.Stderr, tr("这里没有桌面，窗口开不了。账还在后台记着。"))
		closed()
		return
	}
	me, err := os.Executable()
	if err != nil {
		return
	}
	c := exec.Command(me, "-window")
	c.Env = append(os.Environ(), "WEBKIT_DISABLE_DMABUF_RENDERER=1") // 有的显卡驱动开着它会一片空白
	in, _ := c.StdinPipe()
	if c.Start() != nil {
		openIn(u)
		return
	}
	icon := filepath.Join(dataDir(), "icon.png")
	if _, err := os.Stat(icon); err != nil {
		os.WriteFile(icon, iconPNG, 0o600)
	}
	io.WriteString(in, u+"\n"+icon+"\n") // 地址里有钥匙，不放在命令行里
	ui.in = in
	go func() {
		err := c.Wait()
		ui.mu.Lock()
		ui.in = nil
		ui.mu.Unlock()
		var x *exec.ExitError
		if errors.As(err, &x) && x.ExitCode() == 3 { // 没有 WebKit
			openIn(u)
			return
		}
		closed()
	}()
}

// 没有 WebKit 时的退路：借 Chrome 一类的浏览器开一个不带地址栏的窗口；再没有就用平时的浏览器
func openIn(u string) {
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(n); err == nil {
			c := exec.Command(p, "--app="+u, "--window-size=1200,800")
			c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if c.Start() == nil {
				go c.Wait()
				return
			}
		}
	}
	openWith(u, "")
}

func windowProcess() {
	r := bufio.NewReader(os.Stdin)
	u, _ := r.ReadString('\n')
	icon, _ := r.ReadString('\n')
	u, icon = strings.TrimSpace(u), strings.TrimSpace(icon)
	if x, err := url.Parse(u); err != nil || x.Hostname() != "127.0.0.1" {
		os.Exit(2)
	}
	setLang(langNow())
	look := (&App{}).look()
	os.Exit(showWindow(u, english.Load(), look == "dark" || look == "auto" && systemDark(), icon))
}

func systemDark() bool {
	o, err := ask(2*time.Second, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme")
	return err == nil && strings.Contains(o, "dark")
}

func openApps() map[string]bool { // 正开着的程序，按文件名
	out := map[string]bool{}
	ds, _ := os.ReadDir("/proc")
	for _, d := range ds {
		if x, err := os.Readlink("/proc/" + d.Name() + "/exe"); err == nil {
			out[strings.ToLower(filepath.Base(strings.TrimSuffix(x, " (deleted)")))] = true
		}
	}
	return out
}

func giveBack() {}
