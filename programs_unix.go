package main

import "strings"

// Mac 和 Linux 上，常在后台写东西的程序叫什么。左边是程序的文件名，小写
var unixPrograms = map[string]string{
	// macOS
	"finder": "访达", "softwareupdated": "macOS 更新", "suhelperd": "macOS 更新", "installd": "macOS 安装软件", "system_installd": "macOS 安装软件", "mds": "聚焦搜索", "mds_stores": "聚焦搜索", "mdworker_shared": "聚焦搜索", "photoanalysisd": "“照片”识别", "photolibraryd": "“照片”", "mediaanalysisd": "“照片”识别",
	"bird": "iCloud 同步", "cloudd": "iCloud 同步", "fileproviderd": "网盘同步", "backupd": "时间机器", "nsurlsessiond": "macOS 后台下载", "storedownloadd": "App Store", "appstoreagent": "App Store", "kernel_task": "macOS", "launchd": "macOS", "logd": "macOS 日志", "com.apple.webkit.networking": "网页（Safari 或别的软件里的）", "screencaptureui": "截屏和录屏",
	"mobileassetd": "macOS 下载语音、字体和模型", "idleassetsd": "动态墙纸", "wallpaperagent": "动态墙纸", "corespotlightd": "聚焦搜索", "managedcorespotlightd": "聚焦搜索", "spotlightknowledged": "聚焦搜索", "suggestd": "Siri 和 Apple 智能", "assistantd": "Siri 和 Apple 智能", "siriknowledged": "Siri 和 Apple 智能", "intelligenceplatformd": "Siri 和 Apple 智能", "modelcatalogd": "Siri 和 Apple 智能", "generativeexperiencesd": "Siri 和 Apple 智能",
	"triald": "macOS", "duetexpertd": "macOS", "biomeagent": "macOS", "cfprefsd": "macOS", "nsurlstoraged": "macOS", "usernoted": "macOS", "trustd": "macOS", "syspolicyd": "macOS", "tccd": "macOS", "fseventsd": "macOS", "opendirectoryd": "macOS", "screentimeagent": "macOS", "contextstoreagent": "macOS", "coreduetd": "macOS", "dasd": "macOS", "deleted": "macOS", "revisiond": "文稿的历史版本",
	"imagent": "“信息”", "imtransferagent": "“信息”", "imdpersistenceagent": "“信息”", "identityservicesd": "“信息”", "maild": "“邮件”", "amplibraryagent": "“音乐”", "ampdevicesagent": "备份 iPhone", "applemobilebackup": "备份 iPhone", "mobiletimerd": "macOS", "sharingd": "隔空投送", "replayd": "截屏和录屏", "screencapture": "截屏和录屏", "geod": "地图", "remindd": "提醒事项", "calaccessd": "日历", "calendaragent": "日历", "contactsd": "通讯录", "siriactionsd": "快捷指令", "storekitagent": "App Store", "appstored": "App Store",
	"diagnosticd": "macOS 日志", "reportcrash": "崩溃记录", "spindump": "崩溃记录", "oahd": "macOS", "oahd-helper": "macOS", "com.apple.mobilesoftwareupdate.updatebrainservice": "macOS 更新", "softwareupdate_notify_agent": "macOS 更新", "appinstalld": "macOS 安装软件", "installcoordinationd": "macOS 安装软件",
	"simdiskimaged": "Xcode 的模拟器", "simulator": "Xcode 的模拟器", "com.apple.coresimulator.coresimulatorservice": "Xcode 的模拟器", "xcodebuild": "Xcode 编译软件", "clang": "编译软件", "swift-frontend": "编译软件", "swift-build": "编译软件", "ld": "编译软件", "gcc": "编译软件", "cc1": "编译软件", "cc1plus": "编译软件", "rustc": "编译软件", "ninja": "编译软件", "make": "编译软件",
	"googlesoftwareupdateagent": "Chrome 更新", "googleupdater": "Chrome 更新", "microsoft autoupdate": "Office 更新", "microsoft update assistant": "Office 更新", "com.docker.virtualization": "Docker", "com.docker.backend": "Docker", "com.docker.build": "Docker", "orbstack helper": "OrbStack", "prl_vm_app": "Parallels 虚拟机", "prl_client_app": "Parallels 虚拟机", "bztransmit": "Backblaze 备份", "bzfilelist": "Backblaze 备份",
	"cp": "命令行里的复制", "dd": "命令行里的复制", "ditto": "命令行里的复制", "rsync": "命令行里的复制", "install": "命令行里的复制", "mv": "命令行里的移动", "rm": "命令行里的删除", "tar": "命令行里的压缩和解压", "bsdtar": "命令行里的压缩和解压", "zip": "命令行里的压缩和解压", "unzip": "命令行里的压缩和解压", "7z": "命令行里的压缩和解压", "7za": "命令行里的压缩和解压", "xz": "命令行里的压缩和解压", "zstd": "命令行里的压缩和解压", "gzip": "命令行里的压缩和解压", "gunzip": "命令行里的压缩和解压", "bzip2": "命令行里的压缩和解压",
	"curl": "命令行里的下载", "wget": "命令行里的下载", "wget2": "命令行里的下载", "cat": "命令行", "head": "命令行", "tail": "命令行", "tee": "命令行", "split": "命令行", "sed": "命令行", "awk": "命令行", "touch": "命令行", "mkfile": "命令行", "bash": "命令行", "zsh": "命令行", "fish": "命令行", "terminal": "命令行（终端）", "iterm2": "iTerm2",
	"git": "Git", "git-remote-https": "Git", "go": "Go 开发工具", "npm": "npm", "pnpm": "pnpm", "homebrew": "Homebrew", "archive utility": "归档实用工具（解压）", "archiveservice": "归档实用工具（解压）", "auhelperservice": "归档实用工具（解压）", "imovie": "iMovie", "garageband": "库乐队", "logic pro": "Logic Pro", "capture one": "Capture One", "photo booth": "Photo Booth", "quicktime player": "QuickTime 播放器", "photos": "“照片”", "mail": "“邮件”", "messages": "“信息”", "music": "“音乐”", "tv": "“视频”", "app store": "App Store", "preview": "预览", "safari": "Safari 浏览器", "airdrop": "隔空投送", "desktopserviceshelper": "访达",
	// Linux
	"apt": "系统更新和装软件", "apt-get": "系统更新和装软件", "dpkg": "系统更新和装软件", "dpkg-deb": "系统更新和装软件", "unattended-upgrade": "系统自动更新", "packagekitd": "系统更新和装软件", "dnf": "系统更新和装软件", "dnf5": "系统更新和装软件", "rpm": "系统更新和装软件", "pacman": "系统更新和装软件", "zypper": "系统更新和装软件",
	"snapd": "Snap 装软件", "flatpak": "Flatpak 装软件", "flatpak-system-helper": "Flatpak 装软件", "systemd-journald": "系统日志", "rsyslogd": "系统日志", "systemd-coredump": "崩溃记录", "dockerd": "Docker", "containerd": "Docker", "tracker-miner-fs-3": "文件搜索的索引", "localsearch-3": "文件搜索的索引", "baloo_file": "文件搜索的索引", "nautilus": "文件管理器", "dolphin": "文件管理器", "nemo": "文件管理器", "thunar": "文件管理器", "systemd": "Linux 系统",
	"dde-file-manager": "文件管理器", "peony": "文件管理器", "peony-qt-desktop": "桌面", "caja": "文件管理器", "pcmanfm": "文件管理器", "pcmanfm-qt": "文件管理器", "file-roller": "压缩和解压", "ark": "压缩和解压", "engrampa": "压缩和解压", "deepin-compressor": "压缩和解压",
	"tracker-extract-3": "文件搜索的索引", "localsearch-extractor-3": "文件搜索的索引", "baloo_file_extractor": "文件搜索的索引", "updatedb": "文件搜索的索引", "updatedb.plocate": "文件搜索的索引", "deepin-anything-server": "文件搜索的索引", "deepin-anything-daemon": "文件搜索的索引", "deepin-anything-index": "文件搜索的索引", "deepin-anything-extractor": "文件搜索的索引", "ukui-search": "文件搜索的索引", "ukui-search-service": "文件搜索的索引",
	"gnome-software": "软件商店", "plasma-discover": "软件商店", "snap-store": "软件商店", "deepin-app-store": "软件商店", "kylin-software-center": "软件商店", "aptd": "系统更新和装软件", "dnf5daemon-server": "系统更新和装软件", "rpm-ostree": "系统更新和装软件", "yay": "系统更新和装软件", "paru": "系统更新和装软件", "apt.systemd.daily": "系统自动更新", "update-manager": "系统自动更新", "lastore-daemon": "系统自动更新", "fwupd": "系统自动更新",
	"ll-cli": "玲珑装软件", "ll-package-manager": "玲珑装软件", "timeshift": "系统快照", "snapperd": "系统快照", "snapper": "系统快照", "duplicity": "备份", "deja-dup": "备份", "restic": "备份", "borg": "备份",
	"gnome-shell": "桌面", "plasmashell": "桌面", "kwin_wayland": "桌面", "dde-desktop": "桌面", "akonadiserver": "KDE 的邮件、日历和联系人", "evolution": "Evolution 邮件", "podman": "Podman", "buildkitd": "Docker", "containerd-shim-runc-v2": "Docker", "libvirtd": "虚拟机", "qemu-kvm": "虚拟机", "virtqemud": "虚拟机", "k3s": "Kubernetes 的镜像和数据", "kubelet": "Kubernetes 的镜像和数据",
	"mysqld": "MySQL 数据库", "mariadbd": "MariaDB 数据库", "postgres": "PostgreSQL 数据库", "mongod": "MongoDB 数据库", "redis-server": "Redis 数据库", "nginx": "这台电脑上的网站", "apache2": "这台电脑上的网站", "httpd": "这台电脑上的网站",
	"wineserver": "Wine", "wine64-preloader": "Wine", "wine-preloader": "Wine", "steam_osx": "Steam", "transmission-gtk": "Transmission 下载器", "aria2c": "aria2 下载器", "ffmpeg": "ffmpeg 转换视频", "handbrakecli": "HandBrake 转换视频",
}

// 推出来的前面带个记号，见 owner_unix.go
func programUnix(who string) string {
	if len(who) > 1 && strings.IndexByte("@?+-", who[0]) >= 0 {
		return likely(who)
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
var unixOpeners = map[string]bool{"systemd": true, "init": true, "gnome-shell": true, "plasmashell": true, "gnome-terminal-server": true, "gnome-terminal-": true, "konsole": true, "xterm": true, "kitty": true, "alacritty": true, "ptyxis": true, "ptyxis-agent": true, "kgx": true, "tmux": true, "screen": true, "login": true, "sshd": true, "sudo": true, "su": true, "pkexec": true, "gdm-session-worker": true, "sddm-helper": true, "dbus-daemon": true, "xfce4-terminal": true, "zsh": true, "fish": true, "dash": true, "bash": true, "sh": true,
	"launchd": true, "finder": true, "terminal": true, "iterm2": true, "iterm": true, "ghostty": true, "warp": true, "wezterm": true, "wezterm-gui": true, "hyper": true, "loginwindow": true, "script": true, "sshd-session": true,
	// 账本也会启动命令行工具（比如真机自测）。只在向上找时停下，自己写的仍算自己的。
	"cbill": true, "disk ledger": true}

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

const smallTools = "curl wget cp mv rm dd mkdir rmdir ln install touch cat tee tar gzip gunzip bzip2 xz zstd unzip zip 7z 7za cpio rsync ditto sed awk head tail split mktemp"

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
