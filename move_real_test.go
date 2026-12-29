//go:build !windows

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 搬家的规矩在真的文件系统上再跑一遍：真的复制、改名、留入口，在每一步之前杀掉、出错、换人动手，
// 原来的一个字节都不能少。“别的硬盘”用一个文件夹代替；真的另一块硬盘在 CBILL_MOVE_DRIVE 里给，试跑脚本会挂一块上来

type realWorld struct {
	base, home, ext string
	drives          []extDisk
	op              func(name, path string) error
	onlyCheck       bool
}

// 每个动作之前先问一声：可以报错，也可以当场“被杀”
type hookFS struct {
	moveFS
	w *realWorld
}

func (h hookFS) do(name, p string) error {
	if h.w.op != nil {
		return h.w.op(name, p)
	}
	return nil
}
func (h hookFS) Kind(p string) place {
	if h.do("kind", p) != nil {
		return unsure
	}
	return h.moveFS.Kind(p)
}
func (h hookFS) Walk(p string, exact bool, stop func() bool) (moveTree, error) {
	if err := h.do("walk", p); err != nil {
		return nil, err
	}
	return h.moveFS.Walk(p, exact, stop)
}
func (h hookFS) Parents(p string, note bool) error {
	return errors.Join(h.do("parents", p), h.moveFS.Parents(p, note))
}
func (h hookFS) MakeDir(p string, top, private bool) error {
	if err := h.do("mkdir", p); err != nil {
		return err
	}
	return h.moveFS.MakeDir(p, top, private)
}
func (h hookFS) Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) error {
	if err := h.do("copy", from); err != nil {
		return err
	}
	return h.moveFS.Copy(from, to, e, top, private, func(n int64) error { return errors.Join(tick(n), h.do("half", to)) })
}
func (h hookFS) Dress(from, to string, e *moveEnt) error {
	if err := h.do("dress", to); err != nil {
		return err
	}
	return h.moveFS.Dress(from, to, e)
}
func (h hookFS) Sum(p string, tick func(int64) error) ([32]byte, int64, error) {
	if err := h.do("sum", p); err != nil {
		return [32]byte{}, 0, err
	}
	return h.moveFS.Sum(p, tick)
}
func (h hookFS) Rename(p, n string) error {
	if err := h.do("rename", p); err != nil {
		return err
	}
	return h.moveFS.Rename(p, n)
}
func (h hookFS) Link(p, t string) error {
	if err := h.do("mklink", p); err != nil {
		return err
	}
	return h.moveFS.Link(p, t)
}
func (h hookFS) Unlink(p string) error {
	if err := h.do("unlink", p); err != nil {
		return err
	}
	return h.moveFS.Unlink(p)
}
func (h hookFS) Drop(p string, dir bool) error {
	if err := h.do("drop", p); err != nil {
		return err
	}
	return h.moveFS.Drop(p, dir)
}
func (h hookFS) Flush(v string) error {
	if err := h.do("flush", v); err != nil {
		return err
	}
	if h.w.op != nil { // 几百遍地落盘太慢，真的落盘在一来一回那项里测
		return nil
	}
	return h.moveFS.Flush(v)
}
func (h hookFS) Save(n string, b []byte) error {
	if err := h.do("save", n); err != nil {
		return err
	}
	if h.w.op != nil {
		return os.WriteFile(filepath.Join(h.w.base, "data", n), b, 0o600)
	}
	return h.moveFS.Save(n, b)
}
func (h hookFS) Busy(p string, t moveTree, limit time.Duration, stop func() bool) []string {
	if h.w.op != nil {
		return nil
	}
	return h.moveFS.Busy(p, t, limit, stop)
}
func (h hookFS) Enter() func()         { return func() {} }
func (h hookFS) Shown(p string) string { return h.moveFS.(*unixDisk).Shown(p) }
func (h hookFS) Named(p string) string { return h.moveFS.(*unixDisk).Named(p) }
func (h hookFS) Mend(p, target string) { h.moveFS.(*unixDisk).Mend(p, target) }

// 每次故障注入都要清掉只读测试目录。只改目录，不沿着测试里的链接走。
func writableTestDirs(root string) {
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Type()&os.ModeSymlink == 0 {
			return os.Chmod(path, 0o700)
		}
		return err
	})
}

func newWorld(t *testing.T) *realWorld {
	t.Helper()
	b, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &realWorld{base: b, home: b + "/home", ext: b + "/ext"}
	if x := os.Getenv("CBILL_MOVE_DRIVE"); x != "" {
		w.ext, err = os.MkdirTemp(x, "cbill_test")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { writableTestDirs(w.ext); os.RemoveAll(w.ext) })
	}
	t.Cleanup(func() { writableTestDirs(w.base) })
	for _, d := range []string{"/home", "/ext", "/data"} {
		os.MkdirAll(b+d, 0o755)
	}
	w.drives = []extDisk{{ID: "test-disk", Label: "备份盘", At: w.ext, Dev: devOf(w.ext), Out: true}}
	put := func(p, s string, perm os.FileMode) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chmod(p, perm)
	}
	for _, r := range []string{w.home + "/Videos/毕业素材", w.home + "/.cache/huggingface"} {
		put(r+"/a.mp4", "first", 0o644)
		put(r+"/空格 和\n换行\\反斜杠", "odd", 0o600)
		put(r+"/caf\u00e9 が 한글.txt", "accents", 0o644) // 有的硬盘会把这些字拆开来存
		put(r+"/里层/run.sh", "#!/bin/sh", 0o755)
		put(r+"/里层/更里/只读.txt", strings.Repeat("third", 5000), 0o444)
		os.MkdirAll(r+"/空的", 0o700)
		os.Symlink("../a.mp4", r+"/里层/链接")
		os.Symlink("里层", r+"/去里层")
		os.Symlink("/etc/hosts", r+"/外面写死的")
		sparseSample(t, r+"/空洞.img")
		setNote(r+"/a.mp4", "备注")
		setNote(r+"/里层", "文件夹备注")
		old := time.Unix(1600000000, 123456789)
		os.Chtimes(r+"/a.mp4", old, old)
		os.Chtimes(r+"/里层/更里", old, old)
		os.Chmod(r+"/里层/更里", 0o555)
	}
	put(w.home+"/Videos/单个.mp4", "single", 0o640)
	put(w.home+"/Videos/别动.mp4", "other", 0o644)
	return w
}

func (w *realWorld) mover() *Mover {
	d := newUnixDisk(w.base+"/data", w.home, func() []extDisk { return w.drives })
	h := inner(w.home)
	m := NewMover(hookFS{d, w}, h, func(p string) Guard { return GuardOf(p, h, nil) }, nil)
	m.pause = 0
	m.Drives()
	return m
}

// 一个位置下所有东西的样子：内容、权限、时间、附加信息、链接指向哪
func snap(p string) map[string]string {
	out := map[string]string{}
	filepath.Walk(p, func(q string, fi os.FileInfo, err error) error {
		if err != nil {
			out[q] = err.Error()
			return nil
		}
		r, s := sameName(strings.TrimPrefix(q, p)), fi.Mode().String()
		if fi.Mode()&os.ModeSymlink != 0 {
			l, _ := os.Readlink(q)
			out[r] = "→ " + l
			return nil
		}
		s += fmt.Sprint(" ", fi.ModTime().Unix(), " ", getNote(q))
		if !fi.IsDir() {
			b, _ := os.ReadFile(q)
			s += fmt.Sprintf(" %d %x", len(b), sha256.Sum256(b))
		}
		out[r] = s
		return nil
	})
	return out
}

func realCases(w *realWorld) map[string]string {
	return map[string]string{"文件夹": w.home + "/Videos/毕业素材", "单个文件": w.home + "/Videos/单个.mp4", "软件数据": w.home + "/.cache/huggingface"}
}

func (w *realWorld) dst(src string) string {
	if strings.Contains(src, "/.cache/") {
		return w.ext + "/MovedFromComputer" + strings.TrimPrefix(src, w.home)
	}
	return w.ext + "/从这台电脑搬来的" + strings.TrimPrefix(src, w.home)
}

func (w *realWorld) settled(m *Mover, src string, want, others map[string]string) error {
	if len(m.log.Jobs)+len(m.log.Left) != 0 {
		return fmt.Errorf("还有没收拾完的：%+v %+v", m.log.Jobs, m.log.Left)
	}
	fi, err := os.Lstat(src)
	at := src
	if soft := strings.Contains(src, "/.cache/"); err != nil && !soft || err == nil && soft && fi.Mode()&os.ModeSymlink != 0 {
		at = w.dst(src)
		if l := m.List(); len(l) != 1 || !l[0].OK || outer(l[0].To) != at {
			return fmt.Errorf("列表不对：%+v", l)
		}
		if b, err := os.ReadFile(src + "/里层/run.sh"); soft && (err != nil || string(b) != "#!/bin/sh") {
			return errors.New("从原来的位置读不到")
		}
	} else if err != nil || len(m.log.Done) != 0 {
		return fmt.Errorf("%v %+v", err, m.log.Done)
	}
	if got := snap(at); !maps.Equal(got, want) {
		return fmt.Errorf("%s 和原来不一样：\n%v\n%v", at, got, want)
	}
	now := w.others(src)
	if !maps.Equal(now, others) {
		return fmt.Errorf("碰了别的：\n%v\n%v", now, others)
	}
	l, _ := filepath.Glob(w.ext + "/*/*/*" + halfZh + "*")
	if len(l) > 0 {
		return fmt.Errorf("剩下了 %v", l)
	}
	return nil
}

func (w *realWorld) others(src string) map[string]string {
	m := snap(w.home)
	for k := range m {
		if q := w.home + k; beneath(q, src) || beneath(src, q) {
			delete(m, k)
		}
	}
	return m
}

func onThis(t *testing.T, f func()) {
	as(t, runtimeKind(), func() {
		f()
	})
}

func runtimeKind() string {
	if runtime.GOOS == "darwin" {
		return onMac
	}
	return onLinux
}

// 先扩大文件，再写尾部。目标盘也做一个同样的对照，HFS+ 会为整段分配空间。
func sparseSample(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate((3 << 20) + 4); err == nil {
		_, err = f.WriteAt([]byte("tail"), 3<<20)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestLocalPathDoesNotScanExternalDisks(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := newUnixDisk(base, base, func() []extDisk {
		t.Fatal("检查系统盘文件时不该枚举外接盘")
		return nil
	})
	if kind := d.Kind(inner(base)); kind != realDir {
		t.Fatalf("系统盘目录识别失败：%v", kind)
	}
}

func TestRealMoveRoundTrip(t *testing.T) {
	onThis(t, func() {
		for _, name := range []string{"文件夹", "单个文件", "软件数据"} {
			w := newWorld(t)
			ownHome = strings.Split(inner(w.home), `\`)
			src := realCases(w)[name]
			want, others := snap(src), w.others(src)
			var sourceRoom int64
			if name != "单个文件" {
				fi, err := os.Stat(src + "/空洞.img")
				if err != nil {
					t.Fatal(err)
				}
				sourceRoom = sizeOnDisk(fi)
			}
			m := w.mover()
			c := m.Check(inner(src), "D")
			if !c.OK || outer(c.To) != w.dst(src) || c.Size == 0 || len(c.Tips) == 0 {
				t.Fatalf("%s %+v", name, c)
			}
			moveOut(m, inner(src))
			if s := m.State(); !s.OK {
				t.Fatal(name, s.Err)
			}
			if err := w.settled(m, src, want, others); err != nil {
				t.Fatal(name, err)
			}
			if name != "单个文件" {
				probe := filepath.Join(w.ext, "sparse-probe")
				sparseSample(t, probe)
				// 三份都在关闭、读完内容后用路径查询，不能拿写入中的 f.Stat 和落盘后的 os.Stat 比。
				a, ea := os.ReadFile(probe)
				b, eb := os.ReadFile(w.dst(src) + "/空洞.img")
				if ea != nil || eb != nil || sha256.Sum256(a) != sha256.Sum256(b) {
					t.Fatal("空洞文件内容不一致", ea, eb)
				}
				ref, err := os.Stat(probe)
				if err != nil {
					t.Fatal(err)
				}
				room := sizeOnDisk(ref)
				if err := os.Remove(probe); err != nil {
					t.Fatal(err)
				}
				fi, err := os.Stat(w.dst(src) + "/空洞.img")
				if err != nil {
					t.Fatal(err)
				}
				got := sizeOnDisk(fi)
				t.Logf("空洞文件：源 %d，目标 %d，目标盘对照 %d", sourceRoom, got, room)
				if got > max(1<<20, sourceRoom, room) {
					t.Error("中间空着的地方被填满了")
				}
			}
			if fi, _ := os.Lstat(filepath.Dir(strings.Split(w.dst(src), "Videos")[0] + "x")); name != "软件数据" && fi.Mode().Perm() != 0o700 {
				t.Error("别的账号看得到：", fi.Mode())
			}
			moveBack(m)
			if s := m.State(); !s.OK {
				t.Fatal(name, "搬回来", s.Err)
			}
			if err := w.settled(m, src, want, others); err != nil {
				t.Fatal(name, "搬回来", err)
			}
			if l, _ := os.ReadDir(w.ext); len(l) != 0 {
				t.Error(name, "空文件夹没收掉", l)
			}
		}
	})
}

// 在每一个动作之前被杀掉，再打开都能收拾好
func TestRealMoveKilledAnywhere(t *testing.T) {
	onThis(t, func() {
		for _, name := range []string{"文件夹", "单个文件", "软件数据"} {
			for _, back := range []bool{false, true} {
				for k := 1; ; k++ {
					if testing.Short() && k%5 != 0 {
						continue
					}
					w := newWorld(t)
					ownHome = strings.Split(inner(w.home), `\`)
					src := realCases(w)[name]
					want, others := snap(src), w.others(src)
					if back {
						w.op = func(string, string) error { return nil }
						if m := w.mover(); true {
							moveOut(m, inner(src))
							if !m.State().OK {
								t.Fatal(m.State())
							}
						}
					}
					n, at := 0, ""
					w.op = func(name, p string) error {
						if n++; n == k {
							at = name + " " + p
							panic(killed{})
						}
						return nil
					}
					dead := run1(func() {
						m := w.mover()
						if n = 0; back {
							moveBack(m)
						} else {
							moveOut(m, inner(src))
						}
					})
					w.op = func(string, string) error { return nil }
					m := w.mover()
					m.Recover()
					if err := w.settled(m, src, want, others); err != nil {
						t.Fatalf("%s 搬回=%v 第 %d 步（%s）被杀：%v", name, back, k, at, err)
					}
					if !dead {
						if k < 25 {
							t.Fatal("动作太少", k)
						}
						break
					}
				}
			}
		}
	})
}

// 从第 k 个动作起连着失败几次
func TestRealMoveErrorsAnywhere(t *testing.T) {
	onThis(t, func() {
		for _, name := range []string{"文件夹", "软件数据"} {
			for _, times := range []int{1, 1 << 30} {
				for k := 1; ; k += 2 {
					w := newWorld(t)
					ownHome = strings.Split(inner(w.home), `\`)
					src := realCases(w)[name]
					want, others := snap(src), w.others(src)
					m := w.mover()
					n := 0
					w.op = func(string, string) error {
						if n++; n >= k && n < k+times {
							return syscall.EIO
						}
						return nil
					}
					moveOut(m, inner(src))
					if n < k {
						break
					}
					s := m.State()
					if s.Busy || !s.OK && s.Err == "" {
						t.Fatal(name, k, s)
					}
					w.op = func(string, string) error { return nil }
					m = w.mover()
					m.Recover()
					if err := w.settled(m, src, want, others); err != nil {
						t.Fatal(name, k, times, err)
					}
				}
			}
		}
	})
}

func TestRealMoveRefuses(t *testing.T) {
	onThis(t, func() {
		w := newWorld(t)
		ownHome = strings.Split(inner(w.home), `\`)
		m := w.mover()
		v := w.home + "/Videos/毕业素材"
		say := func(p, want string) {
			t.Helper()
			if c := m.Check(inner(p), "D"); c.OK || !strings.Contains(c.Why, want) {
				t.Errorf("%s：%v %q，想要“%s”", p, c.OK, c.Why, want)
			}
		}
		os.Link(v+"/a.mp4", v+"/另一个名字")
		say(v, "共用同一份")
		os.Remove(v + "/另一个名字")
		os.Symlink("../别动.mp4", v+"/指到外面")
		say(v, "指向别处的入口")
		os.Remove(v + "/指到外面")
		os.Symlink(v+"/a.mp4", v+"/写死了自己")
		say(v, "指向别处的入口")
		os.Remove(v + "/写死了自己")
		syscall.Mkfifo(v+"/管道", 0o600)
		say(v, "特殊的文件")
		os.Remove(v + "/管道")
		os.Symlink(v, w.home+"/Videos/入口")
		say(w.home+"/Videos/入口", "指向别处的入口")
		os.Symlink(w.home+"/Videos", w.home+"/绕路")
		say(w.home+"/绕路/毕业素材", "实际在别的地方")
		if runtime.GOOS == "darwin" {
			if err := os.Mkdir(w.home+"/Movies", 0o700); err != nil {
				t.Fatal(err)
			}
			say(w.home+"/Movies", "不能搬")
		} else {
			say(w.home+"/Videos", "不能搬")
		}
		os.Mkdir(w.home+"/.ssh", 0o700)
		say(w.home+"/.ssh", "不能搬")
		if runtime.GOOS == "darwin" {
			say("/etc", "指向别处的入口")
			say("/private/etc", "不能搬")
		} else {
			say("/etc", "不能搬")
		}
		w.drives = nil
		m.fs.(hookFS).moveFS.(*unixDisk).at = time.Time{}
		say(v, "这块硬盘不能放")
		// 软件的数据不放到不一定在的硬盘上
		w.drives = []extDisk{{ID: "test-disk", Label: "备份盘", At: w.ext, Dev: devOf(w.ext), Loose: true}}
		say(w.home+"/.cache/huggingface", "不是一开机就接上的")
		if c := m.Check(inner(v), "D"); !c.OK {
			t.Error(c.Why)
		}
	})
}

// 有人开着就不搬；看的时候没开、刚好这时候打开的，也要发现
func TestRealMoveInUse(t *testing.T) {
	onThis(t, func() {
		w := newWorld(t)
		ownHome = strings.Split(inner(w.home), `\`)
		m := w.mover()
		src := w.home + "/Videos/毕业素材"
		want := snap(src)
		for how, line := range map[string]string{"开着在写": `exec 3>>里层/run.sh; sleep 60`, "开着在看": `exec 3<a.mp4; cd /; sleep 60`, "待在里面": `cd 里层; sleep 60`} {
			c := exec.Command("/bin/sh", "-c", line)
			c.Dir = src
			c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			c.Start()
			time.Sleep(300 * time.Millisecond)
			if x := m.Check(inner(src), "D"); x.OK || len(x.Busy) == 0 || !strings.Contains(x.Why, "正开着") {
				t.Errorf("%s：%+v", how, x)
			}
			syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			c.Wait()
		}
		if x := m.Check(inner(src), "D"); !x.OK {
			t.Fatal(x.Why)
		}
		var c *exec.Cmd
		w.op = nil
		late := lateFS{m.fs.(hookFS), func() {
			if c == nil {
				c = exec.Command("/bin/sh", "-c", `exec 3>>里层/run.sh; sleep 60`)
				c.Dir = src
				c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				c.Start()
				time.Sleep(300 * time.Millisecond)
			}
		}}
		m.fs = late
		moveOut(m, inner(src))
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		c.Wait()
		if s := m.State(); s.OK || !strings.Contains(s.Err, "正开着") || !maps.Equal(snap(src), want) {
			t.Error(s, slices.Sorted(maps.Keys(snap(src))))
		}
		if l, _ := os.ReadDir(w.ext); len(l) != 0 {
			t.Error("没收拾干净", l)
		}
	})
}

type lateFS struct {
	hookFS
	f func()
}

func (l lateFS) Dress(from, to string, e *moveEnt) error { l.f(); return l.hookFS.Dress(from, to, e) }

// 硬盘拔了：说得清楚，什么都不丢，也不会把东西写到只剩空壳的挂载点里去；插回来（哪怕换了地方）照常用
func TestRealMoveUnplugged(t *testing.T) {
	onThis(t, func() {
		w := newWorld(t)
		ownHome = strings.Split(inner(w.home), `\`)
		m := w.mover()
		hf, vid := w.home+"/.cache/huggingface", w.home+"/Videos/毕业素材"
		want := snap(hf)
		moveOut(m, inner(hf))
		moveOut(m, inner(vid))
		if len(m.List()) != 2 {
			t.Fatal(m.State(), m.List())
		}
		disk := m.fs.(hookFS).moveFS.(*unixDisk)
		plug := func(v []extDisk) { w.drives = v; disk.at = time.Time{} }
		was := w.drives
		plug(nil)
		for _, x := range m.List() {
			if x.OK || !strings.Contains(x.Why, "备份盘") || m.Back(x.ID) == nil {
				t.Errorf("%+v", x)
			}
		}
		if disk.Kind(`D:\从这台电脑搬来的`) != noDrive || disk.Parents(`D:\从这台电脑搬来的\新的`, false) == nil {
			t.Error("硬盘不在，却还往那里写")
		}
		// 换了个地方接上来
		if os.Getenv("CBILL_MOVE_DRIVE") == "" {
			os.Rename(w.ext, w.ext+" 1")
			plug([]extDisk{{ID: "test-disk", Label: "备份盘", At: w.ext + " 1", Dev: was[0].Dev}})
			for _, x := range m.List() {
				if !x.OK || !strings.HasPrefix(outer(x.To), w.ext+" 1/") {
					t.Errorf("%+v", x)
				}
			}
			if _, err := os.ReadFile(hf + "/a.mp4"); err != nil {
				t.Error("入口没跟着改", err)
			}
		} else {
			plug(was)
		}
		for range 2 {
			moveBack(m)
			if !m.State().OK {
				t.Fatal(m.State())
			}
		}
		if !maps.Equal(snap(hf), want) || len(m.List()) != 0 {
			t.Error(m.List())
		}
	})
}

// 正在搬的时候硬盘拔了：原来的一点没动；插回来以后，那边没搬完的自己收掉
func TestRealMoveUnpluggedHalfway(t *testing.T) {
	onThis(t, func() {
		for _, when := range []string{"half", "sum", "rename", "flush"} {
			w := newWorld(t)
			ownHome = strings.Split(inner(w.home), `\`)
			src := w.home + "/Videos/毕业素材"
			want, others := snap(src), w.others(src)
			m := w.mover()
			disk, was := m.fs.(hookFS).moveFS.(*unixDisk), w.drives
			w.op = func(name, p string) error {
				if name == when && w.drives != nil {
					w.drives, disk.at = nil, time.Time{}
				}
				if w.drives == nil && (strings.HasPrefix(p, "D:") || name == "half") {
					return syscall.ENXIO
				}
				return nil
			}
			moveOut(m, inner(src))
			if s := m.State(); s.OK || !maps.Equal(snap(src), want) {
				t.Fatal(when, s)
			}
			w.op, w.drives, disk.at = func(string, string) error { return nil }, was, time.Time{}
			m = w.mover()
			m.Recover()
			if err := w.settled(m, src, want, others); err != nil {
				t.Fatal(when, err)
			}
		}
	})
}

// 搬的过程里有人改了：不搬，改过的留着
func TestRealMoveChanged(t *testing.T) {
	onThis(t, func() {
		for _, how := range []string{"改内容", "偷偷改内容", "多一个", "少一个", "改权限"} {
			w := newWorld(t)
			ownHome = strings.Split(inner(w.home), `\`)
			src := w.home + "/Videos/毕业素材"
			m := w.mover()
			var want map[string]string
			w.op = func(name, p string) error {
				if name != "flush" || want != nil {
					return nil
				}
				f := src + "/里层/run.sh"
				fi, _ := os.Stat(f)
				switch how {
				case "改内容":
					os.WriteFile(f, []byte("changed"), 0o755)
				case "偷偷改内容":
					os.WriteFile(f, []byte("#!/bin/no"), 0o755)
					os.Chtimes(f, fi.ModTime(), fi.ModTime())
				case "多一个":
					os.WriteFile(src+"/new", []byte("n"), 0o644)
				case "少一个":
					os.Remove(f)
				case "改权限":
					os.Chmod(f, 0o700)
				}
				want = snap(src)
				return nil
			}
			moveOut(m, inner(src))
			if s := m.State(); s.OK || !strings.Contains(s.Err, "文件变了") || !maps.Equal(snap(src), want) {
				t.Fatal(how, s, snap(src))
			}
		}
	})
}
