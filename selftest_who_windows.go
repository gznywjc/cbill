package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// “谁写的”的自动测试：只看系统里正在跑的程序叫什么、替谁干活，不动任何东西。结果里只写程序名和服务名

func testWho(a *App, mark func(bool, string), say func(string, ...any)) {
	// 启动一个命令行，要能说出是我们启动的，命令行也要读得到
	me, _ := os.Executable()
	c := exec.Command("cmd.exe", "/c", "pause")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	in, _ := c.StdinPipe()
	err := c.Start()
	if err == nil {
		time.Sleep(3 * time.Second) // 等启动事件送到
		pid := uint32(c.Process.Pid)
		_, line, up, ok := ask(pid)
		want := "cmd.exe:" + filepath.Base(me)
		mark(ok && strings.Contains(line, "/c pause") && up == uint32(os.Getpid()) && strings.EqualFold(a.tr.who(pid), want), fmt.Sprintf("认得出命令行是谁启动的：%s", a.tr.who(pid)))
		fresh := &Trace{procs: map[uint32]proc{}, ended: map[uint32]time.Time{}} // 没赶上启动事件的，从系统问来也要一样
		fresh.listProcs()
		mark(strings.EqualFold(fresh.who(pid), want), fmt.Sprintf("启动事件没赶上时也认得出：%s", fresh.who(pid)))
		in.Close()
		c.Process.Kill()
		c.Wait()
	} else {
		mark(false, fmt.Sprintf("启动命令行：%v", err))
	}

	t := &Trace{procs: map[uint32]proc{}, ended: map[uint32]time.Time{}}
	t.listProcs()
	total, shared, plain, pages, lost := 0, 0, 0, 0, 0
	seen := map[string]int{}
	t0 := time.Now()
	for pid, p := range t.procs {
		l := strings.ToLower(p.name)
		if !isHost(l) {
			continue
		}
		k := t.who(pid)
		seen[p.name+" → "+k+" → "+Program(k)]++
		switch l {
		case hostSvc:
			if total++; !strings.Contains(k, ":") {
				if len(servicesIn(pid)) > 1 { // 几个服务合住一个进程（服务器版的 Windows 都这样），本来就分不开
					shared++
				} else {
					plain++
				}
			}
		case hostWeb:
			if pages++; strings.EqualFold(k, hostWeb) {
				lost++
			}
		}
	}
	mark(total > 10 && plain*10 <= total, fmt.Sprintf("系统服务：%d 个进程，几个服务合住的 %d 个，说不清的 %d 个", total, shared, plain))
	mark(lost == 0, fmt.Sprintf("内嵌网页：%d 个进程，说不清是哪个软件的 %d 个", pages, lost))
	var list []string
	for s, n := range seen {
		list = append(list, fmt.Sprintf("     %s（%d 个）", s, n))
	}
	sort.Strings(list)
	say("     全部弄清用时 %s：\n%s\n", time.Since(t0).Round(time.Millisecond), strings.Join(list, "\n"))
}

// 账本里的名字可能带着“是谁启动的”，比较时只看前半截
func hostOf(who string) string {
	h, _, _ := strings.Cut(who, ":")
	return h
}
