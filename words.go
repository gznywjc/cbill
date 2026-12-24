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
//
// 只是想说“这个文件夹是某某软件的”，写到 names.go 里更省事；这里放要专门说明的，和能一键清理的。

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
	{`c:\windows\systemtemp`, "Windows 自己用的临时文件", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\serviceprofiles`, "Windows 后台服务的数据和缓存", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\fonts`, "电脑里装的字体", "别手动删，去“设置 → 个性化 → 字体”里卸载", "sys", "ok", ""},
	{`c:\windows\assembly`, "很多软件都要用的 .NET 运行库", "别删，删了很多软件会打不开", "sys", "ok", ""},
	{`c:\windows\microsoft.net`, "很多软件都要用的 .NET 运行库", "别删，删了很多软件会打不开", "sys", "ok", ""},
	{`c:\windows\minidump`, "蓝屏时留下的记录", "用来查蓝屏的原因，可以用系统自带的“磁盘清理”来清", "sys", "ok", ""},
	{`c:\windows\livekernelreports`, "硬件或驱动出错时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\prefetch`, "让软件打开得更快的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\panther`, "安装和升级 Windows 时的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\csc`, "网络文件夹在这台电脑上的副本", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\web`, "Windows 自带的壁纸", "正常，不用管", "sys", "ok", ""},
	{`c:\windows\system32\driverstore`, "硬件驱动的安装文件", "别手动删，删错了硬件会用不了", "sys", "ok", ""},
	{`c:\windows\system32\config`, "Windows 的设置都存在这里", "别动", "sys", "ok", ""},
	{`c:\windows\installer`, "软件的卸载和修复信息", "别删，删了以后软件会卸不掉", "sys", "ok", ""},
	{`c:\windows`, "Windows 系统本体", "别动", "sys", "ok", ""},
	{`c:\recovery`, "Windows 恢复环境", "别动", "sys", "ok", ""},
	{`c:\$winreagent`, "更新 Windows 恢复环境时用的文件", "正常，不用管", "sys", "ok", ""},
	{`c:\$sysreset`, "重置电脑时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\$getcurrent`, "升级 Windows 时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`c:\config.msi`, "安装软件时的临时文件", "装完会自己消失", "sys", "ok", ""},
	{`c:\programdata\microsoft\search`, "Windows 搜索的索引", "正常，不用管", "sys", "ok", ""},
	{`c:\programdata\microsoft\windows defender`, "Windows 安全中心的病毒库", "正常，不用管", "sys", "ok", ""},
	{`c:\programdata\microsoft\visualstudio`, "Visual Studio 的安装缓存", "卸载或修改 Visual Studio 时要用，别动", "app", "ok", ""},
	{`c:\programdata\microsoft\windows\wer`, "软件出错时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`\appdata\local\microsoft\windows\wer`, "软件出错时留下的记录", "正常，不用管", "sys", "ok", ""},
	{`\appdata\local\microsoft\windows\inetcache`, "Outlook 和老软件看网页留下的缓存", "正常，不用管", "sys", "ok", ""},
	{`\appdata\local\microsoft\windows\webcache`, "Windows 记网页缓存用的数据库", "正常，不用管", "sys", "ok", ""},
	{`\appdata\local\microsoft\windows\explorer`, "图片和文件的缩略图", "正常，不用管", "sys", "ok", ""},
	{`\appdata\local\microsoft\windows\fonts`, "你自己装的字体", "别手动删，去“设置 → 个性化 → 字体”里卸载", "sys", "ok", ""},
	{`\appdata\roaming\microsoft\windows\start menu`, "开始菜单里的快捷方式", "正常，不用管", "sys", "ok", ""},
	{`\appdata\roaming\microsoft\windows\recent`, "最近打开过哪些文件的记录", "正常，不用管", "sys", "ok", ""},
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
	{`\xwechat_files`, "微信的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\wechat files`, "微信的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\wxwork`, "企业微信的聊天记录和文件", "聊天记录和文件也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\tencent files`, "QQ 的聊天记录和文件", "聊天记录也在这里，删之前先进去看清楚", "data", "ask", ""},
	{`\appdata\roaming\kingsoft`, "WPS 的数据和备份", "里面有文档备份，删之前先进去看清楚", "data", "ok", ""},
	{`\appdata\local\anthropicclaude`, "Claude 桌面版的程序", "不用了可以直接卸载", "app", "ok", ""},
	{`\appdata\local\cbill`, "C 盘账本自己", "就是这个软件的记录", "app", "ok", ""},

	// 软件本体
	{`c:\program files\windowsapps`, "应用商店装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`\xboxgames`, "Xbox 游戏", "不玩了可以直接卸载", "app", "ask", ""},
	{`\steamapps`, "Steam 游戏", "不玩了可以直接卸载", "app", "ask", ""},

	// 你自己的文件
	{`\downloads`, "你下载的文件", "看完、装完的可以删，想留的建议搬到别的盘", "mine", "ask", ""},
	{`\desktop`, "桌面上的文件", "你自己决定", "mine", "ask", ""},
	{`\videos`, "你的视频", "你自己决定，大文件建议搬到别的盘", "mine", "ask", ""},
	{`\pictures`, "你的图片", "你自己决定", "mine", "ask", ""},
	{`\music`, "你的音乐", "你自己决定", "mine", "ask", ""},
	{`\documents`, "你的文档", "你自己决定；有些软件也把数据放在这里", "mine", "ask", ""},
	{`\saved games`, "游戏存档", "删了进度就没了，要留着", "data", "ok", ""},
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
	w, _ := look(bucket)
	return w
}

// 说明一个文件夹，要求有一条正好就是说它的。用在翻文件夹的时候，那里比账本里的位置更深
func explainHere(place string) (Word, bool) {
	w, whole := look(place)
	return w, whole && w.match != "" && (w.match[0] != '\\' || softSpot(strings.ToLower(place)))
}

// 两张表里都找一遍，谁写得更具体听谁的；一样具体时听词典的。whole：这条说的正好就是这个文件夹，不是它外面的哪一层
func look(place string) (w Word, whole bool) {
	place = strings.TrimSuffix(place, `\`)
	b := strings.ToLower(place) + `\`
	soft, end := softSpot(b), 0
	for _, x := range words {
		if soft && x.match[0] == '\\' && !strings.HasPrefix(x.match, `\appdata\`) { // 软件的数据里也会有叫 downloads、desktop 的，那不是你的
			continue
		}
		if e := matchEnd(b, x.match); e > 0 {
			w, end = x, e
			break
		}
	}
	n, e, at := nameOf(b)
	if at == 'L' && updater(b) != "" {
		n = nil
	}
	switch {
	case n != nil && e > end:
		end = e
		if w = n.word(at, end < len(b)-1); w.match == "" && at == 'F' { // 公司名下没听说过的，至少有个名字
			p := place[end+1:]
			if i := strings.IndexByte(p, '\\'); i >= 0 {
				p = p[:i]
			}
			w.what = spaced(p, "的程序")
		}
		return w, end == len(b)-1
	case end > 0:
	default:
		w = guessWord(place, at)
	}
	w.what, w.advice = tr(w.what), tr(w.advice)
	return w, end == len(b)-1
}

// m 是完整的几层文件夹名。对得上就返回它在 b 里到哪为止
func matchEnd(b, m string) int {
	if m[0] != '\\' {
		if len(b) > len(m) && b[:len(m)] == m && b[len(m)] == '\\' {
			return len(m)
		}
		return 0
	}
	if strings.HasPrefix(m, `\appdata\`) { // 只会紧跟在用户文件夹后面，不用满篇去找
		if b[0] == '~' {
			if e := matchEnd(b[2:], m[1:]); e > 0 {
				return e + 2
			}
		}
		return 0
	}
	for from := 0; ; {
		i := strings.Index(b[from:], m)
		if i < 0 {
			return 0
		}
		if from += i + len(m); b[from] == '\\' { // b 总是以 \ 结尾，不会越界
			return from
		}
	}
}

// 很多软件用同一套更新办法（electron-updater），都把下载的新版安装包放在 AppData\Local 的“名字-updater”里。返回那个名字
func updater(b string) string {
	b, _, _ = strings.Cut(strings.TrimPrefix(b, `~\appdata\local\`), `\`)
	if s, ok := strings.CutSuffix(b, "-updater"); ok {
		return s
	}
	return ""
}

// 不认识，但至少能从文件夹名说出是哪个软件的
func guessWord(place string, at byte) Word {
	p := strings.Split(place, `\`)
	i := map[byte]int{'F': 2, 'O': 3, 'A': 3, 'P': 2, 'K': 4, 'L': 3, 'R': 3, 'W': 3, 'U': 1}[at]
	if at == 'F' && p[0] == "~" { // Local\Programs 里的
		i = 4
	}
	if at == 'K' && p[0] != "~" { // ProgramData\Packages 里的
		i = 3
	}
	if i > 0 && len(p) > i {
		name, low := shortName(p[i]), strings.ToLower(p[i])
		switch at {
		case 'F':
			return Word{"", spaced(name, "的程序"), "不用了可以直接卸载", "app", "ok", ""}
		case 'O':
			return Word{"", spaced(name, "共用的程序文件"), "几个软件一起用的，别手动删", "app", "ok", ""}
		case 'K', 'A': // 发布者.名字_版本_编号，只要中间的名字
			name, _, _ = strings.Cut(p[i], "_")
			if _, s, ok := strings.Cut(name, "."); ok && s != "" {
				name = s
			}
			if at == 'A' {
				return Word{"", spaced(name, "的程序"), "不用了可以直接卸载", "app", "ok", ""}
			}
			return Word{"", spaced(name, "存的数据"), "卸载对应的软件时会一起清掉", "data", "ok", ""}
		case 'L':
			if s := updater(low + `\`); s != "" {
				name = name[:len(name)-len("-updater")]
				for _, r := range []string{`~\appdata\local\`, `~\appdata\roaming\`, `~\appdata\local\programs\`} {
					if n, e, _ := nameOf(r + s + `\`); n != nil && e == len(r)+len(s) {
						if name = n.zh; english.Load() {
							name = n.en
						}
						break
					}
				}
				return Word{"-updater", spaced(name, "更新时下载的安装包"), "可以删，下次更新会重新下载", "cache", "ask", ""}
			}
			if len(p) > i+1 && strings.EqualFold(p[i+1], "Saved") { // 虚幻引擎做的游戏都这么放
				return Word{"", spaced(name, "存的数据"), "多半是个游戏，存档也在这里，别手动删", "data", "ok", ""}
			}
		case 'W': // 多半是 公司\游戏，后一个名字才认得出来
			if len(p) > i+1 && !plainDir[strings.ToLower(p[i+1])] {
				name = p[i+1]
			}
			return Word{"", spaced(name, "存的数据"), "多半是游戏的存档，别手动删", "data", "ok", ""}
		case 'U':
			if low == ".cache" && len(p) > 2 {
				return Word{"", spaced(p[2], "存的缓存"), "多半能重新下载，拿不准就先别动", "model", "ask", ""}
			}
			if strings.HasPrefix(low, ".") && len(low) > 1 && low != ".cache" {
				return Word{"", spaced(p[i][1:], "存的数据"), "多半是开发工具或 AI 工具的，别手动删", "model", "ok", ""}
			}
		}
		if at != 'U' {
			return Word{"", spaced(name, "存的数据"), "软件自己的数据，别手动删", "data", "ok", ""}
		}
	}
	switch {
	case at == 'K':
		return Word{"packages", "应用商店软件的数据", "卸载对应的软件时会一起清掉", "data", "ok", ""}
	case at == 'C' && len(p) > 1 && strings.HasPrefix(strings.ToLower(p[1]), "python"):
		return Word{"", "Python 和它装的包", "不用这个 Python 了，可以整个卸载", "model", "ask", ""}
	}
	return Word{"", "还没认出来的位置", "不确定是什么，先别动", "unk", "unk", ""}
}

// 看不出是哪个软件的文件夹名
var plainDir = map[string]bool{"cache": true, "caches": true, "logs": true, "log": true, "config": true, "data": true, "temp": true, "unity": true, "saved": true, "webcache": true, "user data": true, "update": true, "common": true}

// 几家大公司的软件都装在同一个公司文件夹里，要多看一层才知道是哪个
func isMaker(dir string) bool {
	switch strings.ToLower(dir) {
	case "tencent", "bytedance", "alibaba", "baidu", "netease", "kingsoft", "microsoft", "google", "adobe", "autodesk", "jetbrains", "nvidia corporation", "huawei", "lenovo", "asus",
		"epic games", "ea games", "electronic arts", "ubisoft", "common files":
		return true
	}
	return false
}

// 归类办法的版本。改了 Bucket 的分法就加一，旧存档会重新扫一遍，已经记下的流水还留着
const bucketRules = 1

// 归类位置：细到能看出用途，又不至于一堆零碎；同时隐去用户名
func Bucket(path string) string {
	p := strings.Split(path, `\`)
	dirs := p[:len(p)-1] // 去掉文件名
	if len(dirs) < 2 {   // 直接放在 C 盘根目录的文件，如虚拟内存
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
		case "programdata", "program files", "program files (x86)":
			if len(rest) > 1 && isMaker(rest[1]) {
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
