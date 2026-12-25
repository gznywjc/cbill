package main

/*
#include "mac_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"strings"
	"sync"
)

// 窗口、菜单栏图标和系统通知。画面在 mac_darwin.m，这里只管接线

var ui struct {
	app    *App
	start  func()
	mu     sync.Mutex
	closed func()
	out    chan<- change
}

func uiRun(a *App, start func()) {
	ui.app, ui.start = a, start
	uiWords()
	C.mac_run()
}

func uiWords() {
	b, _ := json.Marshal(map[string]string{"name": tr("C 盘账本"), "open": tr("打开 C 盘账本"), "quit": tr("退出（不再记录）"), "hide": tr("隐藏窗口"), "edit": tr("编辑"), "undo": tr("撤销"), "cut": tr("剪切"), "copy": tr("拷贝"), "paste": tr("粘贴"), "all": tr("全选"), "window": tr("窗口"), "min": tr("最小化"), "close": tr("关闭窗口（继续记录）")})
	p, free := give(string(b))
	defer free()
	C.mac_words(p)
}

func uiQuit() { C.mac_stop() }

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
	ui.mu.Lock()
	ui.closed = closed
	ui.mu.Unlock()
	p, free := give(u)
	defer free()
	look, dark := ui.app.look(), C.int(0)
	if look == "dark" || look == "auto" && systemDark() {
		dark = 1
	}
	C.mac_window(p, dark)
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

//export goClosed
func goClosed() {
	ui.mu.Lock()
	f := ui.closed
	ui.mu.Unlock()
	if f != nil {
		go f()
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

func windowProcess() {}
