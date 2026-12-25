//go:build !windows

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// 会让人丢东西的地方，一处一个测试。真动文件的都只在 t.TempDir() 里

func put(t *testing.T, p string, size int) string {
	t.Helper()
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil || os.WriteFile(p, make([]byte, size), 0o644) != nil {
		t.Fatal(p)
	}
	return p
}

// 临时换一个用户文件夹
func atHome(t *testing.T) string {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	return home
}

func TestGuardMore(t *testing.T) {
	level := func(p, home string) string { return GuardOf(inner(p), inner(home), nil).Level }
	as(t, onLinux, func() {
		for _, p := range []string{"/", "/usr", "/etc/passwd", "/home/me/.ssh", "/home/me/x"} { // 不知道用户文件夹在哪时，什么都不能动
			if g := level(p, "/"); g != noDelete {
				t.Errorf("没有用户文件夹：%s → %s", p, g)
			}
		}
		for p, want := range map[string]string{".local/share/kwalletd/kdewallet.kwl": noDelete, ".password-store/mail.gpg": noDelete, "Dropbox/a.doc": mindful, "VirtualBox VMs/win10": mindful, ".claude/projects": mindful, "work/a": canDelete} {
			if g := level("/home/me/"+p, "/home/me"); g != want {
				t.Errorf("%s → %s，想要 %s", p, g, want)
			}
		}
	})
	as(t, onMac, func() {
		for p, want := range map[string]string{"Movies/婚礼.fcpbundle": mindful, "Movies/iMovie Library.imovielibrary": mindful, "Movies/a.fcpbundle/x": noDelete, "Parallels/Win.pvm": mindful, "Backups/Mac.sparsebundle": mindful, "Movies/a.mov": canDelete} {
			if g := GuardOf(inner("/Users/me/"+p), inner("/Users/me"), nil); g.Level != want || want == mindful && g.Why == "" {
				t.Errorf("%s → %+v，想要 %s", p, g, want)
			}
		}
	})
}

// 叫“缓存”，但清了要很久才弄得回来，或者根本弄不回来的
func TestCachesWorthKeeping(t *testing.T) {
	for n, want := range map[string]bool{"AndroidStudio2026.1": true, "llama.cpp": true, "org.R-project.R": true, "JetBrains": true, "com.apple.Safari": true, "com.tinyspeck.slackmacgap": false, "Homebrew": false} {
		if cacheKeep(n) != want {
			t.Errorf("%s 想要 %v", n, want)
		}
	}
	for _, rules := range [][]CleanRule{macRules, linuxRules} {
		i := slices.IndexFunc(rules, func(r CleanRule) bool { return r.ID == "gobuild" })
		if !rules[i].keeps("fuzz") || rules[i].keeps("0a") {
			t.Error("go-build 里的 fuzz 要留着")
		}
	}
}

// 名字里自己带 * 的文件夹：以前会没完没了地找下去，程序直接崩掉
func TestSpreadWithStarInName(t *testing.T) {
	home := atHome(t)
	for _, n := range []string{"a*b", "aXb", "*", "c"} {
		os.MkdirAll(filepath.Join(home, "Library/Caches", n, "in"), 0o755)
	}
	got := spread(expand(`%HOME%\Library\Caches\*\in`))
	slices.Sort(got)
	var want []string
	for _, n := range []string{"*", "a*b", "aXb", "c"} {
		want = append(want, filepath.Join(home, "Library/Caches", n, "in"))
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestCleanStaysInside(t *testing.T) {
	home := atHome(t)
	keep := put(t, home+"/work/keep.txt", 9)
	c := home + "/.cache/go-build"
	put(t, c+"/0a/x", 5000)
	put(t, c+"/fuzz/corpus", 5000)
	os.Symlink(home+"/work", c+"/link")
	r := CleanRule{ID: "t", Dirs: []string{`%HOME%\.cache\go-build`}, Keep: []string{"fuzz"}}
	if res := (unixCleaner{}).Clean(r); res.Files != 2 || !there(keep) || !there(c+"/fuzz/corpus") || there(c+"/0a") || there(c+"/link") {
		t.Errorf("%+v", res)
	}
	put(t, c+"/0b/x", 5000)
	was := mountPoints
	defer func() { mountPoints = was }()
	mountPoints = func() []string { return []string{"/", c + "/0b/disk"} }
	if res := (unixCleaner{}).Clean(r); res.Files != 0 || !there(c+"/0b/x") {
		t.Errorf("里面接着别的磁盘，还是清了：%+v", res)
	}
	os.Rename(c, home+"/moved")
	os.Symlink(home+"/moved", c)
	mountPoints = was
	if res := (unixCleaner{}).Clean(r); res.Files != 0 || !there(home+"/moved/0b/x") {
		t.Errorf("整个被指到别处，还是清了：%+v", res)
	}
}

// 文件夹里接着移动硬盘、网盘的，不能整个删下去，也不能连着它一起挪进回收站
func TestNeverDeletesThroughMounts(t *testing.T) {
	as(t, thisSystem, func() {
		home := atHome(t)
		disk := home + "/东西/我的 网盘"
		put(t, home+"/东西/a.txt", 10)
		os.MkdirAll(disk, 0o755)
		was := mountPoints
		defer func() { mountPoints = was }()
		mountPoints = func() []string { return []string{"/", disk} }
		photo := put(t, disk+"/唯一的照片.jpg", 5000)
		sh := &unixShell{home: home, soft: map[string]Soft{}}
		d := NewDesk(sh)
		for _, forever := range []bool{true, false} {
			if err := d.Delete([]string{inner(home + "/东西")}, forever); err != nil {
				t.Fatal(err)
			}
			wait(t, func() bool { return !d.Task().Busy })
			if x := d.Task(); x.Count != 0 || len(x.Fail) != 1 || !strings.Contains(x.Fail[0], "网盘") || !there(photo) {
				t.Errorf("永久删除=%v：%+v", forever, x)
			}
		}
		if c := emptyDir(home, func(string) bool { return false }); !there(photo) || c.Skipped == 0 {
			t.Errorf("清空回收站时删到别的磁盘上去了：%+v", c)
		}
		mountPoints = was
		if r := sh.Erase(inner(home + "/东西/a.txt")); r.Skipped != 0 || r.Note != "" || there(home+"/东西/a.txt") {
			t.Errorf("普通文件应该能删：%+v", r)
		}
	})
}

// Mac 上文件夹的名字能有七百多个字节
func TestTreeWithLongNames(t *testing.T) {
	f := fakeFS{"/": {"a": 1}}
	for i := range 40 {
		f["/"+strings.Repeat("长", 90+i)] = map[string]int64{"x": 10}
	}
	tr := NewTree(f.read)
	tr.book = func(string, int64, string) {}
	tr.Count("/", 2, nil, nil)
	for range 2 {
		for p := range f {
			if at, _ := tr.find(p); at < 0 || tr.path(at) != p {
				t.Fatal("名字读回来不对")
			}
		}
		if n, _ := tr.Sum("/"); n != 401*sector || tr.Dirs() != 41 {
			t.Error(n, tr.Dirs())
		}
		tr.Tidy(true)
	}
}

func bookkeeper(read func(string) (Look, error)) *App {
	a := &App{jobs: make(chan func())}
	a.eng = NewEngine(NewLedger("C:", 0), nil, NewBill(), nil)
	a.eng.L.totals = map[string]int64{}
	a.tree = NewTree(read)
	a.tree.book, a.tree.jobs = a.book, a.jobs
	return a
}

// 原来看得到、后来没权限了：帮手量出来的已经是整个的大小，里面的不能再算一遍
func TestShutFolderCountsOnce(t *testing.T) {
	as(t, onLinux, func() {
		f := fakeFS{"/": {}, "/srv": {"a": 100}, "/srv/db": {"b": 500}, "/srv/db/x": {"c": 900}}
		a := bookkeeper(f.read)
		a.tree.Count("/", 1, nil, nil)
		a.eng.counted = true
		a.box.sized = map[string]int64{"/srv": 1500 * sector}
		a.settle(time.Now(), false)
		var sum int64
		for _, n := range a.eng.L.totals {
			sum += n
		}
		if n, _ := a.tree.Sum("/srv"); n != 1500*sector || sum != 1500*sector || !a.eng.counted {
			t.Error(n, sum)
		}
	})
}

// 数到一半退出：存下来的要能读回来；不为了补数整个硬盘拖着不存；存完以后那边停下来，不能拿着作废的号接着动
func TestQuitHalfway(t *testing.T) {
	as(t, onLinux, func() {
		f, gate, half := fakeFS{"/": {"a": 1}, "/old": {}, "/zoo": {}}, make(chan bool), make(chan bool, 9)
		var reads atomic.Int32
		slow := false
		a := bookkeeper(func(d string) (Look, error) {
			reads.Add(1)
			if slow && d != "/" {
				half <- true
				<-gate
			}
			return f.read(d)
		})
		a.tree.Count("/", 1, nil, nil)
		a.file = filepath.Join(t.TempDir(), "ledger.bin")
		a.steady, slow = true, true
		a.ready.Store(true)
		delete(f, "/old") // 空出几个格子，存盘时才会重新排号
		delete(f, "/zoo")
		for i := range 5 {
			f[fmt.Sprint("/new", i)] = map[string]int64{"x": 10}
		}
		a.box.deep = map[string]bool{"/": true}
		reads.Store(0)
		done := make(chan bool)
		go func() { a.tree.Check("/"); close(done) }()
		<-half
		a.save()
		close(gate)
		<-done
		if n := reads.Load(); n != 2 {
			t.Error("退出时还在数：", n)
		}
		if tr, _, _, _, err := LoadTree(a.file, f.read); err != nil || tr.Dirs() != 6 {
			t.Error("没存好：", err)
		}
	})
}

// 两份一起记，账会互相盖掉
func TestOnlyOneRuns(t *testing.T) {
	was := dataAt
	defer func() { dataAt = was }()
	dataAt = t.TempDir()
	put(t, sockPath(), 0) // 上次断电留下的
	if !firstOne() || there(sockPath()) {
		t.Fatal("第一份应该能开")
	}
	first := held
	l, err := net.Listen("unix", sockPath())
	if err != nil {
		t.Fatal(err)
	}
	heard := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		b := make([]byte, 16)
		n, _ := c.Read(b)
		heard <- string(b[:n])
		c.Write([]byte("ok"))
		c.Close()
	}()
	if firstOne() || <-heard != "open\n" {
		t.Error("第二份应该让第一份打开窗口，自己走开")
	}
	l.Close()
	os.Remove(sockPath())
	time.AfterFunc(700*time.Millisecond, func() { syscall.Flock(int(first.Fd()), syscall.LOCK_UN) })
	if !firstOne() { // 装好以后换一份来跑：等上一份存完
		t.Error("上一份退出以后应该能开")
	}
	held.Close()
}
