package main

/*
#include "mac_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

// 桌面操作在 Mac 上的实现

func knownDirs(home string) []Folder {
	return []Folder{{"下载", home + "/Downloads"}, {"桌面", home + "/Desktop"}, {"文档", home + "/Documents"}, {"视频", home + "/Movies"}, {"图片", home + "/Pictures"}, {"音乐", home + "/Music"}}
}

func dataRoots(home string) (out []string) {
	for _, d := range []string{"Application Support", "Containers", "Group Containers", "Caches", "HTTPStorages", "WebKit", "Logs"} {
		out = append(out, home+"/Library/"+d)
	}
	return append(out, "/Library/Application Support", home)
}

func (s *unixShell) Origin(path string) string {
	p, free := give(outer(path))
	defer free()
	var l []any
	json.Unmarshal([]byte(take(C.mac_from(p))), &l)
	for i := len(l) - 1; i >= 0; i-- { // 后一个是你点下载的那个网页，比存文件的服务器更好认
		v, _ := l[i].(string)
		if u, err := url.Parse(v); err == nil && u.Hostname() != "" && strings.HasPrefix(u.Scheme, "http") {
			return strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	return ""
}

func (s *unixShell) Reveal(path string) error {
	p := outer(path)
	if !there(p) {
		return errors.New(tr("已经不在了"))
	}
	c, free := give(p)
	defer free()
	C.mac_reveal(c)
	return nil
}

func (s *unixShell) Browse(u string) error {
	c, free := give(u)
	defer free()
	if C.mac_open(c) == 0 {
		return errors.New(tr("浏览器没有打开，请自己打开这个网页：") + u)
	}
	return nil
}

// ---------- 废纸篓 ----------

var binned []string

func trash(p string) (to string, err error) {
	c, free := give(p)
	defer free()
	var why *C.char
	if r := C.mac_trash(c, &why); r != nil {
		if to = take(r); dataAt != "" { // 自测：记下来，做完自己收走
			binned = append(binned, to)
		}
		return to, nil
	}
	code, say, _ := strings.Cut(take(why), " ")
	if code == "513" { // 没有写的权限
		return "", os.ErrPermission
	}
	return "", errors.New(say)
}

func (s *unixShell) Recycle(path string) (Moved, error) {
	m := Moved{From: path}
	p := outer(path)
	touch(filepath.Dir(p))
	touch(p)
	touch(s.home + "/.Trash")
	to, err := trash(p)
	if errors.Is(err, os.ErrPermission) {
		return m, errors.New(tr("没有权限动它"))
	}
	if err != nil {
		return m, err
	}
	m.Bin = inner(to)
	return m, nil
}

func (s *unixShell) Restore(m Moved) error {
	from, to := outer(m.Bin), outer(m.From)
	if m.Bin == "" || len(from) < 4 {
		return errors.New(tr("请在废纸篓里把它放回去"))
	}
	if there(to) {
		return errors.New(tr("原来的位置已经有同名的东西了"))
	}
	touch(filepath.Dir(to))
	touch(filepath.Dir(from))
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := os.Rename(from, to); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New(tr("回收站里已经没有它了"))
		}
		return errors.New(tr("请在废纸篓里把它放回去"))
	}
	return nil
}

// ---------- 软件 ----------

const macOwn = "macOS 自带的，不能卸载"

func (s *unixShell) Apps() []Soft {
	var out []Soft
	seen := map[string]bool{}
	add := func(p string) {
		c, free := give(p)
		var i struct {
			ID, Name, Ver string
			Used          int64
		}
		err := json.Unmarshal([]byte(take(C.mac_app(c))), &i)
		free()
		if err != nil || i.Name == "" || i.ID == keyName || seen[p] {
			return
		}
		seen[p] = true
		learn(i.ID, i.Name)
		x := Soft{ID: p, Name: i.Name, Version: i.Ver, Used: i.Used, Dir: inner(p), Quiet: true, key: i.ID, Icon: "p:" + inner(p), keys: []string{plainName(bareID(i.ID)), plainName(strings.TrimSuffix(filepath.Base(p), ".app"))}}
		if strings.HasPrefix(p, "/Applications/Utilities/") || i.ID == "com.apple.Safari" {
			x.Fixed = macOwn
		}
		out = append(out, x)
	}
	var walk func(d string, deep int)
	walk = func(d string, deep int) {
		l, _ := os.ReadDir(d)
		for _, e := range l {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := under(d, e.Name())
			if strings.HasSuffix(e.Name(), ".app") {
				add(p)
			} else if deep < 2 {
				walk(p, deep+1)
			}
		}
	}
	walk("/Applications", 0)
	walk(s.home+"/Applications", 0)
	return s.keep(out)
}

func (s *unixShell) Uninstall(x Soft) error {
	x, ok := s.known(x.ID) // 只认自己列出来的，页面传来的只是名字
	if !ok || !there(x.ID) || !strings.HasSuffix(x.ID, ".app") {
		return errors.New(tr("没找到这个软件，可能已经卸载了"))
	}
	for _, a := range openList() {
		if a.ID != "" && strings.EqualFold(a.ID, x.key) {
			return errors.New(trf("先退出 %s 再卸载", x.Name))
		}
	}
	touch(x.ID)
	touch(filepath.Dir(x.ID))
	_, err := trash(x.ID)
	if errors.Is(err, os.ErrPermission) { // 归系统管的，请访达来移，它会弹出自己的密码框
		_, err = ask(5*time.Minute, "/usr/bin/osascript", "-e", "on run a", "-e", `tell application "Finder" to delete (POSIX file (item 1 of a) as alias)`, "-e", "end run", x.ID)
		if err != nil {
			return errors.New(tr("没有输入密码，或者不允许控制访达，没有动"))
		}
	}
	if err != nil {
		return errors.New(tr("没有卸载成：") + err.Error())
	}
	return nil
}

func (s *unixShell) Icon(key string) []byte {
	kind, what := 'e', strings.TrimPrefix(key, ".")
	if p, ok := strings.CutPrefix(key, "p:"); ok {
		kind, what = 'p', outer(p)
	} else if key == "dir" {
		kind = 'd'
	}
	c, free := give(what)
	defer free()
	var n C.int
	b := C.mac_icon(C.int(kind), c, &n)
	if b == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(b))
	return C.GoBytes(b, n)
}

// ---------- 清理要用到的系统工具 ----------

func toolSize(r CleanRule) (int64, string) {
	if r.Tool != "trash" {
		return 0, ""
	}
	if hidden(homeDirOnce() + "/.Trash") {
		return 0, "none" // 没允许之前看不到里面，清完才知道
	}
	n, _ := treeSize(homeDirOnce() + "/.Trash")
	return n, ""
}

func toolClean(r CleanRule) (c CleanResult) {
	if r.Tool != "trash" {
		return
	}
	d := homeDirOnce() + "/.Trash"
	touch(d)
	if hidden(d) {
		free, _, _ := diskSpace()
		if _, err := ask(10*time.Minute, "/usr/bin/osascript", "-e", `tell application "Finder" to if (count items of trash) > 0 then empty trash`); err != nil {
			c.Note = tr("要在弹出来的窗口里允许控制访达，才能替你清空废纸篓")
			return
		}
		now, _, _ := diskSpace()
		c.Freed = max(0, now-free)
		return
	}
	l, _ := os.ReadDir(d)
	for _, e := range l {
		if e.Name() == ".DS_Store" {
			continue
		}
		p := under(d, e.Name())
		n, _ := treeSize(p)
		if os.RemoveAll(p) == nil {
			c.Freed += n
			c.Files++
		} else {
			c.Skipped++
		}
	}
	return
}
