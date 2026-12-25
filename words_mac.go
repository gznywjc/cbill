package main

import "strings"

// Mac 上的词典和清理规则。写法和 words.go、clean.go 一样：~ 是用户文件夹，c:\ 是硬盘最外层。
// 欢迎补充，只写确实知道的。

var macWords = []Word{
	// 系统
	{`c:\system`, "macOS 系统本体", "别动", "sys", "ok", ""},
	{`c:\library\developer\commandlinetools`, "苹果的命令行开发工具", "不写代码可以删，再用会提示重新安装", "model", "ok", ""},
	{`c:\library\developer\coresimulator`, "iOS 模拟器用的系统", "不做苹果开发用不上；要删，在 Xcode 的设置里删最稳妥", "model", "ok", ""},
	{`c:\library\updates`, "macOS 更新下载的文件", "更新完会自己消失", "sys", "ok", ""},
	{`c:\library\audio`, "库乐队和 Logic 的音色和乐段", "不做音乐用不上，可以在库乐队里管理", "data", "ok", ""},
	{`c:\library\application support\garageband`, "库乐队的音色和课程", "不做音乐用不上，可以在库乐队里管理", "data", "ok", ""},
	{`c:\library\application support\logic`, "Logic 的音色", "不做音乐用不上，可以在 Logic 里管理", "data", "ok", ""},
	{`c:\library`, "几个用户和软件共用的数据", "别动", "sys", "ok", ""},
	{`c:\private\var\folders`, "系统和软件正在用的临时文件", "重启以后会自己清掉一些", "sys", "ok", ""},
	{`c:\private\var\vm`, "macOS 的虚拟内存和休眠文件", "内存紧张时会变大，重启后通常会缩回去", "sys", "ok", ""},
	{`c:\private\tmp`, "临时文件", "重启以后会自己消失", "sys", "ok", ""},
	{`c:\private\var\log`, "macOS 的日志", "正常，不用管", "sys", "ok", ""},
	{`c:\private`, "macOS 自己用的数据", "正常，不用管", "sys", "ok", ""},
	{`c:\opt\homebrew`, "Homebrew 装的软件", "别手动删，用 Homebrew 自己的办法卸载", "app", "ok", ""},
	{`c:\usr\local`, "Homebrew 和开发工具装的软件", "别手动删，用它们自己的办法卸载", "app", "ok", ""},
	{`c:\usr`, "macOS 系统本体", "别动", "sys", "ok", ""},
	{`c:\bin`, "macOS 系统本体", "别动", "sys", "ok", ""},
	{`c:\sbin`, "macOS 系统本体", "别动", "sys", "ok", ""},
	{`c:\cores`, "软件崩溃时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\applications\utilities`, "macOS 自带的工具", "别动", "sys", "ok", ""},

	// 你自己的文件
	{`~\.trash`, "废纸篓", "清空以后，空间才会真正回来", "mine", "ask", "trash"},
	{`~\downloads`, "你下载的文件", "看完、装完的可以删，想留的建议挪到移动硬盘", "mine", "ask", ""},
	{`~\desktop`, "桌面上的文件", "你自己决定", "mine", "ask", ""},
	{`~\documents`, "你的文档", "你自己决定；有些软件也把数据放在这里", "mine", "ask", ""},
	{`~\pictures\photos library.photoslibrary`, "“照片”里的照片和视频", "想腾地方，可以在“照片”的设置里打开“优化 Mac 储存空间”", "mine", "ok", ""},
	{`~\pictures`, "你的图片", "你自己决定", "mine", "ask", ""},
	{`~\movies\jianyingpro`, "剪映的草稿和缓存", "草稿也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`~\movies\capcut`, "剪映国际版（CapCut）的草稿和缓存", "草稿也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`~\movies\tv`, "“视频”里下载的影片", "看完的可以在“视频”里删掉下载", "mine", "ask", ""},
	{`~\movies`, "你的视频", "你自己决定，大文件建议挪到移动硬盘", "mine", "ask", ""},
	{`~\music\music`, "“音乐”里的歌", "可以在“音乐”里删掉下载", "mine", "ask", ""},
	{`~\music\garageband`, "库乐队的工程", "你自己决定", "mine", "ask", ""},
	{`~\music`, "你的音乐", "你自己决定", "mine", "ask", ""},
	{`~\applications`, "装在你自己名下的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`~\parallels`, "Parallels 的虚拟机", "里面是一整套系统，删了就全没了", "model", "ask", ""},
	{`~\virtual machines.localized`, "VMware 的虚拟机", "里面是一整套系统，删了就全没了", "model", "ask", ""},

	{`~\library\application support\cbill`, "硬盘账本自己的记录", "正常，不用管", "data", "ok", ""},

	// 网盘和手机
	{`~\library\mobile documents`, "iCloud 云盘里的文件", "和 iCloud 同步，删了别的设备上也会没有", "mine", "ask", ""},
	{`~\library\cloudstorage`, "网盘同步的文件", "和网盘同步，删了别的设备上也会没有", "mine", "ask", ""},
	{`~\library\application support\mobilesync`, "iPhone 和 iPad 的备份", "手机里的照片和聊天记录可能只备份在这里，确定不要了再删", "data", "ask", ""},
	{`~\library\itunes\iphone software updates`, "iPhone 的系统更新包", "更新完就用不上了，可以清", "cache", "clean", "ipsw"},

	// macOS 自己的软件
	{`~\library\messages`, "“信息”里的聊天记录和图片", "想腾地方，在“信息”里删对话", "data", "ok", ""},
	{`~\library\mail`, "“邮件”里的邮件和附件", "想腾地方，在“邮件”里删", "data", "ok", ""},
	{`~\library\safari`, "Safari 的书签和浏览记录", "别手动删", "data", "ok", ""},
	{`~\library\photos`, "“照片”用的数据", "正常，不用管", "data", "ok", ""},
	{`~\library\metadata`, "聚焦搜索的索引", "正常，不用管", "sys", "ok", ""},
	{`~\library\biome`, "macOS 自己用的数据", "正常，不用管", "sys", "ok", ""},
	{`~\library\application support\com.apple.wallpaper`, "动态墙纸的视频", "在系统设置里换成普通墙纸，过些天会自己清掉", "sys", "ok", ""},
	{`~\library\containers\com.apple.mediaanalysisd`, "照片识别用的缓存", "正常，不用管", "sys", "ok", ""},
	{`~\library\group containers\group.com.apple.notes`, "备忘录", "别手动删，在“备忘录”里删", "data", "ok", ""},
	{`~\library\containers\com.apple.podcasts`, "播客下载的节目", "听完的可以在“播客”里删掉下载", "data", "ok", ""},
	{`~\library\group containers\243lu875e5.groups.com.apple.podcasts`, "播客下载的节目", "听完的可以在“播客”里删掉下载", "data", "ok", ""},

	// 开发
	{`~\library\developer\xcode\deriveddata`, "Xcode 编译时的中间文件", "可以清，下次编译会重新生成", "cache", "clean", "xcode"},
	{`~\library\developer\xcode\ios devicesupport`, "连过的 iPhone 的调试文件", "可以清，再连上手机会重新生成", "cache", "clean", "devsupport"},
	{`~\library\developer\xcode\archives`, "Xcode 打包好的 App", "已经上架、不用再查问题的可以删", "model", "ask", ""},
	{`~\library\developer\coresimulator\devices`, "iOS 模拟器", "不用的模拟器可以删，在 Xcode 的设置里删最稳妥", "model", "ask", ""},
	{`~\library\developer`, "Xcode 存的数据", "不做苹果开发可以删", "model", "ask", ""},
	{`~\library\android\sdk`, "安卓开发工具", "不做安卓开发可以删，再用要重新下载", "model", "ask", ""},
	{`~\library\containers\com.docker.docker`, "Docker 的镜像和容器", "镜像和容器都在一个大文件里，删了就全没了", "model", "ask", ""},
	{`~\library\group containers\group.com.docker`, "Docker 的设置", "别手动删", "model", "ok", ""},
	{`~\library\pnpm`, "pnpm 留下的依赖", "几个项目共用的，别手动删", "model", "ok", ""},
	{`~\library\caches\ms-playwright`, "自动化工具用的浏览器", "不做网页自动化可以删，再用会重新下载", "model", "ask", ""},
	{`~\library\caches\jetbrains`, "JetBrains 编辑器的索引", "索引会重新建，但改代码的本地历史也在里面，删了就没了", "cache", "ask", ""},
}

// 软件的编号 → 名字。装在电脑上的会自动认，这里写的是：中文名更好认的，和需要专门提醒的
var byID = map[string]soft{
	"com.tencent.xinwechat": {"微信", "WeChat", "chat"}, "com.tencent.wework": {"企业微信", "WeCom", "chat"}, "com.tencent.weworkmac": {"企业微信", "WeCom", "chat"}, "com.tencent.qq": {"QQ", "QQ", "chat"}, "com.tencent.qqmusicmac": {"QQ 音乐", "QQ Music", "tidy"}, "com.tencent.meeting": {"腾讯会议", "Tencent Meeting", ""}, "com.tencent.tenvideo": {"腾讯视频", "Tencent Video", "tidy"},
	"com.alibaba.dingtalkmac": {"钉钉", "DingTalk", "chat"}, "com.electron.lark": {"飞书", "Feishu", "chat"}, "com.bytedance.macos.feishu": {"飞书", "Feishu", "chat"}, "com.netease.163music": {"网易云音乐", "NetEase Cloud Music", "tidy"}, "com.baidu.baidunetdisk-mac": {"百度网盘", "Baidu Netdisk", ""}, "com.kingsoft.wpsoffice.mac": {"WPS", "WPS Office", "draft"},
	"com.lemon.lvpro": {"剪映专业版", "JianyingPro", "draft"}, "com.lemon.lvoverseas": {"剪映国际版（CapCut）", "CapCut", "draft"}, "com.bilibili.bilibilipc": {"哔哩哔哩", "Bilibili", "tidy"}, "com.sogou.inputmethod.sogou": {"搜狗输入法", "Sogou Input", "word"},
	"com.google.chrome": {"Chrome 浏览器", "Google Chrome", "web"}, "com.microsoft.edgemac": {"Edge 浏览器", "Microsoft Edge", "web"}, "org.mozilla.firefox": {"Firefox 浏览器", "Firefox", "web"}, "firefox": {"Firefox 浏览器", "Firefox", "web"}, "com.apple.safari": {"Safari 浏览器", "Safari", "web"}, "com.brave.browser": {"Brave 浏览器", "Brave", "web"}, "company.thebrowser.browser": {"Arc 浏览器", "Arc", "web"},
	"google chrome": {"Chrome 浏览器", "Google Chrome", "web"}, "microsoft edge": {"Edge 浏览器", "Microsoft Edge", "web"}, "brave browser": {"Brave 浏览器", "Brave", "web"}, "netease cloud music": {"网易云音乐", "NetEase Cloud Music", "tidy"},
	"chrome": {"Chrome 浏览器", "Google Chrome", "web"}, "google-chrome": {"Chrome 浏览器", "Google Chrome", "web"}, "chromium": {"Chromium 浏览器", "Chromium", "web"}, "microsoft-edge": {"Edge 浏览器", "Microsoft Edge", "web"}, "mozilla": {"Firefox 浏览器", "Firefox", "web"}, "org.mozilla.thunderbird": {"Thunderbird 邮件", "Thunderbird", "mail"},
	"com.microsoft.vscode": {"VS Code", "VS Code", ""}, "com.microsoft.word": {"Word", "Word", "draft"}, "com.microsoft.excel": {"Excel", "Excel", "draft"}, "com.microsoft.powerpoint": {"PowerPoint", "PowerPoint", "draft"}, "com.microsoft.outlook": {"Outlook", "Outlook", "mail"}, "com.microsoft.teams2": {"Teams", "Teams", "chat"}, "com.microsoft.onenote.mac": {"OneNote", "OneNote", "note"},
	"com.hnc.discord": {"Discord", "Discord", ""}, "com.tinyspeck.slackmacgap": {"Slack", "Slack", ""}, "us.zoom.xos": {"Zoom", "Zoom", "rec"}, "ru.keepcoder.telegram": {"Telegram", "Telegram", "chat"}, "org.telegram.desktop": {"Telegram", "Telegram", "chat"}, "net.whatsapp.whatsapp": {"WhatsApp", "WhatsApp", "chat"}, "com.spotify.client": {"Spotify", "Spotify", "tidy"}, "com.valvesoftware.steam": {"Steam", "Steam", "play"},
	"com.openai.chat": {"ChatGPT", "ChatGPT", "ask"}, "com.anthropic.claudefordesktop": {"Claude", "Claude", "ask"}, "com.todesktop.230313mzl4w4u92": {"Cursor", "Cursor", ""}, "md.obsidian": {"Obsidian", "Obsidian", "note"}, "notion.id": {"Notion", "Notion", "later"}, "com.parallels.desktop.console": {"Parallels Desktop", "Parallels Desktop", ""}, "com.apple.dt.xcode": {"Xcode", "Xcode", ""},
}

var macFixed = map[string]Note{
	`c:`:                             {Desc: "你的整块硬盘"},
	`c:\users`:                       {Desc: "每个用户自己的文件"},
	`c:\applications`:                {Desc: "软件安装的地方"},
	`c:\library`:                     {Desc: "几个用户和软件共用的数据"},
	`c:\library\application support`: {Desc: "几个用户共用的软件数据"},
	`c:\system`:                      {Desc: "macOS 系统本体"},
	`c:\volumes`:                     {Desc: "接在这台 Mac 上的磁盘"},
	`c:\private`:                     {Desc: "macOS 自己用的数据"},
	`~`:                              {Desc: "你的用户文件夹，桌面、下载、文稿都在里面"},
	`~\library`:                      {Desc: "软件存设置、数据和缓存的地方，占地方的大头常在这里"},
	`~\library\application support`:  {Desc: "软件存的设置和数据"},
	`~\library\caches`:               {Desc: "软件的缓存"},
	`~\library\containers`:           {Desc: "软件存的数据，每个软件一个文件夹"},
	`~\library\group containers`:     {Desc: "同一家公司的几个软件共用的数据"},
	`~\library\preferences`:          {Desc: "软件的设置"},
	`~\library\logs`:                 {Desc: "软件的日志"},
	`~\library\developer`:            {Desc: "Xcode 存的数据"},
	`~\library\cloudstorage`:         {Desc: "网盘同步的文件"},
	`~\.cache`:                       {Desc: "开发工具和 AI 工具下载的东西"},
	`~\applications`:                 {Desc: "装在你自己名下的软件"},
	`~\public`:                       {Desc: "同一个网络里的人能看到的共享文件夹"},
}

const quitFirst = "软件会重新生成，下次打开可能慢一点。正开着的软件会跳过"

var macRules = []CleanRule{
	{ID: "appcache", Name: "软件的缓存", Note: quitFirst, Dirs: []string{`%HOME%\Library\Caches\*`}, Unit: true, Say: "own"},
	{ID: "chrome", Name: "Chrome 的网页缓存", Note: webNote, App: "Chrome", Procs: []string{"google chrome"}, Dirs: []string{`%HOME%\Library\Caches\Google\Chrome`}, On: true},
	{ID: "edge", Name: "Edge 的网页缓存", Note: webNote, App: "Edge", Procs: []string{"microsoft edge"}, Dirs: []string{`%HOME%\Library\Caches\Microsoft Edge`}, On: true},
	{ID: "firefox", Name: "Firefox 的网页缓存", Note: webNote, App: "Firefox", Procs: []string{"firefox"}, Dirs: []string{`%HOME%\Library\Caches\Firefox`}, On: true},
	{ID: "logs", Name: "软件的日志", Note: "只清七天前的，没有影响", Dirs: []string{`%HOME%\Library\Logs`}, Older: 7 * day, On: true, Say: "own"},
	{ID: "ipsw", Name: "iPhone 的系统更新包", Note: "更新完就用不上了", Dirs: []string{`%HOME%\Library\iTunes\iPhone Software Updates`}, On: true, Say: "own"},
	{ID: "steam", Name: "Steam 商店的网页缓存", Note: "游戏和存档都不动", App: "Steam", Procs: []string{"steam_osx"}, Dirs: caches(`%HOME%\Library\Application Support\Steam\config\htmlcache`)},

	{ID: "xcode", Name: "Xcode 编译时的中间文件", Note: "下次编译会重新生成，要多等一会儿", App: "Xcode", Procs: []string{"xcode"}, Dirs: []string{`%HOME%\Library\Developer\Xcode\DerivedData`}, Dev: true, Say: "own"},
	{ID: "devsupport", Name: "连过的 iPhone 的调试文件", Note: "再连上手机会重新生成", App: "Xcode", Procs: []string{"xcode"}, Dirs: []string{`%HOME%\Library\Developer\Xcode\iOS DeviceSupport`}, Dev: true, Say: "own"},
	{ID: "brew", Name: "Homebrew 下载过的安装包", Note: "装好的软件不受影响", Dirs: []string{`%HOME%\Library\Caches\Homebrew`}, Dev: true, On: true},
	{ID: "pip", Name: "装 Python 包时留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\Library\Caches\pip`}, Dev: true, On: true},
	{ID: "uv", Name: "uv 留下的 Python 安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.cache\uv`}, Dev: true, On: true},
	{ID: "npm", Name: "npm 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.npm\_cacache`}, Dev: true, On: true},
	{ID: "yarn", Name: "Yarn 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\Library\Caches\Yarn`}, Dev: true, On: true},
	{ID: "pods", Name: "CocoaPods 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\Library\Caches\CocoaPods`}, Dev: true, On: true},
	{ID: "gobuild", Name: "Go 编译时的中间文件", Note: "下次编译会重新生成", Dirs: []string{`%HOME%\Library\Caches\go-build`}, Keep: []string{"fuzz"}, Dev: true, On: true}, // fuzz 是一点点试出来的，要重新跑很久

	{ID: "trash", Name: "废纸篓", Note: "里面是你删掉的文件，清空后找不回来", Tool: "trash", Say: "own"},
}

// 开发和 AI 工具的文件夹，三个系统上名字都一样
func sharedWords() (out []Word) {
	for _, w := range words {
		if strings.HasPrefix(w.match, `\.`) || has(`\node_modules \anaconda3 \miniconda3 \steamapps`, w.match) {
			out = append(out, w)
		}
	}
	return
}
