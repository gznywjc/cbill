package main

import (
	"strings"
	"testing"
	"time"
)

// 清理规则的底线：位置写得够具体，通配符管得住，说明和账单对得上
func TestCleanRulesStaySafe(t *testing.T) {
	// 出现在位置最后的名字，必须本身就说明它是缓存、临时文件或安装残留
	ends := map[string]bool{"temp": true, "cache": true, "code cache": true, "gpucache": true, "dawncache": true, "dawngraphitecache": true, "dawnwebgpucache": true, "shadercache": true, "grshadercache": true, "graphitedawncache": true, "cache2": true, "_cacache": true,
		"deliveryoptimization": true, "reportarchive": true, "reportqueue": true, "minidump": true, "livekernelreports": true, "crashdumps": true, "pending": true, "download": true, "windows.old": true,
		"d3dscache": true, "dxcache": true, "dxccache": true, "vkcache": true, "glcache": true, "displaydriver": true, "downloader": true, "framethumbnail": true, "audiowave": true, "recognize": true, "algorithmcache": true}
	vars := []string{"%LOCALAPPDATA%", "%APPDATA%", "%PROGRAMDATA%", "%USERPROFILE%", "%SystemRoot%", "%SystemDrive%"}
	ids, names, where := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, r := range cleanRules {
		if ids[r.ID] || names[r.Name] || r.Note == "" {
			t.Error("编号或名字重复，或没写后果：", r.ID)
		}
		ids[r.ID], names[r.Name] = true, true
		if (r.App == "") != (len(r.Procs) == 0) {
			t.Error("有软件名就要有程序名：", r.ID)
		}
		for _, p := range r.Procs {
			if p != strings.ToLower(p) || !strings.HasSuffix(p, ".exe") {
				t.Error("程序名要小写：", p)
			}
		}
		if len(r.Dirs)+len(r.Files) == 0 && r.Tool == "" {
			t.Error("没写清哪里：", r.ID)
		}
		if r.On && (r.Say != "" || r.Tool != "" && r.Tool != "delivery") { // 找不回来的、会拖慢东西的、要等很久的，都由用户自己勾
			t.Error("这个不该默认勾选：", r.ID)
		}
		for _, d := range append(append([]string{}, r.Dirs...), r.Files...) {
			seg := strings.Split(d, `\`)
			known := false
			for _, v := range vars {
				known = known || seg[0] == v
			}
			if !known || len(seg) < 2 || strings.Contains(d, "..") || strings.Contains(d, "/") || strings.Contains(d, `\\`) {
				t.Error("位置写得不对：", d)
			}
			if k := strings.ToLower(d); where[k] != "" {
				t.Errorf("%s 和 %s 管着同一个位置：%s", r.ID, where[k], d)
			} else {
				where[k] = r.ID
			}
		}
		for _, d := range r.Dirs {
			seg := strings.Split(d, `\`)
			if !ends[strings.ToLower(seg[len(seg)-1])] {
				t.Error("最后一层看不出是缓存：", d)
			}
			for i, s := range seg {
				if strings.Contains(s, "*") && (i == 0 || i == len(seg)-1 || strings.Count(s, "*") > 1 || i == 1 && s == "*") {
					t.Error("通配符太宽：", d)
				}
			}
			x := strings.ReplaceAll(shortVars.Replace(d), "*", "某某")
			b := Bucket(strings.Replace(x, "~", `C:\Users\Bob`, 1) + `\a\f`)
			if !strings.EqualFold(b, x+`\`) && !strings.HasPrefix(strings.ToLower(b), strings.ToLower(x)+`\`) {
				t.Errorf("账单里没有单独记：%s => %s", d, b)
			}
			if w := Explain(b); w.clean != r.ID || w.what != r.Name || r.Say == "" && (w.kind != "cache" || w.verdict != "clean") {
				t.Errorf("账单上的说明和规则对不上：%s => %+v", d, w)
			}
		}
		for _, f := range r.Files {
			seg := strings.Split(f, `\`)
			if strings.Contains(strings.Join(seg[:len(seg)-1], `\`), "*") || !strings.Contains(seg[len(seg)-1], ".") {
				t.Error("文件写得太宽：", f)
			}
		}
	}
}

// 同一个软件文件夹里，缓存归缓存，别的还归别的
func TestCacheKeptApart(t *testing.T) {
	const u = `C:\Users\Bob\AppData\Local\Google\Chrome\User Data\`
	for in, want := range map[string]string{
		u + `Default\Cache\Cache_Data\f_01`:                  `~\AppData\Local\Google\Chrome\User Data\Default\Cache\`,
		u + `profile 3\code cache\js\x`:                      `~\AppData\Local\Google\Chrome\User Data\profile 3\code cache\`,
		u + `Default\Login Data`:                             `~\AppData\Local\Google\Chrome\`,
		u + `Default\Service Worker\CacheStorage\x\y`:        `~\AppData\Local\Google\Chrome\`,
		u + `Default\Cache`:                                  `~\AppData\Local\Google\Chrome\`, // 是个同名文件，不是文件夹
		u + `Default\Extensions\abc\Cache\x`:                 `~\AppData\Local\Google\Chrome\`,
		`C:\Windows\SoftwareDistribution\Download\ab\x.cab`:  `C:\Windows\SoftwareDistribution\Download\`,
		`C:\Windows\SoftwareDistribution\DataStore\x.edb`:    `C:\Windows\SoftwareDistribution\`,
		`C:\Users\Bob\AppData\Local\foo-updater\pending\a`:   `~\AppData\Local\foo-updater\pending\`,
		`C:\Users\Bob\AppData\Local\JianyingPro\User Data\x`: `~\AppData\Local\JianyingPro\User Data\`,
	} {
		if g := Bucket(in); g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
	for in, clean := range map[string]string{`~\AppData\Local\Google\Chrome\`: "", `~\AppData\Local\foo-updater\pending\`: "updater", `C:\Windows.old\Users\`: "oldwin", `C:\Windows\WinSxS\`: "winsxs", `C:\Windows\`: "", `~\AppData\Local\JianyingPro\User Data\`: ""} {
		if w := Explain(in); w.clean != clean {
			t.Errorf("%s => %+v", in, w)
		}
	}
	if r := cleanFile(`C:\Windows\memory.dmp`); r == nil || r.ID != "bluescreen" || cleanFile(`C:\Windows\explorer.exe`) != nil || cleanFile(`~\MEMORY.DMP`) != nil {
		t.Error("蓝屏记录认错了")
	}
	if !hasDeeper(`~\AppData\Local\Google\Chrome\`) || hasDeeper(`~\AppData\Local\Google\Chrome\User Data\Default\Cache\`) || hasDeeper(`~\Downloads\`) {
		t.Error("扫描时该不该继续细分，判断不对")
	}
}

func TestWildcard(t *testing.T) {
	for _, c := range []struct {
		pat, name string
		ok        bool
	}{{"*", "a", true}, {"Profile *", "profile 12", true}, {"Profile *", "Profile", false}, {"*-updater", "x-updater", true}, {"*-updater", "x-updater2", false}, {"thumbcache_*.db", "thumbcache_96.db", true}, {"thumbcache_*.db", "thumbcache_.d", false}, {"Cache", "cache", true}, {"Cache", "Cache2", false}, {"ab*ba", "aba", false}} {
		if wild(c.pat, c.name) != c.ok {
			t.Error(c)
		}
	}
	chrome := ruleByID("chrome")
	for _, n := range []string{"Cookies", "cookies-journal", "Login Data", "Login Data For Account", "Bookmarks", "History", "Local Storage", "IndexedDB", "Preferences"} {
		if !chrome.keeps(n) {
			t.Error("这个要留着：", n)
		}
	}
	for _, n := range []string{"f_000001", "data_0", "index", "Cache_Data", "js", "wasm"} {
		if chrome.keeps(n) {
			t.Error("这个可以清：", n)
		}
	}
	if ruleByID("temp").keeps("Cookies") || !ruleByID("cloudmusic").keeps("a.NCM") || !ruleByID("nvidia").keeps("Config") {
		t.Error("要留的名字不对")
	}
}

func TestCleanListAndRefuseBusy(t *testing.T) {
	c := &fakeCleaner{busy: "edge"}
	w := NewWeb(&fakeHost{}, c, homeOnly{}, nil)
	t0 := time.Now()
	l := w.list(false)
	if len(l) != len(cleanRules) || time.Since(t0) > time.Second {
		t.Fatal(len(l))
	}
	at := map[string]int{}
	for i, x := range l {
		at[x.ID] = i
		if (x.Busy != "") != (x.ID == "edge") || x.Dev != ruleByID(x.ID).Dev || x.On != ruleByID(x.ID).On {
			t.Errorf("%+v", x)
		}
	}
	if at["temp"] > at["chrome"] || at["recycle"] > at["pip"] || !l[0].On || !l[len(l)-1].Dev {
		t.Error("顺序：先是默认勾选的，写代码的人才有的放最后", at)
	}
	if !w.start([]string{"edge", "chrome"}) {
		t.Fatal("没开始")
	}
	wait2(t, func() bool { return !w.Job().Running })
	if j := w.Job(); strings.Join(c.got, ",") != "chrome" || !strings.Contains(j.Note, "先关掉 Edge 浏览器 再清") {
		t.Fatal(c.got, j)
	}
}

func wait2(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 300 && !ok(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ok() {
		t.Fatal("等太久了")
	}
}
