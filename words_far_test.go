package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func farSoftsFor(t *testing.T) {
	t.Helper()
	old := farSofts.Load()
	setFarSofts([]Soft{{Name: "Steam", Dir: `C:\Program Files (x86)\Steam`}, {Name: "微信", Dir: `D:\WeChat`}, {Name: "剪映专业版 6.1.2", Dir: `D:\MyTools\Jianying\bin\6.1.2`}, {Name: "星露谷物语", Dir: `D:\SteamLibrary\steamapps\common\Stardew Valley`},
		{Name: "怪软件", Dir: `D:\软件`}, {Name: "迅雷", Dir: `D:\Thunder\Program`}, {Name: "Cyberpunk 2077", Dir: `D:\SteamLibrary\steamapps\common\Cyberpunk 2077`}})
	t.Cleanup(func() { farSofts.Store(old) })
}

func TestFarBuckets(t *testing.T) {
	for in, want := range map[string]string{
		`D:\SteamLibrary\steamapps\common\Cyberpunk 2077\bin\x64\a.exe`: `D:\SteamLibrary\steamapps\common\Cyberpunk 2077\`,
		`D:\Program Files (x86)\Steam\steamapps\common\Dota 2\a`:        `D:\Program Files (x86)\Steam\steamapps\common\Dota 2\`,
		`D:\SteamLibrary\steamapps\shadercache\1\a`:                     `D:\SteamLibrary\steamapps\`,
		`D:\WeGameApps\rail_apps\穿越火线(2000123)\x\a`:                     `D:\WeGameApps\rail_apps\穿越火线(2000123)\`,
		`D:\WeGameApps\英雄联盟\Game\a`:                                     `D:\WeGameApps\英雄联盟\`,
		`E:\Epic Games\GTAV\x\y\a`:                                      `E:\Epic Games\GTAV\`,
		`D:\XboxGames\Forza\Content\a`:                                  `D:\XboxGames\Forza\`,
		`D:\Games\miHoYo Launcher\games\Star Rail Game\a`:               `D:\Games\miHoYo Launcher\games\Star Rail Game\`,
		`D:\游戏\我的世界\mods\a`:                                             `D:\游戏\我的世界\`,
		`D:\软件\Tencent\WeChat\x\a`:                                      `D:\软件\Tencent\WeChat\`,
		`D:\Program Files\7-Zip\a`:                                      `D:\Program Files\7-Zip\`,
		`D:\照片\2023\春天\a.jpg`:                                           `D:\照片\2023\`,
		`D:\照片\a.jpg`:                                                   `D:\照片\`,
		`D:\电影.mkv`:                                                     `D:\`,
		`D:\pagefile.sys`:                                               `D:\pagefile.sys`,
		`d:\$RECYCLE.BIN\S-1-5-21\$R1.zip`:                              `D:\$RECYCLE.BIN\`,
		`D:\System Volume Information\{x}\a`:                            `D:\System Volume Information\`,
		`D:\WeChat Files\wxid_abc\FileStorage\a`:                        `D:\WeChat Files\`,
		`D:\资料\xwechat_files\wxid_abc\msg\a`:                            `D:\资料\xwechat_files\`,
		`D:\从 C 盘搬来的\Videos\去年\a.mp4`:                                   `D:\从 C 盘搬来的\Videos\`,
		`D:\MovedFromC\AppData\Local\JianyingPro\User Data\x\a`:         `D:\MovedFromC\AppData\Local\JianyingPro\User Data\`,
		`D:\WpSystem\S-1-5-21-1\AppData\Local\Packages\a`:               `D:\WpSystem\`,
		`D:\Users\小林\Desktop\x\a`:                                       `D:\Users\小林\Desktop\`,
		`D:\?\a.txt`:                                                    `D:\?\`,
	} {
		if g := Bucket(in); g != want {
			t.Errorf("%s => %s，应为 %s", in, g, want)
		}
	}
}

func TestFarWords(t *testing.T) {
	farSoftsFor(t)
	for in, want := range map[string][2]string{
		`D:\SteamLibrary\steamapps\common\Cyberpunk 2077\`: {"Cyberpunk 2077", "app"},
		`D:\SteamLibrary\steamapps\common\Stardew Valley\`: {"《星露谷物语》", "app"},
		`D:\SteamLibrary\steamapps\`:                       {"Steam 游戏", "app"},
		`D:\WeGameApps\rail_apps\某个游戏(2000123)\`:           {"某个游戏", "app"},
		`D:\Epic Games\Launcher\`:                          {"Epic 游戏平台", "app"},
		`D:\Hearthstone\`:                                  {"《炉石传说》", "app"},
		`D:\Genshin Impact\Genshin Impact Game\`:           {"《原神》", "app"},
		`D:\WeChat\`:                                       {"微信的程序", "app"},
		`D:\WeChat\[4.1]\`:                                 {"微信的程序", "app"},
		`D:\WeChat\xwechat_files\`:                         {"微信的聊天记录和文件", "data"},
		`D:\MyTools\Jianying\`:                             {"剪映专业版的程序", "app"},
		`D:\MyTools\别的\`:                                   {"MyTools", "mine"},
		`D:\Thunder\Program\`:                              {"迅雷的程序", "app"},
		`D:\软件\7-Zip\`:                                     {"7-Zip 压缩的程序", "app"},
		`D:\Program Files\Tencent\QQNT\`:                   {"QQ 的程序", "app"},
		`D:\Program Files\没听过\`:                            {"没听过的程序", "app"},
		`D:\Tencent\WeChat\`:                               {"微信的程序", "app"},
		`D:\WeChat Files\`:                                 {"微信的聊天记录和文件", "data"},
		`D:\Tencent Files\`:                                {"QQ 的聊天记录和文件", "data"},
		`D:\BaiduNetdiskDownload\`:                         {"百度网盘下载的文件", "mine"},
		`D:\迅雷下载\`:                                         {"迅雷下载的文件", "mine"},
		`D:\OneDrive\`:                                     {"OneDrive 同步的文件", "mine"},
		`D:\Downloads\`:                                    {"你下载的文件", "mine"},
		`D:\.ollama\models\`:                               {"Ollama 的本地模型", "model"},
		`D:\ollama\blobs\`:                                 {"Ollama 的本地模型", "model"},
		`D:\模型\qwen\`:                                      {"模型", "model"},
		`D:\Virtual Machines\win7\`:                        {"虚拟机", "mine"},
		`D:\leidian\LDPlayer9\`:                            {"雷电模拟器的程序", "app"},
		`D:\$RECYCLE.BIN\`:                                 {"回收站", "mine"},
		`D:\System Volume Information\`:                    {"系统还原点", "sys"},
		`D:\pagefile.sys`:                                  {"Windows 的虚拟内存", "sys"},
		`D:\WindowsApps\`:                                  {"应用商店装的软件", "app"},
		`D:\WpSystem\`:                                     {"应用商店软件的数据", "data"},
		`D:\Windows\`:                                      {"这个盘上的另一套 Windows", "sys"},
		`D:\照片\2023\`:                                      {"照片", "mine"},
		`D:\素材\`:                                           {"素材", "mine"},
		`D:\Python\`:                                       {"Python", "mine"},
		`D:\Code\my-app\`:                                  {"Code", "mine"},
		`D:\origin\`:                                       {"origin", "mine"},
		`D:\line\`:                                         {"line", "mine"},
		`D:\`:                                              {"放在 D 盘最外面的文件", "mine"},
		`E:\从 C 盘搬来的\Videos\`:                              {"你的视频", "mine"},
		`E:\MovedFromC\AppData\Local\JianyingPro\User Data\`: {"剪映的草稿和缓存", "data"},
		`E:\从 C 盘搬来的\毕业设计\`:                                  {"毕业设计", "mine"},
	} {
		w := Explain(in)
		if w.what != want[0] || w.kind != want[1] {
			t.Errorf("%s => %s（%s），应为 %s（%s）", in, w.what, w.kind, want[0], want[1])
		}
		if w.advice == "" || w.kind == "unk" || w.clean != "" && w.clean != "recycle" {
			t.Errorf("%s => %+v", in, w)
		}
	}
	// C 盘的说法一个字都不能变
	for in, want := range map[string]string{`C:\Hearthstone\`: "还没认出来的位置", `C:\照片\`: "还没认出来的位置", `C:\WeChat\`: "还没认出来的位置"} {
		if g := Explain(in).what; g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
	english.Store(true)
	defer english.Store(false)
	if g := Explain(`D:\WeChat\`).what; g != "WeChat app files" {
		t.Error(g)
	}
	for _, x := range farWords {
		if w := Explain(`D:\` + strings.TrimSuffix(x.match, "*") + `\`); hanzi.MatchString(w.advice) || x.what != "" && hanzi.MatchString(w.what) {
			t.Errorf("还有中文：%+v", w)
		}
	}
	for _, x := range farSystem {
		if w := Explain(`D:\` + x.dir + `\`); hanzi.MatchString(w.what + w.advice) {
			t.Errorf("还有中文：%+v", w)
		}
	}
	for _, l := range gameLibs {
		if hanzi.MatchString(tr(l.who)) {
			t.Error("还有中文：", l.who)
		}
	}
	for d, g := range gameNames {
		if hanzi.MatchString(g[1]) {
			t.Error(d, g)
		}
	}
}

func TestFarGuard(t *testing.T) {
	farSoftsFor(t)
	const h = `C:\Users\小林`
	inst := func(p string) bool { return low(p) == `d:\wechat` }
	for p, want := range map[string]string{
		`D:\`: noDelete, `D:`: noDelete, `D:\Windows`: noDelete, `D:\Windows\System32`: noDelete, `D:\$RECYCLE.BIN\S-1\a`: noDelete, `D:\System Volume Information`: noDelete, `D:\pagefile.sys`: noDelete, `D:\WindowsApps\a`: noDelete, `D:\WpSystem\a`: noDelete,
		`D:\Program Files`: noDelete, `D:\Program Files\老软件`: mindful, `D:\Program Files (x86)\Common Files\x`: noDelete, `D:\ProgramData\Microsoft`: noDelete, `D:\$WinREAgent`: noDelete, `D:\照片\..\Windows`: noDelete,
		`D:\SteamLibrary\steamapps\common`: noDelete, `D:\SteamLibrary`: noDelete, `D:\杂物\steamapps`: noDelete, `D:\SteamLibrary\steamapps\common\Dota 2 beta`: isAppDir, `D:\SteamLibrary\steamapps\common\Dota 2 beta\game\a.vpk`: isAppDir, `D:\Epic Games\GTAV`: mindful, `D:\Games\学习版`: mindful,
		`D:\WeChat`: isAppDir, `D:\WeChat Files\wxid\a`: mindful, `D:\资料\xwechat_files`: mindful, `D:\BaiduSyncdisk\a.txt`: mindful, `D:\Virtual Machines\win7`: mindful, `D:\Hearthstone`: mindful, `D:\.ollama`: mindful,
		`D:\照片`: canDelete, `D:\照片\2023\a.jpg`: canDelete, `D:\电影.mkv`: canDelete, `D:\Downloads\setup.exe`: canDelete, `D:\迅雷下载\a.zip`: canDelete, `D:\code\my-app\node_modules`: canDelete,
		`D:\从 C 盘搬来的`: noDelete, `D:\从 C 盘搬来的\Videos\a.mp4`: canDelete, `D:\MovedFromC`: noDelete, `D:\MovedFromC\AppData\Local\JianyingPro\User Data`: mindful, `D:\Users\别人\AppData\Local\x`: mindful,
	} {
		if g := GuardOf(p, h, inst); g.Level != want || g.Level != canDelete && g.Why == "" {
			t.Errorf("%s => %+v，应为 %s", p, g, want)
		}
	}
	// 用户文件夹整个在 D 盘上的，和在 C 盘一样管
	if g := GuardOf(`D:\Users\小林\AppData\Local\Microsoft`, `D:\Users\小林`, nil); g.Level != noDelete {
		t.Error(g)
	}
	if g := GuardOf(`D:\Users\小林\Videos\a.mp4`, `D:\Users\小林`, nil); g.Level != canDelete {
		t.Error(g)
	}
	// 平台还在不在，决定是去卸载还是当成剩下的
	setFarSofts([]Soft{{Name: "7-Zip"}})
	if g := GuardOf(`D:\SteamLibrary\steamapps\common\Dota 2 beta`, h, nil); g.Level != mindful {
		t.Error(g)
	}
}

// 同一个位置，C 盘和别的盘互不影响；分到哪、叫什么都不许慢
func TestFarIsCheap(t *testing.T) {
	t0 := time.Now()
	for i := 0; i < 20000; i++ {
		Bucket(`D:\SteamLibrary\steamapps\common\Cyberpunk 2077\bin\a.exe`)
	}
	if d := time.Since(t0); d > time.Second {
		t.Error(d)
	}
}

func TestFarSaveRelabel(t *testing.T) {
	l := NewLedger("D:", 5)
	l.SetDir(50, 5, "照片")
	l.Set(60, 10*mb)
	l.totals = map[string]int64{`D:\照片\`: 10 * mb, `D:\`: 5 * mb}
	b := NewBill()
	now := time.Now()
	b.Add(gkey{"explorer.exe", `D:\照片\`}, 10*mb, now)
	b.Free(gb, now)
	b.Note([]Event{{now.Unix(), 10 * mb, "explorer.exe", `D:\照片\`}})
	f := filepath.Join(t.TempDir(), "d.bin")
	if err := Save(f, l, b, Mark{7, 8}); err != nil {
		t.Fatal(err)
	}
	l, b, m, err := Load(f)
	if err != nil || m != (Mark{7, 8}) {
		t.Fatal(err, m)
	}
	relabel(l, b, "F:")
	if l.drive != "F:" || l.totals[`F:\照片\`] != 10*mb || l.totals[`F:\`] != 5*mb || len(l.totals) != 2 || l.Path(50, "a.jpg") != `F:\照片\a.jpg` {
		t.Errorf("%+v %s", l.totals, l.Path(50, "a.jpg"))
	}
	if s := b.Sum(1, now); len(s.Rows) != 1 || s.Rows[0].Bucket != `F:\照片\` || b.Events[0].Bucket != `F:\照片\` {
		t.Errorf("%+v", s)
	}
	relabel(l, b, "F:") // 没变就什么都不动
	if l.totals[`F:\照片\`] != 10*mb {
		t.Error(l.totals)
	}
}

// 盘突然拔了：正看着的文件先记下来，回来（换了盘符）再看；没看成的不能算成删了
func TestDriveComesBack(t *testing.T) {
	e, d, now := setup()
	relabel(e.L, e.B, "D:")
	e.L.SetDir(30, 5, "照片")
	d[100], d[101] = 50*mb, 20*mb
	e.Feed(Rec{100, 30, rCreate | rExtend | rClose, 0, "a"}, now)
	e.Settle(now.Add(4*time.Second), false)
	e.Feed(Rec{101, 30, rCreate | rExtend, 0, "b"}, now) // 写到一半
	wait := e.Unsettled()
	e.L.wait = wait
	e.Stat = func(uint64) (int64, bool, bool) { return 0, false, false } // 盘没了，什么都问不到
	e.Settle(now.Add(time.Minute), true)
	if len(wait) != 1 || e.net() != 50*mb || e.L.Get(100) != 50*mb || e.L.totals[`D:\照片\`] != 50*mb {
		t.Fatal(wait, e.net(), e.L.totals)
	}
	f := filepath.Join(t.TempDir(), "d.bin")
	if err := Save(f, e.L, e.B, Mark{9, 9}); err != nil {
		t.Fatal(err)
	}
	l, b, _, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	relabel(l, b, "E:")
	n := NewEngine(l, NewAttr(), b, func(f uint64) (int64, bool, bool) { s, ok := d[f]; return s, ok, true })
	n.counted, n.offline = true, true
	n.Recall(l.wait, now)
	n.Settle(now, true)
	if n.L.totals[`E:\照片\`] != 70*mb || n.at(whoOffline, `E:\照片\`) != 20*mb || n.net() != 70*mb {
		t.Fatal(n.L.totals, n.net())
	}
}

// 归类的办法改了：别的盘重新清点，C 盘不受影响
func TestFarCutApart(t *testing.T) {
	f := filepath.Join(t.TempDir(), "d.bin")
	Save(f, NewLedger("D:", 5), NewBill(), Mark{1, 1})
	g := filepath.Join(t.TempDir(), "c.bin")
	Save(g, NewLedger("C:", 5), NewBill(), Mark{1, 1})
	cutFar++
	defer func() { cutFar-- }()
	if _, _, _, err := Load(f); err == nil {
		t.Error("D 盘该重新清点")
	}
	if _, _, _, err := Load(g); err != nil {
		t.Error("C 盘不该重新清点", err)
	}
}

func TestSayDrive(t *testing.T) {
	for in, want := range map[string]string{"C 盘还剩 3 GB": "D 盘还剩 3 GB", "3 GB free on drive C": "3 GB free on drive D", "C: lost 5 GB within an hour": "D: lost 5 GB within an hour", "Your C: drive": "Your D: drive"} {
		if g := sayDrive(in, "D:"); g != want {
			t.Error(g)
		}
		if g := sayDrive(in, "C:"); g != in {
			t.Error(g)
		}
	}
}

// 别的盘也提醒，说清是哪个盘；C 盘才会说到系统更新
func TestFarRemind(t *testing.T) {
	now, b := time.Now(), NewBill()
	b.Free(3*gb, now)
	m := Memo{far: true}
	n := m.Next(b, 3*gb, 500*gb, now, true)
	if n == nil || strings.Contains(n.Text, "系统更新") || sayDrive(n.Title, "D:") != "D 盘快满了，只剩 3.00 GB" {
		t.Fatalf("%+v", n)
	}
	if b.Left() != 3*gb {
		t.Error(b.Left())
	}
}
