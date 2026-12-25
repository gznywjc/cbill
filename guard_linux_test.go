package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 真的接一块别的磁盘上去试
func TestRealMountIsSafe(t *testing.T) {
	home := atHome(t)
	disk := home + "/东西/我的 网盘"
	os.MkdirAll(disk, 0o755)
	if err := syscall.Mount("tmpfs", disk, "tmpfs", 0, "size=1m"); err != nil {
		t.Skip("这里不让接磁盘：", err)
	}
	defer syscall.Unmount(disk, 0)
	photo := put(t, disk+"/唯一的照片.jpg", 5000)
	sh := &unixShell{home: home, soft: map[string]Soft{}}
	if r := sh.Erase(inner(home + "/东西")); r.Note == "" || !there(photo) {
		t.Errorf("%+v", r)
	}
	if c := emptyDir(home, func(string) bool { return false }); c.Skipped != 1 || !there(photo) {
		t.Errorf("%+v", c)
	}
}

func TestTrashOnLinux(t *testing.T) {
	home := atHome(t)
	sh := &unixShell{home: home, soft: map[string]Soft{}}
	a, b := put(t, home+"/a/报告 1%.txt", 10), put(t, home+"/b/报告 1%.txt", 20)
	m, err := sh.Recycle(inner(a))
	if err != nil || there(a) {
		t.Fatal(err)
	}
	m2, err := sh.Recycle(inner(b))
	if err != nil || m2.Bin == m.Bin {
		t.Fatal("同名的盖掉了", err)
	}
	put(t, a, 5)
	if sh.Restore(m) == nil {
		t.Error("原来的位置有东西，不能盖上去")
	}
	os.Remove(a)
	if err := sh.Restore(m); err != nil || !there(a) {
		t.Error(err)
	}
	// 清空以后，别的软件又扔进来一个同名的：撤销不能把它搬走
	c := toolClean(CleanRule{Tool: "trash"})
	if there(outer(m2.Bin)) || c.Skipped != 0 {
		t.Errorf("%+v", c)
	}
	other, _ := sh.Recycle(inner(put(t, home+"/c/报告 1%.txt", 30)))
	if m2.Bin = other.Bin; sh.Restore(m2) == nil || !there(outer(other.Bin)) {
		t.Error("撤销时搬错了东西")
	}
	// 没删掉的，要留着它原来在哪
	was := mountPoints
	defer func() { mountPoints = was }()
	mountPoints = func() []string { return []string{outer(other.Bin) + "/x"} }
	toolClean(CleanRule{Tool: "trash"})
	if l, _ := filepath.Glob(trashDir() + "/info/*"); len(l) != 1 {
		t.Error(l)
	}
}

// 在设置里打开“开机自动开始记”，写进去的得是系统认得的位置
func TestAutoStartPath(t *testing.T) {
	atHome(t)
	at := homePath()
	put(t, at, 0)
	os.WriteFile(at, []byte("#!/bin/sh\necho 1.0\n"), 0o755)
	a := &App{}
	a.own = &unixSetup{a: a}
	if err := a.SetAuto(true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(autoFile()); !strings.Contains(string(b), "\nExec=\""+at+"\" -background\n") {
		t.Errorf("%s", b)
	}
}

// 点的是哪个软件，卸的就得是哪个包
func TestPackageOfIcon(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	tool := func(name, script string) { os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0o755) }
	icons := []entry{{file: "/s/none.desktop", id: "none", name: "没人管"}, {file: "/s/both.desktop", id: "both", name: "两个包都有"}, {file: "/s/mine.desktop", id: "mine", name: "我的"}}
	keys := func() string {
		var l []string
		for _, x := range nativePkgs(icons) {
			l = append(l, x.Name+"="+x.key)
		}
		return strings.Join(l, " ")
	}
	tool("rpm", `[ "$1" = -qf ] && shift 3
for f; do case $f in
*none*) echo "file $f is not owned by any package";;
*both*) printf 'lib64\t10\t1\nlib32\t10\t1\n';;
*mine*) printf 'mine\t10\t1\n';;
esac; done`)
	if g := keys(); g != "两个包都有=lib64 我的=mine" {
		t.Error("rpm：", g)
	}
	os.Remove(bin + "/rpm")
	tool("pacman", `[ "$1" = -Qo ] || exit 0
shift
for f; do case $f in
*none*) echo "error: No package owns $f" >&2;;
*) n=${f##*/}; echo "$f is owned by ${n%.desktop} 1.0-1";;
esac; done; exit 1`)
	if g := keys(); g != "两个包都有=both 我的=mine" {
		t.Error("pacman：", g)
	}
	for _, x := range []struct {
		how, out, pkg string
		ok            bool
	}{{"apt", "code: /s/a.desktop\n", "code", true}, {"apt", "x:amd64, x:i386: /s/a.desktop\n", "x:i386", true}, {"apt", "code: /s/a.desktop.bak\n", "code", false}, {"apt", "", "code", false}, {"rpm", "lib64\nlib32\n", "lib32", true}, {"rpm", "file /s/a.desktop is not owned by any package\n", "file", false}, {"pacman", "code-git\n", "code", false}} {
		if ownsSays(x.how, x.out, x.pkg, "/s/a.desktop") != x.ok {
			t.Errorf("%+v", x)
		}
	}
	// 要输密码的命令，不能用别的程序放在前面的假货
	tool("sh", "echo 假的")
	if g := sysTool("sh"); g == "" || strings.HasPrefix(g, bin) {
		t.Error(g)
	}
	if err := asRoot("没有这个工具"); err == nil {
		t.Error("没有的工具，不该当成做好了")
	}
}

// 谁都能启动帮手、问它话，所以别人的东西它一个字都不能多说
func TestHelperKeepsSecrets(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("要管理员身份才能试")
	}
	top := t.TempDir()
	for _, p := range []string{filepath.Dir(top), top} {
		os.Chmod(p, 0o755)
	}
	mode := func(p string, m os.FileMode) string { os.MkdirAll(p, 0o755); os.Chmod(p, m); return p }
	put(t, top+"/shut/in/a", 40000)
	put(t, top+"/shut/b", 40000)
	mode(top+"/shut", 0o700)
	put(t, top+"/half/公司合并/a", 40000) // 进得去、但看不到里面有什么
	mode(top+"/half", 0o711)
	pub := mode(top+"/pub", 0o777)
	os.Symlink(top+"/shut/in", pub+"/link")
	os.Symlink("../shut", pub+"/up")
	e := &eyes{uid: 65534, gids: []uint32{65534}, seen: map[string]view{}}
	if n := e.weigh(top + "/shut"); n < 80000 || n > 200000 {
		t.Error("该量得到整个有多大：", n)
	}
	for _, p := range []string{top + "/shut/in", top + "/half/公司合并", pub + "/link", pub + "/up", pub + "/../shut", top + "/没有", "/dev/null", "/dev/pts", "/", "", "x", top + "/shut/"} {
		if n := e.weigh(p); n != 0 {
			t.Errorf("%s 不该说：%d", p, n)
		}
	}
	for p, want := range map[string]string{top + "/shut/in/deep": top + "/shut", top + "/half/公司合并": top + "/half", pub: pub, top + "/shut": top + "/shut", "/": "/"} {
		if g := e.shown(p, time.Now()); g != want {
			t.Errorf("%s 只能说到 %s，说成了 %s", p, want, g)
		}
	}
	if os.Getuid() != 0 || !(&eyes{}).canSee(top+"/shut") {
		t.Error("换身份换到自己头上了")
	}
	if name, _, gid := passwd(1<<30 + 7); name != "" || gid != 65534 {
		t.Error("没登记的人不能随便算进哪个组", gid)
	}
}

func TestHelperPlaceIsAdminOnly(t *testing.T) {
	if !onlyRoot("/usr/share") {
		t.Skip("这台电脑的 /usr 归别人管")
	}
	if onlyRoot(t.TempDir()) || onlyRoot("/usr/share/没有") {
		t.Error("普通程序能改的地方，不能放帮手")
	}
	if as, _ := os.Stat("/usr/share"); as != nil && os.Getuid() == 0 {
		d := t.TempDir()
		os.Chown(d, 1000, 1000)
		if onlyRoot(d) {
			t.Error("归别的用户的地方，不能放帮手")
		}
	}
}

func TestReadDirIsOnlyDirs(t *testing.T) {
	d := t.TempDir()
	put(t, d+"/real/x", 5000)
	os.Symlink(d+"/real", d+"/link")
	syscall.Mkfifo(d+"/pipe", 0o644) // 打开它会一直等下去
	for _, n := range []string{"link", "pipe", "没有"} {
		if l, err := readDir(d + "/" + n); err != errGone || l.Files != 0 {
			t.Error(n, l, err)
		}
	}
	if l, err := readDir(d + "/real"); err != nil || l.Files != 1 {
		t.Error(l, err)
	}
}

func TestInotifyRenameAndClose(t *testing.T) {
	d := t.TempDir()
	out := make(chan change, 100)
	w := newInot(out)
	if w == nil {
		t.Skip("用不了 inotify")
	}
	a, b := d+"/a", d+"/b"
	os.Mkdir(a, 0o755)
	w.watch(a)
	os.Rename(a, b)
	w.watch(b)
	os.Mkdir(a, 0o755)
	w.watch(a) // 名字和刚才一样，已经是另一个文件夹了
	put(t, a+"/x", 1)
	var got []string
	for deadline := time.After(3 * time.Second); !slices.Contains(got, a); {
		select {
		case c := <-out:
			got = append(got, c.dir)
		case <-deadline:
			t.Fatal("改名以后又新建的同名文件夹，看不到变化：", got)
		}
	}
	w.f.Close()
	if w.watch(d) {
		t.Error("关了还在看")
	}
}
