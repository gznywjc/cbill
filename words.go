package main

import "strings"

// 翻译词典：把位置翻成人话。认不出就直说认不出，不猜。
//
// 欢迎补充。每一条：
//   match   位置里的一段，必须是完整的文件夹名，全小写；以 c:\ 开头表示必须在 C 盘最外层
//   what    这是什么，用不懂电脑的人也能看懂的话
//   advice  要不要管、怎么管
//   kind    归到哪一类：sys 系统 / app 软件本体 / cache 缓存 / data 软件存的数据 / model 模型和开发环境 / mine 你自己的文件
//   verdict clean 能清 / ask 你自己决定 / ok 不用管
//   clean   能一键清理时，对应 clean.go 里的规则名
// 从上往下匹配，先写具体的，再写笼统的。

type Word struct{ match, what, advice, kind, verdict, clean string }

var words = []Word{
	// 系统
	{`\pagefile.sys`, "Windows 的虚拟内存", "内存紧张时会变大，重启后通常会缩回去", "sys", "ok", ""},
	{`\swapfile.sys`, "Windows 的虚拟内存", "内存紧张时会变大，重启后通常会缩回去", "sys", "ok", ""},
	{`\hiberfil.sys`, "休眠和快速启动用的文件", "正常，不用管", "sys", "ok", ""},
	{`\system volume information`, "系统还原点", "系统出问题时靠它恢复，旧的会自动清掉", "sys", "ok", ""},
	{`\$recycle.bin`, "回收站", "清空以后，空间才会真正回来", "mine", "ask", "recycle"},
	{`\$windows.~bt`, "Windows 大版本更新的安装文件", "更新完会自己消失", "sys", "ok", ""},
	{`\$windows.~ws`, "Windows 大版本更新的安装文件", "更新完会自己消失", "sys", "ok", ""},
	{`c:\esd`, "Windows 大版本更新的安装文件", "更新完会自己消失", "sys", "ok", ""},
	{`c:\windows.old`, "升级前的旧 Windows", "留着用来退回旧版，升级十天后系统会自己删掉", "sys", "ask", ""},
	{`c:\windows\softwaredistribution`, "Windows 更新下载的文件", "系统会自己清理", "sys", "ok", ""},
	{`c:\windows\temp`, "软件用过的临时文件", "三天前的可以清", "cache", "clean", "temp"},
	{`c:\windows\winsxs`, "Windows 系统本体", "别动", "sys", "ok", ""},
	{`c:\windows\logs`, "Windows 日志", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\installer`, "软件的卸载和修复信息", "别删，删了以后软件会卸不掉", "sys", "ok", ""},
	{`c:\windows`, "Windows 系统本体", "别动", "sys", "ok", ""},
	{`c:\recovery`, "Windows 恢复环境", "别动", "sys", "ok", ""},
	{`c:\programdata\microsoft\search`, "Windows 搜索的索引", "正常，不用管", "sys", "ok", ""},
	{`c:\programdata\microsoft\windows defender`, "Windows 安全中心的病毒库", "正常，不用管", "sys", "ok", ""},
	{`c:\programdata\microsoft\visualstudio`, "Visual Studio 的安装缓存", "卸载或修改 Visual Studio 时要用，别动", "app", "ok", ""},
	{`c:\programdata\usoshared`, "Windows 更新的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\programdata\package cache`, "软件的卸载和修复信息", "别删，删了以后软件会卸不掉", "sys", "ok", ""},

	// 能清的缓存
	{`\appdata\local\temp`, "软件用过的临时文件", "三天前的可以清", "cache", "clean", "temp"},
	{`\appdata\local\pip`, "装 Python 包时留下的安装包", "可以清，下次安装会重新下载", "cache", "clean", "pip"},
	{`\appdata\local\uv`, "uv 留下的 Python 安装包", "可以清，下次安装会重新下载", "cache", "clean", "uv"},
	{`\appdata\local\npm-cache`, "npm 留下的安装包", "可以清，下次安装会重新下载", "cache", "clean", "npm"},
	{`\appdata\local\nvidia\dxcache`, "显卡的画面加速文件", "平时不用管；空间紧张时可以清，下次进游戏会慢一会儿", "cache", "ok", "shader"},
	{`\appdata\local\nvidia\glcache`, "显卡的画面加速文件", "平时不用管；空间紧张时可以清，下次进游戏会慢一会儿", "cache", "ok", "shader"},
	{`\appdata\local\d3dscache`, "显卡的画面加速文件", "平时不用管；空间紧张时可以清，下次进游戏会慢一会儿", "cache", "ok", "shader"},
	{`\appdata\local\crashdumps`, "软件崩溃时留下的记录", "可以清", "cache", "clean", "dump"},

	// 模型和开发环境
	{`\.cache\huggingface`, "Hugging Face 的模型和数据集", "不用的可以删，常用的建议搬到别的盘", "model", "ask", ""},
	{`\.cache\modelscope`, "魔搭的模型和数据集", "不用的可以删，常用的建议搬到别的盘", "model", "ask", ""},
	{`\.modelscope`, "魔搭的模型和数据集", "不用的可以删，常用的建议搬到别的盘", "model", "ask", ""},
	{`\.cache\whisper`, "Whisper 语音模型", "不用了可以删，再用会重新下载", "model", "ask", ""},
	{`\.cache\torch`, "PyTorch 下载的模型", "不用了可以删，再用会重新下载", "model", "ask", ""},
	{`\.ollama`, "Ollama 的本地模型", "不用的模型可以删，再用会重新下载", "model", "ask", ""},
	{`\.paddleocr`, "PaddleOCR 的模型", "不用了可以删，再用会重新下载", "model", "ask", ""},
	{`\.keras`, "Keras 的模型和数据集", "不用了可以删，再用会重新下载", "model", "ask", ""},
	{`\.cache\puppeteer`, "自动化工具用的浏览器", "不做网页自动化可以删，再用会重新下载", "model", "ask", ""},
	{`\appdata\local\ms-playwright`, "自动化工具用的浏览器", "不做网页自动化可以删，再用会重新下载", "model", "ask", ""},
	{`\appdata\local\pypoetry`, "Poetry 的缓存和虚拟环境", "别整个删，里面可能有正在用的虚拟环境", "model", "ok", ""},
	{`\.conda`, "Conda 的 Python 环境", "不用的环境可以进去删掉", "model", "ask", ""},
	{`\anaconda3`, "Conda 的 Python 环境", "不用的环境可以进去删掉", "model", "ask", ""},
	{`\miniconda3`, "Conda 的 Python 环境", "不用的环境可以进去删掉", "model", "ask", ""},
	{`\.gradle`, "Gradle 的安卓和 Java 依赖", "不做开发可以删，再用会重新下载", "model", "ask", ""},
	{`\.m2`, "Maven 的 Java 依赖", "不做开发可以删，再用会重新下载", "model", "ask", ""},
	{`\.android`, "安卓模拟器和开发文件", "不用的模拟器可以进去删掉", "model", "ask", ""},
	{`\.rustup`, "Rust 开发工具", "不写 Rust 可以删，再用要重新安装", "model", "ask", ""},
	{`\.cargo`, "Rust 开发工具", "不写 Rust 可以删，再用要重新安装", "model", "ask", ""},
	{`\.bun`, "Bun 的依赖缓存", "不用了可以删", "model", "ask", ""},
	{`\.npm`, "npm 留下的安装包", "不用了可以删", "model", "ask", ""},
	{`\node_modules`, "前端项目的依赖", "项目不用了可以删，再用要重新安装", "model", "ask", ""},
	{`\appdata\local\wsl`, "WSL 里的 Linux 系统", "里面是一整套 Linux 系统，删了就全没了", "model", "ok", ""},
	{`\appdata\local\docker`, "Docker 的镜像和容器", "镜像和容器都在一个大文件里，删了就全没了", "model", "ask", ""},
	{`\.vscode`, "代码编辑器的插件", "不用的插件可以在编辑器里卸载", "model", "ok", ""},
	{`\.cursor`, "代码编辑器的插件", "不用的插件可以在编辑器里卸载", "model", "ok", ""},
	{`\.trae`, "代码编辑器的插件", "不用的插件可以在编辑器里卸载", "model", "ok", ""},
	{`\appdata\roaming\code`, "代码编辑器的设置和缓存", "别手动删", "model", "ok", ""},
	{`\appdata\roaming\cursor`, "代码编辑器的设置和缓存", "别手动删", "model", "ok", ""},
	{`\appdata\roaming\trae`, "代码编辑器的设置和缓存", "别手动删", "model", "ok", ""},

	// 软件存的数据
	{`\appdata\local\jianyingpro\apps`, "剪映的程序", "更新后旧版本可能还留着", "app", "ok", ""},
	{`\appdata\local\jianyingpro`, "剪映的草稿和缓存", "草稿也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`\appdata\roaming\tencent\wxwork`, "企业微信的数据", "聊天记录和文件也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`\appdata\roaming\tencent\wegame`, "WeGame 的数据", "不玩了可以直接卸载 WeGame", "data", "ok", ""},
	{`\appdata\roaming\tencent\wechat`, "微信的数据", "聊天记录也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`\appdata\roaming\tencent\xwechat`, "微信的数据", "聊天记录也在这里，删之前先进去看清楚", "data", "ok", ""},
	{`\xwechat_files`, "微信的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\wechat files`, "微信的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\wxwork`, "企业微信的聊天记录和文件", "聊天记录和文件也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\tencent files`, "QQ 的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\appdata\roaming\tencent`, "腾讯软件的数据", "软件自己的数据，可以先进去看看是哪个", "data", "ok", ""},
	{`\appdata\local\google`, "Chrome 浏览器的数据", "网页缓存、密码和登录状态都在这里，别整个删", "data", "ok", ""},
	{`\appdata\local\microsoft\edge`, "Edge 浏览器的数据", "网页缓存、密码和登录状态都在这里，别整个删", "data", "ok", ""},
	{`\appdata\local\microsoft`, "Windows 和 Office 的数据", "正常，不用管", "data", "ok", ""},
	{`\appdata\local\packages`, "应用商店软件的数据", "卸载对应的软件时会一起清掉", "data", "ok", ""},
	{`\appdata\roaming\kingsoft`, "WPS 的数据和备份", "里面有文档备份，删之前先进去看清楚", "data", "ok", ""},
	{`\appdata\roaming\claude`, "Claude 桌面版的数据", "别手动删", "data", "ok", ""},
	{`\appdata\local\anthropicclaude`, "Claude 桌面版的程序", "不用了可以直接卸载", "app", "ok", ""},
	{`\appdata\local\cbill`, "C 盘账本自己", "就是这个软件的记录", "app", "ok", ""},

	// 软件本体
	{`\windowsapps`, "应用商店装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`\xboxgames`, "Xbox 游戏", "不玩了可以直接卸载", "app", "ask", ""},
	{`\steamapps`, "Steam 游戏", "不玩了可以直接卸载", "app", "ask", ""},

	// 你自己的文件
	{`\downloads`, "你下载的文件", "看完、装完的可以删，想留的建议搬到别的盘", "mine", "ask", ""},
	{`\desktop`, "桌面上的文件", "你自己决定", "mine", "ask", ""},
	{`\videos`, "你的视频", "你自己决定，大文件建议搬到别的盘", "mine", "ask", ""},
	{`\pictures`, "你的图片", "你自己决定", "mine", "ask", ""},
	{`\music`, "你的音乐", "你自己决定", "mine", "ask", ""},
	{`\documents`, "你的文档", "你自己决定；有些软件也把数据放在这里", "mine", "ask", ""},
	{`\onedrive`, "OneDrive 同步的文件", "同步的文件，删了云端也会一起删", "mine", "ask", ""},
}

var kinds = []struct{ ID, Name string }{
	{"sys", "Windows 系统"}, {"app", "软件和游戏"}, {"data", "软件存的数据"}, {"model", "模型和开发环境"},
	{"cache", "能清的缓存"}, {"mine", "你自己的文件"}, {"unk", "还没认出来"},
}

// 英文名后面接中文时空一格
func spaced(name, tail string) string {
	if tail = tr(tail); len(name) > 0 && name[len(name)-1] < 0x80 || english.Load() {
		return name + " " + tail
	}
	return name + tail
}

func Explain(bucket string) Word {
	b := strings.TrimSuffix(strings.ToLower(bucket), `\`) + `\`
	for _, w := range words {
		if m := w.match + `\`; strings.HasPrefix(b, m) || m[0] == '\\' && strings.Contains(b, m) {
			w.what, w.advice = tr(w.what), tr(w.advice)
			return w
		}
	}
	w := guessWord(bucket)
	w.what, w.advice = tr(w.what), tr(w.advice)
	return w
}

func guessWord(bucket string) Word {
	// 不认识，但至少能说出是哪个软件的
	p := strings.Split(strings.TrimSuffix(bucket, `\`), `\`)
	if len(p) >= 2 {
		switch low := strings.ToLower(p[1]); {
		case low == "program files" || low == "program files (x86)":
			if len(p) > 2 {
				return Word{"", spaced(p[2], "的程序"), "不用了可以直接卸载", "app", "ok", ""}
			}
		case p[0] != "~" && strings.HasPrefix(low, "python"):
			return Word{"", "Python 和它装的包", "不用这个 Python 了，可以整个卸载", "model", "ask", ""}
		case low == "appdata" && len(p) > 4 && strings.EqualFold(p[3], "Programs"):
			return Word{"", spaced(p[4], "的程序"), "不用了可以直接卸载", "app", "ok", ""}
		case low == "programdata" && len(p) > 2:
			return Word{"", spaced(p[2], "存的数据"), "软件自己的数据，别手动删", "data", "ok", ""}
		case low == "appdata" && len(p) > 3:
			return Word{"", spaced(p[3], "存的数据"), "软件自己的数据，别手动删", "data", "ok", ""}
		}
	}
	return Word{"", "还没认出来的位置", "不确定是什么，先别动", "unk", "unk", ""}
}

// 归类位置：细到能看出用途，又不至于一堆零碎；同时隐去用户名
func Bucket(path string) string {
	p := strings.Split(path, `\`)
	dirs := p[:len(p)-1] // 去掉文件名
	if len(dirs) == 1 {  // 直接放在 C 盘根目录的文件，如虚拟内存
		return path
	}
	pre, rest := dirs[0], dirs[1:]
	if len(rest) >= 2 && strings.EqualFold(rest[0], "Users") {
		pre, rest = "~", rest[2:]
	}
	n := 2
	if len(rest) > 0 {
		switch strings.ToLower(rest[0]) {
		case "appdata":
			n = 4
			if len(rest) > 2 && strings.EqualFold(rest[2], "Temp") {
				n = 3
			}
		case "programdata":
			if len(rest) > 1 && strings.EqualFold(rest[1], "Microsoft") {
				n = 3
			}
		case "downloads", "desktop", "videos", "pictures", "music", "onedrive", "$recycle.bin", "system volume information":
			n = 1
		}
	}
	if len(rest) > n {
		rest = rest[:n]
	}
	return pre + `\` + strings.Join(append(rest[:len(rest):len(rest)], ""), `\`)
}

var programs = map[string]string{
	"system": "Windows 系统", "svchost.exe": "Windows 系统服务", "explorer.exe": "你自己（文件资源管理器）",
	"tiworker.exe": "Windows 更新", "trustedinstaller.exe": "Windows 更新", "msiexec.exe": "软件安装程序",
	"chrome.exe": "Chrome 浏览器", "msedge.exe": "Edge 浏览器", "msedgewebview2.exe": "软件内嵌的浏览器", "msmpeng.exe": "Windows 安全中心",
	"jianyingpro.exe": "剪映", "wxwork.exe": "企业微信", "wechat.exe": "微信", "weixin.exe": "微信", "wechatappex.exe": "微信小程序",
	"qq.exe": "QQ", "wps.exe": "WPS", "wpscloudsvr.exe": "WPS 云服务", "promecefpluginhost.exe": "WPS", "wpp.exe": "WPS 演示", "et.exe": "WPS 表格", "searchindexer.exe": "Windows 搜索", "searchprotocolhost.exe": "Windows 搜索",
	"dwm.exe": "Windows 桌面", "vmmem": "WSL 或虚拟机", "vmmemwsl": "WSL", "vmwp.exe": "WSL 或虚拟机",
	"python.exe": "Python", "pythonw.exe": "Python", "pip.exe": "pip", "uv.exe": "uv", "node.exe": "Node.js", "git.exe": "Git",
	"code.exe": "VS Code", "cursor.exe": "Cursor", "powershell.exe": "PowerShell", "pwsh.exe": "PowerShell", "cmd.exe": "命令行",
	"claude.exe": "Claude", "steam.exe": "Steam", "compactos.exe": "Windows 系统", "wsearch.exe": "Windows 搜索",
}

func Program(who string) string {
	if n, ok := programs[strings.ToLower(who)]; ok {
		return tr(n)
	}
	if n, ok := strings.CutPrefix(who, "进程 "); ok {
		return tr("进程 ") + n
	}
	who = tr(who)
	return strings.TrimSuffix(strings.TrimSuffix(who, ".exe"), ".EXE")
}
