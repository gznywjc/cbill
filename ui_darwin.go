package main

/*
#include "mac_darwin.h"
*/
import "C"

import (
	"bufio"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// 菜单栏图标、系统通知在这个进程里；窗口开在单独的进程里，关了就整个没了，后台只剩记账。
// 两边用管道说话，一行一句：这边说 show、words …、reveal …，那边说 quit、follow

var ui struct {
	app   *App
	start func()
	out   chan<- change

	mu sync.Mutex
	in io.WriteCloser // 窗口开着时才有
}

func uiRun(a *App, start func()) {
	ui.app, ui.start = a, start
	uiWords()
	C.mac_run()
}

func uiText() string {
	b, _ := json.Marshal(map[string]string{"name": tr("C 盘账本"), "open": tr("打开 C 盘账本"), "quit": tr("退出（不再记录）"), "hide": tr("隐藏窗口"), "edit": tr("编辑"), "undo": tr("撤销"), "cut": tr("剪切"), "copy": tr("拷贝"), "paste": tr("粘贴"), "all": tr("全选"), "window": tr("窗口"), "min": tr("最小化"), "close": tr("关闭窗口（继续记录）")})
	return string(b)
}

func uiWords() {
	s := uiText()
	p, free := give(s)
	defer free()
	C.mac_words(p)
	uiTell("words " + s)
}

// 跟窗口那边说一句。窗口没开着就返回 false
func uiTell(s string) bool {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if ui.in == nil {
		return false
	}
	_, err := io.WriteString(ui.in, s+"\n")
	return err == nil
}

func uiQuit() {
	ui.mu.Lock()
	if ui.in != nil {
		ui.in.Close() // 那边读到头，自己就走了
	}
	ui.mu.Unlock()
	C.mac_stop()
}

func uiTip(s string) {
	p, free := give(s)
	defer free()
	C.mac_tip(p)
}

func uiNotify(title, text string) {
	a, fa := give(title)
	b, fb := give(text)
	defer fa()
	defer fb()
	C.mac_notify(a, b)
}

func uiOpen(u string, closed func()) {
	if uiTell("show") {
		return
	}
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if ui.in != nil { // 刚关上、还没走干净的那个
		ui.in.Close()
		ui.in = nil
	}
	me, err := os.Executable()
	if err != nil {
		return
	}
	look, dark := ui.app.look(), "0"
	if look == "dark" || look == "auto" && systemDark() {
		dark = "1"
	}
	c := exec.Command(me, "-window")
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	c.Stderr = os.Stderr
	if c.Start() != nil {
		closed()
		return
	}
	io.WriteString(in, u+"\n"+dark+"\n"+uiText()+"\n") // 地址里有钥匙，不放在命令行里
	ui.in = in
	go func() {
		for r := bufio.NewScanner(out); r.Scan(); {
			switch r.Text() {
			case "quit":
				go ui.app.Quit()
			case "follow":
				go ui.app.follow()
			case "focus":
				C.mac_focus_window(C.int(c.Process.Pid))
			}
		}
		c.Wait()
		ui.mu.Lock()
		last := ui.in == in
		if last {
			ui.in = nil
		}
		ui.mu.Unlock()
		if last { // 又开了新的，就不能把页面关掉
			closed()
		}
	}()
}

// 在访达里显示。让正在最前面的窗口那个进程去说，访达才会跟着来到前面
func uiReveal(p string) {
	if !strings.Contains(p, "\n") && uiTell("reveal "+p) {
		return
	}
	c, free := give(p)
	defer free()
	C.mac_reveal(c)
}

//export goMenu
func goMenu(what C.int) {
	a := ui.app
	switch what {
	case 0:
		ui.start()
	case 1:
		go a.open()
	case 2:
		go a.Quit()
	case 3: // 系统要关机，存完盘再走
		a.save()
	case 4:
		go a.follow()
	}
}

// ---------- 窗口那个进程 ----------

func windowProcess() {
	r := bufio.NewReader(os.Stdin)
	line := func() string { s, _ := r.ReadString('\n'); return strings.TrimSuffix(s, "\n") }
	u, dark, words := line(), line(), line()
	if x, err := url.Parse(u); err != nil || x.Hostname() != "127.0.0.1" {
		os.Exit(2)
	}
	go func() {
		for {
			s, err := r.ReadString('\n')
			if err != nil { // 后台那个进程没了，这个窗口留着也没用
				os.Exit(0)
			}
			what, rest, _ := strings.Cut(strings.TrimSuffix(s, "\n"), " ")
			p, free := give(rest)
			switch what {
			case "show":
				C.mac_front()
			case "words":
				C.mac_rename_pane(p)
			case "reveal":
				C.mac_reveal(p)
			}
			free()
		}
	}()
	p, _ := give(u)
	w, _ := give(words)
	d := C.int(0)
	if dark == "1" {
		d = 1
	}
	C.mac_window(p, d, w)
	os.Exit(0)
}

//export goPane
func goPane(what C.int) {
	switch what {
	case 0: // 窗口关了
		os.Exit(0)
	case 1:
		os.Stdout.WriteString("quit\n")
	case 2:
		os.Stdout.WriteString("follow\n")
	case 3:
		os.Stdout.WriteString("focus\n")
	}
}

// ---------- 哪个文件夹有变化 ----------

func startWatch(out chan<- change) string {
	ui.out = out
	if C.mac_watch() == 0 {
		return "系统没有让我们看文件夹的变化，只能每次打开时重新数一遍。"
	}
	return ""
}

//export goChange
func goChange(p *C.char, deep C.int) {
	s := strings.TrimPrefix(C.GoString(p), "/System/Volumes/Data")
	if len(s) > 1 {
		s = strings.TrimRight(s, "/")
	}
	if s == "" {
		s = "/"
	}
	ui.out <- change{dir: s, deep: deep != 0}
}

func giveBack() { C.mac_giveback() }
