package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// 桌面操作在 Linux 上的实现

func knownDirs(home string) (out []Folder) {
	at := map[string]string{}
	b, _ := os.ReadFile(filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "user-dirs.dirs"))
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			v = strings.Trim(v, `"`)
			at[strings.TrimSuffix(strings.TrimPrefix(k, "XDG_"), "_DIR")] = strings.TrimRight(strings.Replace(v, "$HOME", home, 1), "/")
		}
	}
	for _, x := range [][3]string{{"DOWNLOAD", "下载", "Downloads"}, {"DESKTOP", "桌面", "Desktop"}, {"DOCUMENTS", "文档", "Documents"}, {"VIDEOS", "视频", "Videos"}, {"PICTURES", "图片", "Pictures"}, {"MUSIC", "音乐", "Music"}} {
		p := at[x[0]]
		if p == "" {
			p = filepath.Join(home, x[2])
		}
		if strings.HasPrefix(p, "/") {
			out = append(out, Folder{x[1], p})
		}
	}
	return
}

func dataRoots(home string) []string {
	return []string{xdg("XDG_CONFIG_HOME", ".config"), xdg("XDG_DATA_HOME", ".local/share"), xdg("XDG_CACHE_HOME", ".cache"), filepath.Join(home, ".var/app"), filepath.Join(home, "snap"), home}
}

func (s *unixShell) Origin(path string) string {
	for _, k := range []string{"user.xdg.referrer.url", "user.xdg.origin.url"} {
		b := make([]byte, 2048)
		n, err := syscall.Getxattr(outer(path), k, b)
		if err != nil || n <= 0 {
			continue
		}
		if u, err := url.Parse(string(b[:n])); err == nil && u.Hostname() != "" && strings.HasPrefix(u.Scheme, "http") {
			return strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	return ""
}

func fileURL(p string) string { return (&url.URL{Scheme: "file", Path: p}).String() }

// 先请文件管理器打开并选中它；没有这个本事的，就只打开所在的文件夹
func (s *unixShell) Reveal(path string) error {
	p := outer(path)
	fi, err := os.Lstat(p)
	if err != nil {
		return errors.New(tr("已经不在了"))
	}
	if _, err := ask(5*time.Second, "gdbus", "call", "--session", "--dest", "org.freedesktop.FileManager1", "--object-path", "/org/freedesktop/FileManager1",
		"--method", "org.freedesktop.FileManager1.ShowItems", "['"+strings.ReplaceAll(fileURL(p), "'", "%27")+"']", ""); err == nil {
		return nil
	}
	if !fi.IsDir() {
		p = filepath.Dir(p)
	}
	return openWith(p, tr("文件资源管理器没有打开"))
}

func openWith(what, sorry string) error {
	c := exec.Command("xdg-open", what)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if c.Start() != nil {
		return errors.New(sorry)
	}
	go c.Wait()
	return nil
}

func (s *unixShell) Browse(u string) error {
	return openWith(u, tr("浏览器没有打开，请自己打开这个网页：")+u)
}

// ---------- 回收站 ----------
// 按 freedesktop 的约定来，和文件管理器用的是同一个，在那里也能看到、能还原

func trashDir() string { return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "Trash") }

func cameFrom(p string) string { return "Path=" + (&url.URL{Path: p}).EscapedPath() }

func (s *unixShell) Recycle(path string) (Moved, error) {
	m := Moved{From: path}
	p := outer(path)
	files, info := filepath.Join(trashDir(), "files"), filepath.Join(trashDir(), "info")
	if os.MkdirAll(files, 0o700) != nil || os.MkdirAll(info, 0o700) != nil {
		return m, errors.New(tr("回收站打不开，没有动"))
	}
	name := filepath.Base(p)
	for i := 1; i < 10000; i++ {
		if i > 1 {
			e := filepath.Ext(filepath.Base(p))
			name = strings.TrimSuffix(filepath.Base(p), e) + "." + strconv.Itoa(i) + e
		}
		note := filepath.Join(info, name+".trashinfo")
		f, err := os.OpenFile(note, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return m, errors.New(tr("回收站打不开，没有动"))
		}
		fmt.Fprintf(f, "[Trash Info]\n%s\nDeletionDate=%s\n", cameFrom(p), time.Now().Format("2006-01-02T15:04:05"))
		f.Close()
		to := filepath.Join(files, name)
		if _, err := os.Lstat(to); err == nil {
			os.Remove(note)
			continue
		}
		touch(filepath.Dir(p))
		touch(p)
		touch(files)
		if err := os.Rename(p, to); err != nil {
			os.Remove(note)
			switch {
			case errors.Is(err, os.ErrPermission):
				return m, errors.New(tr("没有权限动它"))
			case errors.Is(err, syscall.EXDEV):
				return m, errors.New(tr("它和回收站不在同一个分区，放不进去，没有动"))
			}
			return m, errors.New(tr("没能移到回收站，可能有文件正在用"))
		}
		m.Bin = inner(to)
		return m, nil
	}
	return m, errors.New(tr("没能移到回收站，可能有文件正在用"))
}

func (s *unixShell) Restore(m Moved) error {
	from, to := outer(m.Bin), outer(m.From)
	if _, err := os.Lstat(from); err != nil {
		return errors.New(tr("回收站里已经没有它了"))
	}
	note := filepath.Join(trashDir(), "info", filepath.Base(from)+".trashinfo")
	if b, err := os.ReadFile(note); err == nil && !strings.Contains(string(b), "\n"+cameFrom(to)+"\n") { // 清空过又扔进来一个同名的，不是当时那个
		return errors.New(tr("回收站里已经没有它了"))
	}
	if _, err := os.Lstat(to); err == nil {
		return errors.New(tr("原来的位置已经有同名的东西了"))
	}
	touch(filepath.Dir(to))
	touch(filepath.Dir(from))
	os.MkdirAll(filepath.Dir(to), 0o755)
	if os.Rename(from, to) != nil {
		return errors.New(tr("放不回去"))
	}
	os.Remove(note)
	return nil
}

// ---------- 软件 ----------

type entry struct{ file, id, name, icon, exec, comment string }

func readEntry(p string) (e entry, ok bool) {
	b, err := os.ReadFile(p)
	if err != nil || len(b) > 1<<20 {
		return
	}
	e.file, e.id = p, strings.TrimSuffix(filepath.Base(p), ".desktop")
	in, zh, app := false, "", false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		k, v, _ := strings.Cut(l, "=")
		if !in || v == "" {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "Type":
			app = v == "Application"
		case "Name":
			e.name = v
		case "Name[zh_CN]", "Name[zh]":
			zh = v
		case "Icon":
			e.icon = v
		case "Exec":
			e.exec = v
		case "NoDisplay", "Hidden":
			if strings.EqualFold(v, "true") {
				return e, false
			}
		}
	}
	if zh != "" && !english.Load() {
		e.name = zh
	}
	return e, app && e.name != "" && e.id != "cbill"
}

// Exec 那一行里的第一个词，去掉引号和 env
func execOf(line string) string {
	for _, a := range splitArgs(line) {
		if a == "env" || strings.Contains(a, "=") && !strings.HasPrefix(a, "/") {
			continue
		}
		if !strings.HasPrefix(a, "/") {
			if p, err := exec.LookPath(a); err == nil {
				a = p
			}
		}
		if p, err := filepath.EvalSymlinks(a); err == nil {
			a = p
		}
		return a
	}
	return ""
}

const (
	bySystem = "Linux 自带的，或者别的软件要靠它"
	flatSys  = "/var/lib/flatpak"
)

func (s *unixShell) Apps() []Soft {
	var out []Soft
	seen := map[string]bool{}
	home := s.home
	flatMine := filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "flatpak")
	var native []entry
	for _, d := range []string{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications"), flatMine + "/exports/share/applications", flatSys + "/exports/share/applications", "/var/lib/snapd/desktop/applications", "/usr/local/share/applications", "/usr/share/applications"} {
		l, _ := filepath.Glob(d + "/*.desktop")
		for _, p := range l {
			e, ok := readEntry(p)
			if !ok || seen[e.id] {
				continue
			}
			seen[e.id] = true
			learn(e.id, e.name)
			x := Soft{Name: e.name, icon: e.icon, Quiet: true, keys: []string{plainName(e.id)}}
			switch {
			case strings.HasPrefix(d, flatMine), strings.HasPrefix(d, flatSys):
				root := flatSys
				if strings.HasPrefix(d, flatMine) {
					root, x.user = flatMine, true
				}
				x.ID, x.key, x.Maker = "flatpak:"+e.id, e.id, "Flatpak"
				if q := root + "/app/" + e.id; dirThere(q) {
					x.Dir = inner(q)
				}
			case strings.HasPrefix(d, "/var/lib/snapd"):
				n, _, _ := strings.Cut(e.id, "_")
				if n == "" || seen["snap "+n] {
					continue
				}
				seen["snap "+n] = true
				x.ID, x.key, x.Maker = "snap:"+n, n, "Snap"
				x.keys = append(x.keys, plainName(n))
				learn(n, e.name)
				l, _ := filepath.Glob("/var/lib/snapd/snaps/" + n + "_*.snap")
				for _, f := range l {
					if fi, err := os.Stat(f); err == nil {
						x.guess += fi.Size()
					}
				}
			case strings.HasPrefix(d, home) || strings.HasPrefix(d, "/usr/local"):
				run := execOf(e.exec)
				x.ID, x.key, x.cmd = "own:"+p, p, run
				if !strings.HasPrefix(run, home+"/") { // 只是个入口，程序在别处
					continue
				}
				if strings.EqualFold(filepath.Ext(run), ".appimage") {
					x.Maker = "AppImage"
					if fi, err := os.Stat(run); err == nil {
						x.guess = sizeOnDisk(fi)
					}
				} else {
					x.Fixed = "它不是用软件商店装的，找不到卸载的办法。可以在“文件”里打开它的文件夹，自己决定删不删"
					if q := filepath.Dir(run); q != home && !strings.HasPrefix(q, filepath.Join(home, ".local/bin")) {
						x.Dir = inner(q)
					}
				}
			default:
				native = append(native, e)
				continue
			}
			x.Icon = "a:" + x.ID
			out = append(out, x)
		}
	}
	for _, x := range nativePkgs(native) {
		x.Icon = "a:" + x.ID
		out = append(out, x)
	}
	return s.keep(out)
}

// 系统的软件仓库装的：问它自己，这个图标是哪个包的、多大
func nativePkgs(l []entry) (out []Soft) {
	if len(l) == 0 {
		return
	}
	files := make([]string, len(l))
	for i, e := range l {
		files[i] = e.file
	}
	pkgOf, size, ver, stuck := map[string]string{}, map[string]int64{}, map[string]string{}, map[string]bool{}
	how := ""
	switch {
	case onPath("dpkg-query"):
		how = "apt"
		o, _ := ask(20*time.Second, "dpkg-query", append([]string{"-S"}, files...)...)
		for _, x := range strings.Split(o, "\n") {
			if p, f, ok := strings.Cut(x, ": "); ok {
				p, _, _ = strings.Cut(p, ",")
				pkgOf[f] = strings.TrimSpace(p)
			}
		}
		o, _ = ask(20*time.Second, "dpkg-query", "-W", "-f", "${binary:Package}\t${Installed-Size}\t${Version}\t${Essential}\t${Priority}\n")
		for _, x := range strings.Split(o, "\n") {
			if f := strings.Split(x, "\t"); len(f) == 5 {
				n, _ := strconv.ParseInt(f[1], 10, 64)
				p, _, _ := strings.Cut(f[0], ":")
				for _, k := range []string{f[0], p} {
					size[k], ver[k], stuck[k] = n<<10, f[2], f[3] == "yes" || f[4] == "required" || f[4] == "important"
				}
			}
		}
	case onPath("rpm"):
		how = "rpm"
		for i := 0; i < len(files); i += 200 {
			part := files[i:min(len(files), i+200)]
			one := func(files ...string) []string {
				o, _ := ask(20*time.Second, "rpm", append([]string{"-qf", "--qf", "%{NAME}\t%{SIZE}\t%{VERSION}\n"}, files...)...)
				return strings.Split(strings.TrimSpace(o), "\n")
			}
			l := one(part...)
			if len(l) != len(part) { // 有的文件归两个包管，会回两行，后面的就全对错位了：改成一个一个问
				l = l[:0]
				for _, p := range part {
					l = append(l, one(p)[0])
				}
			}
			for k, x := range l {
				if f := strings.Split(x, "\t"); len(f) == 3 {
					pkgOf[part[k]], ver[f[0]] = f[0], f[2]
					size[f[0]], _ = strconv.ParseInt(f[1], 10, 64)
				}
			}
		}
	case onPath("pacman"):
		how = "pacman"
		o, _ := ask(20*time.Second, "pacman", append([]string{"-Qo"}, files...)...)
		for _, x := range strings.Split(o, "\n") { // /usr/… is owned by 包 版本
			if f, p, ok := strings.Cut(x, " is owned by "); ok {
				pkgOf[f], _, _ = strings.Cut(p, " ")
			}
		}
		o, _ = ask(20*time.Second, "pacman", "-Qi")
		name := ""
		for _, x := range strings.Split(o, "\n") {
			k, v, _ := strings.Cut(x, " : ")
			switch strings.TrimSpace(k) {
			case "Name":
				name = v
			case "Version":
				ver[name] = v
			case "Installed Size":
				var n float64
				var u string
				fmt.Sscanf(v, "%f %s", &n, &u)
				size[name] = int64(n * float64(map[string]int{"B": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30}[u]))
			}
		}
	}
	by := map[string]int{}
	for _, e := range l {
		p := pkgOf[e.file]
		if p == "" {
			continue
		}
		if _, dup := by[p]; dup { // 一个包里有好几个图标，算一个软件
			continue
		}
		by[p] = len(out)
		x := Soft{ID: how + ":" + p, key: p, cmd: e.file, Name: e.name, Version: ver[p], guess: size[p], icon: e.icon, Quiet: true, keys: []string{plainName(p), plainName(e.id)}}
		learn(p, e.name)
		if run := execOf(e.exec); strings.HasPrefix(run, "/opt/") {
			if q := strings.SplitN(run, "/", 5); len(q) > 3 {
				d := strings.Join(q[:4], "/")
				if has(unixMakers, strings.ToLower(q[2])) && dirThere(d) { // /opt/google/chrome
					x.Dir = inner(d)
				} else if dirThere("/opt/" + q[2]) {
					x.Dir = inner("/opt/" + q[2])
				}
			}
		}
		if stuck[p] {
			x.Fixed = bySystem
		}
		out = append(out, x)
	}
	return
}

func onPath(n string) bool { _, err := exec.LookPath(n); return err == nil }

// 只认系统自己的那一份。~/.local/bin 常常排在前面，谁都能往里放一个假的 apt-get，等着你输密码
func sysTool(name string) string {
	for _, d := range []string{"/usr/bin/", "/usr/sbin/", "/bin/", "/sbin/", "/run/wrappers/bin/", "/run/current-system/sw/bin/"} { // 后两个是 NixOS 的
		if fi, err := os.Stat(d + name); err == nil && fi.Mode().IsRegular() {
			return d + name
		}
	}
	return ""
}

// 要输密码的那一步交给系统自己的密码框，这里碰不到密码
func asRoot(args ...string) error {
	if args[0] = sysTool(args[0]); args[0] == "" {
		return errors.New(tr("没找到系统自带的工具，没有动"))
	}
	if os.Getuid() == 0 {
		_, err := ask(30*time.Minute, args[0], args[1:]...)
		return err
	}
	_, err := ask(30*time.Minute, cmp.Or(sysTool("pkexec"), "pkexec"), args...)
	var x *exec.ExitError
	if errors.As(err, &x) && (x.ExitCode() == 126 || x.ExitCode() == 127) {
		return errors.New(tr("没有输入密码，没有动"))
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New(tr("这台电脑上没有 pkexec，弹不出密码框。装上它再试"))
	}
	return err
}

func (s *unixShell) Uninstall(x Soft) error {
	x, ok := s.known(x.ID) // 只认自己列出来的，页面传来的只是名字
	if !ok {
		return errors.New(tr("没找到这个软件，可能已经卸载了"))
	}
	how, _, _ := strings.Cut(x.ID, ":")
	if how != "own" && (x.key == "" || x.key[0] == '-') {
		return errors.New(tr("没找到这个软件，可能已经卸载了"))
	}
	var err error
	if (how == "apt" || how == "rpm" || how == "pacman") && !ownsFile(how, x.key, x.cmd) {
		return errors.New(tr("没找到这个软件，可能已经卸载了"))
	}
	switch how {
	case "flatpak":
		at := "--system"
		if x.user {
			at = "--user"
		}
		_, err = ask(30*time.Minute, "flatpak", "uninstall", "-y", "--noninteractive", at, x.key)
	case "snap":
		err = asRoot("snap", "remove", x.key)
	case "apt":
		if err = onlyIt("apt-get", x.key); err == nil {
			err = asRoot("apt-get", "remove", "-y", x.key)
		}
	case "rpm":
		if _, e := ask(time.Minute, "rpm", "-e", "--test", x.key); e != nil && !strings.Contains(e.Error(), "ermission") {
			err = errors.New(tr("别的软件要靠它，没有卸载"))
		} else {
			err = asRoot("rpm", "-e", x.key)
		}
	case "pacman":
		if err = asRoot("pacman", "-R", "--noconfirm", x.key); err != nil && strings.Contains(err.Error(), "require") {
			err = errors.New(tr("别的软件要靠它，没有卸载"))
		}
	case "own":
		if !strings.EqualFold(filepath.Ext(x.cmd), ".appimage") || !strings.HasPrefix(x.cmd, s.home+"/") {
			return errors.New(tr(x.Fixed))
		}
		if _, err = s.Recycle(inner(x.cmd)); err == nil {
			_, err = s.Recycle(inner(x.key))
		}
	}
	if err != nil {
		return errors.New(tr("没有卸载成：") + err.Error())
	}
	return nil
}

// 动手前再问一遍：你点的这个图标，真是这个包的
func ownsFile(how, pkg, file string) bool {
	var o string
	switch how {
	case "apt":
		o, _ = ask(20*time.Second, "dpkg-query", "-S", file)
	case "rpm":
		o, _ = ask(20*time.Second, "rpm", "-qf", "--qf", "%{NAME}\n", file)
	case "pacman":
		o, _ = ask(20*time.Second, "pacman", "-Qoq", file)
	}
	return ownsSays(how, o, pkg, file)
}

func ownsSays(how, o, pkg, file string) bool {
	for _, l := range strings.Split(o, "\n") {
		if how == "apt" { // 包: 文件；几个包都有的，用逗号隔开
			var ok bool
			if l, ok = strings.CutSuffix(l, ": "+file); !ok {
				continue
			}
		}
		for _, p := range strings.Split(l, ", ") {
			if p == pkg {
				return true
			}
		}
	}
	return false
}

// 先让 apt 演一遍：除了它自己，还要连带卸掉别的，就不卸
func onlyIt(tool, pkg string) error {
	o, err := ask(time.Minute, tool, "-s", "remove", pkg)
	if err != nil {
		return err
	}
	return onlyItSays(o, pkg)
}

func onlyItSays(o, pkg string) error {
	bare, _, _ := strings.Cut(pkg, ":")
	hit := false
	for _, l := range strings.Split(o, "\n") {
		if n, ok := strings.CutPrefix(l, "Remv "); ok {
			n, _, _ = strings.Cut(n, " ")
			if q, _, _ := strings.Cut(n, ":"); q != bare {
				return errors.New(trf("会连带卸掉 %s，没有卸载", q))
			}
			hit = true
		}
	}
	if !hit {
		return errors.New(tr("没找到这个软件，可能已经卸载了"))
	}
	return nil
}

func (s *unixShell) Icon(key string) []byte {
	id, ok := strings.CutPrefix(key, "a:")
	if !ok {
		return nil
	}
	x, _ := s.known(id)
	if x.icon == "" {
		return nil
	}
	var try []string
	if strings.HasPrefix(x.icon, "/") {
		try = []string{x.icon}
	} else {
		for _, r := range []string{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "icons"), filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "flatpak/exports/share/icons"), flatSys + "/exports/share/icons", "/usr/share/icons"} {
			for _, z := range []string{"64x64", "128x128", "48x48", "256x256", "96x96", "512x512", "32x32", "scalable"} {
				e := ".png"
				if z == "scalable" {
					e = ".svg"
				}
				try = append(try, r+"/hicolor/"+z+"/apps/"+x.icon+e)
			}
		}
		for _, z := range []string{"48x48", "48", "scalable"} {
			for _, th := range []string{"Adwaita", "Yaru", "breeze", "Papirus"} {
				try = append(try, "/usr/share/icons/"+th+"/"+z+"/apps/"+x.icon+".png", "/usr/share/icons/"+th+"/apps/"+z+"/"+x.icon+".svg", "/usr/share/icons/"+th+"/"+z+"/apps/"+x.icon+".svg")
			}
		}
		try = append(try, "/usr/share/pixmaps/"+x.icon+".png", "/usr/share/pixmaps/"+x.icon+".svg", "/usr/share/pixmaps/"+x.icon)
	}
	for _, p := range try {
		if fi, err := os.Stat(p); err == nil && fi.Size() < 1<<20 {
			if b, err := os.ReadFile(p); err == nil && (len(b) > 8 && string(b[1:4]) == "PNG" || strings.HasSuffix(p, ".svg")) {
				return b
			}
		}
	}
	return nil
}

// ---------- 清理要用到的系统工具 ----------

func toolSize(r CleanRule) (int64, string) {
	switch r.Tool {
	case "pkgs":
		var n int64
		for _, d := range []string{"/var/cache/apt/archives", "/var/cache/dnf", "/var/cache/libdnf5", "/var/cache/pacman/pkg", "/var/cache/zypp/packages"} {
			s, _ := treeSize(d)
			n += s
		}
		return n, ""
	case "journal":
		if n, _ := treeSize("/var/log/journal"); n > 250<<20 {
			return n - 200<<20, ""
		}
	case "trash":
		a, _ := treeSize(filepath.Join(trashDir(), "files"))
		return a, ""
	}
	return 0, ""
}

func toolClean(r CleanRule) (c CleanResult) {
	before, _ := toolSize(r)
	var err error
	switch r.Tool {
	case "pkgs":
		switch {
		case onPath("apt-get"):
			err = asRoot("apt-get", "clean")
		case onPath("dnf"):
			err = asRoot("dnf", "clean", "packages")
		case onPath("pacman"):
			err = asRoot("pacman", "-Sc", "--noconfirm")
		case onPath("zypper"):
			err = asRoot("zypper", "clean")
		}
	case "journal":
		err = asRoot("journalctl", "--vacuum-size=200M")
	case "trash":
		files := filepath.Join(trashDir(), "files")
		c = emptyDir(files, func(string) bool { return false })
		emptyDir(filepath.Join(trashDir(), "info"), func(n string) bool { return there(under(files, strings.TrimSuffix(n, ".trashinfo"))) }) // 没删掉的，要留着它原来在哪
	}
	after, _ := toolSize(r)
	c.Freed = max(0, before-after)
	if err != nil {
		c.Note = err.Error()
	}
	return
}
