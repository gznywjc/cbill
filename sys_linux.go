package main

import (
	"bufio"
	"cmp"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Linux 上和系统打交道的零碎事

const thisSystem = onLinux

func systemChinese() bool {
	for _, k := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "C.UTF-8" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return false
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	if p, err := filepath.EvalSymlinks(h); err == nil {
		return p
	}
	return h
}

func xdg(env, def string) string {
	if v := os.Getenv(env); strings.HasPrefix(v, "/") {
		return v
	}
	return filepath.Join(homeDir(), def)
}

var dataAt string // 自测时换到别处，不碰真的账本

func dataDir() string {
	if dataAt != "" {
		return dataAt
	}
	return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "cbill")
}

// ---------- 哪些算“这块硬盘” ----------

type mount struct {
	dev          uint64
	at, fs, from string
	root         string   // 挂上来的是那个分区里的哪个文件夹。多半是“/”，btrfs 上是子卷
	bind         bool     // 同一处地方又挂了一次，数过了就不再数
	hide         []string // 这里面的这几处，在别的位置已经数过了
}

func devNo(s string) uint64 {
	a, b, _ := strings.Cut(s, ":")
	x, _ := strconv.ParseUint(a, 10, 32)
	y, _ := strconv.ParseUint(b, 10, 32)
	return x&0xfff<<8 | x&^0xfff<<32 | y&0xff | y&^0xff<<12
}

func inDir(p, dir string) bool { return p == dir || dir == "/" || strings.HasPrefix(p, dir+"/") }

// p 是 from 里的，换成在 to 里的位置
func moveTo(p, from, to string) string {
	if from != "/" {
		p = strings.TrimPrefix(p, from)
	}
	if p = strings.TrimPrefix(p, "/"); p == "" {
		return to
	}
	return under(to, p)
}

// 挂载表里属于“这块硬盘”的：系统所在的分区，和你的文件所在的分区。
// 一个分区常常挂好几处：btrfs 把 / 和 /home 做成两个子卷；Deepin、统信把 /home 指到 /data/home。
// 同一处只数一遍，先认你平时看到的位置
func readMounts(text, home string) (ours []mount) {
	var all []mount
	plain := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		i := 6
		for i < len(f) && f[i] != "-" {
			i++
		}
		if i+2 >= len(f) {
			continue
		}
		at := plain.Replace(f[4])
		all = slices.DeleteFunc(all, func(x mount) bool { return x.at == at }) // 后挂上去的盖住先挂的
		all = append(all, mount{dev: devNo(f[2]), root: plain.Replace(f[3]), at: at, fs: f[i+1], from: f[i+2]})
	}
	root, mine := mountOf(all, "/"), mountOf(all, home)
	rank := func(m mount) int {
		switch m.at {
		case mine.at:
			return 0
		case root.at:
			return 1
		}
		return 1 + len(m.at)
	}
	sort.SliceStable(all, func(i, j int) bool { return rank(all[i]) < rank(all[j]) })
	seen := map[uint64][]string{}
	for _, x := range all {
		if x.dev != root.dev && x.dev != mine.dev && (x.from != root.from || !strings.HasPrefix(x.from, "/")) && (x.from != mine.from || !strings.HasPrefix(x.from, "/")) {
			continue
		}
		for _, r := range seen[x.dev] {
			if inDir(x.root, r) {
				x.bind = true
			} else if inDir(r, x.root) {
				x.hide = append(x.hide, moveTo(r, x.root, x.at))
			}
		}
		if !x.bind {
			seen[x.dev] = append(seen[x.dev], x.root)
		}
		ours = append(ours, x)
	}
	return
}

func mountOf(l []mount, p string) (m mount) {
	for _, x := range l {
		if inDir(p, x.at) && len(x.at) >= len(m.at) {
			m = x
		}
	}
	return
}

var ourVol struct {
	once sync.Once
	dev  map[uint64]bool
	skip map[string]bool
	at   []string // 每个分区看一处就够了
}

var homeAt string // 帮手才用：替谁看的，他的用户文件夹在哪

func diskInit() {
	b, _ := os.ReadFile("/proc/self/mountinfo")
	ourVol.dev, ourVol.skip = map[uint64]bool{}, map[string]bool{"/proc": true, "/sys": true, "/dev": true, "/run": true}
	src := map[string]bool{}
	for _, m := range readMounts(string(b), cmp.Or(homeAt, homeDir())) {
		if m.bind {
			ourVol.skip[m.at] = true
			continue
		}
		for _, p := range m.hide {
			ourVol.skip[p] = true
		}
		var st syscall.Stat_t
		if syscall.Stat(m.at, &st) == nil { // 问文件夹自己：btrfs 的每个子卷各有各的编号，和挂载表里写的不一样
			ourVol.dev[uint64(st.Dev)] = true
		} else {
			ourVol.dev[m.dev] = true
		}
		if !src[m.from] {
			src[m.from] = true
			ourVol.at = append(ourVol.at, m.at)
		}
	}
	if len(ourVol.at) == 0 {
		var st syscall.Stat_t
		syscall.Stat("/", &st)
		ourVol.dev[uint64(st.Dev)], ourVol.at = true, []string{"/"}
	}
}

// 现在接着的所有磁盘和网盘，各在哪。随时会变，每次都重新看
var mountPoints = func() (out []string) {
	b, _ := os.ReadFile("/proc/self/mountinfo")
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 4 {
			out = append(out, r.Replace(f[4]))
		}
	}
	return
}

func ourDisk(dev uint64) bool { ourVol.once.Do(diskInit); return ourVol.dev[dev] }

func skipDir(p string) bool { ourVol.once.Do(diskInit); return ourVol.skip[p] }

func diskSpace() (free, total int64, err error) {
	ourVol.once.Do(diskInit)
	for _, p := range ourVol.at {
		var s syscall.Statfs_t
		if e := syscall.Statfs(p, &s); e != nil {
			err = e
			continue
		}
		free += int64(s.Bavail) * s.Bsize
		total += int64(s.Blocks-s.Bfree+s.Bavail) * s.Bsize // 系统留给管理员的那几个百分点谁也用不上，不算在里面
	}
	if total > 0 {
		err = nil
	}
	return
}

func memUse() int64 {
	b, _ := os.ReadFile("/proc/self/statm")
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0
	}
	rss, _ := strconv.ParseInt(f[1], 10, 64)
	shared, _ := strconv.ParseInt(f[2], 10, 64)
	return (rss - shared) * int64(os.Getpagesize())
}

// ---------- 看一个文件夹 ----------

// 只看名字、大小，不打开文件
func readDir(dir string) (Look, error) {
	if skipDir(dir) {
		return Look{}, nil
	}
	f, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) // 刚被换成链接或管道的不跟过去，也不等
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return Look{}, errGone
		}
		return Look{}, err
	}
	defer f.Close()
	var st syscall.Stat_t
	if syscall.Fstat(int(f.Fd()), &st) != nil || !ourDisk(uint64(st.Dev)) { // 接在这里的是别的盘
		return Look{}, nil
	}
	var l Look
	for {
		names, err := f.ReadDir(1024)
		for _, e := range names {
			if e.IsDir() {
				s := Sub{Name: e.Name()}
				if fi, err := e.Info(); err == nil {
					if st, ok := fi.Sys().(*syscall.Stat_t); ok {
						s.ID = uint32(st.Ino) ^ uint32(st.Ino>>32)
					}
				}
				l.Dirs = append(l.Dirs, s)
				continue
			}
			l.Files++
			if e.Type()&(os.ModeSymlink|os.ModeDevice|os.ModeSocket|os.ModeNamedPipe) != 0 {
				continue
			}
			if fi, err := e.Info(); err == nil {
				l.Size += sizeOnDisk(fi)
			}
		}
		if err == io.EOF {
			return l, nil
		}
		if err != nil {
			return Look{}, err
		}
	}
}

// 能看的地方都看得到，没有要用户单独允许的
func allowed() bool { return true }

func hidden(string) bool { return false }

// ---------- AI 密钥和代理 ----------

// 存在只有你自己能读的文件里（ai.json 的权限是 0600）。Linux 各家的密钥环不统一，照实说明，不假装加密
func seal(b []byte) ([]byte, error)   { return b, nil }
func unseal(b []byte) ([]byte, error) { return b, nil }

func systemProxy(r *http.Request) (*url.URL, error) { return http.ProxyFromEnvironment(r) }

// ---------- 开机自动开始记 ----------

func autoFile() string {
	return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "autostart", "cbill.desktop")
}

func autoOn() bool { _, err := os.Stat(autoFile()); return err == nil }

func setAuto(on bool, exe string) error {
	if !on {
		if err := os.Remove(autoFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New(tr("关不掉开机启动"))
		}
		return nil
	}
	os.MkdirAll(filepath.Dir(autoFile()), 0o755)
	if os.WriteFile(autoFile(), []byte(desktopEntry(exe, true)), 0o644) != nil {
		return errors.New(tr("没能打开开机启动"))
	}
	return nil
}

func desktopEntry(exe string, auto bool) string {
	q := `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(exe) + `"`
	s := "[Desktop Entry]\nType=Application\nName=Disk Ledger\nName[zh_CN]=硬盘账本\nComment=See what is filling your disk\nComment[zh_CN]=看清硬盘被谁占了\nIcon=cbill\nTerminal=false\nCategories=Utility;System;\nStartupWMClass=cbill\n"
	if auto {
		return s + "Exec=" + q + " -background\nX-GNOME-Autostart-enabled=true\n"
	}
	return s + "Exec=" + q + "\n"
}

// ---------- 进程 ----------

func procOf(pid int) (p unixProc, ok bool) {
	d := "/proc/" + strconv.Itoa(pid)
	st, err := os.ReadFile(d + "/stat")
	if err != nil {
		return
	}
	s := string(st)
	i, j := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if i < 0 || j < i {
		return
	}
	p.exe = s[i+1 : j]
	if f := strings.Fields(s[j+1:]); len(f) > 1 {
		p.up, _ = strconv.Atoi(f[1])
	}
	if x, err := os.Readlink(d + "/exe"); err == nil {
		p.exe = filepath.Base(strings.TrimSuffix(x, " (deleted)"))
	}
	if shellName(p.exe) != "" {
		b, _ := os.ReadFile(d + "/cmdline")
		p.args = strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	}
	return p, true
}

// 没有帮手的时候，看自己名下的每个程序一共写了多少
func (g *Glance) on() {
	g.mu.Lock()
	defer g.mu.Unlock()
	me, self := os.Getuid(), os.Getpid()
	num := func(b []byte, key string) uint64 {
		_, s, _ := strings.Cut(string(b), key)
		s, _, _ = strings.Cut(s, "\n")
		n, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
		return n
	}
	g.read = func(l []tally) []tally {
		d, err := os.Open("/proc")
		if err != nil {
			return l
		}
		defer d.Close()
		names, _ := d.Readdirnames(-1)
		for _, n := range names {
			pid, err := strconv.Atoi(n)
			var st syscall.Stat_t
			if err != nil || pid == self || syscall.Stat("/proc/"+n, &st) != nil || int(st.Uid) != me {
				continue
			}
			b, err := os.ReadFile("/proc/" + n + "/io")
			if err != nil {
				continue
			}
			w := num(b, "\nwrite_bytes:")
			w -= min(w, num(b, "cancelled_write_bytes:"))
			l = append(l, tally{pid, uint64(st.Ctim.Nano()), w})
		}
		return l
	}
	g.name = func(pid int) string { return whoIs(pid, procOf) }
	g.open = func(pid int) (l []string) {
		at := "/proc/" + strconv.Itoa(pid)
		fds, _ := os.ReadDir(at + "/fd")
		for _, f := range fds {
			p, err := os.Readlink(at + "/fd/" + f.Name())
			if err != nil || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "/dev/") {
				continue
			}
			b, _ := os.ReadFile(at + "/fdinfo/" + f.Name())
			if n := num(b, "flags:"); n%10 != 0 { // 写的是八进制，最后一位是 0 就只是读
				l = append(l, filepath.Dir(strings.TrimSuffix(p, " (deleted)")))
			}
		}
		return
	}
}

func downloader(string) (string, time.Time) { return "", time.Time{} }

func running(names []string) string {
	ds, _ := os.ReadDir("/proc")
	me := os.Getuid()
	for _, d := range ds {
		if d.Name()[0] < '0' || d.Name()[0] > '9' {
			continue
		}
		fi, err := d.Info()
		if err != nil || int(fi.Sys().(*syscall.Stat_t).Uid) != me {
			continue
		}
		x, err := os.Readlink("/proc/" + d.Name() + "/exe")
		if err != nil {
			continue
		}
		x = strings.ToLower(filepath.Base(strings.TrimSuffix(x, " (deleted)"))) // 软件刚更新过、还没重开的，后面带着这个
		for _, n := range names {
			if x == n {
				return n
			}
		}
	}
	return ""
}

// ---------- 提醒 ----------

func uiTip(string) {}

func notify(title, text string, click func()) {
	args := []string{"--app-name=" + tr("C 盘账本"), "--icon=cbill", title, text}
	c := exec.Command("notify-send", append([]string{"--action=default=" + tr("打开")}, args...)...) // 0.8 以后才能点
	out, err := c.StdoutPipe()
	if err == nil && c.Start() == nil {
		t := time.AfterFunc(time.Hour, func() { c.Process.Kill() })
		l, _ := bufio.NewReader(out).ReadString('\n')
		err = c.Wait()
		t.Stop()
		if strings.TrimSpace(l) == "default" && click != nil {
			click()
			return
		}
	}
	if err != nil && exec.Command("notify-send", args...).Run() != nil { // 没装 notify-send 的，直接跟桌面说
		ask(5*time.Second, "gdbus", "call", "--session", "--dest", "org.freedesktop.Notifications", "--object-path", "/org/freedesktop/Notifications",
			"--method", "org.freedesktop.Notifications.Notify", tr("C 盘账本"), "0", "cbill", title, text, "[]", "{}", "8000")
	}
}

func calm() {} // 用的是普通优先级，平时一天也看不了多少
