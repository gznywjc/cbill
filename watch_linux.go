package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// 听系统说哪个文件夹有变化。
//
// 要看全整块硬盘、还要知道是哪个程序写的，得用 fanotify，它只对管理员开放。
// 所以单独分出一个小帮手（cbill -watch），只有它是管理员：它听、它说“哪个文件夹、哪个程序”，别的什么都不做；
// 你自己本来看不到的文件夹（比如 Docker 的），只说它一共多大，不说里面有什么。主程序始终是普通权限。
// 没拿到权限时退一步用 inotify：看得到你自己文件夹里的变化，说不出是谁写的。

const (
	helperPath  = "/usr/local/lib/cbill/cbill" // 自己安装时放在这里，归管理员所有，普通程序改不了
	helperDeb   = "/usr/lib/cbill/cbill"       // .deb 装的
	helperHello = "cbill-watch 1"
	policyPath  = "/usr/share/polkit-1/actions/io.github.gznywjc.cbill.policy"
)

const (
	fanClassNotif, fanCloexec, fanDirFid, fanName, fanUnlimQ = 0, 1, 0x400, 0x800, 0x10
	fanAdd, fanFilesystem                                    = 1, 0x100
	fanModify, fanCloseWrite, fanFrom, fanTo, fanCreate      = 0x2, 0x8, 0x40, 0x80, 0x100
	fanDelete, fanOverflow, fanOnDir                         = 0x200, 0x4000, 0x40000000
	atFdcwd                                                  = -100
)

// 标准库里没写这个编号：amd64 是 304，arm64 是 265
var openByHandle = map[string]uintptr{"amd64": 304, "arm64": 265}[runtime.GOARCH]

// ---------- 帮手：以管理员身份运行 ----------

type eyes struct {
	fan    int
	mounts map[uint64]int // 哪个分区 → 打开着的一个文件夹
	uid    int
	gids   []uint32
	seen   map[string]view // 刚看过的文件夹：你看不看得到
	who    map[int32]named
	mu     sync.Mutex
	out    *bufio.Writer
	last   map[string]said
}

type view struct {
	ok bool
	at time.Time
}

type named struct {
	name string
	at   time.Time
}

type said struct {
	who string
	at  time.Time
}

func watchHelper() {
	e := &eyes{mounts: map[uint64]int{}, seen: map[string]view{}, who: map[int32]named{}, last: map[string]said{}, out: bufio.NewWriter(os.Stdout)}
	for _, k := range []string{"PKEXEC_UID", "SUDO_UID"} {
		if n, err := strconv.Atoi(os.Getenv(k)); err == nil && n > 0 {
			e.uid = n
			break
		}
	}
	if e.uid == 0 {
		e.uid = os.Getuid()
	}
	if err := e.start(); err != nil {
		io.WriteString(os.Stdout, "sorry "+err.Error()+"\n")
		os.Exit(1)
	}
	go func() { // 主程序问的只有一件事：这个打不开的文件夹一共多大。它走了，跟着走
		r := bufio.NewReader(os.Stdin)
		for {
			p, err := r.ReadString(0)
			if err != nil {
				os.Exit(0)
			}
			p = strings.TrimSuffix(p, "\x00")
			n := e.weigh(p)
			e.mu.Lock()
			e.out.WriteString("=" + strconv.FormatInt(n, 10) + "\x00" + p + "\x00")
			e.out.Flush()
			e.mu.Unlock()
		}
	}()
	e.out.WriteString(helperHello + "\n")
	e.out.Flush()
	e.listen()
}

func (e *eyes) start() error {
	fd, _, no := syscall.Syscall(syscall.SYS_FANOTIFY_INIT, fanClassNotif|fanCloexec|fanDirFid|fanName|fanUnlimQ, syscall.O_RDONLY|syscall.O_LARGEFILE|syscall.O_CLOEXEC, 0)
	if no != 0 {
		return errors.New("fanotify: " + no.Error())
	}
	e.fan = int(fd)
	e.gids = groupsOf(e.uid)
	home := homeOf(e.uid)
	b, _ := os.ReadFile("/proc/self/mountinfo")
	n := 0
	var last error
	for _, m := range readMounts(string(b), home) {
		if m.bind {
			continue
		}
		p, _ := syscall.BytePtrFromString(m.at)
		if no := markFS(e.fan, fanModify|fanCloseWrite|fanFrom|fanTo|fanCreate|fanDelete|fanOnDir, p); no != 0 {
			last = no
			continue
		}
		n++
		if d, err := syscall.Open(m.at, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0); err == nil {
			var s syscall.Statfs_t
			if syscall.Fstatfs(d, &s) == nil {
				e.mounts[*(*uint64)(unsafe.Pointer(&s.Fsid))] = d
			}
		}
	}
	if n == 0 {
		return errors.New("fanotify_mark: " + last.Error())
	}
	return nil
}

func markFS(fan int, mask uint64, p *byte) syscall.Errno {
	at := atFdcwd
	if unsafe.Sizeof(uintptr(0)) == 8 {
		_, _, no := syscall.Syscall6(syscall.SYS_FANOTIFY_MARK, uintptr(fan), fanAdd|fanFilesystem, uintptr(mask), uintptr(at), uintptr(unsafe.Pointer(p)), 0)
		return no
	}
	return syscall.ENOSYS
}

func (e *eyes) listen() {
	b := make([]byte, 64<<10)
	for {
		n, err := syscall.Read(e.fan, b)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			os.Exit(1)
		}
		now := time.Now()
		for p := b[:n]; len(p) >= 24; {
			size := int(binary.NativeEndian.Uint32(p))
			if size < 24 || size > len(p) {
				break
			}
			mask, pid := binary.NativeEndian.Uint64(p[8:]), int32(binary.NativeEndian.Uint32(p[20:]))
			if mask&fanOverflow != 0 {
				e.say("", "/", true)
			} else if dir := e.dirOf(p[24:size]); dir != "" {
				e.tell(dir, pid, now)
			}
			p = p[size:]
		}
		e.mu.Lock()
		err = e.out.Flush()
		e.mu.Unlock()
		if err != nil {
			os.Exit(0)
		}
		if len(e.seen) > 4096 {
			clear(e.seen)
		}
		if len(e.last) > 4096 {
			clear(e.last)
		}
		if len(e.who) > 1024 {
			clear(e.who)
		}
	}
}

// 记录里写的是文件夹的编号，换成它现在的位置
func (e *eyes) dirOf(info []byte) string {
	for len(info) >= 20 {
		kind, size := info[0], int(binary.NativeEndian.Uint16(info[2:]))
		if size < 20 || size > len(info) {
			return ""
		}
		if kind == 2 || kind == 3 { // DFID_NAME DFID
			mfd, ok := e.mounts[binary.NativeEndian.Uint64(info[4:])]
			if !ok {
				return ""
			}
			n := int(binary.NativeEndian.Uint32(info[12:]))
			if n < 0 || 20+n > size {
				return ""
			}
			h := make([]byte, 8+n)
			copy(h, info[12:20+n])
			fd, _, no := syscall.Syscall(openByHandle, uintptr(mfd), uintptr(unsafe.Pointer(&h[0])), 0x200000|syscall.O_CLOEXEC) // O_PATH
			if no != 0 {
				return "" // 文件夹自己也没了，它的上级会另外报一条
			}
			p, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(fd)))
			syscall.Close(int(fd))
			if err != nil || !strings.HasPrefix(p, "/") || strings.HasSuffix(p, " (deleted)") {
				return ""
			}
			return p
		}
		info = info[size:]
	}
	return ""
}

func (e *eyes) tell(dir string, pid int32, now time.Time) {
	w, ok := e.who[pid]
	if !ok || now.Sub(w.at) > 20*time.Second {
		w = named{whoIs(int(pid), procOf), now}
		if w.name == "" && ok {
			w.name = e.who[pid].name // 已经退出了，刚才还认得
		}
		e.who[pid] = w
	}
	if l := e.last[dir]; l.who == w.name && now.Sub(l.at) < time.Second { // 刚说过
		return
	}
	e.last[dir] = said{w.name, now}
	for dir != "/" && !e.sees(dir, now) { // 你看不到的，只说最外面那一层
		up := filepath.Dir(dir)
		if e.sees(up, now) {
			break
		}
		dir = up
	}
	e.say(w.name, dir, false)
}

func (e *eyes) sees(dir string, now time.Time) bool {
	v, ok := e.seen[dir]
	if !ok || now.Sub(v.at) > time.Minute {
		v = view{e.canSee(dir), now}
		e.seen[dir] = v
	}
	return v.ok
}

// 整个文件夹占多大。不出这个分区，也不跟着链接走
func (e *eyes) weigh(dir string) (n int64) {
	if !strings.HasPrefix(dir, "/") {
		return 0
	}
	for line := []string{dir}; len(line) > 0; {
		d := line[len(line)-1]
		line = line[:len(line)-1]
		l, err := readDir(d)
		if err != nil {
			continue
		}
		n += l.Size
		for _, s := range l.Dirs {
			line = append(line, under(d, s.Name))
		}
	}
	return
}

func (e *eyes) say(who, dir string, deep bool) {
	k := byte('.')
	if deep {
		k = '*'
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.out.WriteByte(k)
	e.out.WriteString(who)
	e.out.WriteByte(0)
	e.out.WriteString(dir)
	e.out.WriteByte(0)
}

// 换成你的身份打开一次试试。打不开的，说明你本来就看不到，不说
func (e *eyes) canSee(dir string) bool {
	if e.uid == 0 {
		return true
	}
	done := make(chan bool)
	go func() {
		runtime.LockOSThread() // 不解锁：这个线程换过身份，用完就扔
		gid := uint32(e.uid)
		if len(e.gids) > 0 {
			gid = e.gids[0]
			syscall.RawSyscall(syscall.SYS_SETGROUPS, uintptr(len(e.gids)), uintptr(unsafe.Pointer(&e.gids[0])), 0)
		} else {
			syscall.RawSyscall(syscall.SYS_SETGROUPS, 0, 0, 0)
		}
		syscall.RawSyscall(syscall.SYS_SETRESGID, uintptr(gid), uintptr(gid), uintptr(gid))
		if _, _, no := syscall.RawSyscall(syscall.SYS_SETRESUID, uintptr(e.uid), uintptr(e.uid), uintptr(e.uid)); no != 0 {
			done <- false
			return
		}
		fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
		if err == nil {
			syscall.Close(fd)
		}
		done <- err == nil
	}()
	return <-done
}

func passwd(uid int) (name, home string, gid int) {
	b, _ := os.ReadFile("/etc/passwd")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, ":"); len(f) >= 6 && f[2] == strconv.Itoa(uid) {
			gid, _ = strconv.Atoi(f[3])
			return f[0], f[5], gid
		}
	}
	return "", "", uid
}

func homeOf(uid int) string {
	_, h, _ := passwd(uid)
	if h == "" {
		return homeDir()
	}
	if p, err := filepath.EvalSymlinks(h); err == nil {
		return p
	}
	return h
}

func groupsOf(uid int) []uint32 {
	name, _, gid := passwd(uid)
	out := []uint32{uint32(gid)}
	b, _ := os.ReadFile("/etc/group")
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) < 4 || name == "" {
			continue
		}
		for _, m := range strings.Split(f[3], ",") {
			if n, err := strconv.Atoi(f[2]); err == nil && m == name && n != gid {
				out = append(out, uint32(n))
			}
		}
	}
	return out
}

// ---------- 主程序这边 ----------

var ears struct {
	mu   sync.Mutex
	stop func()
	ask  io.Writer
	ino  *inot
	out  chan<- change
}

const partWhy = "现在只看得到你自己文件夹里的变化，也说不出是哪个程序写的。允许一次，就能看全。"

func helperExe() string {
	for _, p := range []string{helperPath, helperDeb} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Sys().(*syscall.Stat_t).Uid == 0 && fi.Mode().Perm()&0o022 == 0 {
			return p
		}
	}
	return ""
}

func startWatch(out chan<- change) string {
	ears.mu.Lock()
	defer ears.mu.Unlock()
	ears.out = out
	if ears.stop != nil {
		ears.stop()
		ears.stop = nil
	}
	var c *exec.Cmd
	switch {
	case os.Getuid() == 0:
		me, _ := os.Executable()
		c = exec.Command(me, "-watch")
	case helperExe() != "":
		if _, err := os.Stat(policyPath); err == nil { // 没有登记过的话，pkexec 每次都要问密码，不在这里弹
			c = exec.Command("pkexec", helperExe(), "-watch")
		}
	}
	if c != nil && listenTo(c, out) {
		ears.ino = nil
		return ""
	}
	ears.ino = newInot(out)
	return partWhy
}

func listenTo(c *exec.Cmd, out chan<- change) bool {
	c.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=C.UTF-8"}
	in, e1 := c.StdinPipe()
	rd, e2 := c.StdoutPipe()
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if e1 != nil || e2 != nil || c.Start() != nil {
		return false
	}
	r := bufio.NewReaderSize(rd, 64<<10)
	hello := make(chan bool, 1)
	go func() {
		l, err := r.ReadString('\n')
		hello <- err == nil && strings.TrimSpace(l) == helperHello
	}()
	ok := false
	select {
	case ok = <-hello:
	case <-time.After(20 * time.Second):
	}
	if !ok {
		in.Close()
		go func() { time.Sleep(time.Second); c.Process.Kill(); c.Wait() }()
		return false
	}
	var mine atomic.Bool
	ears.stop = func() { mine.Store(true); in.Close() }
	ears.ask = in
	go func() {
		for {
			who, err := r.ReadString(0)
			if err != nil {
				break
			}
			dir, err := r.ReadString(0)
			if err != nil {
				break
			}
			c := change{dir: strings.TrimSuffix(dir, "\x00"), who: strings.TrimSuffix(who[1:], "\x00"), deep: who[0] == '*'}
			if who[0] == '=' {
				c.size, _ = strconv.ParseInt(c.who, 10, 64)
				c.who, c.sized = "", true
			}
			out <- c
		}
		c.Wait()
		if !mine.Load() { // 帮手自己没了：退一步，并把漏掉的补上
			ears.mu.Lock()
			ears.ino, ears.ask = newInot(out), nil
			ears.mu.Unlock()
			out <- change{dir: "/", deep: true}
		}
	}()
	return true
}

// 打不开的文件夹，请帮手量一下一共多大。量好了从 changes 里回来
func askSize(dir string) bool {
	ears.mu.Lock()
	defer ears.mu.Unlock()
	if ears.ask == nil || strings.ContainsRune(dir, 0) {
		return false
	}
	_, err := io.WriteString(ears.ask, dir+"\x00")
	return err == nil
}

// ---------- 退路：inotify ----------

type inot struct {
	mu  sync.Mutex
	fd  int
	dir map[int32]string
	has map[string]bool
	max int
	out chan<- change
}

const inotMask = 0x2 | 0x8 | 0x40 | 0x80 | 0x100 | 0x200 | 0x400 | 0x800 | 0x01000000 | 0x02000000

func newInot(out chan<- change) *inot {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	if err != nil {
		return nil
	}
	w := &inot{fd: fd, dir: map[int32]string{}, has: map[string]bool{}, max: 8000, out: out}
	if b, err := os.ReadFile("/proc/sys/fs/inotify/max_user_watches"); err == nil {
		if n, _ := strconv.Atoi(strings.TrimSpace(string(b))); n > 0 {
			w.max = min(n/2, 30000) // 每个要占内核 1 KB 左右，而且别的软件也要用
		}
	}
	go w.listen()
	return w
}

func (w *inot) listen() {
	b := make([]byte, 64<<10)
	for {
		n, err := syscall.Read(w.fd, b)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n <= 0 {
			return
		}
		for p := b[:n]; len(p) >= 16; {
			wd, mask, l := int32(binary.NativeEndian.Uint32(p)), binary.NativeEndian.Uint32(p[4:]), int(binary.NativeEndian.Uint32(p[12:]))
			w.mu.Lock()
			d := w.dir[wd]
			if mask&0x8000 != 0 { // 不看了，或者文件夹没了
				delete(w.dir, wd)
				delete(w.has, d)
			}
			w.mu.Unlock()
			switch {
			case mask&0x4000 != 0:
				w.out <- change{dir: "/", deep: true}
			case d != "":
				if mask&0x40000100 == 0x40000100 && l > 0 { // 新文件夹，跟着看
					name := string(p[16 : 16+l])
					w.watch(under(d, name[:max(0, strings.IndexByte(name+"\x00", 0))]))
				}
				w.out <- change{dir: d}
			}
			p = p[min(len(p), 16+l):]
		}
	}
}

func (w *inot) watch(dir string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.has[dir] || len(w.has) >= w.max {
		return len(w.has) < w.max
	}
	wd, err := syscall.InotifyAddWatch(w.fd, dir, inotMask)
	if err != nil {
		return err != syscall.ENOSPC
	}
	w.dir[int32(wd)], w.has[dir] = dir, true
	return true
}

// 数完以后，从你自己的文件夹开始一层一层看过去，外面的先看
func watchMore(t *Tree) {
	ears.mu.Lock()
	w := ears.ino
	ears.mu.Unlock()
	if w == nil {
		return
	}
	for _, from := range []string{homeDir(), "/opt", "/var/log", "/var/cache", "/usr"} {
		if !w.below(t, from, false) {
			return
		}
	}
}

func (w *inot) below(t *Tree, from string, again bool) bool {
	at, _ := t.find(from)
	if at < 0 {
		return true
	}
	type one struct {
		at  int32
		dir string
	}
	for line := []one{{at, from}}; len(line) > 0; line = line[1:] {
		x := line[0]
		if !w.watch(x.dir) {
			return false
		}
		if again { // 开始看之前的那一瞬间可能又写了点什么
			go func() { w.out <- change{dir: x.dir} }()
		}
		for k := t.n[x.at].kid; k >= 0; k = t.n[k].next {
			if n := t.name(k); n != "node_modules" && n != ".git" {
				line = append(line, one{k, under(x.dir, n)})
			}
		}
	}
	return true
}

// 刚冒出来的文件夹
func watchNew(t *Tree, dir string) {
	ears.mu.Lock()
	w := ears.ino
	ears.mu.Unlock()
	if w != nil && (strings.HasPrefix(dir, homeDir()+"/") || strings.HasPrefix(dir, "/opt/") || strings.HasPrefix(dir, "/usr/")) {
		w.below(t, dir, true)
	}
}

// 没有帮手的时候，看不到的地方靠“剩下的空间对不上”来发现，见 main_unix.go
func watchPartly() bool { ears.mu.Lock(); defer ears.mu.Unlock(); return ears.ino != nil }

// ---------- 请管理员放一份帮手 ----------

func askAccess() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	out, err := exec.Command("pkexec", me, "-allow").CombinedOutput()
	if err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) && (x.ExitCode() == 126 || x.ExitCode() == 127) {
			return errors.New(tr("没有允许，还是只看一部分"))
		}
		return errors.New(tr("没弄成：") + lastLine(string(out)+err.Error()))
	}
	ears.mu.Lock()
	ch := ears.out
	ears.mu.Unlock()
	if ch == nil {
		return nil
	}
	if startWatch(ch) != "" {
		return errors.New(tr("这个 Linux 版本太旧，只能看一部分"))
	}
	ch <- change{dir: "/", deep: true}
	return nil
}

// 以管理员身份运行一次：把自己放到只有管理员能改的地方，并登记“这个用户坐在电脑前时可以直接启动它”
func allowHelper() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(me)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(helperPath), 0o755); err != nil {
		return err
	}
	if err := putFile(helperPath, b, 0o755); err != nil {
		return err
	}
	return putFile(policyPath, []byte(policyText(helperPath)), 0o644)
}

func putFile(p string, b []byte, mode os.FileMode) error {
	if err := os.WriteFile(p+".new", b, mode); err != nil {
		return err
	}
	os.Chmod(p+".new", mode)
	return os.Rename(p+".new", p)
}

func policyText(exe string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC "-//freedesktop//DTD PolicyKit Policy Configuration 1.0//EN" "http://www.freedesktop.org/standards/PolicyKit/1/policyconfig.dtd">
<policyconfig>
  <vendor>gznywjc</vendor>
  <vendor_url>https://github.com/gznywjc/cbill</vendor_url>
  <action id="io.github.gznywjc.cbill.watch">
    <description>Watch which folders change</description>
    <description xml:lang="zh_CN">看哪些文件夹有变化</description>
    <message>Disk Ledger wants to see which folders change and which program changed them</message>
    <message xml:lang="zh_CN">硬盘账本想知道哪些文件夹有变化、是哪个程序写的</message>
    <icon_name>cbill</icon_name>
    <defaults>
      <allow_any>auth_admin</allow_any>
      <allow_inactive>auth_admin</allow_inactive>
      <allow_active>yes</allow_active>
    </defaults>
    <annotate key="org.freedesktop.policykit.exec.path">` + exe + `</annotate>
    <annotate key="org.freedesktop.policykit.exec.argv1">-watch</annotate>
  </action>
</policyconfig>
`
}
