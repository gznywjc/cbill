//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// 真机自测：cbill -selftest。账本放在临时文件夹，只动自己建的 cbill_test，做完收拾干净。
// 每一项打印“好”或“坏”，有坏的就以 1 退出，GitHub 上的机器靠这个判断

type exam struct{ bad int }

func (x *exam) check(ok bool, what string, more ...any) {
	mark := "好  "
	if !ok {
		mark, x.bad = "坏  ", x.bad+1
	}
	fmt.Println(mark + fmt.Sprintf(what, more...))
}

func selfTest() int {
	if os.Getenv("CBILL_TEST_MOVE") != "" {
		return moveChild()
	}
	x := &exam{}
	tmp, _ := os.MkdirTemp("", "cbill_test")
	defer os.RemoveAll(tmp)
	dataAt = tmp
	home := homeDir()
	box := filepath.Join(home, "cbill_test")
	os.RemoveAll(box)
	defer os.RemoveAll(box)
	defer sweepTest()

	if p, ok := procOf(os.Getpid()); ok { // 下面那些命令是自测启动的，别算到自己头上
		unixOpeners[strings.ToLower(p.exe)] = true
	}
	a := newApp()
	t0 := time.Now()
	go a.run()
	for !a.ready.Load() && a.fail.Load() == nil && time.Since(t0) < 20*time.Minute {
		time.Sleep(100 * time.Millisecond)
	}
	if e := a.fail.Load(); e != nil || !a.ready.Load() {
		x.check(false, "清点整块硬盘：%v", e)
		return 1
	}
	took := time.Since(t0)
	st := a.State(1)
	var sum int64
	n := 0
	a.do(func() {
		for _, v := range a.eng.L.totals {
			sum += v
		}
		n = a.tree.Dirs()
	})
	used := st.Total - st.Free
	x.check(sum > used/4 && sum < used*5/2, // btrfs 会压缩，数出来的是压缩以前的
		"清点整块硬盘：%d 个文件、%d 个文件夹，用了 %.1f 秒；数出来 %s，系统说已用 %s", st.Files, n, took.Seconds(), Plain(sum), Plain(used))
	fmt.Printf("    权限齐全：%v；只看得到一部分的原因：%q\n", !st.Shut, st.Part)
	for i, p := range st.Places {
		if i < 14 {
			fmt.Printf("    %10s  %s　%s　[%s]\n", Plain(p.Size), p.What, p.Advice, p.Bucket)
		}
	}

	// 实时记录：别的程序写了 30 MB
	at := func(p string) (v int64) {
		b := `~\` + filepath.Base(p) + `\`
		a.do(func() {
			for k, n := range a.eng.L.totals {
				if strings.HasPrefix(k, b) {
					v += n
				}
			}
		})
		return
	}
	wait := func(f func() bool) (time.Duration, bool) {
		t := time.Now()
		for time.Since(t) < 40*time.Second {
			if f() {
				return time.Since(t), true
			}
			time.Sleep(200 * time.Millisecond)
		}
		return time.Since(t), false
	}
	deep := filepath.Join(box, "一层", "two")
	exec.Command("/bin/sh", "-c", `mkdir -p "$0" && dd if=/dev/urandom of="$0/big.bin" bs=1000000 count=30`, deep).Run()
	d, ok := wait(func() bool { return at(box) >= 28<<20 })
	x.check(ok, "实时记录：新文件夹里写了 30 MB，%.1f 秒后入账，记为 %s", d.Seconds(), Plain(at(box)))
	who := func() (s []string) {
		a.do(func() {
			sum := map[string]int64{}
			for _, d := range a.eng.B.Days {
				for g, v := range d.G {
					if strings.HasPrefix(g.bucket, `~\cbill_test\`) {
						sum[g.who] += abs(v)
					}
				}
			}
			for k, v := range sum {
				s = append(s, Program(k)+" "+Plain(v))
			}
		})
		return
	}
	fmt.Printf("    是谁写的：%v\n", who())
	exec.Command("/bin/sh", "-c", `dd if=/dev/urandom of="$0/big.bin" bs=1000000 count=20 conv=notrunc oflag=append 2>/dev/null || head -c 20000000 /dev/urandom >> "$0/big.bin"`, deep).Run()
	d, ok = wait(func() bool { return at(box) >= 47<<20 })
	x.check(ok, "实时记录：同一个文件又变大 20 MB，%.1f 秒后入账，记为 %s", d.Seconds(), Plain(at(box)))
	os.Rename(box, box+"2")
	d, ok = wait(func() bool { return at(box) == 0 && at(box+"2") >= 47<<20 })
	x.check(ok, "实时记录：整个文件夹改名，%.1f 秒后跟上", d.Seconds())
	os.Rename(box+"2", box)
	wait(func() bool { return at(box) >= 47<<20 })

	// 删除、撤销
	desk := a.web.desk
	job := func() Task {
		for i := 0; i < 600 && desk.Task().Busy; i++ {
			time.Sleep(50 * time.Millisecond)
		}
		return desk.Task()
	}
	big := inner(filepath.Join(deep, "big.bin"))
	err := desk.Delete([]string{big}, false)
	t := job()
	x.check(err == nil && t.Count == 1 && !there(outer(big)), "移到%s：%v %v", tr("回收站"), err, t.Fail)
	d, ok = wait(func() bool { return at(box) < 1<<20 })
	x.check(ok, "实时记录：删掉以后 %.1f 秒减掉", d.Seconds())
	fmt.Printf("    是谁动的：%v\n", who())
	if t.Count == 1 {
		err = desk.Undo()
		t = job()
		x.check(err == nil && t.Count == 1 && there(outer(big)), "撤销，放回原处：%v %v", err, t.Fail)
	}
	err = desk.Delete([]string{big}, true)
	t = job()
	x.check(err == nil && t.Count == 1 && !there(outer(big)), "直接删除自己的文件：%v %v", err, t.Fail)

	// 不该删的，一个都删不动
	os.MkdirAll(filepath.Join(box, "real"), 0o755)
	os.WriteFile(filepath.Join(box, "real", "keep.txt"), []byte("x"), 0o644)
	os.Symlink(filepath.Join(box, "real"), filepath.Join(box, "link"))
	for _, p := range neverTouch(home) {
		desk.Delete([]string{inner(p)}, false)
		if t = job(); t.Count != 0 || len(t.Fail) == 0 {
			x.check(false, "不该能删：%s", p)
		}
	}
	desk.Delete([]string{inner(filepath.Join(box, "link", "keep.txt")), inner(filepath.Join(box, "link"))}, true)
	t = job()
	x.check(t.Count == 0 && there(filepath.Join(box, "real", "keep.txt")), "系统、密钥、整个用户文件夹、指向别处的入口：都拦住了 %v", t.Fail)

	// 清理：只清规则写明的，链接指向的不碰，要留的留着，太新的不动
	c := filepath.Join(box, "cache")
	os.MkdirAll(filepath.Join(c, "sub"), 0o755)
	old := time.Now().Add(-30 * day)
	for _, f := range []string{"a.tmp", "sub/b.tmp", "sub/keep.db", "new.tmp"} {
		os.WriteFile(filepath.Join(c, f), make([]byte, 1<<20), 0o644)
		if f != "new.tmp" {
			os.Chtimes(filepath.Join(c, f), old, old)
		}
	}
	os.Symlink(filepath.Join(box, "real"), filepath.Join(c, "out"))
	r := CleanRule{ID: "selftest", Dirs: []string{`%HOME%\cbill_test\cache`}, Older: 7 * day, Keep: []string{"keep.db"}}
	m, _ := unixCleaner{}.Measure(r, time.Now().Add(5*time.Second))
	res := unixCleaner{}.Clean(r)
	x.check(m >= 2<<20 && m < 3<<20 && res.Files >= 2 && there(filepath.Join(c, "new.tmp")) && there(filepath.Join(c, "sub/keep.db")) && !there(filepath.Join(c, "sub/b.tmp")) && there(filepath.Join(box, "real", "keep.txt")),
		"清理：事先量 %s，清掉 %d 个文件 %s", Plain(m), res.Files, Plain(res.Freed))
	for _, i := range a.web.list(true) {
		fmt.Printf("    能清：%10s  %s%s\n", Plain(i.Size), i.Name, map[bool]string{true: "（正开着：" + i.Busy + "）"}[i.Busy != ""])
	}

	// 软件
	t0 = time.Now()
	desk.Softs()
	for i := 0; i < 1200; i++ {
		if _, busy := desk.Softs(); !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	l, _ := desk.Softs()
	fmt.Printf("    软件 %d 个，量完用了 %.1f 秒\n", len(l), time.Since(t0).Seconds())
	t0 = time.Now()
	top := desk.List(`C:\`, false)
	x.check(len(top.Items) > 3, "打开整块硬盘那一页：%d 项，%.1f 秒", len(top.Items), time.Since(t0).Seconds())
	for i, s := range l {
		if i < 25 {
			fmt.Printf("    %-28s 程序 %9s  数据 %9s  %s %s\n", s.Name, Plain(s.Size), Plain(s.Data), s.ID, s.Fixed)
		}
	}
	x.app(desk, job)

	x.more()
	x.moving(a, box)
	x.unknownShare(a) // 平时系统自己在忙的
	x.wrote(a, box)
	os.RemoveAll(box)
	time.Sleep(5 * time.Second)

	// 占用。等刚才点开的那些页面都算完，量的才是平时
	for i := 0; i < 600; i++ {
		desk.mu.Lock()
		still := desk.busy != "" || desk.softB || desk.findB
		desk.mu.Unlock()
		if !still {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	runtime.GC()
	t0 = time.Now()
	a.do(func() { a.store() })
	saved := time.Since(t0)
	fi, _ := os.Stat(a.file)
	c0, w0, n0 := cpuTime(), time.Now(), 0
	a.do(func() { n0, a.spent = a.checks, nil })
	time.Sleep(20 * time.Second)
	cost := (cpuTime() - c0).Seconds() / time.Since(w0).Seconds() / float64(runtime.NumCPU()) * 100
	var where []string
	a.do(func() {
		n0 = a.checks - n0
		for k := range a.spent {
			where = append(where, k)
		}
		sortBy(where, func(x, y string) bool { return a.spent[x] > a.spent[y] })
		for i, k := range where {
			where[i] = fmt.Sprintf("%s %.3f 秒", k, a.spent[k].Seconds())
		}
	})
	defer fmt.Println("    时间花在：", strings.Join(where[:min(8, len(where))], "；"))
	x.check(cost < 2, "后台占用：处理器 %.2f%%，内存 %s，存档 %s（写一次 %.1f 秒），20 秒里重看了 %d 个文件夹", cost, Plain(memUse()), Plain(fi.Size()), saved.Seconds(), n0)
	stamp := func() string {
		var b strings.Builder
		a.do(func() {
			n := int64(0)
			for _, v := range a.eng.L.totals {
				n += v
			}
			fmt.Fprint(&b, a.tree.Dirs(), n>>20)
		})
		return b.String()
	}
	was := stamp()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Printf("    内存细账：用着 %s，占着 %s，还给系统 %s，栈 %s，一共要过 %s\n", Plain(int64(ms.HeapAlloc)), Plain(int64(ms.HeapInuse)), Plain(int64(ms.HeapReleased)), Plain(int64(ms.StackInuse)), Plain(int64(ms.Sys)))
	t2, totals, _, _, err := LoadTree(a.file, readDir)
	x.check(err == nil && t2 != nil && len(totals) > 0, "存档能读回来：%v（%s）", err, was)

	fmt.Printf("一共 %d 项不对\n", x.bad)
	if x.bad > 0 {
		return 1
	}
	return 0
}

func there(p string) bool { _, err := os.Lstat(p); return err == nil }

// 自己造一个假软件，看能不能认出来、卸干净
func (x *exam) app(desk *Desk, job func() Task) {
	name := fakeApp()
	if name == "" {
		return
	}
	desk.mu.Lock()
	desk.softT, desk.softs = time.Time{}, nil
	desk.mu.Unlock()
	id := ""
	for i := 0; i < 1200 && id == ""; i++ {
		l, busy := desk.Softs()
		for _, s := range l {
			if s.Name == name {
				id = s.ID
			}
		}
		if !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	x.check(id != "", "软件列表里认得出刚放进去的假软件 %s", name)
	if id == "" {
		return
	}
	err := desk.Uninstall(id)
	t := job()
	x.check(err == nil && t.Gone && !fakeThere(), "在软件里卸载它：%v %v", err, t.Fail)
}
