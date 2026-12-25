package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Linux：用 .deb 装的归系统管；自己下载的，放到你的用户文件夹里，软件列表里加一个图标

func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	return p
}

func byPackage() bool { return strings.HasPrefix(selfPath(), "/usr/") }

func homePath() string {
	if byPackage() {
		return selfPath()
	}
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "cbill", "app", "cbill")
}

func exeIn(at string) string { return at }

func menuFile() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications", "cbill.desktop")
}

func iconFile() string {
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "icons/hicolor/256x256/apps/cbill.png")
}

func placeSelf(me, at string) error {
	b, err := os.ReadFile(me)
	if err != nil {
		return errors.New(tr("读不到程序自己"))
	}
	for _, d := range []string{filepath.Dir(at), filepath.Dir(menuFile()), filepath.Dir(iconFile())} {
		if os.MkdirAll(d, 0o755) != nil {
			return errors.New(tr("没有地方可以放"))
		}
	}
	if putFile(at, b, 0o755) != nil || putFile(menuFile(), []byte(desktopEntry(at, false)), 0o644) != nil {
		return errors.New(tr("没有地方可以放"))
	}
	putFile(iconFile(), iconPNG, 0o644)
	exec.Command("update-desktop-database", filepath.Dir(menuFile())).Run()
	return nil
}

func takeAway(at string) error {
	if byPackage() {
		return asRoot("apt-get", "remove", "-y", "cbill")
	}
	if _, err := os.Stat(helperPath); err == nil { // 管理员那边放过帮手的，一起拿走
		if err := asRoot("rm", "-f", helperPath, policyPath); err != nil {
			return err
		}
	}
	os.RemoveAll(filepath.Dir(at))
	os.Remove(menuFile())
	os.Remove(iconFile())
	return nil
}

func forgetKey() {}

// 等这一份退出了，再打开装好的那一份
func reopen(exe string) error {
	c := exec.Command("/bin/sh", "-c", `sleep 1.5; exec "$0"`, exe)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

// 打包时要的两个文件，和自己安装时写的是同一份内容
func printFile(what string) {
	switch what {
	case "menu":
		os.Stdout.WriteString(strings.Replace(desktopEntry("/usr/bin/cbill", false), `"/usr/bin/cbill"`, "/usr/bin/cbill", 1))
	case "policy":
		os.Stdout.WriteString(policyText(helperDeb))
	}
}
