package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestCleanDirSafety(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	mk := func(size int, p ...string) string {
		f := filepath.Join(append([]string{dir}, p...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, make([]byte, size), 0o644)
		return f
	}
	has := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	a, b := mk(1<<20, "c", "x", "1"), mk(1<<20, "c", "x", "y", "2")
	busy, other := mk(1<<20, "c", "busy", "u"), mk(1<<20, "c", "busy", "o")
	old, fresh := mk(1<<20, "c", "old.tmp"), mk(1<<20, "c", "new.tmp")
	h, err := syscall.CreateFile(u16(busy), 0xC0000000, 1, nil, 3, 0x80, 0)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{old, fresh} {
		if p == old {
			setTimes(p, past)
		}
	}
	var r CleanResult
	cleanDir(filepath.Join(dir, "c"), 72*time.Hour, true, &r) // 只有 old.tmp 够旧
	if has(old) || !has(fresh) || !has(a) || r.Files != 1 {
		t.Fatalf("按时间清：%+v", r)
	}
	r = CleanResult{}
	cleanDir(filepath.Join(dir, "c"), 0, true, &r)
	if has(a) || has(b) || has(filepath.Join(dir, "c", "x")) || !has(busy) || !has(other) || r.Skipped == 0 {
		t.Fatalf("正在用的要跳过：%+v", r)
	}
	syscall.CloseHandle(h)
	if root, _ := realRoot(filepath.Join(dir, "没有这个文件夹")); root != "" {
		t.Fatal(root)
	}
}

func setTimes(p string, at time.Time) {
	h, _ := syscall.CreateFile(u16(p), 0x100, 7, nil, 3, 0x80, 0)
	ftm := syscall.NsecToFiletime(at.UnixNano())
	k32.NewProc("SetFileTime").Call(uintptr(h), uintptr(unsafe.Pointer(&ftm)), 0, uintptr(unsafe.Pointer(&ftm)))
	syscall.CloseHandle(h)
}

func TestStructSizes(t *testing.T) {
	if n := unsafe.Sizeof(notifyData{}); n != 976 {
		t.Fatal("NOTIFYICONDATAW", n)
	}
}

// 冒充系统工具：把自己复制一份，改名叫 cleanmgr.exe 之类，被调用时记下看到了什么
func init() {
	name := strings.ToLower(filepath.Base(os.Args[0]))
	if out := os.Getenv("CBILL_FAKE"); out != "" && (name == "cleanmgr.exe" || name == "dism.exe" || name == "powershell.exe") {
		s := name + " " + strings.Join(os.Args[1:], " ")
		if n := len(os.Args); name == "cleanmgr.exe" && n > 1 {
			k := regOpen(syscall.HKEY_LOCAL_MACHINE, volumeCaches+`\`+os.Getenv("CBILL_ITEM"), 0x100)
			v, ok := k.num("StateFlags" + strings.TrimPrefix(os.Args[1], "/sagerun:"))
			s += fmt.Sprint(" flag=", v, ok)
		}
		os.WriteFile(out, []byte(s), 0o644)
		if name == "dism.exe" {
			os.Exit(3010)
		}
		os.Exit(0)
	}
}

type tree struct {
	t   *testing.T
	dir string
}

func newTree(t *testing.T) tree {
	d, _ := filepath.EvalSymlinks(t.TempDir())
	if !validPath(d) {
		t.Skip("临时文件夹不在 C 盘")
	}
	return tree{t, longName(d)}
}

func (x tree) put(size int, p string) string {
	f := x.dir + `\` + p
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, make([]byte, size), 0o644); err != nil {
		x.t.Fatal(err)
	}
	return f
}

func (x tree) has(p string) bool { _, err := os.Lstat(x.dir + `\` + p); return err == nil }

func far() time.Time { return time.Now().Add(time.Minute) }

// 假的浏览器文件夹：缓存要清掉，登录、密码、收藏、网站数据一个都不能少
func TestCleanBrowserKeepsLogin(t *testing.T) {
	x := newTree(t)
	t.Setenv("LOCALAPPDATA", x.dir)
	const u = `Google\Chrome\User Data\`
	gone := []string{u + `Default\Cache\Cache_Data\data_0`, u + `Default\Cache\Cache_Data\f_000001`, u + `Default\Code Cache\js\a_0`, u + `Default\GPUCache\data_1`, u + `Profile 2\Cache\Cache_Data\f_1`, u + `ShaderCache\data_0`}
	keep := []string{u + `Local State`, u + `Default\Network\Cookies`, u + `Default\Login Data`, u + `Default\Bookmarks`, u + `Default\Preferences`, u + `Default\Local Storage\leveldb\1.ldb`,
		u + `Default\Service Worker\CacheStorage\ab\1`, u + `Default\IndexedDB\x\1`, u + `Default\Extensions\Cache\x`, u + `别的\Cache\x`, u + `Profile 2\History`,
		u + `Default\Cache\Cookies`, u + `Default\Code Cache\Local Storage\1`} // 最后两个是缓存里不该有的名字，真有就留着
	for _, p := range append(append([]string{}, gone...), keep...) {
		x.put(1<<20, p)
	}
	r := *ruleByID("chrome")
	r.Procs = []string{"没有这个程序.exe"}
	c := winCleaner{}
	if n, fuzzy := c.Measure(r, far()); n != int64(len(gone))<<20 || fuzzy != "" {
		t.Fatal("量到", n>>20, fuzzy)
	}
	if n, fuzzy := c.Measure(r, time.Now().Add(-time.Second)); fuzzy != "" && n > int64(len(gone))<<20 {
		t.Fatal(n, fuzzy)
	}
	// 缓存文件正被占着：名字对不上也要看出来
	h, err := syscall.CreateFile(u16(x.dir+`\`+gone[0]), 0xC0000000, 3, nil, 3, 0x80, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res := c.Clean(r); res.Files != 0 || res.Note == "" || !x.has(gone[1]) {
		t.Fatalf("占着的时候不该动：%+v", res)
	}
	syscall.CloseHandle(h)
	// 程序在运行：就拿正在跑的这个测试当例子
	r.Procs = []string{strings.ToLower(filepath.Base(os.Args[0]))}
	if b := c.Busy(r); !strings.HasPrefix(b, "Chrome 浏览器") {
		t.Fatalf("%q", b)
	}
	if res := c.Clean(r); res.Files != 0 || res.Note == "" || !x.has(gone[1]) {
		t.Fatalf("开着的时候不该动：%+v", res)
	}
	r.Procs = []string{"没有这个程序.exe"}
	res := c.Clean(r)
	for _, p := range gone {
		if x.has(p) {
			t.Error("没清掉：", p)
		}
	}
	for _, p := range keep {
		if !x.has(p) {
			t.Error("不该删：", p)
		}
	}
	if res.Files != len(gone) || res.Freed != int64(len(gone))<<20 {
		t.Errorf("%+v", res)
	}
	if n, _ := c.Measure(r, far()); n != 0 {
		t.Error("清完还剩", n)
	}
}

func TestWildcardStaysInside(t *testing.T) {
	x := newTree(t)
	t.Setenv("LOCALAPPDATA", x.dir)
	x.put(1<<20, `foo-updater\pending\a.exe`)
	x.put(1<<20, `foo-updater\installer.exe`)
	x.put(1<<20, `foo\pending\a.exe`)
	x.put(1<<20, `深\foo-updater\pending\a.exe`)
	for _, bad := range []string{`C:\*\x`, `C:\*`, x.dir + `\*`, x.dir + `\foo-updater\*`} {
		if l := spread(bad); len(l) != 0 {
			t.Error("太宽：", bad, l)
		}
	}
	l, _ := rootsOf(CleanRule{Dirs: []string{`%LOCALAPPDATA%\*-updater\pending`, `%LOCALAPPDATA%\foo-updater\pending`, `%没有这个%\x\y`, `%LOCALAPPDATA%\foo-updater\installer.exe`}})
	if len(l) != 1 || !strings.EqualFold(l[0], x.dir+`\foo-updater\pending`) {
		t.Fatal(l)
	}
	if r, _ := realRoot(`D:\Windows\Temp`); r != "" {
		t.Error("只管 C 盘")
	}
	// 被转接到别处的不动
	x.put(1<<20, `real\pending\keep.exe`)
	if err := os.Symlink(x.dir+`\real`, x.dir+`\bar-updater`); err != nil {
		t.Skip("这里建不了链接：", err)
	}
	if l, _ := rootsOf(CleanRule{Dirs: []string{`%LOCALAPPDATA%\*-updater\pending`}}); len(l) != 1 {
		t.Fatal("跟着链接走了", l)
	}
	if r, _ := realRoot(`%LOCALAPPDATA%\bar-updater\pending`); r != "" {
		t.Fatal("跟着链接走了", r)
	}
}

func TestCleanOlderAndSingles(t *testing.T) {
	x := newTree(t)
	t.Setenv("SystemRoot", x.dir)
	setTimes(x.put(1<<20, `LiveKernelReports\WATCHDOG\w.dmp`), time.Now().Add(-20*day))
	old, fresh, dmp := x.put(1<<20, `Minidump\1.dmp`), x.put(1<<20, `Minidump\2.dmp`), x.put(2<<20, `MEMORY.DMP`)
	x.put(1<<20, `explorer.exe`)
	past := time.Now().Add(-20 * day)
	setTimes(old, past)
	setTimes(dmp, past)
	r, c := *ruleByID("bluescreen"), winCleaner{}
	if n, _ := c.Measure(r, far()); n != 4<<20 {
		t.Fatal(n >> 20)
	}
	if res := c.Clean(r); res.Files != 3 || res.Freed != 4<<20 || !x.has(`LiveKernelReports\WATCHDOG`) || !x.has(`Minidump\2.dmp`) || !x.has(`explorer.exe`) || x.has(`MEMORY.DMP`) || x.has(`Minidump\1.dmp`) {
		t.Fatalf("%+v", res)
	}
	setTimes(fresh, past)
	os.WriteFile(x.dir+`\MEMORY.DMP`, make([]byte, 1<<20), 0o644)
	if res := c.Clean(r); res.Files != 1 || !x.has(`MEMORY.DMP`) {
		t.Fatalf("新的蓝屏记录要留着：%+v", res)
	}
	// 显卡安装包：整个版本一起看，要留的名字不动
	t.Setenv("SystemDrive", x.dir)
	t.Setenv("PROGRAMDATA", x.dir+`\pd`)
	for _, p := range []string{`NVIDIA\DisplayDriver\500.1\setup.exe`, `pd\NVIDIA Corporation\Downloader\abc\drv.exe`, `pd\NVIDIA Corporation\Downloader\config\a`, `pd\NVIDIA Corporation\Downloader\status.json`} {
		setTimes(x.put(1<<20, p), past)
	}
	for _, d := range []string{`NVIDIA\DisplayDriver\500.1`, `pd\NVIDIA Corporation\Downloader\abc`, `pd\NVIDIA Corporation\Downloader\config`} {
		setDirTimes(x.dir+`\`+d, past)
	}
	r = *ruleByID("nvidia")
	if n, _ := c.Measure(r, far()); n != 2<<20 {
		t.Fatal(n >> 20)
	}
	if res := c.Clean(r); res.Files != 2 || !x.has(`pd\NVIDIA Corporation\Downloader\config\a`) || !x.has(`pd\NVIDIA Corporation\Downloader\status.json`) || x.has(`NVIDIA\DisplayDriver\500.1`) {
		t.Fatalf("%+v", res)
	}
}

func setDirTimes(p string, at time.Time) {
	h, _ := syscall.CreateFile(u16(p), 0x100, 7, nil, 3, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	ftm := syscall.NsecToFiletime(at.UnixNano())
	k32.NewProc("SetFileTime").Call(uintptr(h), uintptr(unsafe.Pointer(&ftm)), 0, uintptr(unsafe.Pointer(&ftm)))
	syscall.CloseHandle(h)
}

// 要改注册表、开关服务的两个测试只在 Wine 里跑，不动真电脑
func onWine() bool { return syscall.NewLazyDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil }

// 微软的工具：参数对不对，打的勾用完有没有去掉，失败时有没有说
func TestOfficialTools(t *testing.T) {
	if !onWine() {
		t.Skip("只在 Wine 里跑")
	}
	x := newTree(t)
	self, _ := os.ReadFile(os.Args[0])
	for _, p := range []string{"cleanmgr.exe", "Dism.exe", `WindowsPowerShell\v1.0\powershell.exe`} {
		f := x.dir + `\System32\` + p
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, self, 0o755)
	}
	out := x.dir + `\out.txt`
	t.Setenv("SystemRoot", x.dir)
	t.Setenv("SystemDrive", x.dir)
	t.Setenv("LOCALAPPDATA", x.dir)
	t.Setenv("CBILL_FAKE", out)
	t.Setenv("CBILL_ITEM", "Previous Installations")
	saw := func() string { b, _ := os.ReadFile(out); os.Remove(out); return string(b) }
	reg := func(a ...string) { hidden(`C:\windows\system32\reg.exe`, append(a, "/f")...) }
	for _, k := range []string{`\Previous Installations`, `\别的`} {
		reg("add", `HKLM\`+volumeCaches+k)
		defer reg("delete", `HKLM\`+volumeCaches+k)
	}
	reg("add", `HKLM\`+volumeCaches+`\别的`, "/v", "StateFlags7431", "/t", "REG_DWORD", "/d", "2")
	c := winCleaner{}
	x.put(1<<20, `Windows.old\Windows\a.dll`)
	if res := c.Clean(*ruleByID("oldwin")); res.Note != "" || saw() != "cleanmgr.exe /sagerun:7432 flag=2 true" {
		t.Errorf("%+v", res)
	}
	k := regOpen(syscall.HKEY_LOCAL_MACHINE, volumeCaches+`\Previous Installations`, 0x100)
	if _, ok := k.num("StateFlags7432"); ok || k == 0 {
		t.Error("用完没有去掉记号")
	}
	k.close()
	if res := c.Clean(*ruleByID("thumb")); res.Note == "" || saw() != "" {
		t.Errorf("没有这一项时要说清楚：%+v", res)
	}
	if n, f := c.Measure(*ruleByID("winsxs"), far()); n != 0 || f != "none" {
		t.Error(n, f)
	}
	if res := c.Clean(*ruleByID("winsxs")); res.Note != "" || saw() != "dism.exe /Online /Cleanup-Image /StartComponentCleanup /NoRestart" {
		t.Errorf("%+v", res)
	}
	if _, f := c.Measure(*ruleByID("winsxs"), far()); f != "" {
		t.Error("刚清过就不用再列")
	}
	c.Clean(*ruleByID("delivery"))
	if s := saw(); !strings.HasSuffix(s, "Delete-DeliveryOptimizationCache -Force") {
		t.Error(s)
	}
	// 有更新等着重启时，更新相关的两项既不列也不清
	const pend = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`
	x.put(3<<20, `SoftwareDistribution\Download\ab\x.cab`)
	reg("add", pend)
	defer reg("delete", pend)
	if n, _ := c.Measure(*ruleByID("update"), far()); n != 0 {
		t.Error("等重启的时候不该列")
	}
	if res := c.Clean(*ruleByID("update")); res.Note == "" || !x.has(`SoftwareDistribution\Download\ab\x.cab`) {
		t.Errorf("%+v", res)
	}
	reg("delete", pend)
	if res := c.Clean(*ruleByID("update")); res.Files != 1 || x.has(`SoftwareDistribution\Download\ab`) {
		t.Errorf("%+v", res)
	}
}

// 停下的服务一定要恢复，原来没开的不能给开起来
func TestServicesComeBack(t *testing.T) {
	if !onWine() {
		t.Skip("只在 Wine 里跑")
	}
	scm, _, _ := pScmOpen.Call(0, 0, 1)
	if scm == 0 {
		t.Skip("这里没有服务管理")
	}
	open := func(n string) uintptr {
		h, _, _ := pSvcOpen.Call(scm, uintptr(unsafe.Pointer(u16(n))), 0x34)
		return h
	}
	a, b := open("Spooler"), open("bits")
	if a == 0 || b == 0 {
		t.Skip("没有能拿来试的服务")
	}
	if !svcResume(a) || !svcStop(b) {
		t.Skip("这里的服务开关不了")
	}
	for i := 0; i < 50 && svcState(a) != svcRunning; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	did := false
	note := paused([]string{"Spooler", "没有这个服务", "bits"}, func() { did = svcState(a) == svcStopped && svcState(b) == svcStopped })
	if note != "" || !did || svcState(a) == svcStopped || svcState(b) != svcStopped {
		t.Fatal(note, did, svcState(a), svcState(b))
	}
	func() {
		defer func() { recover() }()
		paused([]string{"Spooler"}, func() { panic("中途出错") })
	}()
	if s := svcState(a); s == svcStopped {
		t.Fatal("出错以后没有恢复")
	}
}

func TestMeasureStopsInTime(t *testing.T) {
	x := newTree(t)
	t.Setenv("LOCALAPPDATA", x.dir)
	for i := 0; i < 1500; i++ {
		x.put(4096, fmt.Sprintf(`Temp\%d\a.tmp`, i%60)+fmt.Sprint(i))
	}
	r := CleanRule{Dirs: []string{`%LOCALAPPDATA%\Temp`}}
	if n, f := (winCleaner{}).Measure(r, far()); f != "" || n != 1500*4096 {
		t.Fatal(n, f)
	}
	if n, f := (winCleaner{}).Measure(r, time.Now()); f != "more" || n >= 1500*4096 {
		t.Fatal(n, f)
	}
}
