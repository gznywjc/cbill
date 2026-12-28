package main

/*
#cgo CFLAGS: -fobjc-arc -mmacosx-version-min=12.0 -Wno-deprecated-declarations
#cgo LDFLAGS: -mmacosx-version-min=12.0 -framework Cocoa -framework WebKit -framework CoreServices -framework SystemConfiguration -framework UniformTypeIdentifiers -framework UserNotifications
#include "mac_darwin.h"
*/
import "C"

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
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

// Mac 上和系统打交道的零碎事。真正调用系统的在 mac_darwin.m

const thisSystem = onMac

func take(p *C.char) string {
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func give(s string) (*C.char, func()) {
	p := C.CString(s)
	return p, func() { C.free(unsafe.Pointer(p)) }
}

func systemChinese() bool { return strings.HasPrefix(take(C.mac_lang()), "zh") }

func systemDark() bool { return C.mac_dark() != 0 }

func homeDir() string {
	h, _ := os.UserHomeDir()
	if p, err := filepath.EvalSymlinks(h); err == nil {
		return p
	}
	return h
}

var dataAt string // 自测时换到别处，不碰真的账本

func dataDir() string {
	if dataAt != "" {
		return dataAt
	}
	return filepath.Join(homeDir(), "Library/Application Support/CBill")
}

// ---------- 哪些算“这块硬盘” ----------

var ourVol struct {
	once sync.Once
	dev  [2]uint64
}

// 系统和你的文件在同一块硬盘的两个分卷里，合起来就是访达里看到的那一个
func ourDisk(dev uint64) bool {
	ourVol.once.Do(func() {
		C.mac_quiet(0)
		for i, p := range []string{"/", "/System/Volumes/Data"} {
			var st syscall.Stat_t
			if syscall.Stat(p, &st) == nil {
				ourVol.dev[i] = uint64(st.Dev)
			}
		}
	})
	return dev == ourVol.dev[0] || dev == ourVol.dev[1]
}

// 现在接着的所有磁盘和网盘，各在哪。随时会变，每次都重新看
var mountPoints = func() (out []string) {
	n, err := syscall.Getfsstat(nil, 2) // MNT_NOWAIT：不去等没反应的网盘
	if err != nil {
		return
	}
	l := make([]syscall.Statfs_t, n+8)
	if n, err = syscall.Getfsstat(l, 2); err != nil {
		return
	}
	for i := range l[:min(n, len(l))] {
		var b []byte
		for _, c := range l[i].Mntonname {
			if c == 0 {
				break
			}
			b = append(b, byte(c))
		}
		if p := strings.TrimPrefix(string(b), "/System/Volumes/Data"); strings.HasPrefix(p, "/") {
			out = append(out, p)
		}
	}
	return
}

func skipDir(p string) bool {
	switch p {
	case "/System/Volumes", "/Volumes", "/dev", "/net", "/home", "/.vol", "/.Trashes", "/.Spotlight-V100", "/.fseventsd":
		return true
	}
	return hidden(p)
}

// 只看名字、大小，不打开文件
func readDir(dir string) (l Look, err error) {
	if skipDir(dir) {
		return
	}
	ourDisk(0)
	devs := [2]C.int{C.int(ourVol.dev[0]), C.int(ourVol.dev[1])}
	p, free := give(dir)
	defer free()
	var size C.longlong
	var files, n C.int
	var dirs *C.char
	switch e := C.mac_look(p, &devs[0], &size, &files, &dirs, &n); syscall.Errno(e) {
	case 0:
	case syscall.ENOENT, syscall.ENOTDIR, syscall.ELOOP:
		return l, errGone
	default:
		if e < 0 { // 接在这里的是别的盘
			return
		}
		return l, syscall.Errno(e)
	}
	l.Size, l.Files = int64(size), int(files)
	if dirs != nil {
		b := C.GoBytes(unsafe.Pointer(dirs), n)
		C.free(unsafe.Pointer(dirs))
		for len(b) >= 6 {
			k := 6 + int(binary.LittleEndian.Uint16(b[4:]))
			l.Dirs = append(l.Dirs, Sub{string(b[6:k]), binary.LittleEndian.Uint32(b)})
			b = b[k:]
		}
	}
	return
}

// 在后台慢慢补数的时候，让别的程序先用硬盘。只管叫它的这个线程，你点开的页面不受影响
func calm() {
	runtime.LockOSThread() // 不解锁，用完这个线程就扔了
	C.mac_quiet(1)
}

func diskSpace() (free, total int64, err error) {
	var s syscall.Statfs_t
	if err = syscall.Statfs("/System/Volumes/Data", &s); err != nil {
		if err = syscall.Statfs("/", &s); err != nil {
			return
		}
	}
	return int64(s.Bavail) * int64(s.Bsize), int64(s.Blocks) * int64(s.Bsize), nil
}

func memUse() int64 { return int64(C.mac_footprint()) }

// ---------- 能不能看整个硬盘 ----------

var full struct {
	ok atomic.Bool
	at atomic.Int64
}

// macOS 要你亲手在系统设置里允许“完全磁盘访问权限”。这个文件只有允许了才打得开，拿它来试
func allowed() bool {
	if full.ok.Load() {
		return true
	}
	if testShut {
		return false
	}
	if now := time.Now().Unix(); now-full.at.Load() >= 3 {
		full.at.Store(now)
		if f, err := os.Open("/Library/Application Support/com.apple.TCC/TCC.db"); err == nil {
			f.Close()
			full.ok.Store(true)
		}
	}
	return full.ok.Load()
}

var testShut bool // 自测：装作没有允许

var guarded = []string{"/Desktop", "/Documents", "/Downloads", "/.Trash", "/Library/Mobile Documents", "/Library/CloudStorage", "/Library/Containers", "/Library/Group Containers", "/Library/Mail", "/Library/Messages", "/Library/Safari", "/Library/Calendars", "/Library/Reminders", "/Library/Accounts",
	"/Library/Application Support/AddressBook", "/Library/Application Support/CallHistoryDB", "/Library/Application Support/com.apple.TCC", "/Library/Application Support/MobileSync", "/Library/Application Support/Knowledge", "/Library/Metadata/CoreSpotlight", "/Library/Suggestions", "/Library/IdentityServices", "/Library/HomeKit", "/Library/Biome",
	"/Pictures/Photos Library.photoslibrary", "/Library/Photos", "/Music/Music", "/Movies/TV"}

// 没允许之前，一碰这些地方 macOS 就会一个接一个地弹窗来问。先绕开，在界面上说清楚
func hidden(p string) bool {
	h := homeDirOnce()
	in, mine := strings.CutPrefix(p, h+"/")
	if !mine || full.ok.Load() {
		return false
	}
	in = "/" + in
	for _, g := range guarded {
		if in == g || strings.HasPrefix(in, g+"/") {
			return !allowed()
		}
	}
	return false
}

func askAccess() error {
	exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles").Run()
	return errors.New(tr("在打开的那一页里，把“硬盘账本”打开。macOS 可能会说要重新打开它，照做就行"))
}

func watchPartly() bool { return false }

func askSize(string) bool { return false }

// ---------- AI 密钥和代理 ----------

// 用一把随机的钥匙加密，钥匙放在 macOS 的钥匙串里
var keychain struct {
	mu  sync.Mutex
	key []byte
}

const keyName = "io.github.gznywjc.cbill"

func boxKey(make bool) (cipher.AEAD, error) {
	keychain.mu.Lock()
	defer keychain.mu.Unlock()
	if keychain.key == nil {
		o, err := ask(10*time.Second, "/usr/bin/security", "find-generic-password", "-a", "cbill", "-s", keyName, "-w")
		k, _ := hex.DecodeString(strings.TrimSpace(o))
		if err != nil || len(k) != 32 {
			if !make {
				return nil, errors.New(tr("钥匙串里没有找到钥匙，请重新填一次密钥"))
			}
			k = append([]byte(nil), bytes.Repeat([]byte{0}, 32)...)
			rand.Read(k)
			c := exec.Command("/usr/bin/security", "-i") // 从标准输入说，不在命令行里露出来
			c.Stdin = strings.NewReader("add-generic-password -U -a cbill -s " + keyName + " -l \"Disk Ledger\" -w " + hex.EncodeToString(k) + "\n")
			c.Run() // 它里面那句没成，这里也可能报成功，所以再读一遍，读出来一样才算存住了
			if o, _ := ask(10*time.Second, "/usr/bin/security", "find-generic-password", "-a", "cbill", "-s", keyName, "-w"); strings.TrimSpace(o) != hex.EncodeToString(k) {
				return nil, errors.New(tr("钥匙串打不开，密钥没有存"))
			}
		}
		keychain.key = k
	}
	b, err := aes.NewCipher(keychain.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func seal(b []byte) ([]byte, error) {
	g, err := boxKey(true)
	if err != nil {
		return nil, err
	}
	n := make([]byte, g.NonceSize())
	rand.Read(n)
	return g.Seal(n, n, b, nil), nil
}

func unseal(b []byte) ([]byte, error) {
	g, err := boxKey(false)
	if err != nil {
		return nil, err
	}
	if len(b) < g.NonceSize() {
		return nil, errors.New("broken")
	}
	return g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], nil)
}

func forgetKey() {
	ask(5*time.Second, "/usr/bin/security", "delete-generic-password", "-a", "cbill", "-s", keyName)
}

// 跟随系统设置里的代理；本机和局域网地址不走代理
func systemProxy(r *http.Request) (*url.URL, error) {
	h := r.URL.Hostname()
	if ip := net.ParseIP(h); h == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil, nil
	}
	var p struct {
		HTTPSEnable, HTTPSPort, SOCKSEnable, SOCKSPort int
		HTTPSProxy, SOCKSProxy                         string
		ExceptionsList                                 []string
	}
	json.Unmarshal([]byte(take(C.mac_proxy())), &p)
	for _, x := range p.ExceptionsList {
		if x = strings.ToLower(x); x == strings.ToLower(h) || strings.HasPrefix(x, "*") && strings.HasSuffix(strings.ToLower(h), x[1:]) {
			return nil, nil
		}
	}
	switch {
	case p.HTTPSEnable == 1 && p.HTTPSProxy != "":
		return &url.URL{Scheme: "http", Host: net.JoinHostPort(p.HTTPSProxy, strconv.Itoa(p.HTTPSPort))}, nil
	case p.SOCKSEnable == 1 && p.SOCKSProxy != "":
		return &url.URL{Scheme: "socks5", Host: net.JoinHostPort(p.SOCKSProxy, strconv.Itoa(p.SOCKSPort))}, nil
	}
	return http.ProxyFromEnvironment(r)
}

// ---------- 开机自动开始记 ----------

func autoFile() string {
	return filepath.Join(homeDir(), "Library/LaunchAgents", keyName+".plist")
}

func autoOn() bool { _, err := os.Stat(autoFile()); return err == nil }

func setAuto(on bool, app string) error {
	if !on {
		if err := os.Remove(autoFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New(tr("关不掉开机启动"))
		}
		return nil
	}
	var exe bytes.Buffer
	for _, r := range exeIn(app) {
		switch r {
		case '&':
			exe.WriteString("&amp;")
		case '<':
			exe.WriteString("&lt;")
		default:
			exe.WriteRune(r)
		}
	}
	os.MkdirAll(filepath.Dir(autoFile()), 0o755)
	if os.WriteFile(autoFile(), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
	<key>Label</key><string>`+keyName+`</string>
	<key>ProgramArguments</key><array><string>`+exe.String()+`</string><string>-background</string></array>
	<key>RunAtLoad</key><true/>
	<key>LimitLoadToSessionType</key><string>Aqua</string>
	<key>ProcessType</key><string>Interactive</string>
	<key>AssociatedBundleIdentifiers</key><string>`+keyName+`</string>
</dict></plist>
`), 0o644) != nil {
		return errors.New(tr("没能打开开机启动"))
	}
	return nil
}

// ---------- 进程 ----------

type openApp struct{ ID, Name, Exe string }

func openList() (l []openApp) {
	json.Unmarshal([]byte(take(C.mac_running())), &l)
	return
}

func openApps() map[string]bool {
	out := map[string]bool{}
	for _, a := range openList() {
		for _, k := range []string{a.ID, a.Name, a.Exe} {
			if k != "" {
				out[strings.ToLower(k)] = true
			}
		}
	}
	return out
}

func running(names []string) string {
	open := openApps()
	for _, n := range names {
		if open[n] {
			return n
		}
	}
	return ""
}

func pidPath(pid int) string { return take(C.mac_pidpath(C.int(pid))) }

func procOf(pid int) (p unixProc, ok bool) {
	x := pidPath(pid)
	if x == "" {
		return
	}
	var up C.int
	args := take(C.mac_args(C.int(pid), &up))
	p.exe, p.up = appOf(x), int(up)
	if shellName(p.exe) != "" {
		p.args = strings.Split(strings.TrimRight(args, "\n"), "\n")
	}
	return p, true
}

// 一个进程，写成账本里的样子
func pidName(pid int) string {
	x := pidPath(pid)
	if !strings.Contains(x, ".app/") && strings.HasPrefix(x, "/System/") { // 系统部件，比如替软件上网的那个：算到用它的软件头上
		if b := int(C.mac_behind(C.int(pid))); b > 1 && b != pid {
			if y := pidPath(b); strings.Contains(y, ".app/") {
				return cutName(appOf(y))
			}
		}
	}
	return whoIs(pid, procOf)
}

func (g *Glance) on() {
	raw := make([]C.struct_mac_io, 4096)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.read = func(l []tally) []tally {
		n := int(C.mac_tally(&raw[0], C.int(len(raw))))
		for _, x := range raw[:n] {
			if int(x.pid) != os.Getpid() {
				l = append(l, tally{int(x.pid), uint64(x.born), uint64(x.wrote)})
			}
		}
		return l
	}
	g.name = pidName
	g.open = func(pid int) (l []string) {
		for _, p := range strings.Split(take(C.mac_writing(C.int(pid))), "\n") {
			if p = strings.TrimPrefix(p, "/System/Volumes/Data"); len(p) > 1 {
				l = append(l, filepath.Dir(p))
			}
		}
		return
	}
}

// 0083;65a1b2c3;Google Chrome;一串编号
func downloader(path string) (string, time.Time) {
	p, free := give(path)
	defer free()
	f := strings.Split(take(C.mac_tag(p)), ";")
	if len(f) < 3 {
		return "", time.Time{}
	}
	at, _ := strconv.ParseInt(f[1], 16, 64)
	return cutName(f[2]), time.Unix(at, 0)
}

func watchMore(*Tree)        {}
func watchNew(*Tree, string) {}
func watchHelper()           {}
func allowHelper() error     { return nil }
