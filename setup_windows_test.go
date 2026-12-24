package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// 全部装在临时文件夹里、登记在自己造的位置，不碰真的 Program Files 和卸载列表
type setupRig struct {
	*winSetup
	ran   []string
	autos []string
	job   string // 计划任务指向哪
}

const rigKey = `Software\cbill_test_setup\Uninstall`

func newRig(t *testing.T) *setupRig {
	d := longName(t.TempDir())
	me, _ := os.Executable()
	r := &setupRig{}
	r.winSetup = &winSetup{exe: me, root: filepath.Join(d, "Program Files"), menu: filepath.Join(d, "菜单"), desk: filepath.Join(d, "桌面"), key: syscall.HKEY_CURRENT_USER, at: rigKey + `\CBill`,
		start: func(exe string, args ...string) error {
			r.ran = append(r.ran, filepath.Base(exe)+" "+strings.Join(args, " "))
			return nil
		},
		auto: func(on bool, exe string) error {
			if r.job = exe; !on {
				r.job = ""
			}
			r.autos = append(r.autos, exe)
			return nil
		},
		task: func() string { return r.job }}
	for _, p := range []string{r.root, r.menu, r.desk} {
		os.MkdirAll(p, 0o755)
	}
	k := regOpen(syscall.HKEY_CURRENT_USER, `Software`, syscall.KEY_WRITE|0x10000)
	drop := func() { pRegDrop.Call(uintptr(k), uintptr(unsafe.Pointer(u16("cbill_test_setup")))) }
	drop()
	t.Cleanup(func() { drop(); k.close() })
	return r
}

func ls(d string) string {
	l, _ := os.ReadDir(d)
	var out []string
	for _, e := range l {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return strings.Join(out, "|")
}

func (r *setupRig) reg(name string) string {
	k := regOpen(r.key, r.at, 0x100)
	defer k.close()
	return k.str(name)
}

func TestInstallUpdateRemove(t *testing.T) {
	r := newRig(t)
	if !isAdmin() {
		t.Skip("要管理员权限")
	}
	if s := r.State(); !s.Can || s.Installed || s.Here || s.Path != filepath.Join(r.root, "CBill", "cbill.exe") {
		t.Fatalf("%+v", s)
	}
	// 装
	if err := r.Install(true); err != nil {
		t.Fatal(err)
	}
	s := r.State()
	if !s.Installed || s.Here || s.Version != version || ls(r.dir()) != "cbill.exe|cbill.install" {
		t.Fatalf("%+v %s", s, ls(r.dir()))
	}
	a, _ := os.ReadFile(r.exe)
	b, _ := os.ReadFile(r.target())
	if len(a) == 0 || !slices.Equal(a, b) {
		t.Fatal("抄得不一样")
	}
	for _, p := range []string{filepath.Join(r.menu, "C 盘账本.lnk"), filepath.Join(r.desk, "C 盘账本.lnk")} {
		if g := linkTarget(p); !strings.EqualFold(g, r.target()) {
			t.Error("快捷方式", p, g)
		}
	}
	k := regOpen(r.key, r.at, 0x100)
	size, _ := k.num("EstimatedSize")
	k.close()
	if r.reg("DisplayName") != "C 盘账本" || r.reg("DisplayVersion") != version || r.reg("UninstallString") != `"`+r.target()+`" -uninstall` || r.reg("QuietUninstallString") != `"`+r.target()+`" -uninstall -quiet -keep` || r.reg("Publisher") == "" || size != uint32(len(a)>>10) {
		t.Error("登记不对")
	}
	if g := strings.Join(r.ran, "，"); g != "cbill.exe -takeover" || len(r.autos) != 0 {
		t.Error(g, r.autos)
	}
	// 清单里能认出来，卸载命令也对得上
	k = regOpen(r.key, r.at, 0x100)
	x, ok := readSoft(k, "CBill")
	k.close()
	if !ok || x.Name != "C 盘账本" || !x.Quiet || x.cmd != r.reg("QuietUninstallString") {
		t.Errorf("%+v", x)
	}
	// 开机启动原来指向下载文件夹，跟着改过来；换了语言，快捷方式跟着改名，不留旧的
	r.job, r.ran = `C:\Users\x\Downloads\cbill.exe`, nil
	english.Store(true)
	err := r.Install(false)
	english.Store(false)
	if err != nil || r.job != r.target() || ls(r.menu) != "C Drive Ledger.lnk" || ls(r.desk) != "C Drive Ledger.lnk" || r.reg("DisplayName") != "C Drive Ledger" {
		t.Error(err, r.job, ls(r.menu), ls(r.desk))
	}

	// 双击一份程序：一样新或更旧，打开装好的；更新的，先换掉。旧版正在运行（占着文件）也换得上去
	r.ran = nil
	if !r.arrive([]string{"-background"}) || strings.Join(r.ran, "，") != "cbill.exe -background" {
		t.Error(r.ran)
	}
	os.WriteFile(r.target(), []byte("旧版"), 0o755)
	r.mark(setupNote{Version: "0.0.1", Links: []string{filepath.Join(r.menu, "C Drive Ledger.lnk")}})
	busy, e := syscall.CreateFile(u16(r.target()), syscall.GENERIC_READ, 1|4, nil, syscall.OPEN_EXISTING, 0, 0)
	r.ran = nil
	if e != nil || !r.arrive(nil) || strings.Join(r.ran, "，") != "cbill.exe -takeover" || r.State().Version != version {
		t.Error(e, r.ran, r.State())
	}
	if b, _ = os.ReadFile(r.target()); !slices.Equal(a, b) {
		t.Error("没换上去")
	}
	syscall.CloseHandle(busy)
	r.sweep()
	if ls(r.dir()) != "cbill.exe|cbill.install" {
		t.Error("旧版没收拾", ls(r.dir()))
	}

	// 换不上去：旧版要原样留着
	os.WriteFile(r.target(), []byte("旧版"), 0o755)
	r.mark(setupNote{Version: "0.0.1"})
	good := r.exe
	r.exe = filepath.Join(r.root, "没有这个文件.exe")
	if err := r.place(); err == nil {
		t.Error("该报错")
	}
	small := filepath.Join(r.root, "坏的.exe")
	os.WriteFile(small, []byte("MZ"), 0o755)
	r.exe = small
	if err := r.place(); err == nil {
		t.Error("该报错")
	}
	if b, _ = os.ReadFile(r.target()); string(b) != "旧版" || r.State().Version != "0.0.1" || ls(r.dir()) != "cbill.exe|cbill.install" {
		t.Error("旧版被弄坏了", ls(r.dir()))
	}
	r.exe = good
	if err := r.Install(true); err != nil {
		t.Fatal(err)
	}

	// 卸载：只收走自己的。别人放进来的文件、改指向别处的快捷方式、别的计划任务都不动
	gone, err := r.leave()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(gone)
	os.WriteFile(filepath.Join(r.dir(), "你的文件.txt"), []byte("x"), 0o644)
	r.job = r.target()
	r.wipe()
	if ls(r.dir()) != "你的文件.txt" || ls(r.menu) != "" || ls(r.desk) != "" || r.job != "" || r.reg("DisplayName") != "" {
		t.Error("没收干净，或者收多了", ls(r.dir()), ls(r.menu), ls(r.desk), r.job, r.reg("DisplayName"))
	}
}

func TestInstallKeepsOut(t *testing.T) {
	r := newRig(t)
	if !isAdmin() {
		t.Skip("要管理员权限")
	}
	// 同名的文件夹不是我们的：不动
	os.MkdirAll(r.dir(), 0o755)
	f := filepath.Join(r.dir(), "cbill.exe")
	os.WriteFile(f, []byte("别人的"), 0o644)
	if err := r.Install(true); err == nil || r.State().Installed {
		t.Error("该报错")
	}
	if b, _ := os.ReadFile(f); string(b) != "别人的" || ls(r.dir()) != "cbill.exe" || ls(r.menu) != "" || r.reg("DisplayName") != "" || len(r.ran) != 0 {
		t.Error("动了别人的东西", ls(r.dir()))
	}
	r.wipe()
	if ls(r.dir()) != "cbill.exe" {
		t.Error("没有记号也删了", ls(r.dir()))
	}
	os.RemoveAll(r.dir())
	// 同名的快捷方式指向别的程序：不动；开始菜单放不进去，就整个恢复原样
	l := filepath.Join(r.menu, "C 盘账本.lnk")
	os.WriteFile(l, []byte("不是快捷方式"), 0o644)
	r.menu = filepath.Join(r.menu, "没有这个文件夹")
	if err := r.Install(true); err == nil {
		t.Error("该报错")
	}
	if ls(r.root) != "" || ls(r.desk) != "" || r.reg("DisplayName") != "" {
		t.Error("没恢复原样", ls(r.root), ls(r.desk))
	}
	// 自测版：什么都不做
	r.dead = true
	if err := r.Install(true); err == nil || r.arrive(nil) || r.State().Can || r.Remove(true) == nil || len(r.ran) != 0 {
		t.Error("自测版不该动", r.ran)
	}
	if s := newWinSetup(); !s.dead || s.root == "" || s.menu == "" {
		t.Error("真实位置", s.dead, s.root, s.menu, s.desk)
	}
}

func TestUninstallRelay(t *testing.T) {
	r := newRig(t)
	if !isAdmin() {
		t.Skip("要管理员权限")
	}
	r.uninstall(true, true, false) // 没装过：安静地什么都不做
	if len(r.ran) != 0 {
		t.Error(r.ran)
	}
	if err := r.Install(false); err != nil {
		t.Fatal(err)
	}
	r.ran = nil
	r.uninstall(true, true, false) // 从下载文件夹里那一份叫的：让装好的来做，只转一次手
	r.uninstall(true, true, true)
	r.Remove(false)
	if g := strings.Join(r.ran, "，"); g != "cbill.exe -uninstall -relayed -quiet -keep，cbill.exe -uninstall -quiet" {
		t.Error(g)
	}
	gone, err := r.leave()
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(gone)
	if r.wipe(); ls(r.root) != "" || ls(r.menu) != "" || r.reg("DisplayName") != "" {
		t.Error("没收干净", ls(r.root), ls(r.menu))
	}
}
