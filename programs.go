package main

import (
	"strings"
	"sync"
)

// 程序名词典：账单里“谁写的”。左边是任务管理器“详细信息”里的名字，全小写；右边是大家平时怎么叫它。
// 欢迎补充，只写确实知道的；有中文的，英文写在 english_who.go。这里没有的，直接显示程序名。

var programs = map[string]string{
	// Windows 自己
	"system": "Windows 系统", hostSvc: "Windows 系统服务", "explorer.exe": "你自己（文件资源管理器）", "dwm.exe": "Windows 桌面", "registry": "Windows 系统", "compactos.exe": "Windows 系统",
	"smss.exe": "Windows 系统", "csrss.exe": "Windows 系统", "wininit.exe": "Windows 系统", "winlogon.exe": "Windows 系统", "lsass.exe": "Windows 系统", "services.exe": "Windows 系统", "sihost.exe": "Windows 系统", "taskhostw.exe": "Windows 系统",
	"tiworker.exe": "Windows 更新", "trustedinstaller.exe": "Windows 更新", "wuauclt.exe": "Windows 更新", "usoclient.exe": "Windows 更新", "mousocoreworker.exe": "Windows 更新", "waasmedicagent.exe": "Windows 更新", "setuphost.exe": "Windows 更新", "dismhost.exe": "Windows 更新", "dism.exe": "Windows 更新",
	"msmpeng.exe": "Windows 安全中心", "mpcmdrun.exe": "Windows 安全中心", "nissrv.exe": "Windows 安全中心", "securityhealthservice.exe": "Windows 安全中心", "mpdefendercoreservice.exe": "Windows 安全中心",
	"searchindexer.exe": "Windows 搜索", "searchprotocolhost.exe": "Windows 搜索", "searchfilterhost.exe": "Windows 搜索", "searchhost.exe": "Windows 搜索", "searchapp.exe": "Windows 搜索", "wsearch.exe": "Windows 搜索",
	"startmenuexperiencehost.exe": "开始菜单", "shellexperiencehost.exe": "Windows 桌面", "widgets.exe": "Windows 小组件", "widgetservice.exe": "Windows 小组件", "systemsettings.exe": "Windows 设置", "taskmgr.exe": "任务管理器",
	"runtimebroker.exe": "Windows 组件", "backgroundtaskhost.exe": "Windows 组件", "applicationframehost.exe": "Windows 组件", "wmiprvse.exe": "Windows 组件", hostCOM: "Windows 组件", hostDLL: "Windows 组件", "regsvr32.exe": "Windows 组件",
	"compattelrunner.exe": "Windows 诊断记录", "werfault.exe": "Windows 错误报告", "wermgr.exe": "Windows 错误报告", "vssvc.exe": "系统还原", "srtasks.exe": "系统还原", "cleanmgr.exe": "磁盘清理", "defrag.exe": "Windows 磁盘整理", "spoolsv.exe": "打印服务",
	"mscorsvw.exe": "Windows 的 .NET 组件", "ngen.exe": "Windows 的 .NET 组件", "winstore.app.exe": "Windows 应用商店", "snippingtool.exe": "截图工具", "notepad.exe": "记事本", "mspaint.exe": "画图", "photos.exe": "照片", "phoneexperiencehost.exe": "手机连接",
	"vmmem": "WSL 或虚拟机", "vmwp.exe": "WSL 或虚拟机", "vmmemwsl": "WSL", "wslservice.exe": "WSL", "wsl.exe": "WSL", "wslhost.exe": "WSL",
	"msiexec.exe": "软件安装程序", "cbill.exe": "C 盘账本", "cbill-test.exe": "C 盘账本",

	// 聊天和办公
	"wechat.exe": "微信", "weixin.exe": "微信", "wechatappex.exe": "微信小程序", "wechatweb.exe": "微信", "wechatbrowser.exe": "微信", "wechatocr.exe": "微信", "wechatplayer.exe": "微信", "wechatutility.exe": "微信",
	"wxwork.exe": "企业微信", "wxworkweb.exe": "企业微信", "wxdrive.exe": "企业微信", "qq.exe": "QQ", "tim.exe": "TIM", "qqprotect.exe": "QQ",
	"dingtalk.exe": "钉钉", "feishu.exe": "飞书", "lark.exe": "Lark", "wemeetapp.exe": "腾讯会议", "foxmail.exe": "Foxmail", "zoom.exe": "Zoom", "teams.exe": "Teams", "ms-teams.exe": "Teams",
	"telegram.exe": "Telegram", "discord.exe": "Discord", "slack.exe": "Slack", "whatsapp.exe": "WhatsApp", "skype.exe": "Skype", "line.exe": "LINE", "aliim.exe": "阿里旺旺", "aliworkbench.exe": "千牛",
	"wps.exe": "WPS", "wpscloudsvr.exe": "WPS 云服务", "promecefpluginhost.exe": "WPS", "wpp.exe": "WPS 演示", "et.exe": "WPS 表格", "wpspdf.exe": "WPS PDF", "wpscenter.exe": "WPS", "ksolaunch.exe": "WPS",
	"winword.exe": "Word", "excel.exe": "Excel", "powerpnt.exe": "PowerPoint", "outlook.exe": "Outlook", "olk.exe": "Outlook", "onenote.exe": "OneNote", "msaccess.exe": "Access", "visio.exe": "Visio", "officeclicktorun.exe": "Office 更新", "officec2rclient.exe": "Office 更新",
	"acrobat.exe": "Adobe Acrobat", "acrord32.exe": "Adobe Acrobat", "notion.exe": "Notion", "obsidian.exe": "Obsidian", "typora.exe": "Typora", "xmind.exe": "XMind", "youdaodict.exe": "有道词典", "youdaonote.exe": "有道云笔记",

	// 浏览器
	"chrome.exe": "Chrome 浏览器", "googleupdate.exe": "Chrome 更新", "msedge.exe": "Edge 浏览器", "microsoftedgeupdate.exe": "Edge 更新", hostWeb: "软件内嵌的浏览器", "firefox.exe": "Firefox 浏览器", "brave.exe": "Brave 浏览器", "opera.exe": "Opera 浏览器", "vivaldi.exe": "Vivaldi 浏览器",
	"360se.exe": "360 安全浏览器", "360chrome.exe": "360 极速浏览器", "360chromex.exe": "360 极速浏览器", "qqbrowser.exe": "QQ 浏览器", "sogouexplorer.exe": "搜狗浏览器", "2345explorer.exe": "2345 浏览器", "ucbrowser.exe": "UC 浏览器", "maxthon.exe": "傲游浏览器", "quark.exe": "夸克", "iexplore.exe": "IE 浏览器",

	// 网盘和下载
	"baidunetdisk.exe": "百度网盘", "baidunetdiskhost.exe": "百度网盘", "yundetectservice.exe": "百度网盘", "adrive.exe": "阿里云盘", "quarkclouddrive.exe": "夸克网盘", "weiyun.exe": "腾讯微云", "nutstoreclient.exe": "坚果云", "115browser.exe": "115 浏览器",
	"onedrive.exe": "OneDrive", "onedrive.sync.service.exe": "OneDrive", "filecoauth.exe": "OneDrive", "dropbox.exe": "Dropbox", "googledrivefs.exe": "Google 云端硬盘", "icloudservices.exe": "iCloud", "iclouddrive.exe": "iCloud",
	"thunder.exe": "迅雷", "downloadsdkserver.exe": "迅雷", "idman.exe": "IDM 下载器", "qbittorrent.exe": "qBittorrent", "utorrent.exe": "uTorrent", "bitcomet.exe": "比特彗星", "motrix.exe": "Motrix", "fdm.exe": "Free Download Manager",

	// 影音和创作
	"jianyingpro.exe": "剪映", "capcut.exe": "CapCut", "bcut.exe": "必剪", "cloudmusic.exe": "网易云音乐", "qqmusic.exe": "QQ 音乐", "kugou.exe": "酷狗音乐", "kwmusic.exe": "酷我音乐", "spotify.exe": "Spotify", "itunes.exe": "iTunes", "applemusic.exe": "Apple Music",
	"qqlive.exe": "腾讯视频", "qyclient.exe": "爱奇艺", "youkudesktop.exe": "优酷", "哔哩哔哩.exe": "哔哩哔哩", "douyin.exe": "抖音", "potplayermini64.exe": "PotPlayer", "potplayermini.exe": "PotPlayer", "vlc.exe": "VLC", "mpc-hc64.exe": "MPC-HC",
	"obs64.exe": "OBS Studio", "bdcam.exe": "Bandicam", "photoshop.exe": "Photoshop", "adobe premiere pro.exe": "Premiere Pro", "afterfx.exe": "After Effects", "illustrator.exe": "Illustrator", "lightroom.exe": "Lightroom", "adobe media encoder.exe": "Adobe Media Encoder", "creative cloud.exe": "Adobe Creative Cloud",
	"resolve.exe": "DaVinci Resolve", "blender.exe": "Blender", "cinema 4d.exe": "Cinema 4D", "acad.exe": "AutoCAD", "figma.exe": "Figma", "unity.exe": "Unity", "unity hub.exe": "Unity Hub", "unrealeditor.exe": "虚幻引擎", "wallpaper32.exe": "Wallpaper Engine", "wallpaper64.exe": "Wallpaper Engine",

	// 游戏
	"steam.exe": "Steam", "steamservice.exe": "Steam", "steamwebhelper.exe": "Steam", "wegame.exe": "WeGame", "epicgameslauncher.exe": "Epic 游戏平台", "battle.net.exe": "暴雪战网", "eadesktop.exe": "EA", "origin.exe": "EA", "upc.exe": "Ubisoft Connect", "ubisoftconnect.exe": "Ubisoft Connect", "galaxyclient.exe": "GOG Galaxy",
	"riotclientservices.exe": "拳头游戏客户端", "leagueclient.exe": "英雄联盟", "league of legends.exe": "英雄联盟", "hyp.exe": "米哈游启动器", "yuanshen.exe": "原神", "genshinimpact.exe": "原神", "starrail.exe": "崩坏：星穹铁道", "hearthstone.exe": "炉石传说", "cs2.exe": "CS2", "dota2.exe": "Dota 2",
	"minecraft.exe": "我的世界", "minecraft.windows.exe": "我的世界", "minecraftlauncher.exe": "我的世界", "xboxpcapp.exe": "Xbox", "gamingservices.exe": "Xbox", "gamebar.exe": "Xbox Game Bar", "robloxplayerbeta.exe": "Roblox",
	"dnplayer.exe": "雷电模拟器", "ldvboxheadless.exe": "雷电模拟器", "nox.exe": "夜神模拟器", "mumuplayer.exe": "MuMu 模拟器", "hd-player.exe": "BlueStacks 模拟器",

	// 安全、远程和小工具
	"360tray.exe": "360 安全卫士", "360safe.exe": "360 安全卫士", "zhudongfangyu.exe": "360 安全卫士", "360sd.exe": "360 杀毒", "360zip.exe": "360 压缩", "hipstray.exe": "火绒", "hipsdaemon.exe": "火绒", "hipsmain.exe": "火绒", "usysdiag.exe": "火绒", "qqpctray.exe": "腾讯电脑管家", "qqpcrtp.exe": "腾讯电脑管家", "qqpcmgr.exe": "腾讯电脑管家",
	"kxetray.exe": "金山毒霸", "kxescore.exe": "金山毒霸", "avp.exe": "卡巴斯基", "avastsvc.exe": "Avast", "mbamservice.exe": "Malwarebytes", "lenovopcmanager.exe": "联想电脑管家", "alibabaprotect.exe": "阿里的安全组件",
	"todesk.exe": "ToDesk", "sunloginclient.exe": "向日葵", "teamviewer.exe": "TeamViewer", "anydesk.exe": "AnyDesk", "parsecd.exe": "Parsec",
	"7zfm.exe": "7-Zip", "7zg.exe": "7-Zip", "7z.exe": "7-Zip", "winrar.exe": "WinRAR", "bandizip.exe": "Bandizip", "haozip.exe": "好压", "everything.exe": "Everything", "utools.exe": "uTools", "snipaste.exe": "Snipaste", "sogoucloud.exe": "搜狗输入法", "geek.exe": "Geek Uninstaller",
	"nvcontainer.exe": "NVIDIA 显卡软件", "nvidia app.exe": "NVIDIA 显卡软件", "nvidia share.exe": "NVIDIA 显卡软件", "nvidia overlay.exe": "NVIDIA 显卡软件", "nvidia geforce experience.exe": "NVIDIA 显卡软件", "clash-verge.exe": "Clash Verge", "clash for windows.exe": "Clash for Windows", "v2rayn.exe": "v2rayN",
	"tdxw.exe": "通达信", "hexin.exe": "同花顺", "powertoys.exe": "PowerToys",

	// AI 和开发
	"claude.exe": "Claude", "chatgpt.exe": "ChatGPT", "doubao.exe": "豆包", "cherry studio.exe": "Cherry Studio", "ollama.exe": "Ollama", "ollama app.exe": "Ollama", "lm studio.exe": "LM Studio", "comfyui.exe": "ComfyUI",
	"code.exe": "VS Code", "cursor.exe": "Cursor", "trae.exe": "Trae", "trae cn.exe": "Trae", "windsurf.exe": "Windsurf", "devenv.exe": "Visual Studio", "idea64.exe": "IntelliJ IDEA", "pycharm64.exe": "PyCharm", "webstorm64.exe": "WebStorm", "goland64.exe": "GoLand", "clion64.exe": "CLion", "rider64.exe": "Rider", "datagrip64.exe": "DataGrip", "studio64.exe": "Android Studio",
	"wechatdevtools.exe": "微信开发者工具", "hbuilderx.exe": "HBuilderX", "sublime_text.exe": "Sublime Text", "notepad++.exe": "Notepad++", "docker desktop.exe": "Docker", "com.docker.backend.exe": "Docker", "dockerd.exe": "Docker", "qemu-system-x86_64.exe": "安卓模拟器或虚拟机", "vmware.exe": "VMware", "vmware-vmx.exe": "VMware", "virtualbox.exe": "VirtualBox", "virtualboxvm.exe": "VirtualBox",
	"python.exe": "Python", "pythonw.exe": "Python", "py.exe": "Python", "pip.exe": "pip", "uv.exe": "uv", "conda.exe": "Conda", "_conda.exe": "Conda", "node.exe": "Node.js", "bun.exe": "Bun", "deno.exe": "Deno", "java.exe": "Java", "javaw.exe": "Java", "dotnet.exe": ".NET", "msbuild.exe": "Visual Studio", "go.exe": "Go", "cargo.exe": "Rust", "rustc.exe": "Rust",
	"git.exe": "Git", "git-remote-https.exe": "Git", "bash.exe": "命令行", "sh.exe": "命令行", "cmd.exe": "命令行", "conhost.exe": "命令行", "openconsole.exe": "命令行", "windowsterminal.exe": "命令行", "powershell.exe": "PowerShell", "pwsh.exe": "PowerShell", "wscript.exe": "脚本", "cscript.exe": "脚本", "mshta.exe": "脚本", "curl.exe": "curl", "winget.exe": "winget",
}

// Windows 的服务在干什么。左边是服务名（服务管理器里“服务名称”那一栏），全小写。
// 没写在这里的，显示服务自己的名称。
var services = map[string]string{
	"wuauserv": "Windows 更新", "usosvc": "Windows 更新", "dosvc": "Windows 更新", "waasmedicsvc": "Windows 更新", "bits": "Windows 后台下载",
	"vss": "系统还原", "swprv": "系统还原", "sdrsvc": "Windows 备份", "fhsvc": "Windows 备份",
	"sysmain": "Windows 预读加速", "defragsvc": "Windows 磁盘整理", "storsvc": "Windows 存储管理",
	"diagtrack": "Windows 诊断记录", "dps": "Windows 诊断记录", "wdiservicehost": "Windows 诊断记录", "wdisystemhost": "Windows 诊断记录", "diagsvc": "Windows 诊断记录", "wersvc": "Windows 错误报告", "pcasvc": "Windows 兼容性助手",
	"wsearch": "Windows 搜索", "windefend": "Windows 安全中心", "wdnissvc": "Windows 安全中心", "wscsvc": "Windows 安全中心", "sense": "Windows 安全中心", "securityhealthservice": "Windows 安全中心", "mpssvc": "Windows 防火墙", "bfe": "Windows 防火墙",
	"eventlog": "Windows 系统日志", "winmgmt": "Windows 系统管理", "schedule": "Windows 计划任务", "cryptsvc": "Windows 签名检查",
	"appxsvc": "Windows 应用商店", "installservice": "Windows 应用商店", "clipsvc": "Windows 应用商店", "licensemanager": "Windows 应用商店", "pushtoinstall": "Windows 应用商店", "staterepository": "Windows 应用商店", "appreadiness": "Windows 应用商店",
	"dsmsvc": "Windows 驱动安装", "deviceinstall": "Windows 驱动安装", "fontcache": "Windows 字体", "themes": "Windows 桌面",
	"cdpsvc": "Windows 跨设备同步", "cdpusersvc": "Windows 跨设备同步", "onesyncsvc": "Windows 邮件和日历", "unistoresvc": "Windows 邮件和日历", "userdatasvc": "Windows 邮件和日历", "pimindexmaintenancesvc": "Windows 邮件和日历",
	"wpnservice": "Windows 通知", "wpnuserservice": "Windows 通知", "cbdhsvc": "Windows 剪贴板", "tokenbroker": "Windows 账户", "wlidsvc": "Windows 账户", "profsvc": "Windows 账户", "ngcsvc": "Windows 账户",
	"wlansvc": "Windows 网络", "dhcp": "Windows 网络", "dnscache": "Windows 网络", "nlasvc": "Windows 网络", "netprofm": "Windows 网络", "dusmsvc": "Windows 网络", "iphlpsvc": "Windows 网络",
	"xblgamesave": "Xbox", "xblauthmanager": "Xbox", "vmcompute": "WSL 或虚拟机", "hns": "WSL 或虚拟机", "lxssmanager": "WSL", "stisvc": "扫描仪和相机",
}

// who.go 里认得的工具，以及系统部件替谁干的活
var tools = map[string]string{
	"pip": "pip", "conda": "Conda", "jupyter": "Jupyter", "huggingface": "Hugging Face", "modelscope": "魔搭", "comfyui": "ComfyUI", "sdwebui": "Stable Diffusion", "playwright": "Playwright", "poetry": "Poetry", "yt-dlp": "yt-dlp",
	"npm": "npm", "yarn": "Yarn", "pnpm": "pnpm", "claude-code": "Claude Code", "codex": "Codex", "gemini-cli": "Gemini CLI", "vite": "Vite", "webpack": "webpack", "next": "Next.js",
	"gradle": "Gradle", "maven": "Maven", "minecraft": "我的世界", "schedule": "计划任务", "files": "复制、移动、删除文件", "thumbs": "缩略图",
}

// 系统里登记的服务名称，比如“打印后台处理程序”。只在 Windows 上有
var serviceTitle = func(name string) string { return "" }

var titles sync.Map // 服务名 → 名称，问过就记住

func titleOf(svc string) string {
	if s, ok := titles.Load(svc); ok {
		return s.(string)
	}
	s := serviceTitle(svc)
	if s == "" {
		s = svc
	}
	titles.Store(svc, s)
	return s
}

func Program(who string) string {
	if host, x, ok := strings.Cut(who, ":"); ok {
		return behind(host, x)
	}
	if n, ok := programs[strings.ToLower(who)]; ok {
		return tr(n)
	}
	if posix() {
		return programUnix(who)
	}
	if n, ok := strings.CutPrefix(who, "进程 "); ok {
		return tr("进程 ") + n
	}
	who = tr(who)
	return strings.TrimSuffix(strings.TrimSuffix(who, ".exe"), ".EXE")
}

// 壳和它在替谁干活，见 who.go
func behind(host, x string) string {
	if strings.EqualFold(host, hostSvc) {
		if n, ok := services[strings.ToLower(x)]; ok {
			return tr(n)
		}
		return trf("Windows 系统服务（%s）", titleOf(x))
	}
	h := Program(host)
	if exeName(x) == "" {
		n, ok := tools[x]
		if !ok {
			return h
		}
		return trf("%s（%s）", h, tr(n))
	}
	n := Program(x)
	if n == h {
		return h
	}
	if !english.Load() { // 中文和英文之间空一格
		if n[0] < 0x80 {
			n = " " + n
		}
		if n[len(n)-1] < 0x80 {
			n += " "
		}
	}
	return trf("%s（由%s启动）", h, n)
}
