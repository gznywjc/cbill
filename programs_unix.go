package main

import "strings"

// Mac 和 Linux 上，常在后台写东西的程序叫什么。左边是程序的文件名，小写
var unixPrograms = map[string]string{
	// macOS
	"finder": "访达", "softwareupdated": "macOS 更新", "suhelperd": "macOS 更新", "installd": "macOS 安装软件", "system_installd": "macOS 安装软件", "mds": "聚焦搜索", "mds_stores": "聚焦搜索", "mdworker_shared": "聚焦搜索", "photoanalysisd": "“照片”识别", "photolibraryd": "“照片”", "mediaanalysisd": "“照片”识别",
	"bird": "iCloud 同步", "cloudd": "iCloud 同步", "fileproviderd": "网盘同步", "backupd": "时间机器", "nsurlsessiond": "macOS 后台下载", "storedownloadd": "App Store", "appstoreagent": "App Store", "kernel_task": "macOS", "launchd": "macOS", "logd": "macOS 日志", "com.apple.webkit.networking": "网页（Safari 或别的软件里的）", "screencaptureui": "截屏和录屏",
	// Linux
	"apt": "系统更新和装软件", "apt-get": "系统更新和装软件", "dpkg": "系统更新和装软件", "dpkg-deb": "系统更新和装软件", "unattended-upgrade": "系统自动更新", "packagekitd": "系统更新和装软件", "dnf": "系统更新和装软件", "dnf5": "系统更新和装软件", "rpm": "系统更新和装软件", "pacman": "系统更新和装软件", "zypper": "系统更新和装软件",
	"snapd": "Snap 装软件", "flatpak": "Flatpak 装软件", "flatpak-system-helper": "Flatpak 装软件", "systemd-journald": "系统日志", "rsyslogd": "系统日志", "systemd-coredump": "崩溃记录", "dockerd": "Docker", "containerd": "Docker", "tracker-miner-fs-3": "文件搜索的索引", "localsearch-3": "文件搜索的索引", "baloo_file": "文件搜索的索引", "nautilus": "文件管理器", "dolphin": "文件管理器", "nemo": "文件管理器", "thunar": "文件管理器", "systemd": "Linux 系统",
}

// @ 开头的，是看不到谁在写、按“这个文件夹是谁的”推出来的
func programUnix(who string) string {
	if n, ok := strings.CutPrefix(who, "@"); ok {
		s, _ := whose(n)
		return trf("多半是 %s", s.name())
	}
	l := strings.ToLower(who)
	if n, ok := unixPrograms[l]; ok {
		return tr(n)
	}
	if n, ok := programs[l+".exe"]; ok {
		return tr(n)
	}
	l = strings.TrimSuffix(l, ".exe")
	if s, known := whose(l); known {
		return s.name()
	}
	return tr(strings.TrimSuffix(who, ".exe"))
}

// 数据文件夹叫 243LU875E5.group.com.xx.yy 的，只留软件编号；别的原样
func bareID(n string) string {
	if !posix() || strings.Count(n, ".") < 2 {
		return n
	}
	n = strings.TrimPrefix(teamID.ReplaceAllString(strings.ToLower(n), ""), "group.")
	return strings.TrimSuffix(strings.TrimSuffix(n, ".savedstate"), ".shipit")
}

// ---------- 是哪个程序在写（Linux） ----------

// 从窗口、桌面、登录程序里启动的，不算“哪个软件启动的”
var unixOpeners = map[string]bool{"systemd": true, "init": true, "gnome-shell": true, "plasmashell": true, "gnome-terminal-server": true, "gnome-terminal-": true, "konsole": true, "xterm": true, "kitty": true, "alacritty": true, "ptyxis": true, "ptyxis-agent": true, "kgx": true, "tmux": true, "screen": true, "login": true, "sshd": true, "sudo": true, "su": true, "pkexec": true, "gdm-session-worker": true, "sddm-helper": true, "dbus-daemon": true, "xfce4-terminal": true, "zsh": true, "fish": true, "dash": true, "bash": true, "sh": true}

// 脚本用的壳，换成 who.go 里认得的名字：python3.12 → python.exe
func shellName(exe string) string {
	n := strings.ToLower(exe)
	switch {
	case strings.HasPrefix(n, "python"):
		return "python.exe"
	case n == "node" || n == "nodejs":
		return "node.exe"
	case n == "java":
		return "java.exe"
	case n == "bash" || n == "dash" || n == "sh" || n == "zsh":
		return "bash.exe"
	}
	return ""
}

const smallTools = "cp mv rm dd mkdir rmdir ln install touch cat tee tar gzip gunzip bzip2 xz zstd unzip zip 7z 7za cpio rsync ditto sed awk head tail split mktemp"

type unixProc struct {
	exe  string // 程序的文件名
	args []string
	up   int // 是谁启动的
}

// 一个进程，写成账本里的样子。命令行看完就丢，只留认得的工具名
func whoIs(pid int, get func(pid int) (unixProc, bool)) string {
	p, ok := get(pid)
	if !ok || p.exe == "" {
		return ""
	}
	sh := shellName(p.exe)
	if has(smallTools, strings.ToLower(p.exe)) { // 复制、解压这些小工具是替别人干活的：能找到是哪个软件叫它来的，就算那个软件的
		for up, n := p.up, 0; up > 1 && n < 6; n++ {
			q, ok := get(up)
			if !ok {
				break
			}
			l := strings.ToLower(q.exe)
			if shellName(q.exe) == "" && !has(smallTools, l) {
				if x := cutName(q.exe); x != "" && !unixOpeners[l] {
					return x
				}
				break
			}
			up = q.up
		}
		return cutName(p.exe)
	}
	if sh == "" {
		if l := strings.ToLower(p.exe); strings.HasPrefix(l, "webkit") && strings.HasSuffix(l, "process") { // 替别的软件显示网页的部件
			if q, ok := get(p.up); ok {
				return cutName(q.exe)
			}
		}
		return cutName(p.exe)
	}
	if t := toolOf(sh, p.args); t != "" {
		return sh + ":" + t
	}
	for up, n := p.up, 0; up > 1 && n < 6; n++ {
		q, ok := get(up)
		if !ok || unixOpeners[strings.ToLower(q.exe)] && shellName(q.exe) == "" {
			break
		}
		if shellName(q.exe) == "" {
			if x := cutName(q.exe); x != "" {
				return sh + ":" + x + ".exe"
			}
		}
		up = q.up
	}
	return sh
}

func cutName(s string) string {
	if len(s) > maxExtra-4 || strings.ContainsAny(s, "\":*?<>|\r\n\t") {
		return ""
	}
	return s
}
