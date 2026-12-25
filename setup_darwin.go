package main

/*
#include "mac_darwin.h"
*/
import "C"

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Mac：放进“应用程序”文件夹就算装好了

const appName = "Disk Ledger.app"

// 现在跑的是哪个 .app；直接跑里面那个程序文件的时候，返回空
func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if i := strings.Index(p, ".app/Contents/MacOS/"); i > 0 {
		return p[:i+4]
	}
	return ""
}

func homePath() string {
	me := selfPath()
	if me == "" {
		return ""
	}
	mine := filepath.Join(homeDir(), "Applications")
	if d := filepath.Dir(me); d == "/Applications" || d == mine { // 已经在了，不管叫什么
		return me
	}
	if syscall.Access("/Applications", 2) == nil {
		return "/Applications/" + appName
	}
	return filepath.Join(mine, appName)
}

func exeIn(app string) string {
	if !strings.HasSuffix(app, ".app") {
		return app
	}
	return app + "/Contents/MacOS/cbill"
}

func placeSelf(me, at string) error {
	if i, _ := appAt(at); there(at) && i.ID != keyName { // 这个名字很普通，别的软件也可能叫它
		return errors.New(tr("“应用程序”里已经有一个同名的别的软件，没有动它"))
	}
	os.MkdirAll(filepath.Dir(at), 0o755)
	tmp := at + ".new"
	os.RemoveAll(tmp)
	if _, err := ask(time.Minute, "/usr/bin/ditto", "--noqtn", me, tmp); err != nil {
		os.RemoveAll(tmp)
		return errors.New(tr("放不进“应用程序”文件夹"))
	}
	if there(at) {
		if err := os.RemoveAll(at); err != nil {
			os.RemoveAll(tmp)
			return errors.New(tr("换不掉原来那一份，可以先把它拖到废纸篓"))
		}
	}
	return os.Rename(tmp, at)
}

func takeAway(at string) error {
	if i, _ := appAt(at); i.ID != keyName {
		return errors.New(tr("“应用程序”里已经有一个同名的别的软件，没有动它"))
	}
	_, err := trash(at)
	if errors.Is(err, os.ErrPermission) {
		return errors.New(tr("没有权限动它"))
	}
	return err
}

// 等这一份退出了，再请系统打开装好的那一份
func reopen(exe string) error {
	c := exec.Command("/bin/sh", "-c", `sleep 1.5; exec /usr/bin/open -n "$0"`, strings.TrimSuffix(exe, "/Contents/MacOS/cbill"))
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

func printFile(string) {}
