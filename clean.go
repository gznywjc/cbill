package main

import (
	"strings"
	"time"
)

// 清理规则。只收录“删了会自动重新生成”的东西；聊天记录、草稿、模型、文档一律不在这里。
// 想加一条，请先确认：清掉以后，软件不需要任何人工操作就能恢复正常，登录和设置都还在。

type CleanRule struct {
	ID    string
	Name  string
	Note  string        // 清掉以后会怎样
	Dirs  []string      // 开头必须是 %变量%。中间的文件夹名可以带一个 *，只匹配那一层；最后一层必须写死
	Files []string      // 单个文件；只有文件名可以带 *
	Older time.Duration // 只清多久以前的；0 表示不限
	Unit  bool          // 以最外层文件夹为单位：里面有一个文件正在用，就整个不动
	On    bool          // 默认勾选：只给清了完全没感觉的
	Dev   bool          // 只有写代码的人才会有
	App   string        // 是哪个软件的，给人看的名字
	Procs []string      // 它的程序，小写。有一个还在运行就不清
	Tool  string        // 不自己删，交给系统自带的工具，见 clean_tools_windows.go
	Keep  []string      // 夹在里面、但不能删的名字，小写，可以带一个 *
	At    string        // 只对回收站有用：清哪个盘的，空着是 C 盘
	Say   string        // 在账单和地图上的结论：空是“可以清”；ok 是“平时不用管”；own 是 words.go 里另外写了
}

const day = 24 * time.Hour

var cleanRules = []CleanRule{
	{ID: "temp", Name: "软件用过的临时文件", Note: "只清三天前的，正在用的会跳过", Dirs: []string{`%LOCALAPPDATA%\Temp`, `%SystemRoot%\Temp`}, Older: 3 * day, Unit: true, On: true},

	// Windows 自己的。凡是微软给了专门工具的，都用它的工具，不自己硬删
	{ID: "delivery", Name: "Windows 留着传给别的电脑的更新文件", Note: "没有影响", Tool: "delivery", On: true,
		Dirs: []string{`%SystemRoot%\ServiceProfiles\NetworkService\AppData\Local\Microsoft\Windows\DeliveryOptimization\Cache`, `%SystemRoot%\SoftwareDistribution\DeliveryOptimization`}},
	{ID: "wer", Name: "Windows 攒下的出错报告", Note: "没有影响", On: true,
		Dirs: []string{`%PROGRAMDATA%\Microsoft\Windows\WER\ReportArchive`, `%PROGRAMDATA%\Microsoft\Windows\WER\ReportQueue`, `%PROGRAMDATA%\Microsoft\Windows\WER\Temp`,
			`%LOCALAPPDATA%\Microsoft\Windows\WER\ReportArchive`, `%LOCALAPPDATA%\Microsoft\Windows\WER\ReportQueue`}},
	{ID: "bluescreen", Name: "蓝屏和死机时留下的记录", Note: "只清七天前的；正在找人修蓝屏的话，先留着给他看", Older: 7 * day, On: true,
		Dirs: []string{`%SystemRoot%\Minidump`, `%SystemRoot%\LiveKernelReports`}, Files: []string{`%SystemRoot%\MEMORY.DMP`}},
	{ID: "dump", Name: "软件崩溃时留下的记录", Note: "没有影响", Dirs: []string{`%LOCALAPPDATA%\CrashDumps`}, On: true},
	{ID: "updater", Name: "软件自动更新时下载的安装包", Note: "只清七天前的，软件照常用", Dirs: []string{`%LOCALAPPDATA%\*-updater\pending`}, Older: 7 * day, On: true},
	{ID: "update", Name: "Windows 更新下载过的安装包", Note: "装好的更新不受影响，没装完的会重新下载", Dirs: []string{`%SystemRoot%\SoftwareDistribution\Download`}, Tool: "update"},
	{ID: "oldwin", Name: "升级前的旧 Windows", Note: "清掉以后就不能退回旧版了，里面没搬出来的文件也会一起没。会打开系统自带的磁盘清理，等它自己关掉", Dirs: []string{`%SystemDrive%\Windows.old`}, Tool: "oldwin", Say: "own"},
	{ID: "winsxs", Name: "Windows 更新换下来的旧部件", Note: "电脑照常用，只是最近装的更新可能退不回去。要等几分钟到半小时，中途别关机", Tool: "winsxs"},
	{ID: "thumb", Name: "图片和视频的缩略图", Note: "下次打开图片文件夹会慢一点。会打开系统自带的磁盘清理，等它自己关掉", Files: []string{`%LOCALAPPDATA%\Microsoft\Windows\Explorer\thumbcache_*.db`}, Tool: "thumb"},

	// 显卡
	{ID: "shader", Name: "显卡的画面加速文件", Note: "下次进游戏会慢一会儿", Say: "ok",
		Dirs: []string{`%LOCALAPPDATA%\D3DSCache`, `%LOCALAPPDATA%\NVIDIA\DXCache`, `%LOCALAPPDATA%\NVIDIA\GLCache`,
			`%USERPROFILE%\AppData\LocalLow\NVIDIA\DXCache`, `%USERPROFILE%\AppData\LocalLow\NVIDIA\PerDriverVersion\DXCache`,
			`%LOCALAPPDATA%\AMD\DxCache`, `%LOCALAPPDATA%\AMD\DxcCache`, `%LOCALAPPDATA%\AMD\VkCache`, `%LOCALAPPDATA%\AMD\GLCache`,
			`%USERPROFILE%\AppData\LocalLow\AMD\DxCache`, `%USERPROFILE%\AppData\LocalLow\Intel\ShaderCache`}},
	{ID: "nvidia", Name: "显卡驱动装完剩下的安装包", Note: "显卡照常用，想装回旧驱动时要重新下载", Older: 7 * day, Unit: true, Keep: []string{"config", "status.json"},
		Dirs: []string{`%SystemDrive%\NVIDIA\DisplayDriver`, `%PROGRAMDATA%\NVIDIA Corporation\Downloader`}},

	// 浏览器
	web("chrome", "Chrome 的网页缓存", "Chrome 浏览器", `%LOCALAPPDATA%\Google\Chrome\User Data`, "chrome.exe"),
	web("edge", "Edge 的网页缓存", "Edge 浏览器", `%LOCALAPPDATA%\Microsoft\Edge\User Data`, "msedge.exe"),
	web("360se", "360 安全浏览器的网页缓存", "360 安全浏览器", `%APPDATA%\360se6\User Data`, "360se.exe"),
	web("360chrome", "360 极速浏览器的网页缓存", "360 极速浏览器", `%LOCALAPPDATA%\360Chrome\Chrome\User Data`, "360chrome.exe"),
	web("qqbrowser", "QQ 浏览器的网页缓存", "QQ 浏览器", `%LOCALAPPDATA%\Tencent\QQBrowser\User Data`, "qqbrowser.exe"),
	web("quark", "夸克的网页缓存", "夸克", `%LOCALAPPDATA%\Quark\User Data`, "quark.exe"),
	web("sogou", "搜狗浏览器的网页缓存", "搜狗浏览器", `%LOCALAPPDATA%\Sogou\SogouExplorer\User Data`, "sogouexplorer.exe"),
	web("2345", "2345 浏览器的网页缓存", "2345 浏览器", `%LOCALAPPDATA%\2345Explorer\User Data`, "2345explorer.exe"),
	web("brave", "Brave 的网页缓存", "Brave 浏览器", `%LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data`, "brave.exe"),
	web("vivaldi", "Vivaldi 的网页缓存", "Vivaldi 浏览器", `%LOCALAPPDATA%\Vivaldi\User Data`, "vivaldi.exe"),
	{ID: "firefox", Name: "Firefox 的网页缓存", Note: webNote, Dirs: []string{`%LOCALAPPDATA%\Mozilla\Firefox\Profiles\*\cache2`}, App: "Firefox 浏览器", Procs: []string{"firefox.exe"}, On: true},

	// 常用软件。只收得准确说出“这个子文件夹就是缓存”的
	{ID: "qq", Name: "QQ 的界面缓存", Note: "下次打开 QQ 会慢一点，聊天记录和收到的文件都不动", App: "QQ", Procs: []string{"qq.exe"}, Dirs: caches(`%APPDATA%\QQ`)},
	{ID: "teams", Name: "Teams 的界面缓存", Note: "下次打开 Teams 会慢一点", App: "Teams", Procs: []string{"ms-teams.exe", "teams.exe"},
		Dirs: append(caches(`%APPDATA%\Microsoft\Teams`), caches(`%LOCALAPPDATA%\Packages\MSTeams_8wekyb3d8bbwe\LocalCache\Microsoft\MSTeams\EBWebView\*`)...)},
	{ID: "steam", Name: "Steam 的商店页面缓存", Note: "商店页面第一次打开会慢一点，游戏和登录都不动", App: "Steam", Procs: []string{"steam.exe", "steamwebhelper.exe"},
		Dirs: append(caches(`%LOCALAPPDATA%\Steam\htmlcache`), caches(`%LOCALAPPDATA%\Steam\htmlcache\Default`)...)},
	{ID: "cloudmusic", Name: "网易云音乐边听边存的歌", Note: "再听的时候会重新加载，你下载的歌不动", App: "网易云音乐", Procs: []string{"cloudmusic.exe"}, Keep: []string{"*.ncm", "*.mp3", "*.flac"},
		Dirs: []string{`%LOCALAPPDATA%\NetEase\CloudMusic\Cache\Cache`}},
	// 剪映的 Cache 里混着你贴进去的图片、下载的素材和渲染好的片段，草稿会用到，那些一概不碰
	{ID: "jianying", Name: "剪映自动生成的预览图和波形", Note: "草稿和素材都不动，下次打开草稿会重新生成", App: "剪映", Procs: []string{"jianyingpro.exe"},
		Dirs: []string{`%LOCALAPPDATA%\JianyingPro\User Data\Cache\frameThumbnail`, `%LOCALAPPDATA%\JianyingPro\User Data\Cache\audioWave`,
			`%LOCALAPPDATA%\JianyingPro\User Data\Cache\recognize`, `%LOCALAPPDATA%\JianyingPro\User Data\Cache\AlgorithmCache`}},

	// 写代码的人才有
	{ID: "pip", Name: "装 Python 包时留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%LOCALAPPDATA%\pip\cache`}, Dev: true, On: true},
	{ID: "uv", Name: "uv 留下的 Python 安装包", Note: "下次安装会重新下载", Dirs: []string{`%LOCALAPPDATA%\uv\cache`}, Dev: true, On: true},
	{ID: "npm", Name: "npm 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%LOCALAPPDATA%\npm-cache\_cacache`}, Dev: true, On: true},

	{ID: "recycle", Name: "回收站", Note: "里面是你删掉的文件，清空后找不回来", Tool: "recycle", Say: "own"},
}

const webNote = "网页第一次打开会慢一点，不会掉登录，收藏和密码都不动"

// Chrome 一家的浏览器，数据都按同一个样子放：每个用户一个文件夹，缓存在里面各占一个子文件夹。
// 网站自己存的数据（IndexedDB、Local Storage、Service Worker\CacheStorage）不是缓存，
// 浏览器自己也把它们和 Cookie 归在一起，清了有的网站会丢离线内容，所以不收。
func web(id, name, app, base string, procs ...string) CleanRule {
	r := CleanRule{ID: id, Name: name, Note: webNote, App: app, Procs: procs, On: true}
	for _, d := range []string{"ShaderCache", "GrShaderCache", "GraphiteDawnCache"} {
		r.Dirs = append(r.Dirs, base+`\`+d)
	}
	for _, user := range []string{"Default", "Profile *"} {
		r.Dirs = append(r.Dirs, caches(base+`\`+user)...)
	}
	return r
}

// 用网页做界面的软件（Electron、WebView2 之类），缓存也是同样几个名字
func caches(base string) (out []string) {
	for _, d := range []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache"} {
		out = append(out, base+`\`+d)
	}
	return out
}

// 有软件归属的规则多加一道保险：缓存里本不该有这些名字，真碰见了就留着不删
var precious = []string{"cookies*", "login data*", "web data*", "bookmarks*", "history*", "preferences", "local state", "local storage", "indexeddb", "session storage",
	"com.lveditor.draft", "draft_content.json", "draft_info.json"}

func (r CleanRule) keeps(name string) bool {
	for _, k := range r.Keep {
		if wild(k, name) {
			return true
		}
	}
	if len(r.Procs) > 0 {
		for _, k := range precious {
			if wild(k, name) {
				return true
			}
		}
	}
	return false
}

// 不分大小写，最多一个 *，不跨文件夹
func wild(pat, name string) bool {
	a, b, ok := strings.Cut(pat, "*")
	if !ok {
		return strings.EqualFold(pat, name)
	}
	return len(name) >= len(a)+len(b) && strings.EqualFold(name[:len(a)], a) && strings.EqualFold(name[len(name)-len(b):], b)
}

func ruleByID(id string) *CleanRule {
	for i := range cleanRules {
		if cleanRules[i].ID == id {
			return &cleanRules[i]
		}
	}
	return nil
}

// ---------- 账单和地图上怎么算、怎么说 ----------

// 规则里的位置，写成账单里的样子：~ 是用户文件夹
type spot struct {
	seg  []string
	rule *CleanRule
}

var shortVars = strings.NewReplacer(`%LOCALAPPDATA%`, `~\AppData\Local`, `%APPDATA%`, `~\AppData\Roaming`, `%USERPROFILE%`, `~`, `%HOME%`, `~`, `%PROGRAMDATA%`, `C:\ProgramData`, `%SystemRoot%`, `C:\Windows`, `%SystemDrive%`, `C:`)

var dirSpots, fileSpots, deepSpots = indexRules()

func indexRules() (dirs, files []spot, deep map[string][]spot) {
	deep = map[string][]spot{}
	for i := range cleanRules {
		r := &cleanRules[i]
		for _, d := range r.Dirs {
			s := spot{strings.Split(shortVars.Replace(d), `\`), r}
			dirs = append(dirs, s)
			if n := bucketDepth(s.seg[1:]); len(s.seg)-1 > n { // 比平时归类的更深，要单独记
				k := strings.ToLower(strings.Join(s.seg[:n+1], `\`))
				deep[k] = append(deep[k], s)
			}
		}
		for _, f := range r.Files {
			files = append(files, spot{strings.Split(shortVars.Replace(f), `\`), r})
		}
	}
	return
}

func (s spot) covers(seg []string) bool {
	if len(seg) < len(s.seg) {
		return false
	}
	for i := len(s.seg) - 1; i >= 0; i-- { // 越往后越特别，从后往前比，多半第一下就排除了
		if !wild(s.seg[i], seg[i]) {
			return false
		}
	}
	return true
}

// 平时只归类到某个软件；软件里能清的那几个缓存文件夹再往下细分，才说得清“其中多少能清”。
// 返回应该归到第几层
func deeper(pre string, rest []string, n int) int {
	if len(rest) <= n || len(rest[n-1]) == 0 {
		return n
	}
	l := deepSpots[strings.ToLower(pre+`\`+strings.Join(rest[:n], `\`))]
	if l == nil {
		return n
	}
	seg := append([]string{pre}, rest...)
	for _, s := range l {
		if s.covers(seg) {
			return len(s.seg) - 1
		}
	}
	return n
}

func hasDeeper(bucket string) bool {
	return deepSpots[strings.ToLower(strings.TrimSuffix(bucket, `\`))] != nil
}

// 这个位置整个都归某条规则管时，说明直接取自规则，不用在词典里再写一遍
func cleanWord(bucket string) (Word, bool) {
	seg := strings.Split(strings.TrimSuffix(bucket, `\`), `\`)
	for _, s := range dirSpots {
		if s.rule.Say == "own" || !s.covers(seg) {
			continue
		}
		w := Word{bucket, tr(s.rule.Name), trf("可以清。%s", tr(s.rule.Note)), "cache", "clean", s.rule.ID}
		if s.rule.Say == "ok" {
			w.verdict, w.advice = "ok", trf("平时不用管，空间紧张时可以清。%s", tr(s.rule.Note))
		}
		return w, true
	}
	return Word{}, false
}

// short 是把用户文件夹写成 ~ 的完整路径
func cleanFile(short string) *CleanRule {
	seg := strings.Split(short, `\`)
	for _, s := range fileSpots {
		if len(seg) == len(s.seg) && s.covers(seg) {
			return s.rule
		}
	}
	return nil
}

func (r CleanRule) root() string {
	if r.At != "" {
		return r.At + `\`
	}
	return `C:\`
}

func soon() time.Time { return time.Now().Add(weighEach) }

// ---------- 界面和各系统的接口 ----------

type CleanItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Note  string `json:"note"`
	Size  int64  `json:"size"`
	On    bool   `json:"on"`
	Dev   bool   `json:"dev,omitempty"`   // 只有写代码的人才会有的，界面上放后面
	Busy  string `json:"busy,omitempty"`  // 哪个软件正开着，要先关掉才能清
	Fuzzy string `json:"fuzzy,omitempty"` // 大小说不准：more 是没量完、实际更多；none 是事先算不出，清完才知道
}

type CleanResult struct {
	Freed   int64
	Files   int
	Skipped int
	Note    string
}

// 平台相关的部分由各系统实现
type Cleaner interface {
	Measure(r CleanRule, until time.Time) (size int64, fuzzy string) // 到点就停，fuzzy 的意思见 CleanItem
	Busy(r CleanRule) string                                         // 正开着的是哪个软件；没有就返回空
	Clean(r CleanRule) CleanResult
}
