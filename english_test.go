//go:build !windows

package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var cjk = regexp.MustCompile(`[\x{4e00}-\x{9fff}]`)

// 界面上会出现的每一句中文，都要在 english.go 里有对应的英文。
// 加了新词条却没写英文时，这里会列出来。
func TestEverythingHasEnglish(t *testing.T) {
	skip := map[string]bool{"etw_windows.go": true, "main_other.go": true, "mem_windows.go": true, "mft.go": true, "mft_windows.go": true, "move_other.go": true, "selftest_clean_windows.go": true, "selftest_disks_windows.go": true, "selftest_move_windows.go": true, "selftest_setup_windows.go": true, "selftest_who_windows.go": true, "selftest_ci_windows.go": true, "selftest_windows.go": true, "state.go": true, "who_windows.go": true, "window_windows.go": true, "words_far_table.go": true, "sys_words.go": true, "selftest_unix.go": true, "selftest_linux.go": true, "selftest_darwin.go": true, "selftest_wrote_unix.go": true, "selftest_move_unix.go": true} // 自测、日志用的不翻
	files, _ := os.ReadDir(".")
	fs := token.NewFileSet()
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || strings.HasPrefix(n, "english") || skip[n] {
			continue
		}
		p, err := parser.ParseFile(fs, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		inside := "" // 只写进测试日志的几个函数不用翻
		ast.Inspect(p, func(x ast.Node) bool {
			if fn, ok := x.(*ast.FuncDecl); ok {
				inside = fn.Name.Name
			}
			b, ok := x.(*ast.BasicLit)
			if !ok || b.Kind != token.STRING || inside == "dump" || inside == "depthUnix" || inside == "guardUnix" && strings.HasPrefix(s0(b), "desktop ") || inside == "desktopEntry" || inside == "policyText" || inside == "Text" || inside == "main" && !strings.Contains(b.Value, "管理员") {
				return true
			}
			s, _ := strconv.Unquote(b.Value)
			if !cjk.MatchString(s) || inside == "Inside" || inside == "trayTitle" || strings.Contains(s, "副本") || strings.Contains(s, "|安装") || strings.HasPrefix(s, "你在帮") || s == "问是谁开着" || s == "整个重数 " || strings.Contains(s, `"what"`) || strings.HasPrefix(s, "\n直接回答") || s == "资料：\n" || s == " 盘" || s == "只回复两个字：可以" || s == "安装程序" || s == "版本" {
				return true
			}
			if _, ok := inEnglish[s]; !ok && !known(s) {
				t.Errorf("%s 缺英文：%q", fs.Position(b.Pos()), s)
			}
			return true
		})
	}
	js := map[string]string{}
	if err := json.Unmarshal([]byte(pageEnglish), &js); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{"C 盘账本": true}
	for _, m := range regexp.MustCompile(`\bT\('([^']+)'`).FindAllStringSubmatch(page, -1) {
		used[m[1]] = true
	}
	body := page[strings.Index(page, `<div id="app">`):strings.LastIndex(page, "<script>")]
	for _, m := range regexp.MustCompile(`>([^<>]+)<|(?:title|placeholder)="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		if s := strings.TrimSpace(m[1] + m[2]); cjk.MatchString(s) {
			used[s] = true
		}
	}
	hole := regexp.MustCompile(`\{\d\}`)
	for s := range used {
		if e, ok := js[s]; !ok {
			t.Errorf("ui/en.json 缺英文：%q", s)
		} else if a, b := hole.FindAllString(s, -1), hole.FindAllString(e, -1); len(a) != len(b) || cjk.MatchString(e) {
			t.Errorf("对不上：%q %q", s, e)
		}
	}
	for s := range js {
		if !used[s] {
			t.Errorf("ui/en.json 里多出来的：%q", s)
		}
	}
	script := regexp.MustCompile(`(?m)/\*.*?\*/|(^|[\s;}])// .*$|\bT\('[^']*'|\[的和、，）\)”.\]|\(的程序\|存的数据\|的数据\)`).ReplaceAllString(page[strings.LastIndex(page, "<script>"):], "")
	for i, l := range strings.Split(script, "\n") {
		if cjk.MatchString(l) {
			t.Errorf("界面脚本第 %d 行有没包 T() 的中文：%s", i, cjk.FindString(l))
		}
	}
	if s := func() string { english.Store(true); defer english.Store(false); return pageNow() }(); !strings.Contains(s, `<html lang="en"`) || !strings.Contains(s, "C Drive Ledger") {
		t.Error("英文页面没有生效")
	}
	verb := regexp.MustCompile(`%[a-z]`)
	for zh, e := range inEnglish {
		if a, b := verb.FindAllString(zh, -1), verb.FindAllString(e, -1); strings.Join(a, "") != strings.Join(b, "") {
			t.Errorf("占位符对不上：%q %q", zh, e)
		}
		if cjk.MatchString(e) {
			t.Errorf("英文里有中文：%q", e)
		}
	}
}

func s0(b *ast.BasicLit) string { s, _ := strconv.Unquote(b.Value); return s }

// 不显示给人看的：软件名的对照表、计划任务名
func known(s string) bool {
	if strings.HasPrefix(s, `~\`) { // 路径
		return true
	}
	for _, n := range names { // 软件名在表里自带英文，appnames_test.go 会查
		if n.zh == s || n.dir == strings.ToLower(s) {
			return true
		}
	}
	_, soft := dataOf[s]
	_, prog := programs[s]
	_, class := manyEnglish[s]
	for _, n := range classNames {
		class = class || n == s
	}
	for _, k := range kinds {
		class = class || k.Name == s
	}
	return soft || prog || class || strings.Contains(s, "<Task") || strings.HasPrefix(s, "<RegistrationInfo>")
}

func TestEnglishOutput(t *testing.T) {
	english.Store(true)
	defer english.Store(false)
	for in, want := range map[string]string{`~\AppData\Local\pip\cache\`: "Python packages (pip)", `C:\Program Files\Steam\`: "Steam app files", `~\AppData\Local\b1\x\`: "Black Myth: Wukong saves and settings", `~\AppData\Local\nosuch\x\`: "nosuch data", `C:\什么\`: "Unidentified locations"} {
		if g := Explain(in).what; g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
	if g := Program("svchost.exe"); g != "Windows services" {
		t.Error(g)
	}
	f := newFake()
	d := NewDesk(f)
	wait(t, func() bool { _, busy := d.Softs(); return !busy })
	var l Listing
	wait(t, func() bool { l = d.List(fakeHome+`\Downloads`, false); return !l.Busy })
	for _, x := range l.Items {
		for _, s := range []string{x.Desc, strings.ReplaceAll(strings.ReplaceAll(x.Hint, "操作系统课件", ""), "毕业典礼素材", ""), x.Guard.Why} {
			if cjk.MatchString(s) {
				t.Errorf("还有中文：%s：%s", x.Name, s)
			}
		}
	}
	if x := find(l, "QQ_9.9.31_x64.exe"); x.Desc != "QQ installer, downloaded from im.qq.com" {
		t.Error(x.Desc)
	}
	if x := find(l, "毕业典礼素材"); x.Desc != "Mostly videos (2)" {
		t.Error(x.Desc)
	}
	_, texts, _ := d.material([]string{fakeHome + `\AppData\Local\b1`}, "")
	if cjk.MatchString(texts[0]) {
		t.Error(texts[0])
	}
}

// 对照表和词典里的每一条，英文界面里都不能冒出中文
func TestPlacesInEnglish(t *testing.T) {
	setLang("en")
	defer setLang("zh")
	han := regexp.MustCompile(`\p{Han}|。|，`)
	try := func(b string) {
		if w := Explain(b); han.MatchString(w.what+w.advice) && !han.MatchString(b) {
			t.Errorf("%s：%s / %s", b, w.what, w.advice)
		}
	}
	for _, x := range words {
		try(strings.TrimPrefix(x.match, `\`))
		try(x.match + `\x`)
	}
	for i := range names {
		d := strings.ReplaceAll(names[i].dir, "*", "1")
		for _, r := range []string{`~\AppData\Local\`, `~\AppData\LocalLow\`, `~\AppData\Roaming\`, `C:\ProgramData\`, `C:\Program Files\`, `C:\`, `~\`, `~\Documents\`} {
			try(r + d)
			try(r + d + `\zzz\q`)
		}
	}
}

// 问 AI 时发出去的话：位置写成这个系统的样子，用户名换成 ~，不冒出 C: 和反斜杠
func TestAskOnMac(t *testing.T) {
	as(t, onMac, func() {
		ownHome = strings.Split(fakeHome, `\`)
		d := NewDesk(newFake())
		_, texts, err := d.material([]string{fakeHome + `\Downloads`}, "")
		if err != nil || len(texts) != 1 {
			t.Fatal(texts, err)
		}
		if s := texts[0]; !strings.Contains(s, "位置：~/Downloads") || strings.ContainsAny(s, `\`) || strings.Contains(s, "小林") || strings.Contains(s, "C:") {
			t.Error(s)
		}
	})
}
