package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 清理规则的自测。会动手删的，只在 dir（cbill_test）里自己造的假文件夹上做；
// 微软的那几样工具只看在不在、问不问得到，不真的去清。
func cleanChecks(a *App, dir, precious string, mark func(bool, string), say func(string, ...any)) {
	has := func(p ...string) bool { _, err := os.Lstat(filepath.Join(p...)); return err == nil }
	base := filepath.Join(dir, "web", "User Data")
	defer os.RemoveAll(filepath.Join(dir, "web"))
	put := func(p string) {
		f := filepath.Join(base, p)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, make([]byte, 1<<20), 0o644)
	}
	gone := []string{`Default\Cache\Cache_Data\data_0`, `Default\Code Cache\js\1`, `Default\GPUCache\data_1`, `Profile 2\Cache\Cache_Data\f_1`, `ShaderCache\data_0`}
	left := []string{`Local State`, `Default\Network\Cookies`, `Default\Login Data`, `Default\Bookmarks`, `Default\Local Storage\leveldb\1.ldb`, `Default\Service Worker\CacheStorage\ab\1`, `Default\IndexedDB\x\1`, `Default\Cache\Cookies`}
	for _, p := range append(append([]string{}, gone...), left...) {
		put(p)
	}
	os.MkdirAll(filepath.Join(precious, "Cache"), 0o755)
	os.WriteFile(filepath.Join(precious, "Cache", "keep2.txt"), make([]byte, 1<<20), 0o644)
	link := filepath.Join(base, "Profile 9")
	hidden("cmd.exe", "/c", "mklink", "/J", link, precious)
	defer hidden("cmd.exe", "/c", "rd", link)

	c, r := winCleaner{}, web("cbill_test", "测试", "测试", `%USERPROFILE%\cbill_test\web\User Data`, "ping.exe")
	busy := exec.Command(system32("PING.EXE"), "-n", "30", "127.0.0.1")
	busy.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	busy.Start()
	time.Sleep(1500 * time.Millisecond)
	res := c.Clean(r)
	mark(c.Busy(r) != "" && res.Files == 0 && res.Note != "" && has(base, gone[0]), "清理规则：软件开着时不清")
	if busy.Process != nil {
		busy.Process.Kill()
		busy.Wait()
	}
	time.Sleep(1500 * time.Millisecond)
	n, _ := c.Measure(r, time.Now().Add(5*time.Second))
	res = c.Clean(r)
	ok := n == int64(len(gone))<<20 && res.Files == len(gone)
	for _, p := range gone {
		ok = ok && !has(base, p)
	}
	mark(ok, fmt.Sprintf("清理规则：量到多少就清掉多少（量到 %s，清掉 %s，%s）", Plain(n), Plain(res.Freed), res.Note))
	ok = has(precious, "Cache", "keep2.txt")
	for _, p := range left {
		ok = ok && has(base, p)
	}
	mark(ok, "清理规则：登录、密码、收藏、网站数据都还在，也没有跟着链接走")

	// 下面只看，不动
	var miss []string
	scm, _, _ := pScmOpen.Call(0, 0, 1)
	for _, s := range []string{"bits", "wuauserv"} {
		h, _, _ := pSvcOpen.Call(scm, uintptr(unsafe.Pointer(u16(s))), 0x4|0x10|0x20)
		if st := svcState(h); h == 0 || st < svcStopped || st > 7 {
			miss = append(miss, s)
		}
		pSvcClose.Call(h)
	}
	pSvcClose.Call(scm)
	top := regOpen(syscall.HKEY_LOCAL_MACHINE, volumeCaches, 0x100)
	keys := strings.Join(top.keys(), "|") + "|"
	top.close()
	for _, s := range []string{"Previous Installations", "Thumbnail Cache"} {
		if !strings.Contains(keys, s+"|") {
			miss = append(miss, s)
		}
	}
	for _, s := range []string{"cleanmgr.exe", "Dism.exe"} {
		if !has(system32(s)) {
			miss = append(miss, s)
		}
	}
	if out, err := hidden(system32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", "(Get-Command Delete-DeliveryOptimizationCache).Parameters.ContainsKey('Force')"); err != nil || !strings.Contains(string(out), "True") {
		miss = append(miss, "Delete-DeliveryOptimizationCache")
	}
	mark(len(miss) == 0, "清理规则：要用到的系统工具和服务都在。缺的："+strings.Join(miss, "、"))
	t0 := time.Now()
	l := a.web.list(true)
	took := time.Since(t0)
	mark(took < weighAll+2*time.Second, fmt.Sprintf("清理规则：量完全部大小用时 %s", took.Round(10*time.Millisecond)))
	for _, x := range l {
		say("     %10s %s %s %s\n", Plain(x.Size), x.Name, x.Fuzzy, x.Busy)
	}
}
