package main

/*
#include "mac_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 搬到别的盘：Mac 上跟系统打交道的部分

var testDrives []string // 自测：这几处的映像文件也算数，平时是空的

// 能搬去的硬盘。Mac 上几乎都是外接的。exFAT、NTFS 存不下权限和标签，不算；
// 和系统在同一块里的另一个宗卷不算（搬了也不腾地方）；时间机器的盘不算；映像文件不算（它自己就在系统盘上）
func extDisks() (out []extDisk) {
	n, err := syscall.Getfsstat(nil, 2)
	if err != nil {
		return
	}
	l := make([]syscall.Statfs_t, n+8)
	if n, err = syscall.Getfsstat(l, 2); err != nil {
		return
	}
	str := func(b []int8) string {
		var s []byte
		for _, c := range b {
			if c == 0 {
				break
			}
			s = append(s, byte(c))
		}
		return string(s)
	}
	ourDisk(0)
	own := map[string]bool{}
	for i := range l[:min(n, len(l))] {
		if at := str(l[i].Mntonname[:]); at == "/" || at == "/System/Volumes/Data" {
			own[wholeDisk(str(l[i].Mntfromname[:]))] = true
		}
	}
	for i := range l[:min(n, len(l))] {
		s := &l[i]
		at, fs, from := str(s.Mntonname[:]), str(s.Fstypename[:]), str(s.Mntfromname[:])
		const readOnly, local, hidden = 1, 0x1000, 0x100000
		if !has("apfs hfs", fs) || s.Flags&readOnly != 0 || s.Flags&local == 0 || s.Flags&hidden != 0 || !strings.HasPrefix(at, "/Volumes/") || own[wholeDisk(from)] || syscall.Access(at, 2|1) != nil {
			continue
		}
		p, free := give(at)
		id, label, ok := strings.Cut(take(C.mac_volume(p)), "\n")
		free()
		if !ok || id == "" {
			continue
		}
		v := extDisk{ID: id, Label: label, At: at, Dev: devOf(at)}
		testImage := slices.Contains(testDrives, at)
		k := diskFacts(id, at, testImage)
		image := k.bus == "Disk Image" && !testImage
		if k.bus == "" || image || k.backup || v.Dev == 0 {
			continue
		}
		v.Out, v.Slow = !k.inside, k.slow
		out = append(out, v)
	}
	return
}

// /dev/disk3s5s1 → disk3
func wholeDisk(from string) string { return diskNo.FindString(from) }

var diskNo = regexp.MustCompile(`disk\d+`)

type diskFact struct {
	bus                  string
	inside, slow, backup bool
}

var facts sync.Map // 问一次要一两百毫秒，同一块盘只问一次

func diskFacts(id, at string, testImage bool) (f diskFact) {
	if x, ok := facts.Load(id + at); ok {
		return x.(diskFact)
	}
	wait := 10 * time.Second
	if testImage {
		// Intel 测试机首次查询 HFS+ 映像可能超过十秒。普通硬盘仍按原来的时限返回。
		wait = 90 * time.Second
	}
	start := time.Now()
	o, err := ask(wait, "/usr/sbin/diskutil", "info", "-plist", at)
	if testImage {
		fmt.Printf("    diskutil info %s %.1fs %v\n", at, time.Since(start).Seconds(), err)
	}
	if err != nil {
		return
	}
	f = readFacts(o)
	if f.bus == "" {
		return f // 刚挂载时资料可能还不全，下一次刷新再问
	}
	for _, n := range []string{"Backups.backupdb", ".com.apple.timemachine.supported"} { // 老式的时间机器
		f.backup = f.backup || there(at+"/"+n)
	}
	if l, _ := filepath.Glob(at + "/*.backupbundle"); len(l) > 0 {
		f.backup = true
	}
	facts.Store(id+at, f)
	return
}

func readFacts(plist string) (f diskFact) {
	key := func(k string) string {
		_, s, _ := strings.Cut(plist, "<key>"+k+"</key>")
		s = strings.TrimSpace(s)
		s, _, _ = strings.Cut(s, "\n")
		return s
	}
	f.bus = strings.TrimSuffix(strings.TrimPrefix(key("BusProtocol"), "<string>"), "</string>")
	f.inside = key("Internal") == "<true/>" && key("RemovableMediaOrExternalDevice") != "<true/>"
	f.slow = key("SolidState") == "<false/>"
	_, roles, _ := strings.Cut(plist, "<key>APFSVolumeRole")
	roles, _, _ = strings.Cut(roles, "</array>")
	f.backup = strings.Contains(roles, "<string>Backup</string>")
	return
}

const noLinks = 0x20000000 // O_NOFOLLOW_ANY：路上有一层是链接就不打开

func hold(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|syscall.O_DIRECTORY|noLinks|syscall.O_CLOEXEC, 0)
}

func openPlain(p string, flag int) (*os.File, error) {
	if flag&syscall.O_DIRECTORY == 0 {
		flag |= syscall.O_NOFOLLOW
	}
	return os.OpenFile(p, flag|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
}

func number(e C.int) error {
	if e == 0 {
		return nil
	}
	return syscall.Errno(e)
}

func renameNew(from, to string) error {
	a, fa := give(from)
	b, fb := give(to)
	defer fa()
	defer fb()
	return number(C.mac_rename(a, b))
}

func syncDisk(p string) error {
	a, free := give(p)
	defer free()
	return number(C.mac_flush(a))
}

func statTimes(st *syscall.Stat_t) (made, mod, chg int64) { // “Mac OS 扩展”只记到秒，比的时候都按秒算
	return st.Birthtimespec.Nano(), st.Mtimespec.Sec, st.Ctimespec.Nano()
}

func statFlags(st *syscall.Stat_t) uint32 { return st.Flags }

func refuseFlags(f uint32, name string) error {
	switch {
	case f&0x40000000 != 0: // 内容还在网上，一读就要下载
		return errors.New(trf("“%s”和云端同步，内容不全在这台电脑上，没有动", name))
	case f&(0x2|0x4) != 0:
		return errors.New(trf("“%s”被锁定了，没有动", name))
	case f&(0x80|0x20000|0x40000|0x80000|0x100000|0x800000) != 0: // 系统锁着、保护着的
		return errors.New(trf("“%s”归系统管，没有动", name))
	}
	return nil
}

func shrunk(f uint32) bool { return f&0x20 != 0 }

func litter(n string) bool { return n == ".DS_Store" }

func init() { sameName = sameForm }

func sameForm(s string) string {
	for i := range len(s) {
		if s[i] >= 0x80 {
			p, free := give(s)
			defer free()
			return take(C.mac_same(p))
		}
	}
	return s
}

func synced(p string) bool {
	a, free := give(p)
	defer free()
	return C.mac_synced(a) != 0
}

func beingWritten(*os.File) bool { return false } // Mac 上问不出来，靠搬之前、换之前各看一遍谁开着

func uncached(f *os.File) { C.mac_uncached(C.int(f.Fd())) }

func extras(f *os.File) ([]byte, error) {
	var n, e C.int
	p := C.mac_extras(C.int(f.Fd()), &n, &e)
	if p == nil {
		return nil, number(e)
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoBytes(unsafe.Pointer(p), n), number(e)
}

func sameStuff(a, b *os.File) error { return number(C.mac_dress(C.int(a.Fd()), C.int(b.Fd()))) }

func insiders(dir string, limit time.Duration, stop func() bool) (out []int) {
	p, free := give(dir)
	defer free()
	var pids [64]C.int
	n := int(C.mac_inside(p, &pids[0], 64, C.double(limit.Seconds())))
	for _, x := range pids[:n] {
		if !has("mds mds_stores mdworker_shared mdworker fseventsd QuickLookUIService quicklookd com.apple.quicklook.ThumbnailsAgent Spotlight", appOf(pidPath(int(x)))) { // 来看一眼、做索引的，不碍事
			out = append(out, int(x))
		}
	}
	return
}

func calmDown(on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	C.mac_calm(v)
}

func stayAwake() func() {
	c := exec.Command("/usr/bin/caffeinate", "-i", "-m", "-w", strconv.Itoa(os.Getpid()))
	if c.Start() != nil {
		return func() {}
	}
	return func() { c.Process.Kill(); c.Wait() }
}
