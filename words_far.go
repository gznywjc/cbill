package main

import (
	"slices"
	"strings"
	"sync/atomic"
)

// 别的盘（D 盘、E 盘……）上的东西怎么归类、怎么说、哪些不许删。C 盘的在 words.go，两边互不影响。
//
// 别的盘和 C 盘不一样：最外层的文件夹大多是用户自己起的名字，照着名字写就是最好的说明。
// 所以顺序是：先认系统的、游戏库的、我们自己搬过去的，再看登记里哪个软件装在这里，再查词典，剩下的就是你自己的文件夹。

func isFar(p string) bool {
	return len(p) >= 2 && p[1] == ':' && p[0]|0x20 != 'c' && !posix()
}

// "D:\x" → "D:"
func driveOf(p string) string {
	if len(p) < 2 || p[1] != ':' {
		return "C:"
	}
	return strings.ToUpper(p[:1]) + ":"
}

// 固定的几种文件夹在 words_far_table.go

func movedRoot(name string) bool {
	return strings.EqualFold(name, rootZh) || strings.EqualFold(name, rootEn) || strings.EqualFold(name, rootSoft)
}

func isGames(name string) bool {
	for _, l := range gameLibs {
		if l.who == "" && l.dir == name {
			return true
		}
	}
	return false
}

func farSystemAt(top string) int {
	return slices.IndexFunc(farSystem, func(x struct{ dir, what, advice string }) bool { return x.dir == top })
}

// 从哪一层起是某个游戏。dirs 是盘符后面的各层；返回游戏在第几层（从 1 数），没有就是 0
func gameAt(dirs []string) (at int, who string) {
	for i := range dirs[:min(len(dirs), 6)] {
		for _, l := range gameLibs {
			n := 1 + strings.Count(l.dir, `\`)
			if i+n > len(dirs) || n == 1 && !strings.EqualFold(dirs[i], l.dir) || n > 1 && !strings.EqualFold(strings.Join(dirs[i:i+n], `\`), l.dir) {
				continue
			}
			if l.who == "" && i > 0 { // “游戏”这种名字，只在最外层才算数
				continue
			}
			if sub, w := gameAt(dirs[i+n:]); sub > 0 { // D:\Games\SteamLibrary\steamapps\common 这样套着的，以里面的为准
				return i + n + sub, w
			}
			return i + n + 1, l.who
		}
	}
	return 0, ""
}

// ---------- 归类 ----------

// 直接放在盘最外层的系统文件
func farSysFile(name string) bool {
	switch strings.ToLower(name) {
	case "pagefile.sys", "swapfile.sys", "hiberfil.sys", "bootmgr", "bootnxt", "bootsect.bak", "bootstat.dat":
		return true
	}
	return false
}

func bucketFar(p []string) string {
	dirs := p[:len(p)-1]
	pre := strings.ToUpper(dirs[0])
	if len(dirs) < 2 { // 最外层的文件：系统的单独说，你自己的合在一起
		if farSysFile(p[len(p)-1]) {
			return pre + `\` + p[len(p)-1]
		}
		return pre + `\`
	}
	rest := dirs[1:]
	if n := farDepth(rest); len(rest) > n {
		rest = rest[:n]
	}
	return pre + `\` + strings.Join(rest, `\`) + `\`
}

func farDepth(rest []string) int {
	top := strings.ToLower(rest[0])
	switch {
	case top == "$recycle.bin" || top == "system volume information" || farSystemAt(top) >= 0:
		return 1
	case movedRoot(rest[0]):
		if len(rest) > 1 {
			return 1 + bucketDepth(rest[1:])
		}
		return 1
	case top == "users" || top == "programdata":
		return 3
	}
	for i := range rest[:min(len(rest), 5)] {
		if farChats[strings.ToLower(rest[i])] {
			return i + 1
		}
	}
	if at, _ := gameAt(rest); at > 0 {
		return at
	}
	switch top {
	case "downloads", "desktop", "onedrive", "下载", "download":
		return 1
	}
	if softHomes[top] && len(rest) > 1 && isMaker(rest[1]) {
		return 3
	}
	return 2
}

// ---------- 登记里写着装在别的盘的软件 ----------

type softAt struct{ dir, name string } // dir 是小写、以 \ 结尾

type farKnown struct {
	at   []softAt
	have map[string]bool // 哪些游戏平台还装着
}

var farSofts atomic.Pointer[farKnown]

// 登记的位置常常多写了一层：D:\Foo\bin、D:\Foo\app\1.2.3
func trimSoftDir(dir string) string {
	p := strings.Split(strings.ToLower(strings.TrimRight(dir, `\`)), `\`)
	for len(p) > 2 {
		switch s := p[len(p)-1]; {
		case strings.Trim(s, "0123456789.v_-") == "", strings.HasPrefix(s, "app-"):
		case s == "bin", s == "bin64", s == "bin32", s == "app", s == "x64", s == "x86", s == "win64", s == "win32", s == "program", s == "current", s == "application", s == "client", s == "64bit":
		default:
			return strings.Join(p, `\`) + `\`
		}
		p = p[:len(p)-1]
	}
	return strings.Join(p, `\`) + `\`
}

// 软件名单变了就换一份。名单里没有装在别的盘的，也要换：用来判断游戏平台还在不在
func setFarSofts(l []Soft) {
	k := &farKnown{have: map[string]bool{}}
	for _, s := range l {
		n := strings.ToLower(s.Name)
		for who, signs := range libSigns {
			for _, x := range signs {
				k.have[who] = k.have[who] || strings.Contains(n, x)
			}
		}
		if s.Dir == "" || s.Broken || !isFar(s.Dir) {
			continue
		}
		dir := trimSoftDir(s.Dir)
		if tooWide(strings.TrimSuffix(dir, `\`)) {
			continue
		}
		k.at = append(k.at, softAt{dir, softTitle(s.Name)})
	}
	farSofts.Store(k)
}

// 有的软件把装软件的总文件夹登记成了自己的，不能整个算在它头上
func tooWide(dir string) bool {
	p := strings.Split(dir, `\`)
	return len(p) == 2 && (softHomes[p[1]] || isGames(p[1]) || movedRoot(p[1]) || shared[plainName(p[1])])
}

// 去掉版本号这些：“7-Zip 25.01 (x64)” → “7-Zip”
func softTitle(s string) string {
	if i := strings.IndexAny(s, "(（"); i > 1 {
		s = s[:i]
	}
	w := strings.Fields(s)
	for len(w) > 1 && strings.Trim(strings.ToLower(w[len(w)-1]), "0123456789.v") == "" && strings.Contains(w[len(w)-1], ".") {
		w = w[:len(w)-1]
	}
	for len(w) > 1 && (strings.EqualFold(w[len(w)-1], "version") || w[len(w)-1] == "版本" || w[len(w)-1] == "-") {
		w = w[:len(w)-1]
	}
	return strings.Join(w, " ")
}

// b 是小写、以 \ 结尾的位置。返回它是哪个软件的，和管到第几个字
func softHere(b string) (name string, end int) {
	k := farSofts.Load()
	if k == nil {
		return "", 0
	}
	for _, s := range k.at {
		if len(s.dir)-1 > end && strings.HasPrefix(b, s.dir) {
			name, end = s.name, len(s.dir)-1
		}
	}
	return
}

// ---------- 说明 ----------

func gameTitle(b, dir string) string {
	if g, ok := gameNames[strings.ToLower(dir)]; ok {
		if english.Load() {
			return g[1]
		}
		return g[0]
	}
	if n, end := softHere(b); n != "" && strings.HasSuffix(b[:end], strings.ToLower(`\`+dir)) { // 登记里的名字多半是翻译过的
		return n
	}
	if i := strings.LastIndexByte(dir, '('); i > 0 && strings.HasSuffix(dir, ")") && strings.Trim(dir[i+1:len(dir)-1], "0123456789") == "" { // WeGame：游戏名(2000123)
		return strings.TrimSpace(dir[:i])
	}
	return dir
}

// 和 look 一样：whole 表示说的正好就是这个文件夹。w.match 空着表示只是照着名字说的
func lookFar(place string) (Word, bool) {
	w, whole := farWord(place)
	for _, x := range farAdvice { // 词典里“建议搬到别的盘”是对 C 盘说的
		if w.advice == tr(x[0]) {
			w.advice = tr(x[1])
		}
	}
	return w, whole
}

var farAdvice = [][2]string{{"看完、装完的可以删，想留的建议搬到别的盘", "看完、装完的可以删"}, {"你自己决定，大文件建议搬到别的盘", "你自己决定"}, {"不用的可以删，常用的建议搬到别的盘", "不用的可以删，再用会重新下载"}}

func farWord(place string) (w Word, whole bool) {
	place = strings.TrimSuffix(place, `\`)
	p := strings.Split(place, `\`)
	b := strings.ToLower(place) + `\`
	if len(p) < 2 {
		return Word{"", trf("放在 %s 盘最外面的文件", strings.TrimSuffix(p[0], ":")), tr("你自己决定"), "mine", "ask", ""}, false
	}
	top, last := strings.ToLower(p[1]), len(p) == 2
	switch i := farSystemAt(top); {
	case i >= 0:
		x := farSystem[i]
		w = Word{x.dir, tr(x.what), tr(x.advice), "sys", "ok", ""}
		if top == "windowsapps" {
			w.kind = "app"
		} else if top == "wpsystem" {
			w.kind = "data"
		}
		return w, last
	case top == "$recycle.bin" || top == "system volume information" || last && farSysFile(p[1]):
		w, _ = look(`C:` + place[2:])
		return w, last
	case movedRoot(p[1]):
		return lookMoved(p)
	case top == "programdata":
		return look(`C:` + place[2:])
	case top == "users" && len(p) > 3:
		if w, whole = look(`C:` + place[2:]); w.kind == "unk" || strings.EqualFold(p[3], "appdata") {
			w = Word{"", tr("另一个用户文件夹"), tr("多半是以前的系统留下的，先看看里面有什么"), "mine", "ask", ""}
			if strings.EqualFold(p[3], "appdata") {
				w.kind, w.what = "data", tr("另一个用户文件夹里软件的数据")
			}
		}
		return w, whole && w.match != ""
	}
	dirs := p[1:]
	if at, who := gameAt(dirs); at > 0 && at <= len(dirs) {
		dir := dirs[at-1]
		w = Word{"game", gameTitle(strings.ToLower(p[0]+`\`+strings.Join(dirs[:at], `\`))+`\`, dir), tr("不玩了可以直接卸载"), "app", "ask", ""}
		if libOwn[strings.ToLower(dir)] {
			w.what = trf("%s 游戏平台", tr(who))
		}
		return w, at == len(dirs)
	} else if at > 0 && who != "" { // 游戏库这一层自己
		return Word{"game", trf("%s 的游戏", tr(who)), tr("不玩了可以直接卸载"), "app", "ask", ""}, true
	}
	if g, ok := gameNames[top]; ok {
		if w = (Word{"game", g[0], tr("不玩了可以直接卸载"), "app", "ask", ""}); english.Load() {
			w.what = g[1]
		}
		return w, last
	}
	if n, end := softHere(b); n != "" {
		if chat := chatIn(b); chat > end { // 软件的文件夹里放着聊天记录
			return look(`C:` + place[2:])
		}
		const pf = `c:\program files\`
		if x, e, _ := nameOf(pf + b[3:]); x != nil && e-len(pf)+3 == end && english.Load() { // 登记的是中文名，词典里有英文的
			n = strings.TrimSpace(x.en)
		}
		return Word{"soft", spaced(n, "的程序"), tr("不用了可以直接卸载"), "app", "ok", ""}, end == len(b)-1
	}
	if softHomes[top] && len(p) > 2 {
		return look(`C:\Program Files\` + strings.Join(p[2:], `\`))
	}
	for _, x := range farWords {
		name, tail := strings.CutSuffix(x.match, "*")
		if top != name && !(tail && strings.HasPrefix(top, name)) {
			continue
		}
		if x.what = tr(x.what); x.what == "" {
			x.what = p[1]
		}
		x.advice = tr(x.advice)
		return x, last
	}
	if softHomes[top] {
		return Word{"", p[1], tr("里面是装好的软件，不用了可以直接卸载"), "app", "ok", ""}, false
	}
	// 词典里“C 盘最外层”和“用户文件夹里”的，放在别的盘最外层一样认得
	if w, whole = look(`C:` + place[2:]); w.kind != "unk" && (w.match != "" || top != "python") {
		return w, whole
	}
	if w, whole = look(`~` + place[2:]); w.kind != "unk" {
		return w, whole
	}
	// 直接放在最外层的软件：只认游戏平台、聊天软件、大公司，别的名字太像用户自己起的
	if n, _, _ := nameOf(`c:\program files\` + b[3:]); n != nil && n.dir != "origin" {
		if s := sayOf(n.say).id; s == "play" || s == "emu" || s == "chat" || s == "maker" {
			return look(`C:\Program Files\` + place[3:])
		}
	}
	return Word{"", p[1], tr("你自己的文件夹，删不删由你定"), "mine", "ask", ""}, last
}

// 我们从 C 盘搬过来的，照它原来的位置来说
func lookMoved(p []string) (w Word, whole bool) {
	if len(p) < 3 {
		return Word{"moved", tr("从 C 盘搬来的"), tr("在“清理”页能搬回去"), "mine", "ask", ""}, true
	}
	if w, whole = look(`~\` + strings.Join(p[2:], `\`)); w.kind == "unk" {
		w, whole = Word{"", p[2], "", "mine", "ask", ""}, false
	}
	if w.verdict == "clean" { // 清理规则只管 C 盘
		w.verdict = "ask"
	}
	w.clean, w.advice = "", tr("从 C 盘搬来的，在“清理”页能搬回去")
	if w.kind != "mine" {
		w.advice = tr("从 C 盘搬来的，软件还在用，别手动删；在“清理”页能搬回去")
	}
	return w, whole && w.match != ""
}

func chatIn(b string) int {
	for d := range farChats {
		if i := strings.Index(b, `\`+d+`\`); i >= 0 {
			return i + 1 + len(d)
		}
	}
	return 0
}

// ---------- 能不能删 ----------

func guardFar(p, home string) Guard {
	low := strings.ToLower(strings.TrimRight(p, `\`))
	if strings.HasPrefix(low, strings.ToLower(home[:min(2, len(home))])) && strings.HasPrefix(low[2:]+`\`, `\users\`) { // 用户文件夹整个在这个盘上，和在 C 盘一样管
		return guardPlace("c:"+p[2:], "c:"+home[2:])
	}
	parts := strings.Split(low, `\`)
	never := func(s string) Guard { return Guard{noDelete, tr(s)} }
	if len(parts) < 2 || strings.Contains(low, `\..`) || strings.ContainsAny(low[2:], ":*?\"<>|") {
		return never("这是整个盘，不能删。")
	}
	top := parts[1]
	switch {
	case top == "$recycle.bin":
		return never("回收站请整个清空。")
	case top == "system volume information" || farSystemAt(top) >= 0 || strings.HasPrefix(top, "$") || len(parts) == 2 && (farSysFile(top) || strings.HasSuffix(top, ".sys")):
		return never("这是 Windows 的一部分，不能删。")
	case top == "program files" || top == "program files (x86)" || top == "programdata":
		return guardPlace("c:"+low[2:], home)
	case movedRoot(top):
		if len(parts) == 2 {
			return never("这个文件夹本身要留着，可以进去删里面的东西。")
		}
		if strings.EqualFold(top, rootSoft) {
			return Guard{mindful, tr("这是从 C 盘搬来的软件数据，软件还在用，删了就没了。")}
		}
	}
	for _, x := range parts[1:] {
		if w, ok := delicate[x]; ok {
			return Guard{mindful, tr(w)}
		}
	}
	at, who := gameAt(parts[1:])
	if last := parts[len(parts)-1]; at == 0 && (last == "steamapps" || strings.HasPrefix(last, "steamlibrary")) { // 包着游戏库的那两层
		at, who = len(parts), "Steam"
	}
	if at > 0 && who != "" {
		k := farSofts.Load()
		here := k == nil || k.have[who] || who == "Xbox" // 平台还装着
		if here && at > len(parts)-1 {
			return never("这里放着平台装的所有游戏，请在平台里一个个卸载。")
		}
		if here {
			return Guard{isAppDir, trf("这是 %s 装的游戏，直接删会留下残余。请用卸载；软件列表里没有它的话，在 %s 里卸载。", tr(who), tr(who))}
		}
		return Guard{mindful, tr("这是游戏的程序文件，但装它的平台已经不在了，多半是重装系统前留下的。")}
	}
	switch w, _ := lookFar(p); w.kind {
	case "sys":
		return never("这是 Windows 的一部分，不能删。")
	case "app":
		return Guard{mindful, tr("这是软件的程序文件，但没找到对应的卸载记录，多半是卸载后剩下的。")}
	case "data", "model":
		if strings.Contains(low+`\`, `\node_modules\`) { // 你自己项目里的依赖
			break
		}
		return Guard{mindful, w.advice + strings.TrimSpace(tr("。"))}
	default:
		if w.advice == tr("同步的文件，删了云端也会一起删") || w.advice == tr("每个虚拟机都是一整套系统，删了里面的东西就全没了") {
			return Guard{mindful, w.advice + strings.TrimSpace(tr("。"))}
		}
	}
	return Guard{Level: canDelete}
}

func insideSoft(q, dir string) bool {
	if !strings.HasPrefix(q, dir+`\`) {
		return false
	}
	for _, x := range strings.Split(q[len(dir)+1:], `\`) {
		if yoursInside[x] || farChats[x] {
			return false
		}
	}
	return true
}
