package main

import (
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type disk map[uint64]int64

const mb = 1 << 20

func setup() (*Engine, disk, time.Time) {
	l := NewLedger("C:", 5)
	for _, d := range []struct {
		id, p uint64
		n     string
	}{{10, 5, "Users"}, {11, 10, "Bob"}, {12, 11, "AppData"}, {13, 12, "Local"}, {14, 13, "pip"}, {15, 11, "Downloads"}, {20, 5, "$Recycle.Bin"}} {
		l.SetDir(d.id, d.p, d.n)
	}
	d := disk{}
	e := NewEngine(l, NewAttr(), NewBill(), func(f uint64) (int64, bool, bool) { s, ok := d[f]; return s, ok, true })
	e.counted = true
	return e, d, time.Now()
}

func (e *Engine) net() (n int64) {
	for _, d := range e.B.Days {
		for _, v := range d.G {
			n += v
		}
	}
	return
}

func (e *Engine) at(who, b string) (n int64) {
	for _, d := range e.B.Days {
		n += d.G[gkey{who, b}]
	}
	return
}

func TestOverwriteCountsOnce(t *testing.T) { // 反复覆盖写，只按最终占用记
	e, d, now := setup()
	d[100] = 50 * mb
	for i := 0; i < 100; i++ {
		e.Feed(Rec{100, 14, rCreate | 1 | rExtend | rClose, 0, "a.whl"}, now)
	}
	e.A.Wrote(`C:\Users\Bob\AppData\Local\pip\a.whl`, "python.exe", prWrite, now)
	e.Settle(now.Add(4*time.Second), false)
	if e.net() != 50*mb || e.at("python.exe", `~\AppData\Local\pip\`) != 50*mb {
		t.Fatal(e.net())
	}
}

func TestDownloadRenameDelete(t *testing.T) {
	e, d, now := setup()
	d[200] = 100 * mb // 长时间开着的下载：没有 CLOSE 也要持续入账
	e.Feed(Rec{200, 15, rCreate | rExtend, 0, "x.crdownload"}, now)
	e.A.Wrote(`c:\users\bob\downloads\x.crdownload`, "chrome.exe", prWrite, now)
	e.Settle(now.Add(6*time.Second), false)
	d[200] = 300 * mb
	e.Settle(now.Add(20*time.Second), false)
	if e.net() != 300*mb {
		t.Fatal(e.net())
	}
	e.Feed(Rec{200, 15, rRenameO, 0, "x.crdownload"}, now)
	e.Feed(Rec{200, 15, rRenameN | rClose, 0, "x.zip"}, now)
	d[200] = 301 * mb
	e.Settle(now.Add(40*time.Second), false)
	if e.at("chrome.exe", `~\Downloads\`) != 301*mb || e.net() != 301*mb {
		t.Fatal(e.net())
	}
	delete(d, 200)
	e.A.Deleted(`C:\Users\Bob\Downloads\x.zip`, "explorer.exe", now)
	e.Feed(Rec{200, 15, rDelete | rClose, 0, "x.zip"}, now)
	e.Settle(now.Add(4*time.Second), false)
	if e.net() != 0 || e.at("explorer.exe", `~\Downloads\`) != -301*mb {
		t.Fatal(e.net())
	}
}

// 删除后编号立刻分给新文件：不论先结算哪个，两笔都要对
func TestRecordReuse(t *testing.T) {
	for i := 0; i < 50; i++ {
		e, d, now := setup()
		old, reused := uint64(3)<<48|300, uint64(4)<<48|300
		e.L.Set(old, 700*mb)
		e.Feed(Rec{old, 14, rDelete | rClose, 0, "old.bin"}, now)
		d[reused] = 20 * mb
		e.Feed(Rec{reused, 15, rCreate | rExtend | rClose, 0, "new.bin"}, now)
		e.Settle(now.Add(4*time.Second), false)
		if e.at(whoUnknown, `~\AppData\Local\pip\`) != -700*mb || e.at(whoUnknown, `~\Downloads\`) != 20*mb || e.L.Get(reused) != 20*mb {
			t.Fatal(e.net())
		}
	}
}

func TestMetaOnlyAndWarmup(t *testing.T) {
	e, d, now := setup()
	d[1] = 9 * mb
	e.Feed(Rec{1, 14, 0x8000 | rClose, 0, "f"}, now) // 只改了属性
	if len(e.pend) != 0 {
		t.Fatal("不该入账")
	}
	e.counted = false
	e.Feed(Rec{1, 14, rCreate | rClose, 0, "f"}, now)
	e.Settle(now, true)
	if e.net() != 0 || e.L.Get(1) != 9*mb || e.L.totals[`~\AppData\Local\pip\`] != 9*mb {
		t.Fatal(e.net())
	}
}

func TestAttrPriority(t *testing.T) {
	a, now := NewAttr(), time.Now()
	a.Wrote(`C:\a`, "pip.exe", prWrite, now)
	a.Wrote(`C:\A`, "System", prWrite, now)
	a.Wrote(`C:\a`, "MsMpEng.exe", prOpen, now)
	if w := a.Find([]string{`c:\A`}, false); w != "pip.exe" {
		t.Fatal(w)
	}
	a.DeletedName(`sub\a.bin`, "cmd.exe", now)
	a.DeletedName(`old.bin`, "cmd.exe", now.Add(-2*time.Minute))
	if a.Find([]string{`C:\x\A.bin`}, true) != "cmd.exe" || a.Find([]string{`C:\x\old.bin`}, true) != "" {
		t.Fatal("按文件名归因")
	}
	a.Prune(now.Add(4 * time.Minute))
	if len(a.writers)+len(a.killers) != 0 {
		t.Fatal("没清干净")
	}
}

func TestMoveTransfers(t *testing.T) {
	e, d, now := setup()
	e.L.Set(1, 3<<30)
	d[1] = 3 << 30
	e.Feed(Rec{1, 15, rRenameO, 0, "big.iso"}, now)
	e.Feed(Rec{1, 20, rRenameN | rClose, 0, "$R1.iso"}, now)
	e.A.Wrote(`C:\$Recycle.Bin\$R1.iso`, "explorer.exe", prOpen, now)
	e.Settle(now.Add(4*time.Second), false)
	if e.net() != 0 || e.at("explorer.exe", `~\Downloads\`) != -3<<30 || e.at("explorer.exe", `C:\$Recycle.Bin\`) != 3<<30 {
		t.Fatal(e.B.Days)
	}
	e.Walk = func(dir string, _ func(uint64) int64) map[string]int64 {
		if dir != `C:\Users\Bob\Downloads\pip2` {
			t.Fatal(dir)
		}
		return map[string]int64{"": 10 * mb, `\http`: 90 * mb}
	}
	e.Feed(Rec{14, 13, rRenameO, attrDir, "pip"}, now)
	e.Feed(Rec{14, 15, rRenameN | rClose, attrDir, "pip2"}, now)
	e.Settle(now.Add(4*time.Second), false)
	if e.net() != 0 || e.at(whoUnknown, `~\AppData\Local\pip\`) != -10*mb || e.at(whoUnknown, `~\AppData\Local\pip\http\`) != -90*mb || e.at(whoUnknown, `~\Downloads\`) != 100*mb {
		t.Fatal(e.B.Days)
	}
}

func TestSystemAndAlreadyOpen(t *testing.T) {
	e, d, now := setup()
	e.counted = false
	e.System([]SysFile{{70, `C:\pagefile.sys`, 8 << 30}, {71, `C:\System Volume Information\{a}`, 1 << 30}}, now)
	e.counted = true
	e.System([]SysFile{{70, `C:\pagefile.sys`, 9 << 30}}, now)
	if e.net() != 0 || e.at("System", `C:\pagefile.sys`) != 1<<30 || e.at("System", `C:\System Volume Information\`) != -1<<30 {
		t.Fatal(e.B.Days)
	}
	e.L.Set(80, 100*mb) // 启动前就开着的文件，没有新日志也要看到它变大
	d[80] = 100 * mb
	asked := 0
	e.Holder = func(string) string { asked++; return "vmmem" }
	e.WatchOpen(Rec{80, 14, rExtend, 0, "disk.vhdx"}, now)
	e.Settle(now, false)
	d[80] = 600 * mb
	e.Settle(now.Add(11*time.Second), false)
	if e.net() != 500*mb || e.at("vmmem", `~\AppData\Local\pip\`) != 500*mb || asked != 1 {
		t.Fatal(e.net(), asked)
	}
}

func TestBucketAndWords(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\Bob\AppData\Local\NVIDIA\DXCache\x\y.bin`:     `~\AppData\Local\NVIDIA\DXCache\`,
		`C:\Users\Bob\AppData\Local\Temp\pip-1\y`:               `~\AppData\Local\Temp\`,
		`C:\Users\Bob\Downloads\movie\a.mp4`:                    `~\Downloads\`,
		`C:\Users\Bob\.cache\huggingface\hub\m\b`:               `~\.cache\huggingface\`,
		`C:\pagefile.sys`:                                       `C:\pagefile.sys`,
		`C:\Windows\Temp\a`:                                     `C:\Windows\Temp\`,
		`C:\Program Files\App\bin\a.dll`:                        `C:\Program Files\App\`,
		`C:\ProgramData\Microsoft\Windows Defender\Scans\a`:     `C:\ProgramData\Microsoft\Windows Defender\`,
		`C:\Users\Bob\Documents\xwechat_files\wxid_abc\msg\a.x`: `~\Documents\xwechat_files\`,
	} {
		if g := Bucket(in); g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
	for in, want := range map[string]string{
		`~\AppData\Local\pip\`:               "装 Python 包时留下的安装包",
		`~\AppData\Local\pipeline\`:          "pipeline 存的数据", // 不能误认成 pip
		`C:\Program Files (x86)\Steam\`:      "Steam 的程序",
		`C:\pagefile.sys`:                    "Windows 的虚拟内存",
		`~\AppData\Local\Microsoft\Windows\`: "Windows 和 Office 的数据",
		`C:\Windows\System32\`:               "Windows 系统本体",
		`C:\mystuff\`:                        "还没认出来的位置",
	} {
		if g := Explain(in).what; g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
	// 词典自检：能一键清理的必须有对应规则，类别和结论不能写错
	rules, kind := map[string]bool{"": true}, map[string]bool{}
	for _, r := range cleanRules {
		rules[r.ID] = true
	}
	for _, k := range kinds {
		kind[k.ID] = true
	}
	for _, w := range words {
		if w.match != strings.ToLower(w.match) || !strings.HasPrefix(w.match, `\`) && !strings.HasPrefix(w.match, `c:\`) || !rules[w.clean] || !kind[w.kind] || !strings.Contains("clean ask ok", w.verdict) {
			t.Error("词典写错：", w.match)
		}
	}
}

func TestSheetMergesAndLive(t *testing.T) {
	e, _, now := setup()
	e.B.Free(100<<30, now)
	pip, dl := `~\AppData\Local\pip\`, `~\Downloads\`
	e.add(gkey{"fsutil.exe", dl}, 1<<30, now)
	e.add(gkey{"powershell.exe", dl}, -1<<30, now)
	e.add(gkey{"python.exe", pip}, 700*mb, now)
	e.add(gkey{"explorer.exe", pip}, -200*mb, now)
	e.B.Free(100<<30-510*mb, now)
	s := e.B.Sum(1, now)
	if len(s.Rows) != 1 || s.Rows[0].Delta != 500*mb || len(s.Rows[0].Who) != 2 || s.Even != 1 || s.Used-s.Net != 10*mb {
		t.Fatalf("%+v", s)
	}
	if n := len(e.Live(now.Add(9*time.Second), 5*mb)); n != 4 || len(e.Live(now.Add(20*time.Second), 5*mb)) != 0 || len(e.B.Events) != 4 {
		t.Fatal("播报", n)
	}
	t.Log("\n" + s.Text())
}

func TestDayRollover(t *testing.T) {
	b, d1 := NewBill(), time.Date(2026, 12, 23, 23, 0, 0, 0, time.Local)
	b.Free(100<<30, d1)
	b.Free(90<<30, d1.Add(30*time.Minute))
	b.Free(85<<30, d1.Add(10*time.Hour)) // 夜里没开机，差额算到第二天头上
	if s := b.Sum(1, d1.Add(10*time.Hour)); s.Used != 5<<30 {
		t.Fatal(s.Used)
	}
	if s := b.Sum(7, d1.Add(10*time.Hour)); s.Used != 15<<30 {
		t.Fatal(s.Used)
	}
	b.Free(80<<30, d1.AddDate(0, 0, 60))
	if len(b.Days) != 1 {
		t.Fatal("旧账没清", len(b.Days))
	}
}

func TestSaveLoad(t *testing.T) {
	e, _, now := setup()
	for i := uint64(1000); i < 60000; i++ {
		e.L.Set(i, rand.Int63n(1<<32))
	}
	e.L.Set(1<<40, 8*mb)
	e.L.SetDir(14, 13, "pip改名")
	e.add(gkey{"python.exe", `~\Downloads\`}, 5*mb, now)
	e.B.Free(1<<40, now)
	f := filepath.Join(t.TempDir(), "s.bin")
	if err := Save(f, e.L, e.B, Mark{77, 88}); err != nil {
		t.Fatal(err)
	}
	l, b, m, err := Load(f)
	if err != nil || m != (Mark{77, 88}) || b.Sum(1, now).Net != 5*mb || l.totals[`~\Downloads\`] != 5*mb {
		t.Fatal(err, m)
	}
	for i := uint64(1000); i < 60000; i += 7 {
		if l.Get(i) != e.L.Get(i) {
			t.Fatal(i)
		}
	}
	if p := l.Path(14, "x"); l.Get(1<<40) != 8*mb || p != `C:\Users\Bob\AppData\Local\pip改名\x` {
		t.Fatal(p)
	}
	raw, _ := os.ReadFile(f)
	for _, bad := range [][]byte{raw[:len(raw)/2], raw[:3], append(append([]byte{}, raw[:900]...), append([]byte{raw[900] ^ 1}, raw[901:]...)...)} {
		os.WriteFile(f, bad, 0o600)
		if _, _, _, err := Load(f); err == nil {
			t.Fatal("坏存档没被发现")
		}
	}
}

func TestOfflineChanges(t *testing.T) {
	e, d, now := setup()
	e.offline = true
	d[9] = 40 * mb
	e.Feed(Rec{9, 15, rCreate | rClose, 0, "a"}, now)
	e.Settle(now, true)
	if e.at(whoOffline, `~\Downloads\`) != 40*mb {
		t.Fatal(e.B.Days)
	}
}

type fakeHost struct{ auto bool }

func (h *fakeHost) State(int) State       { return State{Phase: "run"} }
func (h *fakeHost) SetAuto(on bool) error { h.auto = on; return nil }
func (h *fakeHost) SetLook(string)        {}
func (h *fakeHost) SetLang(s string)      { setLang(s) }
func (h *fakeHost) Quit()                 {}
func (h *fakeHost) Who(string) []string   { return nil }

type homeOnly struct{ Shell }

func (homeOnly) Home() string { return `C:\Users\Bob` }

type fakeCleaner struct{ got []string }

func (c *fakeCleaner) Measure(r CleanRule) int64 { return 5 * mb }
func (c *fakeCleaner) Clean(r CleanRule) CleanResult {
	c.got = append(c.got, r.ID)
	return CleanResult{Freed: mb, Files: 1}
}

func TestWebGuard(t *testing.T) {
	h, c := &fakeHost{}, &fakeCleaner{}
	w := NewWeb(h, c, homeOnly{}, nil)
	srv := w.guard("127.0.0.1:9")
	w.once = "one"
	do := func(method, url, body string, f func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Host = "127.0.0.1:9"
		r.AddCookie(&http.Cookie{Name: "cbill", Value: w.key})
		r.Header.Set("X-CBill", "1")
		if f != nil {
			f(r)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		return rec
	}
	noKey := func(r *http.Request) { r.Header.Del("Cookie") }
	for name, code := range map[string][2]int{
		"没有钥匙":  {do("GET", "/api/state", "", noKey).Code, 403},
		"域名伪装":  {do("GET", "/api/state", "", func(r *http.Request) { r.Host = "evil.com:9" }).Code, 403},
		"跨站提交":  {do("POST", "/api/clean", `{"IDs":["pip"]}`, func(r *http.Request) { r.Header.Del("X-CBill") }).Code, 403},
		"乱填项目":  {do("POST", "/api/clean", `{"IDs":["C:\\Windows"]}`, nil).Code, 409},
		"错的钥匙":  {do("GET", "/?k=123", "", noKey).Code, 403},
		"一次性钥匙": {do("GET", "/?k=one", "", noKey).Code + do("GET", "/?k=one", "", noKey).Code, 302 + 403},
		"正常打开":  {do("GET", "/", "", nil).Code, 200},
		"正常看状态": {do("GET", "/api/state?days=7", "", nil).Code, 200},
		"看别的盘":  {do("GET", `/api/ls?p=D:\x`, "", nil).Code, 200},
		"跨站删除":  {do("POST", "/api/delete", `{"Paths":["C:\\Users\\Bob\\a"]}`, func(r *http.Request) { r.Header.Del("X-CBill") }).Code, 403},
		"空着删除":  {do("POST", "/api/delete", `{}`, nil).Code, 409},
		"打开乱路径": {do("POST", "/api/open", `{"Path":"C:\\a\" /root,\"D:"}`, nil).Code, 409},
		"开机启动":  {do("POST", "/api/auto", `{"On":true}`, nil).Code, 200},
		"清理":    {do("POST", "/api/clean", `{"IDs":["pip","temp"]}`, nil).Code, 200},
	} {
		if code[0] != code[1] {
			t.Errorf("%s：%d，应为 %d", name, code[0], code[1])
		}
	}
	for i := 0; w.Job().Running && i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if j := w.Job(); !h.auto || strings.Join(c.got, ",") != "temp,pip" || j.Freed != 2*mb || j.Done == 0 {
		t.Fatal(c.got, j)
	}
}

// 清理规则的底线：只能指向缓存类文件夹
func TestCleanRulesStaySafe(t *testing.T) {
	for _, r := range cleanRules {
		for _, d := range r.Dirs {
			if strings.Count(d, `\`) < 1 || !strings.HasPrefix(d, "%") || strings.Contains(d, "..") {
				t.Error("位置太宽：", d)
			}
			x := strings.NewReplacer(`%LOCALAPPDATA%`, `~\AppData\Local`, `%SystemRoot%`, `C:\Windows`).Replace(d)
			if w := Explain(Bucket(x + `\f`)); w.kind != "cache" || w.clean != r.ID {
				t.Error("词典和清理规则对不上：", d, w.what)
			}
		}
	}
}

func TestFilesInDeletedFolder(t *testing.T) {
	e, _, now := setup()
	e.L.Set(9, 30*mb)
	e.Feed(Rec{14, 13, rDelete | rClose, attrDir, "pip"}, now) // 文件夹的删除先到
	e.Feed(Rec{9, 14, rDelete | rClose, 0, "x"}, now)
	e.Settle(now.Add(4*time.Second), false)
	if e.at(whoUnknown, `~\AppData\Local\pip\`) != -30*mb {
		t.Fatal(e.B.Days)
	}
	e.bury(now.Add(time.Minute))
	if len(e.dead) != 1 {
		t.Fatal("丢早了")
	}
	e.Feed(Rec{14, 15, rCreate | rClose, attrDir, "新的"}, now) // 编号被新文件夹拿去用
	e.bury(now.Add(3 * time.Minute))
	if p := e.L.Path(14, "f"); p != `C:\Users\Bob\Downloads\新的\f` || len(e.dead) != 0 {
		t.Fatal(p)
	}
}

func TestSlotSharedByDirsAndFiles(t *testing.T) {
	l := NewLedger("C:", 5)
	l.SetDir(50, 5, "甲")
	l.SetDir(51, 50, "乙")
	if l.Get(50) != 0 || l.Path(51, "f") != `C:\甲\乙\f` || l.DirCount() != 2 {
		t.Fatal(l.Path(51, "f"))
	}
	l.Set(50, 8*mb) // 文件夹删了，编号给了文件
	if l.Get(50) != 8*mb || l.DirCount() != 1 || l.Path(51, "f") != `C:\?\乙\f` {
		t.Fatal(l.DirCount())
	}
	l.SetDir(50, 5, "丙") // 又变回文件夹
	if l.Get(50) != 0 || l.DirCount() != 2 || l.Path(51, "f") != `C:\丙\乙\f` {
		t.Fatal(l.DirCount())
	}
	l.Trim()
	if l.Path(51, "f") != `C:\丙\乙\f` || len(l.dirs) != 2 {
		t.Fatal("整理后对不上")
	}
	l.Set(50, 3*mb) // 整理以后再来一遍：位置是现成的
	l.SetDir(50, 5, "丁")
	if l.DirCount() != 2 || len(l.late) != 0 || l.Path(51, "f") != `C:\丁\乙\f` {
		t.Fatal(l.DirCount(), l.Path(51, "f"))
	}
}
