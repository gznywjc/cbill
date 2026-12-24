package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// 安装、更新、卸载的自动测试：全部装在自己的测试文件夹里，登记在自己名下临时造的位置，不碰真的 Program Files

func testSetup(dir string, mark func(bool, string)) {
	me, _ := os.Executable()
	const top = `Software\cbill_test_setup`
	d := longName(filepath.Join(dir, "setup"))
	for _, p := range []string{"Program Files", "菜单", "桌面"} {
		os.MkdirAll(filepath.Join(d, p), 0o755)
	}
	d = longName(d)
	var ran []string
	task := `C:\没有这个文件夹\cbill.exe`
	s := &winSetup{exe: me, root: filepath.Join(d, "Program Files"), menu: filepath.Join(d, "菜单"), desk: filepath.Join(d, "桌面"), key: syscall.HKEY_CURRENT_USER, at: top + `\Uninstall\CBill`,
		start: func(exe string, args ...string) error { ran = append(ran, strings.Join(args, " ")); return nil },
		auto:  func(on bool, exe string) error { task = exe; return nil },
		task:  func() string { return task }}
	defer os.RemoveAll(d)
	defer func() {
		k := regOpen(syscall.HKEY_CURRENT_USER, `Software`, syscall.KEY_WRITE|0x10000)
		defer k.close()
		pRegDrop.Call(uintptr(k), uintptr(unsafe.Pointer(u16(`cbill_test_setup`))))
	}()
	has := func(p ...string) bool { _, err := os.Lstat(filepath.Join(p...)); return err == nil }
	link := tr("C 盘账本") + ".lnk"

	err := s.Install(true)
	st := s.State()
	mark(err == nil && st.Installed && !st.Here && st.Version == version && strings.EqualFold(linkTarget(filepath.Join(s.menu, link)), s.target()) && has(s.desk, link) && task == s.target() && len(ran) == 1,
		fmt.Sprintf("安装：放好程序、图标，登记，开机启动改指过来（%v）", err))
	// 正在运行的程序也要能换掉：让装好的那份跑着（它当帮手，等我们说话，什么都不做）
	h, e := syscall.LoadLibrary(s.target()) // 当成正在使用的程序装进内存，和运行着一样删不掉
	s.mark(setupNote{Version: "0.0.1"})
	ran = nil
	ok := s.arrive(nil)
	mark(e == nil && ok && s.State().Version == version && strings.Join(ran, "") == "-takeover", fmt.Sprintf("更新：正在用着也换得上去（%v %v）", e, ran))
	syscall.FreeLibrary(h)
	s.sweep()
	mark(!has(s.dir(), "cbill.old0"), "更新：换下来的旧版收拾掉了")
	out, err := s.leave()
	s.wipe()
	mark(err == nil && !has(s.dir()) && !has(s.menu, link) && !has(s.desk, link) && task == "", fmt.Sprintf("卸载：自己放的全部收走（%v）", err))
	os.Remove(out)
	real := newWinSetup()
	mark(real.dead && !real.State().Can && real.root != "" && real.menu != "" && (taskExe() != "") == autoOn(), "自测版永远不安装；读得出开机启动指向哪个程序")
}
