package main

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// 给每个文件、文件夹一句人话：这是什么、哪来的、有没有理由删。
// 只看名字、大小、时间、下载来源和安装包自带的产品名，全部在本机完成。

type Node struct {
	Name string
	Dir  bool
	Link bool // 指向别处的链接：只显示，不进去也不删
	Size int64
	Mod  time.Time

	Exact int64  // 文件内容的准确长度；Size 是它占的空间
	ID    uint64 // 文件编号；同一个文件挂在几个名字下时，编号相同
}

func (n Node) same(o Node) bool { return n.Size == o.Size && n.Exact == o.Exact && n.Size > 0 }

// 某个文件夹里（含下级）都有什么
type Mix struct {
	Files int
	Count [32]int32 // 下标是类别序号
	Bytes [32]int64
	Last  time.Time // 最近一次改动
}

func NewMix() *Mix { return &Mix{} }

var classList = []string{"other", "video", "image", "audio", "doc", "installer", "archive", "disk", "model", "data", "design", "partial", "log", "code", "app", "exe", "font", "torrent"}

var classNo = func() map[string]int {
	m := map[string]int{}
	for i, c := range classList {
		m[c] = i
	}
	return m
}()

func (m *Mix) Add(name string, size int64, mod time.Time) {
	c := classNo[class(name)]
	m.Files++
	m.Count[c]++
	m.Bytes[c] += size
	if mod.After(m.Last) {
		m.Last = mod
	}
}

type extInfo struct{ class, label string }

var exts = func() map[string]extInfo {
	m := map[string]extInfo{}
	for _, x := range []struct{ class, label, list string }{
		{"video", "视频", "mp4 mkv mov avi wmv flv webm m4v ts rmvb mpg mpeg 3gp"},
		{"image", "图片", "jpg jpeg png gif bmp webp heic heif tif tiff svg avif ico"},
		{"image", "相机原片", "raw cr2 cr3 nef arw dng orf rw2"},
		{"audio", "音频", "mp3 wav flac aac m4a ogg wma ape"},
		{"doc", "Word 文档", "doc docx dot dotx wps"},
		{"doc", "表格", "xls xlsx xlsm csv et"},
		{"doc", "演示文稿", "ppt pptx pps ppsx dps key"},
		{"doc", "PDF 文档", "pdf"},
		{"doc", "电子书", "epub mobi azw3"},
		{"doc", "文字文件", "txt md rtf"},
		{"installer", "安装包", "msi msix msixbundle appx appxbundle"},
		{"installer", "安卓安装包", "apk aab xapk"},
		{"installer", "苹果电脑的安装包，Windows 用不了", "dmg pkg"},
		{"installer", "Linux 的安装包，Windows 用不了", "deb rpm appimage"},
		{"archive", "压缩包", "zip rar 7z tar gz tgz bz2 xz zst"},
		{"disk", "光盘或系统镜像", "iso img wim esd"},
		{"disk", "虚拟机磁盘", "vhd vhdx vmdk vdi qcow2"},
		{"model", "AI 模型", "safetensors gguf ckpt pth pt onnx bin ggml tflite h5 pb"},
		{"data", "数据文件", "db sqlite sqlite3 mdb parquet arrow npy npz pkl jsonl feather"},
		{"design", "设计稿", "psd psb ai sketch fig xd cdr indd"},
		{"design", "3D 或工程文件", "blend fbx obj max c4d dwg dxf skp stl step stp 3ds"},
		{"design", "剪辑工程", "prproj aep drp veg"},
		{"partial", "没下载完的文件", "crdownload part partial download !ut td aria2 xltd baiduyun"},
		{"log", "日志", "log etl dmp mdmp"},
		{"code", "代码", "py js ts tsx jsx java c cpp h hpp cs go rs php rb swift kt html css vue json xml yaml yml ipynb sh ps1 bat"},
		{"app", "程序文件", "dll sys ocx jar pyd so node pak asar"},
		{"font", "字体", "ttf ttc otf woff woff2"},
		{"torrent", "下载种子", "torrent"},
	} {
		for _, e := range strings.Fields(x.list) {
			if _, ok := m["."+e]; !ok {
				m["."+e] = extInfo{x.class, x.label}
			}
		}
	}
	m[".exe"] = extInfo{"exe", "程序"}
	return m
}()

var classNames = map[string]string{"video": "视频", "image": "图片", "audio": "音频", "doc": "文档", "installer": "安装包", "archive": "压缩包", "disk": "磁盘镜像", "model": "AI 模型", "data": "数据", "design": "设计和工程文件",
	"partial": "没下完的文件", "log": "日志", "code": "代码", "app": "程序文件", "exe": "程序", "font": "字体", "torrent": "种子", "other": "认不出类型的文件"}

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

func class(name string) string {
	if e, ok := exts[ext(name)]; ok {
		return e.class
	}
	return "other"
}

func stem(name string) string {
	s := strings.TrimSuffix(name, path.Ext(name))
	if strings.HasSuffix(strings.ToLower(s), ".tar") {
		s = s[:len(s)-4]
	}
	return s
}

var (
	copyMark  = regexp.MustCompile(`(?: ?\((\d+)\)|\s*- 副本(?: ?\(\d+\))?| - Copy(?: \(\d+\))?|_\d{1,2})$`)
	setupWord = regexp.MustCompile(`(?i)(setup|install(?:er)?\b|installer|安装)`)
	hashName  = regexp.MustCompile(`^[0-9a-fA-F-]{24,}$`)
)

// 和文件放在一起判断时需要的旁证
type Around struct {
	Origin  string          // 从哪个网站下载的
	Product string          // 安装包自带的产品名
	Setup   bool            // 看文件头就知道是安装程序
	Beside  map[string]Node // 同一个文件夹里的其他东西，键是小写名字
	Has     func(product string) bool
	Now     time.Time
	Soft    bool // 在软件放数据的地方，不是你自己的文件夹
}

type Note struct {
	Desc string `json:"desc"`           // 这是什么
	Hint string `json:"hint,omitempty"` // 为什么可以考虑删
	Tag  string `json:"tag,omitempty"`  // 清理页归类：installer extracted dup partial chat video old

	Unsure bool `json:"unsure,omitempty"` // 说不出是哪个软件的、做什么用的，可以问 AI
}

func isInstaller(name string, sure bool) bool {
	c := class(name)
	return c == "installer" || c == "exe" && (sure || setupWord.MatchString(name))
}

func DescribeFile(n Node, a Around) Note {
	info, ok := exts[ext(n.Name)]
	setup := isInstaller(n.Name, a.Setup)
	var d Note
	switch {
	case n.Link:
		return Note{Desc: tr("一个快捷入口，真正的内容在别处")}
	case setup && a.Product != "":
		d.Desc = spaced(a.Product, "的安装包")
	case setup && info.class == "exe":
		d.Desc = tr("软件的安装包")
	case info.class == "exe" && a.Product != "":
		d.Desc = tr("程序：") + a.Product
	case ok:
		d.Desc = tr(info.label)
	case posix() && n.Name[:1] == "." && strings.Count(n.Name, ".") == 1: // .bashrc .zsh_history
		d.Desc = tr("命令行或软件的设置")
	case ext(n.Name) == "":
		d.Desc, d.Unsure = tr("没有标明类型的文件"), true
	default:
		d.Desc = trf("%s 文件", strings.ToUpper(strings.TrimPrefix(ext(n.Name), ".")))
		d.Unsure = true
	}
	if info.class == "exe" && a.Product == "" || info.class == "app" || info.class == "data" || info.class == "disk" {
		d.Unsure = true
	}
	if a.Origin != "" {
		d.Desc += trf("，从 %s 下载", a.Origin)
	}
	low := strings.ToLower(n.Name)
	switch {
	case info.class == "partial":
		d.Hint, d.Tag = tr("没下载完就停了，留着打不开。"), "partial"
	case setup && a.Has != nil && a.Product != "" && a.Has(a.Product):
		d.Hint, d.Tag = tr("这个软件已经装好了，安装包用不上了。"), "installer"
	case info.class == "archive" && a.Beside != nil && a.Beside[strings.ToLower(stem(n.Name))].Dir:
		d.Hint, d.Tag = tr("旁边有同名文件夹，应该已经解压过了。"), "extracted"
	case a.Beside != nil && copyMark.MatchString(stem(n.Name)):
		orig := copyMark.ReplaceAllString(stem(low), "") + ext(low)
		if o, ok := a.Beside[orig]; ok && !o.Dir && n.same(o) {
			d.Hint, d.Tag = trf("和旁边的“%s”大小一模一样，多半是重复下载。", o.Name), "dup"
		}
	}
	if d.Hint == "" && setup {
		d.Hint, d.Tag = tr("装完以后就用不上了，要用可以重新下载。"), "installer"
	}
	if d.Hint == "" && !n.Mod.IsZero() && a.Now.Sub(n.Mod) > 365*24*time.Hour && n.Size >= 200<<20 {
		d.Hint, d.Tag = trf("%s之后就没再改过。", Ago(n.Mod, a.Now)), "old"
	}
	return d
}

var folderNames = map[string]string{
	"node_modules": "前端项目的依赖，删了可以重新安装", ".git": "代码的历史版本，删了就找不回旧版本",
	"venv": "Python 虚拟环境，删了要重新装依赖", ".venv": "Python 虚拟环境，删了要重新装依赖", "env": "多半是 Python 虚拟环境",
	"site-packages": "装好的 Python 包", "__pycache__": "Python 自动生成的缓存，删了会重新生成",
	"dist": "打包出来的成品", "build": "编译出来的中间文件，一般可以重新生成", "target": "编译出来的中间文件，一般可以重新生成",
	"com.lveditor.draft": "剪映的草稿，删了就没了", "baidunetdiskdownload": "百度网盘下载的文件", "wechatprojects": "微信小程序项目",
	"obs": "OBS 录的视频", "captures": "Xbox Game Bar 的录屏和截图", "screenshots": "截图", "camera roll": "相机照片", "saved pictures": "保存的图片",
	"envs": "Conda 建的各个 Python 环境", "pkgs": "Conda 下载的安装包", "datasets": "数据集", "checkpoints": "训练时存下的模型", "outputs": "程序的输出结果", "logs": "日志",
	"zoom": "Zoom 的录像和文件", "tencent files": "QQ 的聊天记录和收到的文件", "wechat files": "微信的聊天记录和收到的文件", "xwechat_files": "微信的聊天记录和收到的文件", "wxwork": "企业微信收到的文件",
	"my games": "游戏存档，删了进度就没了", "saved games": "游戏存档，删了进度就没了", "wps cloud files": "WPS 云文档在本机的副本", "blobs": "模型的实际内容", "snapshots": "模型的各个版本",
}

// 点进软件的数据文件夹以后常见的几层，很多软件都是同一套（浏览器内核、游戏引擎）。只在软件放数据的地方才这么认
var appFolders = map[string]string{
	"cache": "缓存，一般删了会重新生成", "caches": "缓存，一般删了会重新生成", "cache2": "网页缓存，删了会重新下载", "code cache": "网页缓存，删了会重新生成", "service worker": "网页缓存，删了会重新下载", "webcache": "网页缓存，删了会重新下载", "htmlcache": "网页缓存，删了会重新下载",
	"gpucache": "画面加速文件，删了会重新生成", "shadercache": "画面加速文件，删了会重新生成", "grshadercache": "画面加速文件，删了会重新生成", "graphitedawncache": "画面加速文件，删了会重新生成", "dawncache": "画面加速文件，删了会重新生成", "dawngraphitecache": "画面加速文件，删了会重新生成", "dawnwebgpucache": "画面加速文件，删了会重新生成", "deriveddatacache": "虚幻引擎的画面缓存，删了会重新生成",
	"cachedextensionvsixs": "装插件时下载的安装包，删了不影响用", "cacheddata": "编辑器加快打开用的缓存，删了会重新生成", "workspacestorage": "编辑器记着的每个项目的状态", "globalstorage": "编辑器插件存的数据",
	"crashpad": "软件崩溃时留下的记录", "crashes": "软件崩溃时留下的记录", "crashreports": "软件崩溃时留下的记录", "crash reports": "软件崩溃时留下的记录", "log": "日志",
	"indexeddb": "软件存的内容，聊天记录可能也在里面，别删", "local storage": "软件的设置和登录状态，别删", "session storage": "软件没关时的状态", "network": "登录状态，删了要重新登录",
	"ebwebview": "软件内嵌浏览器的数据，登录状态也在里面", "tdata": "Telegram 的登录状态和缓存",
	"savegames": "游戏存档，删了进度就没了", "saves": "游戏存档，删了进度就没了", "saved": "游戏的存档、设置和日志",
	"extensions": "装的插件", "plugins": "装的插件", "backup": "软件自动做的备份", "backups": "软件自动做的备份",
}

func hub(name string) string { // Hugging Face 缓存：models--BAAI--bge-m3
	for p, w := range map[string]string{"models--": "Hugging Face 上的模型 %s", "datasets--": "Hugging Face 上的数据集 %s", "spaces--": "Hugging Face 上的应用 %s"} {
		if r, ok := strings.CutPrefix(name, p); ok {
			return trf(w, strings.ReplaceAll(r, "--", "/"))
		}
	}
	return ""
}

func DescribeFolder(n Node, m *Mix, a Around) Note {
	if n.Link {
		return Note{Desc: tr("一个快捷入口，真正的内容在别处")}
	}
	var d Note
	if h := hub(n.Name); h != "" {
		return Note{Desc: h, Hint: tr("不用了可以删，再用会重新下载。")}
	}
	if s := packed[ext(n.Name)]; s != "" && posix() {
		return Note{Desc: tr(s)}
	}
	if s, ok := folderNames[strings.ToLower(n.Name)]; ok {
		d.Desc = tr(s)
	} else if a.Soft {
		d.Desc = tr(appFolders[strings.ToLower(n.Name)])
	}
	inside := Inside(m)
	switch {
	case d.Desc == "" && inside != "":
		d.Desc, d.Unsure = inside, true
	case d.Desc == "":
		d.Desc = tr("空文件夹")
	case inside != "" && m.Files > 0:
		d.Desc += tr("。") + inside
	}
	if a.Beside != nil {
		if s := copyMark.ReplaceAllString(strings.ToLower(n.Name), ""); s != strings.ToLower(n.Name) {
			if o, ok := a.Beside[s]; ok && o.Dir {
				d.Hint = trf("旁边还有一个“%s”，这个可能是重复解压或复制的。", o.Name)
				if o.Size == n.Size && n.Size > 0 {
					d.Hint, d.Tag = trf("和旁边的“%s”大小一模一样，多半是重复的。", o.Name), "dup"
				}
			}
		}
	}
	if d.Hint == "" && m != nil && !m.Last.IsZero() && a.Now.Sub(m.Last) > 365*24*time.Hour && n.Size >= 500<<20 {
		d.Hint, d.Tag = trf("里面的东西%s之后就没再动过。", Ago(m.Last, a.Now)), "old"
	}
	return d
}

// “里面主要是视频，14 个，还有 3 个文档”
func Inside(m *Mix) string {
	if m == nil || m.Files == 0 {
		return ""
	}
	type kv struct {
		c int
		b int64
	}
	var l []kv
	var total int64
	for c, n := range m.Count {
		if n > 0 {
			l = append(l, kv{c, m.Bytes[c]})
			total += m.Bytes[c]
		}
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].b != l[j].b {
			return l[i].b > l[j].b
		}
		return l[i].c < l[j].c
	})
	name := func(c int) string { return classNames[classList[c]] }
	if english.Load() {
		a := func(x kv) string {
			return fmt.Sprintf("%s (%s)", classEnglish[classList[x.c]], comma(int(m.Count[x.c])))
		}
		switch {
		case len(l) == 1:
			return "Contains " + a(l[0])
		case total > 0 && l[0].b*2 < total:
			return "Contains " + a(l[0]) + " and " + a(l[1])
		case l[1].b*20 > total:
			return "Mostly " + a(l[0]) + ", plus " + a(l[1])
		}
		return "Mostly " + a(l[0])
	}
	if len(l) == 1 {
		return fmt.Sprintf("里面是 %s 个%s", comma(int(m.Count[l[0].c])), name(l[0].c))
	}
	lead := "里面主要是"
	if total > 0 && l[0].b*2 < total {
		lead = "里面有"
	}
	s := fmt.Sprintf("%s%s（%s 个）", lead, name(l[0].c), comma(int(m.Count[l[0].c])))
	if l[1].b*20 > total {
		s += fmt.Sprintf("和%s（%s 个）", name(l[1].c), comma(int(m.Count[l[1].c])))
	}
	return s
}

func comma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func Ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return ""
	case d < time.Hour:
		return tr("刚刚")
	case d < 24*time.Hour:
		return one(trf("%d 小时前", int(d.Hours())))
	case d < 30*24*time.Hour:
		return one(trf("%d 天前", int(d.Hours()/24)))
	case d < 365*24*time.Hour:
		return one(trf("%d 个月前", int(d.Hours()/24/30)))
	}
	return one(trf("%d 年前", int(d.Hours()/24/365)))
}

// ---------- 能不能删 ----------

const (
	canDelete = "ok"      // 你自己的东西
	mindful   = "careful" // 软件的数据：能删，但要说清后果
	isAppDir  = "app"     // 装好的软件：走卸载
	noDelete  = "never"   // 删了会出事
)

type Guard struct {
	Level string `json:"level"`
	Why   string `json:"why,omitempty"`
}

// 放在你自己的文件夹里，但删错了很心疼的东西
var delicate = map[string]string{
	"onedrive": "这里的文件和云端同步，删了云端也会一起删。", "xwechat_files": "微信的聊天记录和收到的文件都在这里。", "wechat_data": "微信的聊天记录和收到的文件都在这里。", "wechat files": "微信的聊天记录和收到的文件都在这里。",
	"wxwork": "企业微信的聊天记录和收到的文件都在这里。", "tencent files": "QQ 的聊天记录和收到的文件都在这里。", "com.lveditor.draft": "剪映的草稿在这里，删了就没了。",
	"my games": "游戏存档在这里，删了进度就没了。", "saved games": "游戏存档在这里，删了进度就没了。",
}

// path 必须是真实的完整路径；home 是用户文件夹；installed 判断是不是装好的软件
func GuardOf(p, home string, installed func(string) bool) Guard {
	g := guardPlace(p, home)
	// 有的软件把 C:\Program Files 整个登记成自己的位置，所以要先看这个地方本身能不能动
	if g.Level != noDelete && installed != nil && installed(p) {
		return Guard{isAppDir, tr("这是装好的软件，直接删文件夹会留下残余，请用卸载。")}
	}
	return g
}

func guardPlace(p, home string) Guard {
	if posix() {
		return guardUnix(p, home)
	}
	if isFar(p) {
		return guardFar(p, home)
	}
	low := strings.ToLower(strings.TrimRight(p, `\`))
	h := strings.ToLower(strings.TrimRight(home, `\`))
	parts := strings.Split(low, `\`)
	never := func(s string) Guard { return Guard{noDelete, tr(s)} }
	if len(parts) < 2 || parts[0] != "c:" || strings.Contains(low, `\..`) || strings.ContainsAny(low[2:], ":*?\"<>|") {
		return never("只管理 C 盘里的东西。")
	}
	top := parts[1]
	switch top {
	case "windows", "boot", "efi", "recovery", "system volume information", "perflogs", "$sysreset", "$winreagent", "config.msi", "documents and settings", "msocache":
		return never("这是 Windows 的一部分，删了电脑可能开不了机。")
	case "$recycle.bin":
		return never("回收站请整个清空。")
	case "program files", "program files (x86)":
		if len(parts) == 2 || strings.HasPrefix(parts[2], "windows") || parts[2] == "common files" || parts[2] == "modifiablewindowsapps" {
			return never("这里放着所有软件共用的文件。")
		}
		return Guard{mindful, tr("这是软件的程序文件，但没找到对应的卸载记录，多半是卸载后剩下的。")}
	case "programdata":
		if len(parts) == 2 || parts[2] == "microsoft" || parts[2] == "package cache" || parts[2] == "packages" || parts[2] == "regid.1991-06.com.microsoft" {
			return never("系统和软件靠它运行、升级和卸载。")
		}
		return Guard{mindful, tr("这是软件存的数据，删了它的设置或记录可能会丢。")}
	}
	if len(parts) == 2 {
		if strings.HasPrefix(top, "$") || strings.HasSuffix(top, ".sys") || top == "users" || top == "bootmgr" || top == "bootnxt" || top == "bootstat.dat" {
			return never("这是 Windows 的一部分，不能删。")
		}
		return Guard{mindful, tr("放在 C 盘最外层，可能有软件在用，先看看里面是什么。")}
	}
	if top != "users" {
		return Guard{mindful, tr("可能有软件在用，先看看里面是什么。")}
	}
	if low != h && !strings.HasPrefix(low, h+`\`) {
		if len(parts) == 3 || len(parts) > 2 && (parts[2] == "public" || parts[2] == "default") && len(parts) == 4 {
			return never("这是整个用户的文件夹。")
		}
		return Guard{mindful, tr("这是电脑上其他用户的东西。")}
	}
	r := strings.Split(strings.TrimPrefix(strings.TrimPrefix(low, h), `\`), `\`)
	if r[0] == "" {
		return never("这是你整个用户文件夹。")
	}
	if strings.HasPrefix(r[0], "ntuser") {
		return never("这里存着你的 Windows 设置。")
	}
	if len(r) == 1 {
		switch r[0] {
		case "desktop", "documents", "downloads", "pictures", "videos", "music", "onedrive", "appdata", "favorites", "links", "contacts", "searches", "saved games", "3d objects":
			return never("这个文件夹本身要留着，可以进去删里面的东西。")
		}
	}
	if r[0] == "appdata" {
		if len(r) < 3 || r[2] == "cbill" {
			return never("这个文件夹本身要留着，可以进去看里面的东西。")
		}
		if r[2] == "microsoft" || r[2] == "packages" || r[2] == "temp" && len(r) == 3 {
			return never("Windows 和应用商店的软件靠它运行。")
		}
		return Guard{mindful, tr("这是软件存的数据，删了它的设置、登录状态或记录可能会丢。")}
	}
	for i, x := range r {
		if w, ok := delicate[x]; ok {
			if i == len(r)-1 && x == "onedrive" {
				break
			}
			return Guard{mindful, tr(w)}
		}
	}
	if s := dearOnes(`~\` + strings.Join(r, `\`) + `\`); s != "" {
		return Guard{mindful, tr(s) + strings.TrimSpace(tr("。"))}
	}
	if strings.HasPrefix(r[0], ".") {
		return Guard{mindful, tr("这是开发工具或 AI 工具存的，再用时可能要重新下载或设置。")}
	}
	return Guard{Level: canDelete}
}
