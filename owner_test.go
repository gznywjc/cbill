//go:build !windows

package main

import (
	"testing"
	"time"
)

func TestPlaceOwner(t *testing.T) {
	as(t, onMac, func() {
		for p, want := range map[string]string{
			"/private/var/db/diagnostics/Persist": "macOS", "/private/var/protected/x": "macOS", "/System/Library/AssetsV2/com_apple_MobileAsset_Font/x": "macOS", "/Library/Apple/usr": "macOS", "/usr/libexec": "macOS",
			"/Library/Caches/com.apple.iconservices.store": "macOS", "/Library/Application Support/Apple/x": "macOS",
			"/Users/me/Library/Biome/streams": "macOS", "/Users/me/Library/Containers/com.apple.abcd/Data": "macOS", "/Users/me/Library/Preferences": "macOS",
			"/Applications/Slack.app/Contents/MacOS": "装或更新 Slack 的程序", "/Applications/Google Chrome.app": "装或更新 Chrome 浏览器的程序", "/Library/Developer/CommandLineTools/usr/bin": "装或更新 Xcode 的程序",
			"/opt/homebrew/Cellar/node/22/bin": "多半是 Homebrew", "/usr/local/Cellar/x": "多半是 Homebrew", "/usr/local/lib/node_modules/x": "多半是 npm",
			"/Users/me/Library/Containers/com.tencent.xinWeChat/Data/Documents": "多半是微信", "/Users/me/Library/Group Containers/ABCDE12345.com.company.Thing/a": "多半是 Thing", "/Users/me/Library/Application Support/Foobar/a": "多半是 Foobar",
			"/Users/me/Library/Saved Application State/com.tinyspeck.slackmacgap.savedState": "多半是 Slack", "/private/var/folders/ab/xyz123/T/com.google.Chrome/x": "多半是 Chrome 浏览器", "/private/var/folders/ab/xyz123/C/com.apple.QuickLook": "macOS",
			"/Users/me/.Trash/x": "多半是访达", "/Users/me/Pictures/Photos Library.photoslibrary/originals/0": "多半是“照片”", "/Users/me/Movies/旅行.fcpbundle/a": "多半是 Final Cut Pro", "/Users/me/Movies/JianyingPro/User Data": "多半是剪映专业版",
			"/Users/me/.docker/x": "多半是 Docker", "/Users/me/.npm/_cacache": "多半是 npm", "/Users/me/Library/Developer/Xcode/DerivedData/x": "多半是 Xcode",
			// 谁都可能写的，说不出来
			"/Users/me/Downloads": "", "/Users/me/Downloads/x": "", "/Users/me/Movies": "", "/Users/me/Desktop/a": "", "/Users/me": "", "/Users/me/work/x": "", "/private/tmp/x": "", "/usr/local/bin": "", "/private/var/folders/ab/xyz123/T": "", "/private/var/folders/ab/xyz123/T/tmp.a83bd": "",
			"/Users/me/Library/Application Support/Caches/x-updater": "", "/Users/me/Library/Caches/tmp": "", "/Users/me/.cache": "", "/Users/me/.local/share": "", "/": "", "/Users/me/Library/Containers/0A1B2C3D-1111-2222-3333-444455556666": "",
			"/Users/me/Library/Mobile Documents/com~apple~CloudDocs/a": "",
		} {
			got := placeOwner(p)
			if got != "" {
				got = Program(got)
			}
			if got != want {
				t.Errorf("%s → %q，想要 %q", p, got, want)
			}
		}
		if r := appRoot("/Applications/Adobe Photoshop 2026/Adobe Photoshop 2026.app/Contents/x"); r != "/Applications/Adobe Photoshop 2026/Adobe Photoshop 2026.app" {
			t.Error(r)
		}
		if Program(whoUnknown) != "说不准是谁" {
			t.Error(Program(whoUnknown))
		}
	})
	as(t, onLinux, func() {
		for p, want := range map[string]string{"/home/me/.cache/google-chrome/Default": "多半是 Chrome 浏览器", "/home/me/.local/share/Steam/x": "多半是 Steam", "/home/me/.local/share/Trash/files": "多半是文件管理器", "/home/me/Videos": "", "/home/me/.cache/thumbnails/large": "", "/home/me/snap/firefox/common": "多半是 Firefox 浏览器"} {
			got := placeOwner(p)
			if got != "" {
				got = Program(got)
			}
			if got != want {
				t.Errorf("%s → %q，想要 %q", p, got, want)
			}
		}
	})
}

func TestGlanceShortWriteAfterPause(t *testing.T) {
	start := time.Now()
	var n uint64
	g := Glance{
		read: func(l []tally) []tally { return append(l, tally{11, 1, n}) },
		name: func(int) string { return "dd" },
		open: func(int) []string { return []string{"/samples"} },
	}
	yes := func() bool { return true }
	g.Tick(start)
	g.Wake(start.Add(time.Second), yes)
	g.gap = 5 * time.Second
	g.Wake(start.Add(4*time.Second), yes) // 新文件还没写内容
	n = 400 << 20
	g.Wake(start.Add(5*time.Second), yes)
	if got := g.Who("/samples", start.Add(4*time.Second), 900<<20); got != "dd" {
		t.Fatalf("短写入记成了 %q", got)
	}
}

// 有时系统只通知一次新建，等到写完才会有下一条。
func TestGlanceOneNotification(t *testing.T) {
	start := time.Now()
	var n uint64
	g := Glance{
		read: func(l []tally) []tally { return append(l, tally{12, 1, n}) },
		name: func(int) string { return "python.exe" },
		open: func(int) []string { return []string{"/samples"} },
	}
	g.Tick(start)
	g.Wake(start.Add(time.Second), func() bool { return true })
	n = 150 << 20
	g.Tick(start.Add(2 * time.Second))
	if got := g.Who("/samples", start, 400<<20); got != "python.exe" {
		t.Fatal(got)
	}
	for i := 3; i < 20; i++ {
		g.Tick(start.Add(time.Duration(i) * time.Second))
	}
	if g.looks != 4 {
		t.Fatal("停写后不应一直查", g.looks)
	}
}

func TestGlance(t *testing.T) {
	const mb = 1 << 20
	t0 := time.Now()
	at := func(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }
	var now []tally
	open := map[int][]string{}
	names := map[int]string{1: "Safari", 2: "Backup", 3: "cp", 4: "Zed"}
	g := &Glance{read: func(l []tally) []tally { return append(l, now...) }, open: func(p int) []string { return open[p] }, name: func(p int) string { return names[p] }}
	yes := func() bool { return true }

	now = []tally{{1, 1, 500 * mb}, {2, 1, 9000 * mb}, {4, 1, 0}}
	g.Tick(at(0)) // 头一回看只记底数，以前写的不算
	if w := g.Who("/d", at(-5), 500*mb); w != "" {
		t.Error(w)
	}
	now[0].wrote += 100 * mb
	g.Wake(at(10), yes)
	if w := g.Who("/d", at(5), 95*mb); w != "?Safari" { // 只有它对得上
		t.Error(w)
	}
	if w := g.Who("/d", at(5), 30*mb); w != "" { // 对不上的不猜
		t.Error(w)
	}
	if w := g.Who("/d", at(5), 300*mb); w != "" {
		t.Error(w)
	}
	now[1].wrote += 110 * mb
	g.Wake(at(12), yes)
	if w := g.Who("/d", at(5), 95*mb); w != "" { // 两个都对得上，就说不准
		t.Error(w)
	}
	open[1] = []string{"/d/sub"}
	now[0].wrote += 50 * mb
	g.Wake(at(14), yes)
	if w := g.Who("/d", at(13), 90*mb); w != "Safari" { // 正开着这里的文件在写，那就是它
		t.Error(w)
	}
	if w := g.Who("/dd", at(13), 50*mb); w != "?Safari" { // 名字像、其实是另一个文件夹
		t.Error(w)
	}
	// 刚启动的程序，写的都算是这段时间的；编号被别的程序接着用，也不会算错
	now = append(now, tally{3, 7, 200 * mb})
	g.Wake(at(100), yes)
	if w := g.Who("/e", at(98), 200*mb); w != "?cp" {
		t.Error(w)
	}
	now[3] = tally{3, 8, 60 * mb}
	names[3] = "tar"
	g.Wake(at(103), yes)
	if w := g.Who("/e", at(102), 60*mb); w != "?tar" {
		t.Error(w)
	}
	// 有人正往说不清的地方写：系统不吭声也接着看，写完就停
	saw := 0
	g.saw = func(string) { saw++ }
	open[1] = []string{"/d/sub"}
	n0 := g.looks
	for i := range 40 {
		if i < 20 {
			now[0].wrote += 5 * mb
		}
		g.Tick(at(130 + float64(i)))
	}
	if d := g.looks - n0; d < 5 || d > 14 || saw < 5 {
		t.Error("一路看了", d, saw)
	}
	delete(open, 1)
	// 一直有动静就越看越稀，停一会儿又马上看；不值得的不看
	n := g.looks
	for i := range 100 {
		g.Wake(at(200+float64(i)/2), yes)
	}
	if d := g.looks - n; d < 8 || d > 20 {
		t.Error("五十秒里看了", d)
	}
	n = g.looks
	g.Wake(at(400), func() bool { return false })
	if g.looks != n {
		t.Error("不该看")
	}
	if len(g.was) != 4 {
		t.Error(len(g.was))
	}
	now = now[:1]
	g.Tick(at(500))
	if len(g.was) != 1 || len(g.list) != 0 {
		t.Error(len(g.was), len(g.list))
	}
}

// 解压一个包，散在好多文件夹里：合起来对得上，就都算它的；对不上的照实说
func TestLooseTogether(t *testing.T) {
	const mb = 1 << 20
	now := time.Now()
	a := newApp()
	a.eng = NewEngine(NewLedger("C:", 0), nil, NewBill(), nil)
	a.eng.counted = true
	h := homeDirOnce()
	a.glance.read = func(l []tally) []tally { return l }
	a.glance.list = []burst{{now.Add(-2 * time.Second), now, "unzip", 120 * mb, nil}}
	a.since = now.Add(-2 * time.Second)
	// 两笔要进两个不同的账目，不依赖测试机的用户目录深度和默认的 Windows 分组。
	b := func(d string) string {
		if d == h+"/cbill_test2" {
			return `~\cbill_test2\`
		}
		return `~\cbill_test\`
	}
	for i := range 20 {
		d := h + "/cbill_test/包/" + string(rune('a'+i))
		a.book(b(d), 5*mb, d)
	}
	a.book(b(h+"/cbill_test2"), 20*mb, h+"/cbill_test2")
	if len(a.eng.B.Days) != 0 {
		t.Error("还没一起认，不该先记")
	}
	a.sortOut(now)
	got := map[string]int64{}
	for _, d := range a.eng.B.Days {
		for k, v := range d.G {
			got[k.who] += v / mb
		}
	}
	if got["?unzip"] != 120 || len(got) != 1 {
		t.Error(got)
	}
	a.book(b(h+"/cbill_test"), 700*mb, h+"/cbill_test")
	a.book(b(h+"/cbill_test"), -30*mb, h+"/cbill_test")
	a.sortOut(now)
	for _, d := range a.eng.B.Days {
		if v := d.G[gkey{whoUnknown, b(h + "/cbill_test")}]; v != 670*mb {
			t.Error(d.G)
		}
	}
	if n := a.eng.L.totals[b(h+"/cbill_test")]; n != 770*mb {
		t.Error(n)
	}
}
