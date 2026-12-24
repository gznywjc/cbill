package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 安装、更新、卸载自己。不用另外的安装包：把自己这个文件放到 Program Files 里就算装好了。
//
// 放在那里是为了安全：开机启动是以管理员身份运行的，普通程序改不了 Program Files 里的东西，就没法借它拿到权限；
// 清理“下载”文件夹时也不会误删。
//
// 只碰自己建的东西：程序文件夹里有自己的记号才往里写，快捷方式指向自己的才删，计划任务运行自己的才删。
// 自测版（程序名带 test）永远不安装、不登记。

const (
	setupExe    = "cbill.exe"
	setupMark   = "cbill.install" // 记号：是我们建的文件夹，里面写着版本和建过哪些快捷方式
	setupMaker  = "gznywjc"
	setupSite   = "https://github.com/gznywjc/cbill"
	uninstallID = "CBill"
)

type winSetup struct {
	mu    sync.Mutex
	exe   string // 现在跑的这一份
	root  string // 装在哪个大文件夹下面
	menu  string // 开始菜单，所有用户共用的那个：在这里只有管理员能改
	desk  string // 你自己的桌面：不想要了可以直接删，不用管理员
	key   syscall.Handle
	at    string // 登记在哪
	dead  bool   // 自测版，什么都不做
	start func(exe string, args ...string) error
	auto  func(on bool, exe string) error
	task  func() string // 计划任务现在运行的是哪个程序
}

type setupNote struct {
	Version string
	Links   []string
}

func newWinSetup() *winSetup {
	exe, _ := os.Executable()
	return &winSetup{
		exe:  exe,
		root: knownFolder(guid(0x905e63b6, 0xc1bf, 0x494e, 0xb29c65b732d3d21a)), // 问系统要，不看环境变量：环境变量普通程序能改
		menu: knownFolder(guid(0x0139D44E, 0x6AFE, 0x49F2, 0x86903DAFCAE6FFB8)),
		desk: knownFolder(guid(0xB4BFCC3A, 0xDB2C, 0x424C, 0xB0297FE99A87C641)),
		key:  syscall.HKEY_LOCAL_MACHINE, at: uninstallKey + `\` + uninstallID,
		dead:  strings.Contains(strings.ToLower(filepath.Base(exe)), "test"),
		start: startDetached, auto: setAuto, task: taskExe,
	}
}

func (s *winSetup) dir() string    { return filepath.Join(s.root, "CBill") }
func (s *winSetup) target() string { return filepath.Join(s.dir(), setupExe) }

func (s *winSetup) State() SetupState {
	st := SetupState{Can: !s.dead && s.root != "" && isAdmin(), Path: s.target()}
	n, ok := s.note()
	if !ok {
		return st
	}
	st.Installed, st.Version = true, n.Version
	st.Here = sameFile(s.exe, s.target())
	return st
}

// 装过没有：文件夹是真的（没被转接到别处），里面有我们的记号，程序也在
func (s *winSetup) note() (n setupNote, ok bool) {
	if s.root == "" || !realDir(s.dir()) {
		return
	}
	b, err := os.ReadFile(filepath.Join(s.dir(), setupMark))
	if err != nil || len(b) > 1<<16 || json.Unmarshal(b, &n) != nil {
		return
	}
	return n, plainFile(s.target())
}

func (s *winSetup) mark(n setupNote) error {
	b, _ := json.Marshal(n)
	p := filepath.Join(s.dir(), setupMark)
	if err := os.WriteFile(p+".new", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".new", p)
}

// ---------- 安装和更新 ----------

func (s *winSetup) Install(desktop bool) error { return s.install(desktop, s.task() != "") }

func (s *winSetup) InstallAuto(desktop bool) error { return s.install(desktop, true) }

func (s *winSetup) install(desktop, auto bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.State()
	if !st.Can {
		return errors.New(tr("这里装不了"))
	}
	if !st.Here && (!st.Installed || compareVersion(version, st.Version) >= 0) { // 已经装着更新的，就只补图标和登记
		if err := s.place(); err != nil {
			return errors.New(trf("没装成：%v", err))
		}
	}
	err := s.links(desktop)
	if err == nil {
		err = s.register()
	}
	if err != nil {
		if !st.Installed { // 第一次装就没装成，恢复原样
			s.wipe()
		}
		return errors.New(trf("没装成：%v", err))
	}
	if auto { // 原来指向别处的，一起改过来
		if err := s.auto(true, s.target()); err != nil {
			return err
		}
	}
	if st.Here {
		return nil
	}
	if err := s.start(s.target(), "-takeover"); err != nil { // 它起来以后，会请现在这一份存好盘退出
		return errors.New(trf("装好了，但是没能打开：%v", err))
	}
	return nil
}

// place 把现在这一份放到安装位置。先在旁边写好、核对过，再换上去；换不上就把旧的放回来
func (s *winSetup) place() error {
	dir := s.dir()
	made := os.Mkdir(dir, 0o755) == nil
	if !realDir(dir) {
		return errors.New(tr("安装的文件夹被转到了别的地方"))
	}
	if _, err := os.Lstat(filepath.Join(dir, setupMark)); err != nil && !made {
		if l, err := os.ReadDir(dir); err != nil || len(l) > 0 {
			return errors.New(trf("%s 里已经有别的东西，没有动", dir))
		}
	}
	fail := func(err error) error {
		if made {
			os.Remove(dir)
		}
		return err
	}
	fresh, target := filepath.Join(dir, "cbill.new"), s.target()
	if err := copyExe(s.exe, fresh); err != nil {
		os.Remove(fresh)
		return fail(err)
	}
	old := ""
	if _, err := os.Lstat(target); err == nil {
		old = s.spare()
		if err := os.Rename(target, old); err != nil { // 正在运行也能改名，只是不能删
			os.Remove(fresh)
			return fail(err)
		}
	}
	if err := os.Rename(fresh, target); err != nil {
		if old != "" {
			os.Rename(old, target)
		}
		os.Remove(fresh)
		return fail(err)
	}
	n, _ := s.note()
	n.Version = version
	if err := s.mark(n); err != nil {
		os.Remove(target)
		if old != "" {
			os.Rename(old, target)
		}
		return fail(err)
	}
	if old != "" {
		os.Remove(old) // 旧版还在跑的话删不掉，下次启动时再收拾
	}
	return nil
}

// 给换下来的旧版找个没人用的名字
func (s *winSetup) spare() string {
	for i := 0; ; i++ {
		p := filepath.Join(s.dir(), fmt.Sprintf("cbill.old%d", i))
		if os.Remove(p); i == 20 {
			return p
		} else if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}

// 边抄边算，抄完再从盘上读一遍，两边要一模一样。
// 抄的时候不许别人改这个文件
func copyExe(from, to string) error {
	var h syscall.Handle
	var err error
	for i := 0; i < 10; i++ { // 安全软件可能正在查它，等一等
		if h, err = syscall.CreateFile(u16(from), syscall.GENERIC_READ, 1, nil, syscall.OPEN_EXISTING, 0, 0); err != syscall.Errno(32) {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	in := os.NewFile(uintptr(h), from)
	defer in.Close()
	os.Remove(to)
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	a, b := sha256.New(), sha256.New()
	n, err := io.Copy(io.MultiWriter(out, a), in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	f, err := os.Open(to)
	if err != nil {
		return err
	}
	defer f.Close()
	if m, err := io.Copy(b, f); err != nil || m != n || n < 1<<16 || !bytes.Equal(a.Sum(nil), b.Sum(nil)) {
		return errors.New(tr("写进去的和原来的不一样，可能是磁盘有问题，或者被安全软件拦了"))
	}
	return nil
}

// arrive 启动时先看一眼：电脑上已经装着的话，是换掉它，还是打开它。返回 true 表示交给那一份了，自己可以走了
func (s *winSetup) arrive(args []string) bool {
	st := s.State()
	todo, why := whichToRun(version, st), error(nil)
	if todo == runThis {
		if st.Here {
			s.sweep()
		}
		return false
	}
	if todo == upgradeOne {
		if why = s.place(); why == nil {
			s.links(false)
			s.register()
			args = append(args, "-takeover")
		} else {
			msgBox(trf("新版没有换上去：%v\n\n先打开原来的版本。", why))
		}
	}
	return s.start(s.target(), args...) == nil
}

// 装好的那一份每次启动时：收拾换下来的旧版；版本对不上的话（比如有人直接换了文件）把登记改过来
func (s *winSetup) sweep() {
	l, _ := filepath.Glob(filepath.Join(s.dir(), "cbill.old*"))
	for _, p := range append(l, filepath.Join(s.dir(), "cbill.new")) {
		os.Remove(p)
	}
	if n, ok := s.note(); ok && n.Version != version {
		n.Version = version
		s.mark(n)
		s.register()
	}
}

// ---------- 快捷方式和登记 ----------

func (s *winSetup) links(desktop bool) error {
	n, _ := s.note()
	name := tr("C 盘账本") + ".lnk"
	want := []string{filepath.Join(s.menu, name)}
	for _, p := range n.Links { // 以前放过桌面图标，更新时还留着；你自己删掉了的，不再放回来
		if strings.EqualFold(filepath.Dir(p), s.desk) && s.ours(p) {
			desktop = true
		}
	}
	if desktop && s.desk != "" {
		want = append(want, filepath.Join(s.desk, name))
	}
	for _, p := range n.Links { // 换过语言，名字不一样了
		if keep := strings.EqualFold(p, want[0]) || strings.EqualFold(p, want[len(want)-1]); !keep && s.ours(p) {
			os.Remove(p)
		}
	}
	n.Links = nil
	var bad error
	for i, p := range want {
		if err := s.link(p); err == nil {
			n.Links = append(n.Links, p)
		} else if i == 0 { // 桌面图标没放成不要紧，开始菜单里总要有一个
			bad = err
		}
	}
	return errors.Join(bad, s.mark(n))
}

var (
	clsidLink = guid(0x00021401, 0, 0, 0xC000000000000046)
	iidLink   = guid(0x000214F9, 0, 0, 0xC000000000000046)
	iidFile   = guid(0x0000010b, 0, 0, 0xC000000000000046)
)

// 先在自己的文件夹里做好，再放过去：桌面是谁都能改的地方，不能让人借这一步改到别的文件
func (s *winSetup) link(p string) error {
	if _, err := os.Lstat(p); err == nil {
		if t := linkTarget(p); t != "" && !strings.HasPrefix(strings.ToLower(filepath.Base(t)), "cbill") {
			return errors.New(trf("%s 里已经有别的东西，没有动", p))
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	tmp := filepath.Join(s.dir(), "link.new")
	defer os.Remove(tmp)
	err := errors.New(tr("快捷方式没建成"))
	onSTA(func() {
		var l *com
		if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidLink)), 0, 1, uintptr(unsafe.Pointer(&iidLink)), uintptr(unsafe.Pointer(&l))); bad(r) || l == nil {
			return
		}
		defer l.release()
		l.call(20, uintptr(unsafe.Pointer(u16(s.target()))))
		l.call(9, uintptr(unsafe.Pointer(u16(s.dir()))))
		l.call(7, uintptr(unsafe.Pointer(u16(tr("看看 C 盘空间去哪了")))))
		l.call(17, uintptr(unsafe.Pointer(u16(s.target()))), 0)
		f := l.query(iidFile)
		if f == nil {
			return
		}
		defer f.release()
		if !bad(f.call(6, uintptr(unsafe.Pointer(u16(tmp))), 0)) {
			err = nil
		}
	})
	if err != nil {
		return err
	}
	b, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

func linkTarget(p string) (out string) {
	if !plainFile(p) {
		return ""
	}
	onSTA(func() {
		var l *com
		if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidLink)), 0, 1, uintptr(unsafe.Pointer(&iidLink)), uintptr(unsafe.Pointer(&l))); bad(r) || l == nil {
			return
		}
		defer l.release()
		f := l.query(iidFile)
		if f == nil {
			return
		}
		defer f.release()
		if bad(f.call(5, uintptr(unsafe.Pointer(u16(p))), 0)) {
			return
		}
		var b [1024]uint16
		if !bad(l.call(3, uintptr(unsafe.Pointer(&b[0])), 1024, 0, 4)) { // 只看它写的是什么，不去找
			out = syscall.UTF16ToString(b[:])
		}
	})
	return out
}

func (s *winSetup) ours(link string) bool {
	return strings.EqualFold(filepath.Ext(link), ".lnk") && strings.EqualFold(linkTarget(link), s.target())
}

var (
	pRegCreate = adv.NewProc("RegCreateKeyExW")
	pRegSet    = adv.NewProc("RegSetValueExW")
	pRegDrop   = adv.NewProc("RegDeleteTreeW")
)

// 在系统里登记，Windows 设置的“安装的应用”里就能看到，也能从那里卸载
func (s *winSetup) register() error {
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(s.key), uintptr(unsafe.Pointer(u16(s.at))), 0, 0, 0, syscall.KEY_WRITE|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	var fail error
	set := func(name string, typ uintptr, b []byte) {
		if r, _, _ := pRegSet.Call(uintptr(k), uintptr(unsafe.Pointer(u16(name))), 0, typ, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); r != 0 {
			fail = syscall.Errno(r)
		}
	}
	str := func(name, v string) {
		u, _ := syscall.UTF16FromString(v)
		set(name, 1, unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2))
	}
	num := func(name string, v uint32) { set(name, 4, unsafe.Slice((*byte)(unsafe.Pointer(&v)), 4)) }
	exe := `"` + s.target() + `"`
	str("DisplayName", tr("C 盘账本"))
	str("DisplayVersion", version)
	str("DisplayIcon", s.target()+",0")
	str("Publisher", setupMaker)
	str("URLInfoAbout", setupSite)
	str("InstallLocation", s.dir())
	str("InstallDate", time.Now().Format("20060102"))
	str("UninstallString", exe+" -uninstall")
	str("QuietUninstallString", exe+" -uninstall -quiet -keep") // 没人看着的时候，记录留下，不替你做主
	num("NoModify", 1)
	num("NoRepair", 1)
	if st, err := os.Stat(s.target()); err == nil {
		num("EstimatedSize", uint32(st.Size()>>10))
	}
	return fail
}

func (s *winSetup) unregister() {
	k := regOpen(s.key, s.at, 0x100)
	cmd := k.str("UninstallString")
	k.close()
	if cmd == "" || !strings.HasPrefix(strings.ToLower(cmd), strings.ToLower(`"`+s.target()+`"`)) {
		return
	}
	i := strings.LastIndexByte(s.at, '\\')
	up := regOpen(s.key, s.at[:i], syscall.KEY_WRITE|0x10000|0x100)
	defer up.close()
	if up != 0 {
		pRegDrop.Call(uintptr(up), uintptr(unsafe.Pointer(u16(s.at[i+1:]))))
	}
}

// ---------- 卸载 ----------

// Remove 界面上点的卸载：由装好的那一份来做，它会先请现在这一份存盘退出
func (s *winSetup) Remove(keep bool) error {
	st := s.State()
	if !st.Can || !st.Installed {
		return errors.New(tr("C 盘账本没有装在这台电脑上"))
	}
	args := []string{"-uninstall", "-quiet"}
	if keep {
		args = append(args, "-keep")
	}
	if err := s.start(s.target(), args...); err != nil {
		return errors.New(trf("卸载程序没有启动：%v", err))
	}
	return nil
}

func (s *winSetup) uninstall(quiet, keep, relayed bool) {
	say := func(t string) {
		if !quiet {
			msgBox(t)
		}
	}
	st := s.State()
	if !st.Can || !st.Installed {
		say(tr("C 盘账本没有装在这台电脑上"))
		return
	}
	if !st.Here { // 从别处叫的，让装好的那一份自己来；只转一次手，免得来回转
		args := []string{"-uninstall", "-relayed"}
		if quiet {
			args = append(args, "-quiet")
		}
		if keep {
			args = append(args, "-keep")
		}
		if relayed || s.start(s.target(), args...) != nil {
			say(tr("没能卸载，请重新启动电脑后再试"))
		}
		return
	}
	if !quiet && !keep {
		switch msgAsk(tr("要卸载 C 盘账本。\n\n以前的记录要留着吗？留着的话，以后再装可以接着看。\n\n“是”：卸载，留下记录\n“否”：卸载，记录一起删掉\n“取消”：不卸载了"), 3) {
		case 6:
			keep = true
		case 7:
		default:
			return
		}
	}
	os.Chdir(sysDir()) // 站在自己的文件夹里，就删不掉它
	if !takeSeat() {
		say(tr("C 盘账本一直没有退出，没能卸载。\n\n请右键点右下角的小图标，选“退出，停止记账”，再试一次。"))
		return
	}
	if !keep {
		eraseData()
	}
	mine, err := s.leave()
	if err != nil {
		say(trf("没能卸载：%v", err))
		return
	}
	s.wipe()
	deleteLater(mine)
	if keep {
		say(tr("已经卸载，记录还留着"))
	} else {
		say(tr("已经卸载"))
	}
}

// 正在运行的程序删不掉自己，但是能搬走：搬到系统的临时文件夹，文件夹就空出来了
func (s *winSetup) leave() (string, error) {
	name := fmt.Sprintf("cbill-%08x.tmp", uint32(time.Now().UnixNano()))
	var err error
	for _, d := range []string{filepath.Join(filepath.Dir(sysDir()), "Temp"), s.root} { // 不在同一个盘就搬不过去，那就挪到外面一层
		p := filepath.Join(d, name)
		if err = os.Rename(s.target(), p); err == nil {
			return p, nil
		}
	}
	return "", err
}

// 除了记录，自己建过的东西全部收走。不是自己的一样都不动
func (s *winSetup) wipe() {
	if exe := s.task(); exe != "" && (strings.EqualFold(exe, s.target()) || !plainFile(exe)) {
		s.auto(false, "")
	}
	n, ok := s.noteOnly()
	const zh = "C 盘账本"
	for _, d := range []string{s.menu, s.desk} { // 记号里没写的，按名字也看一眼
		n.Links = append(n.Links, filepath.Join(d, zh+".lnk"), filepath.Join(d, inEnglish[zh]+".lnk"))
	}
	for _, p := range n.Links {
		if s.ours(p) {
			os.Remove(p)
		}
	}
	s.unregister()
	if !ok || !realDir(s.dir()) { // 没有记号，就不是我们建的文件夹
		return
	}
	l, _ := filepath.Glob(filepath.Join(s.dir(), "cbill.old*"))
	for _, p := range append(l, s.target(), filepath.Join(s.dir(), "cbill.new"), filepath.Join(s.dir(), "link.new"), filepath.Join(s.dir(), setupMark)) {
		os.Remove(p)
	}
	for i := 0; i < 10; i++ { // 里面还有别的东西就留着，只删空的
		if err := os.Remove(s.dir()); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// 程序已经搬走以后，记号还在
func (s *winSetup) noteOnly() (n setupNote, ok bool) {
	b, err := os.ReadFile(filepath.Join(s.dir(), setupMark))
	return n, err == nil && json.Unmarshal(b, &n) == nil
}

// 记录：账本、设置、窗口的缓存。只认系统说的那个位置，不跟随链接
func eraseData() {
	p := dataDir()
	if up := knownFolder(guid(0xF1B32785, 0x6FBA, 0x4FCF, 0x9D557B8E7F157091)); up == "" || !strings.EqualFold(p, filepath.Join(up, "CBill")) {
		return
	}
	sh := &winShell{}
	for i := 0; i < 20; i++ { // 窗口用的浏览器部件要过几秒才全退出
		if _, err := os.Lstat(p); err != nil {
			return
		}
		sh.Erase(p)
		time.Sleep(500 * time.Millisecond)
	}
}

var pMoveFile = k32.NewProc("MoveFileExW")

// 自己退出以后把这个文件删掉。先跟系统说好下次重启时删，再请命令行等一会儿删，哪个成了都行
func deleteLater(p string) {
	pMoveFile.Call(uintptr(unsafe.Pointer(u16(p))), 0, 4)
	exe := filepath.Join(sysDir(), "cmd.exe")
	c := exec.Command(exe)
	c.Dir = sysDir()
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000,
		CmdLine: `"` + exe + `" /d /q /c "for /l %i in (1,1,30) do (del /f /q "` + p + `" 2>nul & if not exist "` + p + `" exit) & ping -n 2 127.0.0.1 >nul"`}
	c.Start()
}

// ---------- 小工具 ----------

var (
	pSysDir   = k32.NewProc("GetSystemDirectoryW")
	argTaking = "-takeover"
)

func sysDir() string {
	var b [300]uint16
	pSysDir.Call(uintptr(unsafe.Pointer(&b[0])), 300)
	return syscall.UTF16ToString(b[:])
}

func hasArg(s string) bool {
	for _, a := range os.Args[1:] {
		if a == s {
			return true
		}
	}
	return false
}

// 弹窗问一句。kind：3 是/否/取消，4 是/否。返回 6 是、7 否、2 取消
func msgAsk(text string, kind uintptr) uintptr {
	r, _, _ := pMsgBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(tr("C 盘账本")))), kind|0x20|0x10000)
	return r
}

func startDetached(exe string, args ...string) error {
	c := exec.Command(exe, args...)
	c.Dir = sysDir()
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// 是不是一个实实在在的文件夹：不是链接，也没有被转接到别处
func realDir(p string) bool {
	h, err := syscall.CreateFile(u16(p), accAttrs, 7, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var bi syscall.ByHandleFileInformation
	return syscall.GetFileInformationByHandle(h, &bi) == nil && bi.FileAttributes&attrDir != 0 && bi.FileAttributes&0x400 == 0 && strings.EqualFold(finalPath(h), longName(p))
}

func plainFile(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

func sameFile(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// setupFirst 启动后最先做的事：卸载，或者发现已经装着，交给那一份。返回 true 就该退出了
func setupFirst() bool {
	s := newWinSetup()
	if hasArg("-uninstall") {
		if !isAdmin() {
			msgBox(tr("需要管理员权限，才能卸载"))
			return true
		}
		s.uninstall(hasArg("-quiet"), hasArg("-keep"), hasArg("-relayed"))
		return true
	}
	var args []string
	if hasArg("-background") {
		args = append(args, "-background")
	}
	return s.arrive(args)
}
