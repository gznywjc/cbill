package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 搬到别的盘：Linux 上跟系统打交道的部分

// 权限、归谁、大小写、链接都和系统盘上一样的，才放得下。NTFS、exFAT 存不住权限，搬过去再搬回来就变样了
const homely4 = "ext4 ext3 ext2 xfs btrfs f2fs"

var testDrives []string // 自测：这几处也算数，平时是空的

// 能搬去的硬盘：别的、本机的、能往里写的。
// 同一块盘上的另一个 btrfs 子卷不算（搬了也不腾地方），映像文件挂上来的不算（它自己就在系统盘上），系统要用的分区不算
func extDisks() (out []extDisk) {
	b, _ := os.ReadFile("/proc/self/mountinfo")
	ids := map[string]string{}
	l, _ := os.ReadDir("/dev/disk/by-uuid")
	for _, x := range l {
		if p, err := filepath.EvalSymlinks("/dev/disk/by-uuid/" + x.Name()); err == nil {
			ids[p] = x.Name()
		}
	}
	ourVol.once.Do(diskInit)
	return pickVolumes(string(b), homeDirOnce(), testDrives, func(from string) string {
		if p, err := filepath.EvalSymlinks(from); err == nil {
			from = p
		}
		return ids[from]
	}, func(p string) (uint64, bool) { return devOf(p), syscall.Access(p, 2|1) == nil }, wayIn)
}

func pickVolumes(text, home string, extra []string, uuid func(string) string, at func(string) (uint64, bool), way func(uint64) (slow, out bool)) (out []extDisk) {
	plain := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	mine := map[string]bool{}
	for _, m := range readMounts(text, home) {
		mine[m.from] = true
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		i := 6
		for i < len(f) && f[i] != "-" {
			i++
		}
		if i+2 >= len(f) {
			continue
		}
		p, fs, from := plain.Replace(f[4]), f[i+1], f[i+2]
		opt := "," + f[5] + "," + strings.Join(f[min(i+3, len(f)):], ",") + ","
		mustTry := false
		for _, x := range extra {
			mustTry = mustTry || x == p
		}
		if !has(homely4, fs) || !strings.HasPrefix(from, "/dev/") || mine[from] || seen[from] || strings.Contains(opt, ",ro,") || p == "/" {
			continue
		}
		if !mustTry && (strings.HasPrefix(from, "/dev/loop") || systemPlace(p)) {
			continue
		}
		id := uuid(from)
		dev, ok := at(p)
		if id == "" || !ok || dev == 0 {
			continue
		}
		seen[from] = true
		v := extDisk{ID: id, Label: filepath.Base(p), At: p, Dev: dev, Loose: strings.HasPrefix(p, "/media/") || strings.HasPrefix(p, "/run/media/")}
		if longID.MatchString(v.Label) { // 没起过名字的硬盘，挂载的地方就是一串编号
			v.Label = tr("没有名字的硬盘")
		}
		v.Slow, v.Out = way(dev)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	return
}

func systemPlace(p string) bool {
	for _, x := range strings.Fields("/boot /efi /usr /var /etc /opt /snap /nix /ostree /sysroot /proc /sys /dev /tmp /root /lib /bin /sbin /recovery") {
		if inDir(p, x) {
			return true
		}
	}
	return inDir(p, "/run") && !strings.HasPrefix(p, "/run/media/")
}

// 是不是机械硬盘、是不是插在外面的
func wayIn(dev uint64) (slow, out bool) {
	major, minor := dev>>8&0xfff|dev>>32&^0xfff, dev&0xff|dev>>12&^0xff
	p, err := filepath.EvalSymlinks("/sys/dev/block/" + strconv.FormatUint(major, 10) + ":" + strconv.FormatUint(minor, 10))
	if err != nil { // btrfs 的编号对不上设备，问不出来就算了
		return
	}
	for q := p; len(q) > len("/sys/"); q = filepath.Dir(q) {
		if b, err := os.ReadFile(q + "/queue/rotational"); err == nil {
			slow = strings.TrimSpace(string(b)) == "1"
			break
		}
	}
	return slow, strings.Contains(p, "/usb")
}

// 打开一个文件夹，而且确认它真的就在这里，一路上没有经过链接
func hold(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		if fi, e := os.Lstat(p); e == nil && fi.Mode()&os.ModeSymlink != 0 {
			err = syscall.ELOOP
		}
		return nil, err
	}
	if at, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd()))); err != nil || at != p {
		f.Close()
		return nil, syscall.ELOOP
	}
	return f, nil
}

func openPlain(p string, flag int) (*os.File, error) {
	return os.OpenFile(p, flag|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
}

const atHere = -100 // AT_FDCWD

// 改名，有同名的就报错，绝不盖掉
func renameNew(from, to string) error {
	a, err := syscall.BytePtrFromString(from)
	if err != nil {
		return err
	}
	b, err := syscall.BytePtrFromString(to)
	if err != nil {
		return err
	}
	here := atHere
	switch _, _, e := syscall.Syscall6(sysRenameat2, uintptr(here), uintptr(unsafe.Pointer(a)), uintptr(here), uintptr(unsafe.Pointer(b)), 1, 0); e {
	case 0:
		return nil
	case syscall.ENOSYS, syscall.EINVAL: // 老内核、老文件系统没有这个本事：先看一眼再改
		if _, err := os.Lstat(to); err == nil {
			return syscall.EEXIST
		}
		return os.Rename(from, to)
	default:
		return e
	}
}

func syncDisk(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, _, e := syscall.Syscall(sysSyncfs, f.Fd(), 0, 0); e != 0 {
		return e
	}
	return nil
}

func statTimes(st *syscall.Stat_t) (made, mod, chg int64) { // 有的文件系统只记到秒，比的时候都按秒算
	return 0, int64(st.Mtim.Sec), st.Ctim.Nano()
}
func statFlags(*syscall.Stat_t) uint32 { return 0 }
func refuseFlags(uint32, string) error { return nil }
func shrunk(uint32) bool               { return false }
func synced(string) bool               { return false }
func litter(string) bool               { return false }
func sameForm(s string) string         { return s }
func fdPath(f *os.File) string         { return "/proc/self/fd/" + strconv.Itoa(int(f.Fd())) }

// 有谁正往里写：请内核给一个“没人写才给”的凭证，不给就是有人在写。马上还回去，不耽误别人
func beingWritten(f *os.File) bool {
	_, _, e := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), 1024, syscall.F_RDLCK) // F_SETLEASE
	if e == 0 {
		syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), 1024, syscall.F_UNLCK)
	}
	return e == syscall.EAGAIN
}

// 刚写过的还留在内存里，核对时读到的就不是盘上的：先让系统丢掉
func uncached(f *os.File) {
	syscall.Syscall6(sysFadvise, f.Fd(), 0, 0, 4, 0, 0) // POSIX_FADV_DONTNEED
}

// 附加信息：你自己和软件写的（user.*）、共享权限（ACL）。别的系统自己会配上
func extraNames(p string) ([]string, error) {
	b := make([]byte, 64<<10)
	n, err := syscall.Listxattr(p, b)
	if err == syscall.ENOTSUP {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var out []string
	for _, x := range strings.Split(string(b[:n]), "\x00") {
		if strings.HasPrefix(x, "user.") || strings.HasPrefix(x, "system.posix_acl_") {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out, nil
}

func extraOf(p, name string) ([]byte, error) {
	b := make([]byte, 64<<10)
	n, err := syscall.Getxattr(p, name, b)
	if err != nil {
		return nil, err
	}
	return b[:n], nil
}

func extras(f *os.File) ([]byte, error) {
	var w bytes.Buffer
	names, err := extraNames(fdPath(f))
	for _, n := range names {
		b, e := extraOf(fdPath(f), n)
		err = errors.Join(err, e)
		w.WriteString(n + "\x00")
		binary.Write(&w, binary.LittleEndian, uint32(len(b)))
		w.Write(b)
	}
	return w.Bytes(), err
}

// 权限、归哪个组、附加信息、时间，照着 a 给 b 配上。时间最后配，前面几样会动它
func sameStuff(a, b *os.File) error {
	var st syscall.Stat_t
	if err := syscall.Fstat(int(a.Fd()), &st); err != nil {
		return err
	}
	syscall.Fchown(int(b.Fd()), -1, int(st.Gid)) // 你不在那个组里就配不上，不要紧
	if err := syscall.Fchmod(int(b.Fd()), st.Mode&0o7777); err != nil {
		return err
	}
	names, err := extraNames(fdPath(a))
	if err != nil {
		return err
	}
	for _, n := range names {
		v, err := extraOf(fdPath(a), n)
		if err == nil {
			err = syscall.Setxattr(fdPath(b), n, v, 0)
		}
		if err == syscall.ENOTSUP {
			return errors.New(tr("那个盘存不下文件的附加信息，没有动"))
		} else if err != nil {
			return err
		}
	}
	return syscall.UtimesNano(fdPath(b), []syscall.Timespec{st.Atim, st.Mtim})
}

// 哪些程序正用着 dir 里的东西：开着文件、把里面当成当前位置、正在运行里面的程序
func insiders(dir string, limit time.Duration, stop func() bool) (pids []int) {
	t0 := time.Now()
	l, _ := os.ReadDir("/proc")
	in := func(p string) bool { return beneath(strings.TrimSuffix(p, " (deleted)"), dir) }
	for _, x := range l {
		pid, err := strconv.Atoi(x.Name())
		if err != nil {
			continue
		}
		if stop() || limit > 0 && time.Since(t0) > limit {
			break
		}
		at, hit := "/proc/"+x.Name(), false
		for _, n := range []string{"/cwd", "/exe", "/root"} {
			if p, err := os.Readlink(at + n); err == nil && in(p) {
				hit = true
			}
		}
		fds, _ := os.ReadDir(at + "/fd")
		for _, f := range fds {
			if hit {
				break
			}
			if p, err := os.Readlink(at + "/fd/" + f.Name()); err == nil && in(p) {
				hit = true
			}
		}
		if !hit {
			b, _ := os.ReadFile(at + "/maps")
			for from := 0; !hit; { // 每行最后是文件的位置
				i := bytes.Index(b[from:], []byte(" "+dir))
				if i < 0 {
					break
				}
				from += i + 1
				line, _, _ := bytes.Cut(b[from:], []byte("\n"))
				hit = in(string(line))
			}
		}
		if hit && !has("baloo_file tracker-miner-fs-3 localsearch-3 deepin-anything-server", procName(pid)) { // 做索引的，看一眼就走
			pids = append(pids, pid)
		}
	}
	return
}

func procName(pid int) string { p, _ := procOf(pid); return p.exe }

func pidName(pid int) string { return whoIs(pid, procOf) }

// 干活的这个线程让别的程序先用硬盘
func calmDown(on bool) {
	v := uintptr(0) // 照平时的来
	if on {
		v = 2<<13 | 7
	}
	syscall.Syscall(syscall.SYS_IOPRIO_SET, 1, 0, v)
}

func stayAwake() func() {
	c := exec.Command("systemd-inhibit", "--what=idle:sleep", "--who="+tr("C 盘账本"), "--why="+tr("搬到别的盘"), "sleep", "86400")
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if c.Start() != nil {
		return func() {}
	}
	return func() { c.Process.Kill(); c.Wait() }
}
