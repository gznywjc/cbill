package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// 自动测试（程序名里带 test 时运行）：只在自己新建的 cbill_test 文件夹里增删文件，结束后清掉。

type step struct {
	name   string
	who    string
	bucket string
	want   int64
	exe    string
	args   []string
}

func psCmd(s string) []string {
	return []string{"-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop';" + s}
}

func steps(dir, tmp string) []step {
	const ps = "powershell.exe"
	f := func(d, s string) string { return strings.ReplaceAll(s, "$D", "'"+strings.ReplaceAll(d, "'", "''")+"'") }
	home, temp := `~\cbill_test\`, `~\AppData\Local\Temp\`
	return []step{
		{"瞬间结束的程序建一个 1 GB 文件", "fsutil.exe", home, 1 << 30, "fsutil.exe", []string{"file", "createnew", filepath.Join(dir, "a.bin"), "1073741824"}},
		{"删掉它", ps, home, -(1 << 30), ps, psCmd(f(dir, `Remove-Item -LiteralPath (Join-Path $D 'a.bin')`))},
		{"模拟下载：分 20 秒写 300 MB，写完改名", ps, home, 300 << 20, ps, psCmd(f(dir, `$p=Join-Path $D 'x.crdownload'; $b=New-Object byte[] 15728640; $s=[IO.File]::Create($p); 1..20|%{$s.Write($b,0,$b.Length);$s.Flush();Start-Sleep 1}; $s.Close(); Rename-Item -LiteralPath $p 'x.zip'`))},
		{"同一个 20 MB 文件反复覆盖 50 次", ps, home, 20 << 20, ps, psCmd(f(dir, `$p=Join-Path $D 'o.bin'; $b=New-Object byte[] 20971520; 1..50|%{$s=[IO.File]::Open($p,'OpenOrCreate');$s.Write($b,0,$b.Length);$s.Close()}`))},
		{"建一个 64 MB 的文件，一半是空的", ps, home, 64 << 20, ps, psCmd(f(dir, `$b=New-Object byte[] 67108864; $r=New-Object byte[] 33554432; (New-Object Random).NextBytes($r); [Array]::Copy($r,$b,33554432); [IO.File]::WriteAllBytes((Join-Path $D 'w.bin'),$b)`))},
		{"用系统自带的办法压缩它，要按真正占的算", "*", home, -(32 << 20), "compact.exe", []string{"/c", "/exe:xpress4k", "/q", filepath.Join(dir, "w.bin")}},
		{"往临时文件夹写 3000 个小文件", ps, temp, 3000 * 20480, ps, psCmd(f(tmp, `$b=New-Object byte[] 20000; [void](New-Item -ItemType Directory -Force $D); 1..3000|%{[IO.File]::WriteAllBytes((Join-Path $D "f$_.dat"),$b)}`))},
		{"整个文件夹搬走，要从临时文件夹里转出去", ps, temp, -3000 * 20480, ps, psCmd(f(tmp, `Move-Item -LiteralPath $D '`+strings.ReplaceAll(dir, "'", "''")+`\moved'`))},
		{"一次删掉全部测试文件", "cmd.exe", home, -(300<<20 + 20<<20 + 32<<20 + 3000*20480), "cmd.exe", []string{"/c", "rd", "/s", "/q", dir}},
	}
}

func memText() string {
	now, all := memUse()
	return fmt.Sprintf("%s（申请过 %s）", Plain(now), Plain(all))
}

func hidden(exe string, args ...string) ([]byte, error) {
	c := exec.Command(exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c.CombinedOutput()
}

func runTests(a *App) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "cbill_test")
	tmp := filepath.Join(os.TempDir(), "cbill_test_tmp")
	var b strings.Builder
	say := func(f string, v ...any) {
		fmt.Fprintf(&b, f, v...)
		write(filepath.Join(a.test, "测试结果.txt"), b.String())
	}
	say("C 盘账本 %s 自动测试，大约 3 分钟。只在 %s 里增删文件，结束会清掉。\n启动用时 %s，共 %d 个文件，%s，内存 %s\n\n", version, dir, time.Since(a.start).Round(100*time.Millisecond), a.eng.L.files, a.how, memText())
	if _, err := os.Stat(dir); err == nil {
		say("%s 已经存在，为免误删，测试没有进行。\n", dir)
		return
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		say("建不了测试文件夹：%v\n", err)
		return
	}
	defer os.RemoveAll(tmp)
	defer os.RemoveAll(dir)

	pass, total := 0, 0
	mark := func(ok bool, name string) {
		total++
		m := "没通过"
		if ok {
			m = "通过"
			pass++
		}
		say("%d. [%s] %s\n", total, m, name)
	}

	// 清理功能的安全测试，放在前面做：链接指向的东西、正在用的文件，都不能被删
	c, keep := filepath.Join(dir, "clean"), filepath.Join(dir, "precious")
	os.MkdirAll(filepath.Join(c, "a", "b"), 0o755)
	os.MkdirAll(filepath.Join(c, "busy"), 0o755)
	os.MkdirAll(keep, 0o755)
	big := make([]byte, 1<<20)
	os.WriteFile(filepath.Join(c, "a", "1.bin"), big, 0o644)
	os.WriteFile(filepath.Join(c, "a", "b", "只读.bin"), big, 0o444)
	os.WriteFile(filepath.Join(c, "busy", "other.bin"), big, 0o644)
	os.WriteFile(filepath.Join(keep, "keep.txt"), big, 0o644)
	hidden("cmd.exe", "/c", "mklink", "/J", filepath.Join(c, "link"), keep)
	hold, _ := syscall.CreateFile(u16(filepath.Join(c, "busy", "using.bin")), 0xC0000000, 1, nil, 2, 0x80, 0)
	exists := func(p ...string) bool { _, err := os.Lstat(filepath.Join(p...)); return err == nil }
	linked := exists(c, "link", "keep.txt")
	var r CleanResult
	cleanDir(c, 0, true, &r)
	mark(linked && exists(keep, "keep.txt") && exists(c, "link"), "清理：不碰链接指向的文件")
	mark(exists(c, "busy", "using.bin") && exists(c, "busy", "other.bin"), "清理：里面有正在用的文件，整个文件夹不动")
	mark(!exists(c, "a") && r.Files == 2 && r.Freed == 2<<20, fmt.Sprintf("清理：该删的删干净了（%d 个，%s）", r.Files, Plain(r.Freed)))
	syscall.CloseHandle(hold)
	moved := filepath.Join(dir, "redirected")
	hidden("cmd.exe", "/c", "mklink", "/J", moved, keep)
	root, note := realRoot(moved)
	mark(root == "" && note != "" && exists(keep, "keep.txt"), "清理：文件夹被转接到别处时不动手")
	for _, p := range []string{filepath.Join(c, "link"), moved} {
		hidden("cmd.exe", "/c", "rd", p) // 只删链接本身
	}
	cleanChecks(a, dir, keep, mark, say)
	// 你自己选中删除的东西
	sh := a.web.desk.sh.(*winShell)
	it, sub := filepath.Join(dir, "回收 测试.bin"), filepath.Join(dir, "整个 文件夹")
	os.WriteFile(it, big, 0o644)
	os.MkdirAll(filepath.Join(sub, "里层"), 0o755)
	os.WriteFile(filepath.Join(sub, "里层", "2.bin"), big, 0o644)
	m1, e1 := sh.Recycle(it)
	m2, e2 := sh.Recycle(sub)
	mark(e1 == nil && e2 == nil && !exists(it) && !exists(sub) && exists(m1.Bin) && exists(m2.Bin), fmt.Sprintf("删除：文件和文件夹都进了回收站（%v %v）", e1, e2))
	e1, e2 = sh.Restore(m1), sh.Restore(m2)
	mark(e1 == nil && e2 == nil && exists(it) && exists(sub, "里层", "2.bin") && !exists(m1.Bin), fmt.Sprintf("撤销：从回收站放回原处（%v %v）", e1, e2))
	hidden("cmd.exe", "/c", "mklink", "/J", filepath.Join(sub, "入口"), keep)
	er := sh.Erase(sub)
	mark(!exists(sub) && exists(keep, "keep.txt") && er.Files == 1 && er.Skipped == 0, "彻底删除：删干净，链接指向的东西还在")
	home0 := sh.Home()
	safe := true
	for _, p := range []string{`C:\Windows`, `C:\`, home0, home0 + `\Downloads`, home0 + `\AppData\Local`, `C:\Program Files`, `C:\ProgramData\Microsoft`, `C:\pagefile.sys`} {
		if g := a.web.desk.guard(p); g.Level != noDelete {
			safe = false
			say("     没有保护住：%s\n", p)
		}
	}
	mark(safe, "系统文件夹和你的几个主文件夹不许删")
	softs := sh.Apps()
	icons := 0
	for _, x := range softs {
		if len(sh.Icon(x.Icon)) > 0 {
			icons++
		}
	}
	mark(len(softs) > 5 && icons*4 > len(softs) && len(sh.Icon("dir")) > 0 && len(sh.Icon(".mp4")) > 0, fmt.Sprintf("读到 %d 个应用，其中 %d 个有图标", len(softs), icons))
	// 卸载：在用户自己名下临时登记一个假软件，跑完就没了
	const fakeKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\cbill_test`
	cmdExe := filepath.Join(os.Getenv("SystemRoot"), `System32\cmd.exe`)
	reg := func(tail string) {
		hidden("reg.exe", "add", fakeKey, "/v", "DisplayName", "/d", "cbill_test", "/f")
		hidden("reg.exe", "add", fakeKey, "/v", "UninstallString", "/d", cmdExe+" /c "+tail, "/f")
	}
	get := func() (x Soft) {
		for _, y := range sh.Apps() {
			if y.ID == "u:cbill_test" {
				x = y
			}
		}
		return x
	}
	defer hidden("reg.exe", "delete", fakeKey, "/f")
	var ue [3]error
	for i, tail := range []string{"ping -n 3 127.0.0.1 >nul & reg delete " + fakeKey + " /f", "reg delete " + fakeKey + " /f", "exit"} {
		reg(tail)
		x := get()
		x.user = i != 1 // 普通权限和管理员权限各试一次
		ue[i] = sh.Uninstall(x)
	}
	mark(ue[0] == nil && ue[1] == nil && ue[2] != nil, fmt.Sprintf("卸载：等它卸完，也认得出中途取消（%v；%v；%v）", ue[0], ue[1], ue[2]))
	hidden("reg.exe", "delete", fakeKey, "/f")
	testSetup(dir, mark)
	k, e := seal([]byte("钥匙"))
	k2, e2x := unseal(k)
	mark(e == nil && e2x == nil && string(k2) == "钥匙" && !bytes.Contains(k, []byte("钥匙")), "AI 密钥：加密保存，读得回来")
	testWho(a, mark, say)
	survey(a, say)
	os.Remove(it)
	os.RemoveAll(c)
	os.RemoveAll(keep)
	time.Sleep(14 * time.Second)

	sum := func() map[gkey]int64 {
		m := map[gkey]int64{}
		a.do(func() {
			for _, d := range a.eng.B.Days {
				for k, v := range d.G {
					m[k] += v
				}
			}
		})
		return m
	}
	for _, s := range steps(dir, tmp) {
		before := sum()
		msg, err := hidden(s.exe, s.args...)
		time.Sleep(12 * time.Second)
		after := sum()
		for k := range before {
			after[k] += 0
		}
		var got int64
		var seen []string
		for k, v := range after {
			d := v - before[k]
			if strings.HasPrefix(k.bucket, s.bucket) && (s.who == "*" || strings.EqualFold(hostOf(k.who), s.who)) {
				got += d
			}
			if abs(d) >= 1<<20 {
				seen = append(seen, fmt.Sprintf("%s %s %s", Size(d), k.who, k.bucket))
			}
		}
		ok := err == nil && abs(got-s.want) <= abs(s.want)/50+2<<20
		mark(ok, s.name)
		say("     应为 %s（%s），记到 %s\n", Size(s.want), s.who, Size(got))
		if !ok {
			say("     这段时间记到的：%s\n", strings.Join(seen, "；"))
		}
		if err != nil {
			say("     测试命令出错：%v %s\n", err, strings.TrimSpace(string(msg)))
		}
	}

	// 存盘再读回来，要一模一样
	f := filepath.Join(os.TempDir(), "cbill_test_state.bin")
	var err error
	var same bool
	t0 := time.Now()
	a.do(func() {
		if err = Save(f, a.eng.L, a.eng.B, Mark{1, 2}); err == nil {
			l, _, _, e := Load(f)
			if err = e; e == nil {
				same = l.DirCount() == a.eng.L.DirCount() && len(l.slot) == len(a.eng.L.slot)
				for i := uint64(0); same && i < uint64(len(l.slot)); i++ {
					same = l.Get(i) == a.eng.L.Get(i) && (i%97 != 0 || l.Path(i, "") == a.eng.L.Path(i, ""))
				}
			}
		}
	})
	var n int64
	if st, e := os.Stat(f); e == nil {
		n = st.Size()
	}
	os.Remove(f)
	mark(same && err == nil, fmt.Sprintf("存盘再读回来完全一致（%s，用时 %s）", Plain(n), time.Since(t0).Round(time.Millisecond)))
	diskTests(a, dir, mark, say)
	moveTests(filepath.Join(dir, "move"), mark) // 每一步都要等数据真正写到盘上，慢一些
	say("\n通过 %d / %d\n%s\n自己占用：CPU 最近 %.3f%%，内存 %s\n\n测试结束，继续正常记录。\n", pass, total, a.tr.Sources(), a.self().CPU, memText())
}

// 把“应用”和“文件”两页在这台电脑上看到的东西写下来，方便核对有没有认错。只写名字和大小
func survey(a *App, say func(string, ...any)) {
	d := a.web.desk
	var b strings.Builder
	t0 := time.Now()
	var softs []Soft
	for busy := true; busy && time.Since(t0) < 3*time.Minute; time.Sleep(200 * time.Millisecond) {
		softs, busy = d.Softs()
	}
	t1 := time.Since(t0)
	for _, x := range softs {
		used := ""
		if x.Used > 0 {
			used = "，上次打开 " + time.Unix(x.Used, 0).Format("2006-01-02")
		}
		fmt.Fprintf(&b, "%10s + 数据 %-9s 别的盘 %-9s %s [%s]%s %s\n    位置 %s\n", Plain(max(0, x.Size)), Plain(x.Data), Plain(x.Away), x.Name, x.ID[:strings.IndexByte(x.ID, ':')], used, x.Fixed, x.Dir)
		for _, p := range x.DataDirs {
			fmt.Fprintf(&b, "    数据 %s\n", p)
		}
	}
	t0 = time.Now()
	var l Listing
	for l.Busy = true; l.Busy && time.Since(t0) < 3*time.Minute; time.Sleep(200 * time.Millisecond) {
		l = d.List("", false)
	}
	t2 := time.Since(t0)
	show := func(l Listing) {
		fmt.Fprintf(&b, "\n%s  %s\n", l.Path, Plain(l.Size))
		sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Size > l.Items[j].Size })
		for i, x := range l.Items {
			if i == 40 {
				break
			}
			fmt.Fprintf(&b, "%10s  [%s] %s | %s | %s\n", Plain(x.Size), x.Guard.Level, x.Name, x.Desc, x.Hint)
		}
	}
	show(l)
	for _, p := range []string{`C:\`, d.sh.Home() + `\Downloads`, d.sh.Home() + `\AppData\Local`} {
		for l.Busy = true; l.Busy && time.Since(t0) < 5*time.Minute; time.Sleep(200 * time.Millisecond) {
			l = d.List(p, false)
		}
		show(l)
	}
	t0 = time.Now()
	var fs []Find
	for busy := true; busy && time.Since(t0) < 3*time.Minute; time.Sleep(200 * time.Millisecond) {
		fs, busy = d.Finds(false)
	}
	fmt.Fprintf(&b, "\n可以看看的文件，用时 %s\n", time.Since(t0).Round(time.Millisecond))
	for _, f := range fs {
		fmt.Fprintf(&b, "%10s  %s，%d 个\n", Plain(f.Size), f.Name, f.Count)
		for i, x := range f.Items {
			if i == 8 {
				break
			}
			fmt.Fprintf(&b, "    %10s  %s | %s | %s\n", Plain(x.Size), x.Name, x.Desc, x.Hint)
		}
	}
	write(filepath.Join(a.test, "应用和文件.txt"), b.String())
	d.Reset() // 测完就忘掉，内存还回去
	say("     量完全部应用用时 %s，量完你的用户文件夹用时 %s\n", t1.Round(100*time.Millisecond), t2.Round(100*time.Millisecond))
}
