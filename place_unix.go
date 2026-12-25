package main

import (
	"regexp"
	"strings"
	"sync"
)

// Mac 和 Linux 上，一个位置怎么归类、是什么、能不能删。
// 词典本身在 words_mac.go 和 words_linux.go；这里不带编译条件，三个系统上都能跑测试。

// 看起来是文件夹、其实是一整个东西的：不能进去单独挑文件删
var packed = map[string]string{
	".app": "应用程序", ".photoslibrary": "照片图库，你的照片和视频都在里面", ".fcpbundle": "Final Cut Pro 的资源库，剪辑的工程和素材都在里面", ".imovielibrary": "iMovie 的资源库，剪辑的工程和素材都在里面",
	".band": "库乐队的工程", ".logicx": "Logic 的工程", ".musiclibrary": "音乐资料库", ".tvlibrary": "视频资料库", ".sparsebundle": "磁盘映像，里面可能是备份", ".pvm": "Parallels 的虚拟机，里面是一整套系统", ".utm": "UTM 的虚拟机，里面是一整套系统", ".vmwarevm": "VMware 的虚拟机，里面是一整套系统",
	".lrlibrary": "Lightroom 的图库，你的照片都在里面", ".cocatalog": "Capture One 的图库，修图记录都在里面",
	".framework": "软件用的程序部件", ".bundle": "软件用的程序部件", ".plugin": "插件", ".xcarchive": "Xcode 打包好的 App", ".pages": "Pages 文稿", ".numbers": "Numbers 表格", ".key": "Keynote 演示文稿", ".rtfd": "带图片的文字文稿",
}

// ---------- 归类 ----------

func has(list, s string) bool { return strings.Contains(" "+list+" ", " "+s+" ") }

// 公司名下还分好几个软件的，多看一层
const unixMakers = "google microsoft adobe jetbrains tencent bytedance alibaba baidu netease kingsoft apple bravesoftware mozilla nvidia unity"

func depthUnix(rest []string) int {
	if len(rest) == 0 {
		return 2
	}
	r := func(i int) string {
		if i < len(rest) {
			return strings.ToLower(rest[i])
		}
		return ""
	}
	more := func(n int) int { // 第 n 层是公司名的，再往下一层
		if has(unixMakers, r(n-1)) {
			return n + 1
		}
		return n
	}
	if sysKind == onMac {
		switch r(0) {
		case "library":
			switch r(1) {
			case "application support", "caches", "logs":
				return more(3)
			case "containers", "group containers", "cloudstorage", "itunes", "android", "java", "webkit", "httpstorages":
				return 3
			case "developer":
				if has("xcode coresimulator", r(2)) {
					return 4
				}
				return 3
			}
			return 2
		case "system":
			if r(1) == "library" && r(2) == "assetsv2" { // 不是系统本体，是后来下载的：模拟器、语音、Apple 智能，常有几十 GB
				if strings.HasPrefix(r(3), mobileAsset) {
					return 4
				}
				return 3
			}
			return 1
		case "downloads", "desktop", "documents", ".trash", "public", "bin", "sbin", "cores":
			return 1
		case "pictures", "movies", "music":
			if packed[ext(r(1))] != "" || has("jianyingpro capcut cacheclip music tv garageband", r(1)) {
				return 2
			}
			return 1
		case "private":
			if r(1) == "var" && r(2) == "db" && has("oah diagnostics uuidtext", r(3)) {
				return 4
			}
			return 3
		}
	}
	switch r(0) {
	case ".config", ".cache":
		return more(2)
	case ".local":
		if r(1) == "share" || r(1) == "state" {
			return more(3)
		}
		return 2
	case "usr":
		if r(1) == "local" && r(2) == "texlive" || r(1) == "share" && r(2) == "ollama" {
			return 3
		}
		return 2
	}
	if sysKind == onMac {
		return 2
	}
	switch r(0) {
	case ".var":
		return 3
	case "opt":
		if r(1) == "apps" { // 深度、统信的应用商店都装在这里
			return 3
		}
		return more(2)
	case "var":
		if r(1) == "lib" || r(1) == "cache" || r(1) == "log" && r(2) == "journal" {
			return 3
		}
		return 2
	case "documents", "文档":
		if chatDirs[r(1)] {
			return 2
		}
		return 1
	case "downloads", "desktop", "videos", "pictures", "music", "public", "templates", "下载", "桌面", "视频", "图片", "音乐", "公共", "模板", "boot", "tmp", "etc", "bin", "sbin", "lib", "lib64", "lib32", "root", "lost+found":
		return 1
	}
	return 2
}

// 微信、QQ 把聊天记录放在“文档”里，单独算
var chatDirs = map[string]bool{"xwechat_files": true, "wechat_data": true, "wechat files": true, "wxwork": true, "tencent files": true}

// 软件放数据的地方，不是你自己的文件夹。b 全小写，以 \ 结尾
func softUnix(b string) bool {
	for _, p := range []string{`~\library\`, `c:\library\`, `~\.config\`, `~\.local\`, `~\.cache\`, `~\.var\`, `~\snap\`, `c:\private\`, `c:\var\`, `c:\opt\`, `c:\usr\`, `c:\applications\`} {
		if strings.HasPrefix(b, p) {
			return true
		}
	}
	return false
}

// ---------- 是哪个软件的 ----------

type soft struct{ zh, en, say string }

// 电脑上装着的软件，名字和编号的对照。列软件的时候顺便记下
var learned = struct {
	sync.RWMutex
	m map[string]string
}{m: map[string]string{}}

func learn(id, name string) {
	if id = strings.ToLower(id); id == "" || name == "" {
		return
	}
	learned.Lock()
	learned.m[id] = name
	learned.Unlock()
}

var (
	teamID  = regexp.MustCompile(`^(?i)[a-z0-9]{10}\.`)
	withVer = regexp.MustCompile(`^(.*[^\d._ -])[._ -]?v?(\d+(?:\.\d+)*)$`)         // Xcode_16.4、PyCharm2026.1
	longID  = regexp.MustCompile(`^(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`) // iPhone 软件在 Mac 上的数据文件夹，名字是一串编号
)

// 文件夹名 → 软件。known 为假时，只是把文件夹名整理得好看一点
func whose(dir string) (s soft, known bool) {
	id := strings.ToLower(dir)
	for _, cut := range []func(string) string{
		func(x string) string { return x },
		func(x string) string { return strings.TrimPrefix(x, "group.") },
		func(x string) string { return teamID.ReplaceAllString(x, "") },
		func(x string) string { return strings.TrimPrefix(teamID.ReplaceAllString(x, ""), "group.") },
		func(x string) string { return strings.TrimSuffix(strings.TrimSuffix(x, ".savedstate"), ".shipit") },
		func(x string) string { return strings.TrimSuffix(strings.TrimSuffix(x, ".helper"), ".desktop") },
		func(x string) string { return strings.TrimSuffix(x, "-updater") },
	} {
		k := cut(id)
		if n, ok := byID[k]; ok {
			return n, true
		}
		learned.RLock()
		n := learned.m[k]
		learned.RUnlock()
		if n != "" {
			return soft{n, n, ""}, true
		}
	}
	if m := withVer.FindStringSubmatch(id); m != nil { // 带版本号的，同时装着好几个版本时要分得清
		if n, ok := byID[m[1]]; ok {
			return soft{n.zh + " " + m[2], n.en + " " + m[2], n.say}, true
		}
	}
	// 用网页技术做的软件，在三个系统上都用同一个文件夹名，Windows 那张表直接能用
	if n, e, _ := nameOf(`~\appdata\roaming\` + id + `\`); n != nil && e == len(`~\appdata\roaming\`)+len(id) && !sayOf(n.say).many {
		return soft{n.zh, strings.TrimSpace(n.en), n.say}, true
	}
	// com.公司.软件：只要最后那个名字
	if p := strings.Split(teamID.ReplaceAllString(strings.TrimPrefix(dir, "group."), ""), "."); len(p) >= 3 && has("com org net io cn app me dev us co ru de md im ai cc tv", strings.ToLower(p[0])) {
		dir = p[len(p)-1]
		if has("desktop client mac app macos osx helper", strings.ToLower(dir)) {
			dir = p[len(p)-2]
		}
	}
	return soft{dir, dir, ""}, false
}

func (s soft) name() string {
	if english.Load() {
		return s.en
	}
	return s.zh
}

// 这个位置属于哪个软件的哪一块。at：d 数据 c 缓存 l 日志 p 程序；空着是哪个软件的都不是
func ownerOf(p []string) (name string, end int, at byte) {
	r := func(i int) string {
		if i < len(p) {
			return strings.ToLower(p[i])
		}
		return ""
	}
	pick := func(i int, at byte) (string, int, byte) {
		if i >= len(p) || p[i] == "" {
			return "", 0, 0
		}
		if has(unixMakers, r(i)) && i+1 < len(p) && p[i+1] != "" {
			i++
		}
		return p[i], i + 1, at
	}
	switch {
	case r(0) == "~" && r(1) == ".config":
		return pick(2, 'd')
	case r(0) == "~" && r(1) == ".cache":
		return pick(2, 'c')
	case r(0) == "~" && r(1) == ".local" && (r(2) == "share" || r(2) == "state"):
		return pick(3, 'd')
	}
	if sysKind == onMac {
		switch {
		case r(1) == "system" && r(3) == "assetsv2" && strings.HasPrefix(r(4), mobileAsset):
			return p[4], 5, 'a'
		case r(0) == "c:" && r(1) == "applications", r(0) == "~" && r(1) == "applications":
			i := 2
			if len(p) > 3 && !strings.HasSuffix(r(2), ".app") && strings.HasSuffix(r(3), ".app") {
				i = 3
			}
			if i < len(p) && p[i] != "" {
				return strings.TrimSuffix(p[i], ".app"), i + 1, 'p'
			}
		case r(1) == "library":
			switch r(2) {
			case "application support":
				return pick(3, 'd')
			case "caches":
				return pick(3, 'c')
			case "containers", "group containers", "httpstorages", "webkit": // 后两个是软件里网页的登录状态和存的东西，不是缓存
				return pick(3, 'd')
			case "logs":
				return pick(3, 'l')
			}
			if r(0) == "~" && r(2) != "" {
				if _, known := whose(p[2]); known { // 有的软件直接放在资源库下面
					return pick(2, 'd')
				}
			}
		}
		return "", 0, 0
	}
	switch {
	case r(0) == "~" && r(1) == ".var" && r(2) == "app":
		return pick(3, 'd')
	case r(0) == "~" && r(1) == "snap":
		return pick(2, 'd')
	case r(0) == "c:" && r(1) == "opt" && r(2) == "apps" && r(3) != "":
		return pick(3, 'p')
	case r(0) == "c:" && r(1) == "opt":
		return pick(2, 'p')
	case r(0) == "c:" && r(1) == "var" && r(2) == "lib", r(0) == "c:" && r(1) == "var" && r(2) == "cache":
		return pick(3, 'd')
	}
	return "", 0, 0
}

// ---------- 是什么 ----------

func lookUnix(place string) (w Word, whole bool) {
	place = strings.TrimSuffix(place, `\`)
	b, end := strings.ToLower(place)+`\`, 0
	inSoft := softUnix(b)
	for _, x := range words {
		if inSoft && x.match[0] == '\\' && x.match[1] != '.' && x.match != `\node_modules` && x.match != `\steamapps` {
			continue
		}
		if e := matchEnd(b, x.match); e > 0 {
			w, end = x, e
			break
		}
	}
	p := strings.Split(place, `\`)
	home := strings.HasPrefix(b, `~\`) && !strings.HasPrefix(b, `~\library\`)
	if home { // .ssh、.docker、VirtualBox VMs 这些，三个系统上都一样，Windows 那张表直接能用
		if n, e, at := nameOf(strings.Replace(b, `~\文档\`, `~\documents\`, 1)); n != nil && !sayOf(n.say).many && (at == 'U' || at == 'D') {
			if at == 'D' && strings.HasPrefix(b, `~\文档\`) {
				e -= len(`documents`) - len(`文档`)
			}
			if e > end {
				w, end = n.word(at, false), e
			}
		}
	}
	if dir, n, at := ownerOf(p); at != 0 {
		e := len(strings.Join(p[:n], `\`))
		if e > end { // 词典里写得更具体的优先
			up := p[n-2]
			if at == 'c' { // 能一键清的，只有你自己的 ~/Library/Caches
				switch {
				case p[0] != "~" || strings.HasPrefix(strings.ToLower(dir), "com.apple."):
					at = 'k'
				case cacheKeep(dir) || cacheKeep(up):
					at = 'x'
				case home:
					at = 'r'
				}
			} else if at == 'l' && p[0] != "~" {
				at = 'm'
			}
			if _, known := whose(dir); !known && has(unixMakers, strings.ToLower(up)) && !strings.HasPrefix(strings.ToLower(dir), strings.ToLower(up)) {
				dir = up + " " + dir // 不认识，至少说出是哪家公司的
			}
			w, end = softWord(dir, at), e
		}
	}
	if end == 0 {
		w = Word{"", "还没认出来的位置", "不确定是什么，先别动", "unk", "unk", ""}
		if home && len(p) < 2 {
			w = Word{"~", "直接放在用户文件夹里的文件", "你自己决定", "mine", "ask", ""}
		} else if home && len(p[1]) > 1 && p[1][0] == '.' {
			if s, known := whose(p[1][1:]); known {
				w = softWord(p[1][1:], 'd')
			} else {
				w = Word{"", spaced(s.name(), "存的数据"), "多半是开发工具或 AI 工具的，别手动删", "model", "ok", ""}
			}
		} else if strings.HasPrefix(b, `~\library\`) && len(p) > 2 {
			w = Word{"", spaced(p[2], "存的数据"), "软件自己的数据，别手动删", "data", "ok", ""}
		}
	}
	w.what, w.advice = tr(w.what), tr(w.advice)
	return w, end == len(b)-1
}

func softWord(dir string, at byte) Word {
	s, known := whose(dir)
	match := strings.ToLower(dir)
	if !known {
		match = ""
	}
	switch at {
	case 'a':
		return assetWord(match, strings.ToLower(dir))
	case 'p':
		return Word{match, spaced(s.name(), "的程序"), "不用了可以直接卸载", "app", "ok", ""}
	case 'k':
		return Word{match, spaced(s.name(), "的缓存"), "平时不用管", "cache", "ok", ""}
	case 'x':
		return Word{match, spaced(s.name(), "的缓存"), keepWhy, "cache", "ok", ""}
	case 'r':
		return Word{match, spaced(s.name(), "的缓存"), "可以删，再用会自动重建", "cache", "ask", ""}
	case 'c':
		return Word{match, spaced(s.name(), "的缓存"), "可以清，软件会重新生成。先把它退出再清", "cache", "clean", "appcache"}
	case 'l':
		return Word{match, spaced(s.name(), "的日志"), "可以清，没有影响", "cache", "clean", "logs"}
	case 'm':
		return Word{match, spaced(s.name(), "的日志"), "正常，不用管", "sys", "ok", ""}
	}
	if longID.MatchString(dir) {
		return Word{"", "iPhone 或 iPad 软件的数据", "软件自己的数据，别手动删", "data", "ok", ""}
	}
	if x := strings.TrimPrefix(strings.ToLower(dir), "group."); !known && strings.HasPrefix(x, "com.apple.") {
		return Word{strings.ToLower(dir), "macOS 自己用的数据", "正常，不用管", "sys", "ok", ""}
	}
	d := sayOf(s.say)
	if d.kind != "data" && !has("dev db edit agent vm model", d.id) { // Windows 那张表里，别的说法只适合 Windows
		d = sayOf("")
	}
	tail := d.tail
	if tail == "" {
		tail = "的数据"
	}
	return Word{match, spaced(s.name(), tail), d.advice, d.kind, d.verdict, ""}
}

const mobileAsset = "com_apple_mobileasset_"

// macOS 后来另外下载的内容，一种一个文件夹。名字见 theapplewiki.com 的 List of asset types，按里面的词归成几类
func assetWord(match, n string) Word {
	n = strings.TrimPrefix(n, mobileAsset)
	for _, x := range []struct{ part, what, advice, kind string }{
		{"simulatorruntime", "Xcode 下载的模拟器系统", "不做苹果开发用不上；要删，在 Xcode 的设置里删最稳妥", "model"},
		{"metaltoolchain", "Xcode 下载的图形开发工具", "不做苹果开发用不上；要删，在 Xcode 的设置里删最稳妥", "model"},
		{"softwareupdate", "macOS 更新下载的文件", "更新完会自己消失", "sys"},
		{"speechtranslation", "翻译用的语言包", "", "sys"}, {"uaf_translation", "翻译用的语言包", "", "sys"},
		{"texttospeech", "朗读和 Siri 用的声音", "", "sys"}, {"voiceservices", "朗读和 Siri 用的声音", "", "sys"}, {"macintalk", "朗读和 Siri 用的声音", "", "sys"}, {"ttsax", "朗读和 Siri 用的声音", "", "sys"},
		{"uaf_siri", "Siri 和听写用的模型", "", "sys"}, {"speech", "Siri 和听写用的模型", "", "sys"}, {"voicetrigger", "Siri 和听写用的模型", "", "sys"},
		{"uaf_", "Apple 智能的模型", "", "sys"},
		{"dictionar", "词典和各种语言的资料", "", "sys"}, {"linguisticdata", "词典和各种语言的资料", "", "sys"},
		{"font", "macOS 下载的字体", "", "sys"},
		{"wallpaper", "macOS 下载的墙纸", "", "sys"}, {"desktoppicture", "macOS 下载的墙纸", "", "sys"},
		{"", "macOS 另外下载的内容", "", "sys"},
	} {
		if strings.Contains(n, x.part) {
			if x.advice == "" {
				x.advice = "macOS 自己管，别手动删"
			}
			return Word{mobileAsset, x.what, x.advice, x.kind, "ok", ""}
		}
	}
	return Word{}
}

const keepWhy = "里面不全是缓存，删了有的要重新下载，有的找不回来"

// 虽然叫缓存、但不该一起清的。每一条都说得出理由；想加，先弄清楚清掉会怎样
var keepCaches = strings.Join([]string{
	// 系统自己的（com.apple. 开头的在下面一起管）
	"cloudkit geoservices familycircle passkit askpermissiond familycontrolsagent knowledge-agent gamekit animoji metadata temporaryitems sirientitycache",
	// 里面有找不回来的东西：下载好离线听的歌、还没传上去的文件、没存的录音、游戏存档、软件自己的记录
	"com.spotify.client spotify rclone org.zellij-contributors.zellij deno com.rovio.mac.badpiggies com.naturalmotion.csrracingmac audacity codex",
	// 腾讯自己的清理工具（柠檬）也绕开这几个
	"com.tencent.xinwechat com.alibaba.dingtalkmac",
	// 输入法攒的词
	"ibus wetype sogouservices",
	// 装在里面的程序：清了要重新下载、重新装，有的还要自己动手修
	"r org.r-project.r cypress puppeteer camoufox electron electron-builder coursier bazel bazelisk pypoetry pdm pnpm antidote antibody helm tealdeer tlrc com.docker.docker",
	// 正在后台跑的程序，靠里面的文件互相联系
	"docker-secrets-engine cua-driver kitty",
	// 改代码的本地历史也在里面，删错了代码要靠它找回来
	"jetbrains huawei",
	// 自己挑着下载的模型和视频，一个就好几 GB
	"huggingface modelscope torch whisper llama.cpp buzz aerial",
	// 编译了很久攒下的
	"ccache sccache mozilla.sccache",
}, " ")

// 同一个软件有好几个版本、好几个编号的，看开头
var keepCachePrefix = []string{"com.apple.", "group.com.apple", "com.glu.macos.", "ms-playwright",
	"adobe",                                            // InDesign 没存的文稿在 Adobe InDesign 里；别的 Adobe 软件带着年份，看不准是不是开着
	"androidstudio", "intellijidea", "ideaic", "rider"} // 改代码的本地历史

func cacheKeep(dir string) bool {
	d := strings.ToLower(dir)
	for _, p := range keepCachePrefix {
		if strings.HasPrefix(d, p) {
			return true
		}
	}
	return strings.Contains(d, ".inputmethod.") || has(keepCaches, d)
}

// ---------- 能不能删 ----------

func guardUnix(p, home string) Guard {
	never := func(s string) Guard { return Guard{noDelete, tr(s)} }
	careful := func(s string) Guard { return Guard{mindful, tr(s)} }
	q, h := low(p), low(home)
	if !validLocal(p) && q != "c:" {
		return never("位置不对")
	}
	seg := strings.Split(q, `\`)
	if len(seg) < 2 {
		return never("这是整块硬盘。")
	}
	if !strings.Contains(h, `\`) { // 不知道你的用户文件夹在哪，就分不清哪些是系统的，一样都不动
		return never("位置不对")
	}
	for i, x := range seg[1:] {
		seg[i+1] = strings.ToLower(x)
	}
	at := func(i int) string {
		if i < len(seg) {
			return seg[i]
		}
		return ""
	}
	if q != h && !strings.HasPrefix(q, h+`\`) {
		if sysKind == onMac {
			switch at(1) {
			case "applications":
				if len(seg) == 2 || at(2) == "utilities" && len(seg) == 3 {
					return never("这里放着所有软件，可以进去卸载不用的。")
				}
				for i, x := range seg {
					if strings.HasSuffix(x, ".app") && i < len(seg)-1 {
						return Guard{isAppDir, tr("这是软件的一部分，单独删会打不开，请卸载整个软件。")}
					}
				}
				return careful("这是软件的程序文件，但没找到对应的软件。")
			case "library":
				if len(seg) <= 3 || strings.HasPrefix(at(3), "apple") || strings.HasPrefix(at(3), "com.apple.") || at(2) == "apple" || at(2) == "keychains" || at(2) == "updates" {
					return never("系统和软件靠它运行。")
				}
				return careful("这是几个用户共用的软件数据，删了有的软件可能要重新设置。")
			case "users":
				if len(seg) <= 3 {
					return never("这是整个用户的文件夹。")
				}
				return careful("这是电脑上其他用户的东西。")
			case "opt", "usr":
				if at(1) == "opt" && len(seg) > 2 || at(2) == "local" && len(seg) > 3 {
					return careful("这里多半是 Homebrew 装的软件，直接删可能会坏，最好用它自己的办法卸载。")
				}
			}
			return never("这是 macOS 的一部分，删了电脑可能开不了机。")
		}
		switch at(1) {
		case "home":
			if len(seg) <= 3 {
				return never("这是整个用户的文件夹。")
			}
			return careful("这是电脑上其他用户的东西。")
		case "opt", "srv", "mnt", "media", "data":
			if len(seg) == 2 {
				return never("这个文件夹本身要留着，可以进去删里面的东西。")
			}
			return careful("可能有软件在用，先看看里面是什么。")
		case "tmp":
			if len(seg) > 2 {
				return careful("临时文件，可能有软件正在用。重启以后多半会自己消失。")
			}
		}
		return never("这是 Linux 系统的一部分，删了电脑可能开不了机。")
	}
	if q == h {
		return never("这是你整个用户文件夹。")
	}
	r := strings.Split(q[len(h)+1:], `\`)
	for i := range r {
		r[i] = strings.ToLower(r[i])
	}
	in := func(i int) string {
		if i < len(r) {
			return r[i]
		}
		return ""
	}
	own := "这个文件夹本身要留着，可以进去删里面的东西。"
	if has(".ssh .gnupg .pki .password-store", r[0]) || in(0) == "library" && in(1) == "keychains" || in(0) == ".local" && has("keyrings kwalletd", in(2)) {
		return never("你的密码和登录密钥存在这里，删了找不回来。")
	}
	if sysKind == onMac {
		if len(r) == 1 && has("desktop documents downloads pictures movies music library public applications .trash", r[0]) {
			return never(own)
		}
		if r[0] == ".trash" {
			return never("废纸篓请整个清空。")
		}
		if r[0] == "library" {
			if in(1) == "mobile documents" || in(1) == "cloudstorage" {
				if len(r) <= 3 {
					return never("这里和网盘同步，请进去挑里面的东西删。")
				}
				return careful("这里的文件和网盘同步，删了别的设备上也会没有。")
			}
			if len(r) == 2 {
				return never(own)
			}
			if in(1) == "application support" && in(2) == "mobilesync" {
				if len(r) == 3 || len(r) == 4 {
					return never(own)
				}
				return careful("这是手机的备份，确定不要了再删。")
			}
			if in(1) == "developer" {
				if len(r) <= 3 {
					return never(own)
				}
				return careful("这是 Xcode 存的，不做苹果开发可以删。")
			}
			if strings.HasPrefix(in(2), "com.apple.") || strings.HasPrefix(in(2), "group.com.apple.") || strings.HasPrefix(in(2), "systemgroup.com.apple.") || has("mail messages calendars photos safari accounts identityservices preferences launchagents cookies assistant metadata biome", in(1)) ||
				in(1) == "application support" && has("addressbook callhistorydb clouddocs dock knowledge icloud apple", in(2)) {
				return never("macOS 自己的软件靠它运行，也可能存着你的邮件、信息、备忘录。")
			}
			if has("cbill", in(2)) {
				return never("这是硬盘账本自己的记录。")
			}
			if in(1) == "caches" && (cacheKeep(in(2)) || cacheKeep(in(3))) {
				return careful(keepWhy + "。")
			}
			if in(1) == "caches" || in(1) == "logs" {
				return careful("这是软件的缓存，删了会重新生成。先把它退出再删。")
			}
			return careful("这是软件存的数据，删了它的设置、登录状态或记录可能会丢。")
		}
	} else {
		if len(r) == 1 && has("desktop documents downloads pictures videos music public templates 桌面 文档 下载 图片 视频 音乐 公共 模板 .config .local .cache .var snap", r[0]) || r[0] == ".local" && len(r) == 2 || r[0] == ".var" && len(r) == 2 {
			return never(own)
		}
		if r[0] == ".local" && in(2) == "trash" {
			return never("回收站请整个清空。")
		}
		if in(len(r)-1) == "cbill" && has(".config .local .cache", r[0]) || r[0] == ".local" && in(2) == "cbill" {
			return never("这是硬盘账本自己的记录。")
		}
		if r[0] == ".cache" && (cacheKeep(in(1)) || cacheKeep(in(2))) {
			return careful(keepWhy + "。")
		}
		if r[0] == ".cache" {
			return careful("这是软件的缓存，删了会重新生成。先把它退出再删。")
		}
		if has(".config .local .var snap", r[0]) {
			return careful("这是软件存的数据，删了它的设置、登录状态或记录可能会丢。")
		}
	}
	for i, x := range r {
		if w, ok := delicate[x]; ok {
			if i == len(r)-1 && x == "onedrive" {
				break
			}
			return careful(w)
		}
		if packed[ext(x)] != "" && i < len(r)-1 { // 整个资源库里的一部分
			return never("这是一整个资源库的一部分，单独删会坏。")
		}
		if ext(x) == ".photoslibrary" {
			return careful("你的照片和视频都在里面，删了就没了。")
		}
		if has(".fcpbundle .imovielibrary .musiclibrary .tvlibrary .sparsebundle .pvm .utm .vmwarevm", ext(x)) { // 一删就是整个资源库、整台虚拟机
			return Guard{mindful, tr(packed[ext(x)]) + strings.TrimSpace(tr("。"))}
		}
	}
	if s := dearOnes(`~\` + strings.Join(r, `\`) + `\`); s != "" { // 虚拟机、网盘、和 AI 的对话这些，和 Windows 上一样
		return Guard{mindful, tr(s) + strings.TrimSpace(tr("。"))}
	}
	if strings.HasPrefix(r[0], ".") {
		return careful("这是开发工具或 AI 工具存的，再用时可能要重新下载或设置。")
	}
	return Guard{Level: canDelete}
}
