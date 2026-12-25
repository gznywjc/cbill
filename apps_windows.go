package main

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 装了哪些软件、上次什么时候打开过、怎么卸载。名单和卸载命令都来自系统自己的登记。

const uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

type hive struct {
	id   string
	root syscall.Handle
	flag uint32
}

var hives = []hive{{"m64", syscall.HKEY_LOCAL_MACHINE, 0x100}, {"m32", syscall.HKEY_LOCAL_MACHINE, 0x200}, {"u", syscall.HKEY_CURRENT_USER, 0}}

var msiCode = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\}$`)

func (s *winShell) Apps() []Soft {
	if r, ok := s.far.call(farAsk{Do: "apps"}); ok && r.Err == "" {
		out := make([]Soft, len(r.Softs))
		for i, x := range r.Softs {
			out[i] = x.open()
		}
		return out
	}
	used, ran := lastUsed(), prefetch()
	out := append(softsHere(), storeApps()...)
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.soft)
	for i := range out {
		x := &out[i]
		x.Icon = "a:" + x.ID
		if x.icon == "" {
			x.Icon = "a:"
		}
		x.Used = max(used(x.Dir, x.Name), ran(*x))
		s.soft[x.ID] = *x
	}
	return out
}

// 登记在册的，不含应用商店的。只读注册表，很快
func softsHere() (out []Soft) {
	seen := map[string]bool{}
	for _, h := range hives {
		top := regOpen(h.root, uninstallKey, h.flag)
		for _, name := range top.keys() {
			k := regOpen(h.root, uninstallKey+`\`+name, h.flag)
			x, ok := readSoft(k, name)
			k.close()
			if !ok {
				continue
			}
			x.ID, x.user = h.id+":"+name, h.id == "u"
			dup := strings.ToLower(x.Name + "|" + x.Version + "|" + x.Dir)
			if seen[dup] {
				continue
			}
			seen[dup] = true
			out = append(out, x)
		}
		top.close()
	}
	return out
}

func readSoft(k regKey, name string) (x Soft, ok bool) {
	x.Name = k.str("DisplayName")
	if n, _ := k.num("SystemComponent"); x.Name == "" || n == 1 || k.str("ParentKeyName") != "" || strings.Contains(k.str("ReleaseType"), "Update") || strings.Contains(k.str("ReleaseType"), "Hotfix") {
		return x, false
	}
	x.key, x.Maker, x.Version = name, k.str("Publisher"), k.str("DisplayVersion")
	if n, _ := k.num("EstimatedSize"); n > 0 {
		x.guess = int64(n) << 10
	}
	if t, err := time.ParseInLocation("20060102", k.str("InstallDate"), time.Local); err == nil && t.Year() > 2000 && t.Before(time.Now()) {
		x.Installed = t.Unix()
	}
	x.icon = k.str("DisplayIcon")
	msi, _ := k.num("WindowsInstaller")
	plain, quiet := k.str("UninstallString"), k.str("QuietUninstallString")
	switch {
	case msiCode.MatchString(name) && (msi == 1 || strings.Contains(strings.ToLower(plain), "msiexec")):
		x.cmd, x.Quiet = `"`+filepath.Join(os.Getenv("SystemRoot"), `System32\msiexec.exe`)+`" /x `+name+` /qb /norestart`, true
	case quiet != "":
		x.cmd, x.Quiet = resolveCmd(quiet), true
	}
	if x.cmd == "" {
		x.cmd, x.Quiet = resolveCmd(plain), false
	}
	if plain == "" && quiet == "" && msi != 1 {
		return x, false
	}
	if x.Dir = pythonDir(x.Name); x.Dir == "" && !strings.Contains(plain, "app-id") { // 带 app-id 的是浏览器装的网页应用，没有自己的文件夹
		if strings.Contains(plain, "://") { // Steam 这类平台装的游戏，卸载命令指向的是平台自己，不能拿来推断位置
			x.Dir = softDir(k.str("InstallLocation"), "", "")
		} else {
			x.Dir = softDir(k.str("InstallLocation"), x.icon, plain)
		}
	}
	if n, _ := k.num("NoRemove"); n == 1 {
		x.Fixed = "它的开发者不允许卸载"
	} else if x.cmd == "" {
		x.Broken, x.Fixed = true, "它自带的卸载程序已经不见了，多半早就删掉了，只剩一条登记"
		if x.Dir != "" {
			x.Fixed = "它自带的卸载程序已经不见了，可以直接删掉它的文件夹"
		}
	}
	return x, true
}

// 登记的命令常常不带引号，这里找出真正要运行的程序，核对它还在，再把引号补上
func resolveCmd(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	exists := func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
	if s[0] == '"' {
		i := strings.IndexByte(s[1:], '"')
		if i < 0 {
			return ""
		}
		exe, args := s[1:1+i], s[2+i:]
		if !filepath.IsAbs(exe) {
			return resolveCmd(exe + args)
		}
		if !exists(exe) {
			return ""
		}
		return `"` + exe + `"` + args
	}
	l := strings.ToLower(s)
	for i := 0; ; {
		j := strings.Index(l[i:], ".exe")
		if j < 0 {
			break
		}
		i += j + 4
		if exe := s[:i]; filepath.IsAbs(exe) && exists(exe) && (i == len(s) || s[i] == ' ' || s[i] == '\t') {
			return `"` + exe + `"` + s[i:]
		}
	}
	exe, args, _ := strings.Cut(s, " ")
	if !strings.ContainsAny(exe, `\/:`) { // MsiExec.exe、rundll32.exe 这类系统程序
		if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
			exe += ".exe"
		}
		if p := filepath.Join(os.Getenv("SystemRoot"), "System32", exe); exists(p) {
			return `"` + p + `" ` + args
		}
	}
	return ""
}

var userDirs = map[string]bool{"appdata": true, "desktop": true, "documents": true, "downloads": true, "pictures": true, "videos": true, "music": true, "onedrive": true}

// 装在哪个文件夹。登记里没写的，从图标或卸载程序的位置推出来；太靠外、几家共用的不算
func softDir(loc, icon, cmd string) string {
	ok := func(p string) string {
		p = strings.TrimRight(strings.Trim(strings.TrimSpace(strings.ReplaceAll(p, "/", `\`)), `"`), `\`)
		if len(p) < 4 || p[1] != ':' || p[2] != '\\' {
			return ""
		}
		p = longName(filepath.Clean(p))
		if l := strings.ToLower(p); strings.Contains(l, `\package cache`) || strings.Contains(l, `\installshield installation information`) || strings.Contains(l, `\installer2`) { // 只是放安装包的地方
			return ""
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return ""
		}
		r := strings.Split(strings.ToLower(p), `\`)[1:]
		switch {
		case r[0] == "windows" || r[0] == "users" && (len(r) < 3 || len(r) == 3 && userDirs[r[2]] || r[2] == "appdata" && len(r) < 5) || r[0] == "programdata" && (len(r) < 3 && r[len(r)-1] == "package cache" || len(r) > 1 && r[1] == "package cache" || len(r) < 2):
			return ""
		case strings.HasPrefix(r[0], "program files") && (len(r) < 2 || r[1] == "common files" || len(r) == 2 && shared[plainName(r[1])]):
			return ""
		case r[0] == "users" && r[2] == "appdata" && (len(r) == 5 && shared[plainName(r[4])] || r[4] == "temp"):
			return ""
		}
		return p
	}
	if p := ok(loc); p != "" {
		return p
	}
	if f, _ := iconSpec(icon); f != "" && strings.EqualFold(filepath.Ext(f), ".exe") {
		if p := ok(filepath.Dir(f)); p != "" {
			return p
		}
	}
	if c := resolveCmd(cmd); c != "" {
		if f := strings.SplitN(c, `"`, 3); len(f) == 3 && !strings.Contains(strings.ToLower(f[1]), `\installshield`) {
			return ok(filepath.Dir(f[1]))
		}
	}
	return ""
}

var pyName = regexp.MustCompile(`^Python (3\.\d+)(?:\.\d+)?(?:rc\d+|a\d+|b\d+)? \((64|32)-bit\)$`)

// Python 的登记里不写装在哪，它自己另外记了一处
func pythonDir(name string) string {
	m := pyName.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	v := m[1]
	if m[2] == "32" {
		v += "-32"
	}
	for _, h := range []hive{hives[2], hives[0], hives[1]} {
		k := regOpen(h.root, `Software\Python\PythonCore\`+v+`\InstallPath`, h.flag)
		p := strings.TrimRight(k.str(""), `\`)
		k.close()
		if st, err := os.Stat(p); err == nil && st.IsDir() && validLocal(p) {
			return longName(p)
		}
	}
	return ""
}

// ---------- 应用商店的软件 ----------

const (
	pkgKey  = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	pkgFull = `^[A-Za-z0-9.-]+_[0-9.]+_[A-Za-z0-9]+_[A-Za-z0-9.~-]*_[a-z0-9]+$`
)

var pkgName = regexp.MustCompile(pkgFull)

type manifest struct {
	Props struct {
		Name      string `xml:"DisplayName"`
		Maker     string `xml:"PublisherDisplayName"`
		Framework string
		Resource  string `xml:"ResourcePackage"`
		Logo      string
	} `xml:"Properties"`
	Apps []struct {
		Look struct {
			Logo string `xml:"Square44x44Logo,attr"`
			List string `xml:"AppListEntry,attr"`
		} `xml:"VisualElements"`
	} `xml:"Applications>Application"`
}

var pIndirect = syscall.NewLazyDLL("shlwapi.dll").NewProc("SHLoadIndirectString")

func indirect(s string) string {
	if !strings.HasPrefix(s, "@") {
		return s
	}
	var b [512]uint16
	if r, _, _ := pIndirect.Call(uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(&b[0])), 512, 0); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:])
}

func storeApps() []Soft {
	top := regOpen(syscall.HKEY_CURRENT_USER, pkgKey)
	defer top.close()
	var out []Soft
	for _, full := range top.keys() {
		if !pkgName.MatchString(full) {
			continue
		}
		k := regOpen(syscall.HKEY_CURRENT_USER, pkgKey+`\`+full)
		dir, name := k.str("PackageRootFolder"), indirect(k.str("DisplayName"))
		k.close()
		l := strings.ToLower(dir)
		if dir == "" || strings.HasPrefix(l, strings.ToLower(os.Getenv("SystemRoot"))) { // 系统自带的部件
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, "AppxManifest.xml"))
		var m manifest
		if err != nil || xml.Unmarshal(raw, &m) != nil || strings.EqualFold(strings.TrimSpace(m.Props.Framework), "true") || strings.EqualFold(strings.TrimSpace(m.Props.Resource), "true") {
			continue
		}
		show := false
		logo := m.Props.Logo
		for _, a := range m.Apps {
			if a.Look.List != "none" {
				show = true
				if a.Look.Logo != "" {
					logo = a.Look.Logo
				}
				break
			}
		}
		p := strings.Split(full, "_")
		if !show {
			continue
		}
		if name == "" || strings.HasPrefix(name, "ms-resource") {
			if name = m.Props.Name; strings.HasPrefix(name, "ms-resource") {
				name = p[0]
			}
		}
		x := Soft{ID: "s:" + full, Name: name, Version: p[1], Store: true, Quiet: true, key: full, Dir: dir, icon: pickLogo(dir, logo)}
		if !strings.HasPrefix(m.Props.Maker, "ms-resource") {
			x.Maker = m.Props.Maker
		}
		if st, err := os.Stat(dir); err == nil {
			x.Installed = st.ModTime().Unix()
		}
		if d := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", p[0]+"_"+p[len(p)-1]); validPath(d) {
			if _, err := os.Stat(d); err == nil {
				x.DataDirs = []string{d}
			}
		}
		out = append(out, x)
	}
	return out
}

// 清单里写的是 Assets\Logo.png，实际文件带着各种尺寸后缀，挑一张大小合适的
func pickLogo(dir, logo string) string {
	if logo == "" || strings.Contains(logo, "..") {
		return ""
	}
	p := filepath.Join(dir, logo)
	pre := strings.TrimSuffix(p, filepath.Ext(p))
	best, score := "", -1
	l, _ := filepath.Glob(pre + "*.png")
	for _, f := range l {
		s, n := strings.ToLower(f[len(pre):]), 0
		switch {
		case strings.Contains(s, "contrast"):
			continue
		case strings.Contains(s, "targetsize-48"):
			n = 9
		case strings.Contains(s, "scale-200"), strings.Contains(s, "targetsize-64"):
			n = 7
		case strings.Contains(s, "scale-150"), strings.Contains(s, "targetsize-32"):
			n = 5
		case s == ".png":
			n = 4
		}
		if strings.Contains(s, "unplated") {
			n++
		}
		if n > score {
			best, score = f, n
		}
	}
	return best
}

// ---------- 上次打开的时间 ----------

var folderIDs = map[string]string{
	"{6D809377-6AF0-444B-8957-A3773F02200E}": "ProgramW6432", "{7C5A40EF-A0FB-4BFC-874A-C0F2E0B9FA8E}": "ProgramFiles(x86)",
	"{905E63B6-C1BF-494E-B29C-65B732D3D21A}": "ProgramFiles", "{F38BF404-1D43-42F2-9305-67DE0B28FC23}": "SystemRoot",
}

// 系统的开始菜单一直记着每个程序最近一次是什么时候打开的，名字用一种很简单的替换写法存着。
// 一处记程序的位置，一处记快捷方式的名字，两处都看
func lastUsed() func(dir, name string) int64 {
	const key = `Software\Microsoft\Windows\CurrentVersion\Explorer\UserAssist\`
	at, named := map[string]int64{}, map[string]int64{}
	for _, id := range []string{"{CEBFF5CD-ACE2-4F4F-9178-9926F41749EA}", "{F4E57C4B-2036-45F0-A9AB-443BCFE33D9F}"} {
		k := regOpen(syscall.HKEY_CURRENT_USER, key+id+`\Count`)
		k.values(func(name string, b []byte) {
			if len(b) < 68 {
				return
			}
			p, t := rot13(name), nt(b, 60)
			if t.Year() < 2010 {
				return
			}
			if s := plainName(strings.TrimSuffix(base(p), ".lnk")); strings.HasSuffix(p, ".lnk") || !strings.Contains(p, `\`) {
				named[s] = max(named[s], t.Unix())
				return
			}
			if i := strings.IndexByte(p, '}'); i > 0 && p[0] == '{' {
				v := folderIDs[strings.ToUpper(p[:i+1])]
				if v == "" {
					return
				}
				p = os.Getenv(v) + p[i+1:]
			}
			at[strings.ToLower(p)] = t.Unix()
		})
		k.close()
	}
	return func(dir, name string) int64 {
		best := named[plainName(name)]
		if dir == "" {
			return best
		}
		for p, t := range at {
			if t > best && within(p, dir) && !strings.Contains(base(p), "unins") {
				best = t
			}
		}
		return best
	}
}

var dullExe = regexp.MustCompile(`(?i)unins|setup|install|updat|crash|helper|report|service|^(launcher|main|app|client|start|run|python|java|node|electron)\.exe$`)

// 系统为了让软件打开得更快，每次启动都会更新一个小文件，它的时间就是上次启动的时间
func prefetch() func(Soft) int64 {
	at := map[string]int64{}
	l, _ := os.ReadDir(filepath.Join(os.Getenv("SystemRoot"), "Prefetch"))
	for _, e := range l {
		n := strings.ToUpper(e.Name())
		if i := strings.LastIndexByte(n, '-'); i > 0 && strings.HasSuffix(n, ".PF") {
			if st, err := e.Info(); err == nil {
				at[n[:i]] = max(at[n[:i]], st.ModTime().Unix())
			}
		}
	}
	return func(x Soft) (best int64) {
		if x.Store || len(at) == 0 {
			return 0
		}
		try := func(exe string) {
			if exe = strings.ToUpper(exe); !strings.HasSuffix(exe, ".EXE") || dullExe.MatchString(exe) {
				return
			}
			if len(exe) > 29 { // 系统只记前 29 个字符
				exe = exe[:29]
			}
			best = max(best, at[exe])
		}
		if f, _ := iconSpec(x.icon); f != "" {
			try(filepath.Base(f))
		}
		if x.Dir != "" {
			l, _ := os.ReadDir(x.Dir)
			for i, e := range l {
				if i > 400 {
					break
				}
				if !e.IsDir() {
					try(e.Name())
				}
			}
		}
		return best
	}
}

func rot13(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+13)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+13)%26
		}
		return r
	}, s)
}

// ---------- 卸载 ----------

var (
	pJobNew     = k32.NewProc("CreateJobObjectW")
	pJobAdd     = k32.NewProc("AssignProcessToJobObject")
	pJobAsk     = k32.NewProc("QueryInformationJobObject")
	pResume     = syscall.NewLazyDLL("ntdll.dll").NewProc("NtResumeProcess")
	pShellWin   = user32.NewProc("GetShellWindow")
	pWinPid     = user32.NewProc("GetWindowThreadProcessId")
	pDupToken   = adv.NewProc("DuplicateTokenEx")
	pRunAsToken = adv.NewProc("CreateProcessWithTokenW")
)

func (s *winShell) registered(x Soft) bool {
	var k regKey
	if x.Store {
		k = regOpen(syscall.HKEY_CURRENT_USER, pkgKey+`\`+x.key)
	} else {
		for _, h := range hives {
			if strings.HasPrefix(x.ID, h.id+":") {
				k = regOpen(h.root, uninstallKey+`\`+x.key, h.flag)
			}
		}
	}
	defer k.close()
	return k != 0
}

func (s *winShell) Uninstall(x Soft) error {
	f := packSoft(x)
	if r, ok := s.far.call(farAsk{Do: "uninstall", Soft: &f}); ok {
		return r.err()
	}
	if x.Store {
		if !pkgName.MatchString(x.key) {
			return errors.New(tr("名字不对，没有卸载"))
		}
		ps := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
		_, err := hidden(ps, "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; Remove-AppxPackage -Package '"+x.key+"'")
		for i := 0; i < 20 && err == nil && s.registered(x); i++ {
			time.Sleep(500 * time.Millisecond)
		}
		if err != nil || s.registered(x) {
			return errors.New(trf("%s 没有卸载成功，可能是系统需要它", x.Name))
		}
		return nil
	}
	if x.cmd == "" {
		return errors.New(tr("它自带的卸载程序已经不见了"))
	}
	proc, err := start(x.cmd, x.user)
	if err != nil {
		return errors.New(trf("卸载程序没有启动：%v", err))
	}
	defer syscall.CloseHandle(proc)
	job, _, _ := pJobNew.Call(0, 0)
	defer syscall.CloseHandle(syscall.Handle(job))
	pJobAdd.Call(job, uintptr(proc)) // 卸载程序常把自己换个地方再启动，用这个跟住它和它启动的程序
	pResume.Call(uintptr(proc))
	idle := 0
	for t0 := time.Now(); time.Since(t0) < time.Hour; time.Sleep(500 * time.Millisecond) {
		var acc [6]uint64
		pJobAsk.Call(job, 1, uintptr(unsafe.Pointer(&acc[0])), 48, 0)
		if busy := uint32(acc[5]) > 0; busy {
			idle = 0
		} else {
			idle++
		}
		if !s.registered(x) {
			for i := 0; i < 16 && idle == 0; i++ { // 登记没了，再等它把文件删完
				time.Sleep(500 * time.Millisecond)
				pJobAsk.Call(job, 1, uintptr(unsafe.Pointer(&acc[0])), 48, 0)
				if uint32(acc[5]) == 0 {
					idle = 1
				}
			}
			return nil
		}
		if idle > 12 {
			return errors.New(trf("%s 还在，可能在它的窗口里点了取消", x.Name))
		}
	}
	return errors.New(tr("等了一个小时还没卸完，先不等了"))
}

// 启动卸载程序，先停在门口（跟踪装好后再放行）。
// 登记在用户自己名下的，以普通权限运行：那里谁都能写，不能让它借到管理员权限。
func start(cmd string, asUser bool) (syscall.Handle, error) {
	const suspended, unicode = 0x4, 0x400
	if !asUser {
		exe := strings.SplitN(cmd, `"`, 3)[1]
		c := exec.Command(exe)
		c.Dir = filepath.Dir(exe)
		c.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmd, CreationFlags: suspended}
		if err := c.Start(); err != nil {
			return 0, err
		}
		h, err := syscall.OpenProcess(0x1fffff, false, uint32(c.Process.Pid))
		go c.Wait()
		return h, err
	}
	var pid uint32
	w, _, _ := pShellWin.Call()
	pWinPid.Call(w, uintptr(unsafe.Pointer(&pid)))
	p, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return 0, err
	}
	defer syscall.CloseHandle(p)
	var tok syscall.Token
	if err := syscall.OpenProcessToken(p, 0x2|0x8|0x1, &tok); err != nil {
		return 0, err
	}
	defer tok.Close()
	var own syscall.Token
	if r, _, e := pDupToken.Call(uintptr(tok), 0x2000000, 0, 2, 1, uintptr(unsafe.Pointer(&own))); r == 0 {
		return 0, e
	}
	defer own.Close()
	si := syscall.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi syscall.ProcessInformation
	line, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return 0, err
	}
	if r, _, e := pRunAsToken.Call(uintptr(own), 0, 0, uintptr(unsafe.Pointer(&line[0])), suspended|unicode, 0, 0, uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi))); r == 0 {
		return 0, e
	}
	syscall.CloseHandle(pi.Thread)
	return pi.Process, nil
}
