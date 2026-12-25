//go:build !windows

package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

// 演示：不在 Windows 上时，用编造的数据看界面。

type demo struct {
	t0   time.Time
	b    *Bill
	l    *Ledger
	auto bool
	scan bool
	look string
	lang string
	gone map[string]bool
	mute bool
	met  bool
	put  bool
	far  []*demoVol // 别的盘
}

// 演示里的 D 盘和 E 盘：D 盘在记，E 盘还没开始
type demoVol struct {
	v, label    string
	free, total int64
	on          bool
	t0          time.Time // 点了“开始记”的时候
	b           *Bill
	l           *Ledger
}

func (d *demo) disk(v string) *demoVol {
	for _, x := range d.far {
		if x.v == v {
			return x
		}
	}
	return nil
}

func (d *demo) Disks() []DiskInfo {
	out := []DiskInfo{{V: "C", Free: d.b.Left(), Total: 476 << 30, On: true}}
	for _, x := range d.far {
		out = append(out, DiskInfo{V: x.v[:1], ID: x.v, Label: x.label, Free: x.free, Total: x.total, On: x.on})
	}
	return out
}

func (d *demo) StateOf(v string, days int) State {
	x, now := d.disk(v), time.Now()
	s := d.State(days)
	s = State{Phase: "off", Now: s.Now, Look: s.Look, Lang: s.Lang, Ver: s.Ver, Auto: s.Auto, Notify: s.Notify, Self: s.Self}
	if x == nil {
		return s
	}
	if s.Free, s.Total = x.free, x.total; !x.on {
		return s
	}
	if n := now.Sub(x.t0); n < 5*time.Second {
		s.Phase, s.Files = "scan", int(n.Seconds()*61000)
		return s
	}
	s.Phase, s.Files, s.Since, s.Sheet, s.Events, s.Series = "run", 318204, x.b.Since, x.b.Sum(days, now), LiveEvents(x.b.Events), x.b.Series
	s.Places, s.Week = Places(x.l.totals), x.b.Week(x.free, now)
	return s
}

func (d *demo) Track(v string) error {
	if x := d.disk(v); x != nil && !x.on {
		x.on, x.t0 = true, time.Now()
	}
	return nil
}

func (d *demo) Untrack(id string) error { d.disk(id).on = false; return nil }

func (d *demo) State(days int) State {
	now := time.Now()
	if d.scan && now.Sub(d.t0) < 6*time.Second {
		return State{Phase: "scan", Files: int(now.Sub(d.t0).Seconds() * 220000), Free: 154 << 30, Total: 476 << 30, Now: now.Unix(), Look: d.look}
	}
	return State{Phase: "run", Files: 1431259, Free: d.b.Days[dayOf(now)].Free1, Total: 476 << 30, Since: d.b.Since, Now: now.Unix(), Look: d.look, Lang: d.lang, Ver: "0.12.0", Notify: !d.mute, Week: d.b.Week(d.b.Days[dayOf(now)].Free1, now), New: !d.met,
		Self: Self{CPU: 0.03, Mem: 34 << 20}, Sheet: d.b.Sum(days, now), Events: LiveEvents(d.b.Events), Series: d.b.Series, Places: Places(d.l.totals), Auto: d.auto}
}
func (d *demo) SetAuto(on bool) error { d.auto = on; return nil }
func (d *demo) SetLook(s string)      { d.look = s }
func (d *demo) SetLang(s string)      { d.lang = s; setLang(s) }
func (d *demo) SetNotify(on bool)     { d.mute = !on }
func (d *demo) Met()                  { d.met = true }
func (d *demo) Quit()                 {}
func (d *demo) Who(p string) []string {
	b := d.b
	if x := d.disk(driveOf(p)); x != nil {
		b = x.b
	}
	return topNames(b.Writers(strings.ToLower(Bucket(p+`\x`))), 3)
}

func (d *demo) Busy(r CleanRule) string {
	if r.ID == "edge" {
		return tr(r.App)
	}
	return ""
}
func (d *demo) setupState() SetupState {
	return SetupState{Can: true, Installed: d.put, Here: d.put, Path: `C:\Program Files\CBill\cbill.exe`, Version: "0.12.0"}
}

type demoSetup struct{ d *demo }

func (s demoSetup) State() SetupState           { return s.d.setupState() }
func (s demoSetup) Install(bool) error          { time.Sleep(time.Second); s.d.put = true; return nil }
func (s demoSetup) InstallAuto(desk bool) error { s.d.auto = true; return s.Install(desk) }
func (s demoSetup) Remove(bool) error           { s.d.put = false; return nil }

func (d *demo) Measure(r CleanRule, _ time.Time) (int64, string) {
	if d.gone[r.At+r.ID] {
		return 0, ""
	}
	if r.At != "" {
		return map[string]int64{"D:": 2100 << 20}[r.At], ""
	}
	return map[string]int64{"temp": 19 << 30, "pip": 18<<30 + 400<<20, "uv": 15<<30 + 800<<20, "npm": 2 << 30, "shader": 31 << 30, "chrome": 1<<30 + 340<<20, "edge": 2<<30 + 710<<20, "update": 1<<30 + 900<<20, "wer": 210 << 20, "thumb": 180 << 20, "jianying": 3<<30 + 600<<20, "steam": 420 << 20, "recycle": 3 << 30}[r.ID], ""
}
func (d *demo) Clean(r CleanRule) CleanResult {
	time.Sleep(1500 * time.Millisecond)
	n, _ := d.Measure(r, time.Time{})
	d.gone[r.At+r.ID] = true
	return CleanResult{Freed: n, Files: 1200, Skipped: 37}
}

// 编造的一棵文件树
type fake struct {
	tree map[string][]Node // 小写路径 → 里面的东西
	from map[string]string
	prod map[string]string
	bin  map[string]Node
	apps []Soft
	sum  map[string]int64 // 别的盘上，每个位置一共多少
}

const fakeHome = `C:\Users\小林`

func newFake() *fake {
	f := &fake{tree: map[string][]Node{}, from: map[string]string{}, prod: map[string]string{}, bin: map[string]Node{}, sum: map[string]int64{}}
	now := time.Now()
	put := func(path string, mb float64, days int) {
		size := int64(mb * (1 << 20))
		if isFar(path) {
			f.sum[Bucket(path)] += size
		}
		for first := true; len(path) > 3; first = false {
			p, n := parent(path), base(path)
			list := f.tree[low(p)]
			for _, x := range list {
				if x.Name == n {
					return
				}
			}
			f.tree[low(p)] = append(list, Node{Name: n, Dir: !first, Size: map[bool]int64{true: size}[first], Mod: now.AddDate(0, 0, -days)})
			path = p
		}
	}
	h := fakeHome + `\`
	dl := h + `Downloads\`
	for _, x := range []struct {
		p    string
		mb   float64
		days int
	}{
		{dl + `Blender-5.2-windows-x64.msi`, 389, 12}, {dl + `QQ_9.9.31_x64.exe`, 214, 96}, {dl + `jianying-setup.exe`, 3, 40}, {dl + `obs-studio-32-installer.exe`, 151, 201},
		{dl + `毕业典礼素材.zip`, 3277, 160}, {dl + `毕业典礼素材\DSC_0001.mp4`, 2100, 160}, {dl + `毕业典礼素材\DSC_0002.mp4`, 1290, 160}, {dl + `毕业典礼素材\照片\01.jpg`, 9, 160},
		{dl + `ubuntu-26.04-desktop-amd64.iso`, 5900, 230}, {dl + `课程录像.mp4.crdownload`, 812, 300}, {dl + `操作系统课件.pdf`, 46, 30}, {dl + `操作系统课件(1).pdf`, 46, 30}, {dl + `数据集\train.parquet`, 640, 20}, {dl + `数据集\readme.md`, .1, 20}, {dl + `合同扫描件.pdf`, 8, 3},
		{h + `Videos\剪辑成片\去年旅行.mp4`, 6200, 420}, {h + `Videos\剪辑成片\开箱.mp4`, 1850, 70}, {h + `Videos\Captures\录屏 2025-10-02.mp4`, 4300, 448}, {h + `Videos\Captures\录屏 2026-11-20.mp4`, 2900, 34},
		{h + `Pictures\Screenshots\1.png`, 420, 9}, {h + `Pictures\相机\IMG_1.heic`, 5200, 240}, {h + `Desktop\答辩\答辩终稿.pptx`, 88, 190}, {h + `Desktop\答辩\演示视频.mov`, 940, 190}, {h + `Desktop\待办.txt`, .01, 1},
		{h + `Documents\xwechat_files\wxid\msg\a.dat`, 11300, 1}, {h + `Documents\论文\初稿.docx`, 12, 210}, {h + `Documents\WPS Cloud Files\a.docx`, 730, 5},
		{h + `AppData\Local\Temp\a.tmp`, 19600, 4}, {h + `AppData\Local\pip\cache\x`, 18400, 4}, {h + `AppData\Local\uv\cache\x`, 15800, 1}, {h + `AppData\Local\JianyingPro\User Data\x`, 10300, 1}, {h + `AppData\Local\JianyingPro\Apps\JianyingPro.exe`, 5300, 20},
		{h + `AppData\Roaming\obs-studio\basic\x.json`, 38, 201}, {h + `AppData\Roaming\Godot\export_templates\x`, 1900, 90}, {h + `AppData\Local\Google\Chrome\User Data\x`, 2000, 0},
		{h + `.cache\huggingface\hub\models--BAAI--bge-m3\blobs\x`, 4400, 60}, {h + `.cache\huggingface\hub\models--Qwen--Qwen3-8B\blobs\x`, 16100, 130}, {h + `.gradle\caches\x`, 3100, 60},
		{h + `my-website\node_modules\a.js`, 880, 100}, {h + `my-website\src\index.ts`, .2, 100},
		{`C:\Program Files\obs-studio\bin\64bit\obs64.exe`, 760, 201}, {`C:\Program Files\Blender Foundation\Blender 5.2\blender.exe`, 1240, 12}, {`C:\Program Files\Adobe\Adobe Photoshop 2026\Photoshop.exe`, 5900, 90}, {`C:\Program Files\Tencent\QQNT\QQ.exe`, 1320, 9}, {`C:\Program Files\老软件\a.dll`, 210, 900},
		{`C:\Program Files (x86)\Steam\steam.exe`, 1100, 50}, {`C:\Program Files (x86)\Steam\steamapps\common\星露谷物语\x`, 720, 50}, {`C:\Program Files\Microsoft Office\root\WINWORD.EXE`, 4300, 30}, {`C:\Program Files\7-Zip\7zFM.exe`, 6, 400},
		{`D:\Hearthstone\Data\x.unity3d`, 9800, 30}, {`D:\Hearthstone\Hearthstone.exe`, 2, 30}, {`D:\CloudMusic\cloudmusic.exe`, 640, 3}, {h + `AppData\Local\NetEase\CloudMusic\Cache\x`, 1450, 1}, {`D:\WeChat\WeChat.exe`, 780, 20}, {`D:\WeChat Files\a.db`, 23400, 0}, {h + `AppData\Local\Blizzard\Hearthstone\x`, 310, 30}, {h + `AppData\Local\XLRec\drafts\a.dat`, 840, 80}, {h + `AppData\Local\b1\Saved\SaveGames\a.sav`, 619, 80}, {h + `AppData\Local\nplcore\x.dat`, 298, 200},
		{`D:\SteamLibrary\steamapps\common\Cyberpunk 2077\archive\x`, 61800, 12}, {`D:\SteamLibrary\steamapps\common\ELDEN RING\Game\x`, 44200, 40}, {`D:\SteamLibrary\steamapps\common\Stardew Valley\x`, 720, 50}, {`D:\WeGameApps\英雄联盟\Game\x`, 26800, 6},
		{`D:\照片\2023\春节\IMG_1.heic`, 14200, 700}, {`D:\照片\2024\西北\IMG_1.heic`, 9700, 420}, {`D:\视频素材\婚礼跟拍\第一机位.mp4`, 9900, 500}, {`D:\视频素材\婚礼跟拍\第二机位.mp4`, 7300, 500}, {`D:\视频素材\片头.mov`, 640, 90},
		{`D:\BaiduNetdiskDownload\考研资料.zip`, 5600, 310}, {`D:\BaiduNetdiskDownload\考研资料\数学.mp4`, 5900, 310}, {`D:\迅雷下载\ubuntu-24.04-desktop-amd64.iso`, 5900, 600}, {`D:\迅雷下载\DaVinci_Resolve_Setup.exe`, 2900, 260}, {`D:\迅雷下载\纪录片.mkv`, 8100, 30},
		{`D:\Program Files\Blackmagic Design\DaVinci Resolve\Resolve.exe`, 6100, 90}, {`D:\模型\qwen3-8b.gguf`, 8600, 60}, {`D:\从 C 盘搬来的\Videos\毕业旅行.mp4`, 5400, 200}, {`D:\$RECYCLE.BIN\S-1-5-21\$R1.mp4`, 2100, 3}, {`D:\System Volume Information\x`, 180, 1},
		{`E:\电影\科幻\a.mkv`, 412000, 90}, {`E:\备份\旧笔记本\C盘\a`, 186000, 900}, {`E:\Virtual Machines\Windows 7\a.vmdk`, 64000, 400}, {`E:\手机备份\2025-10\a`, 97000, 440}, {`E:\课程录像\高等数学\01.mp4`, 158000, 600}, {`E:\音乐\无损\a.flac`, 26400, 300},
		{`C:\Windows\System32\ntdll.dll`, 18000, 9}, {`C:\Windows\WinSxS\x`, 14000, 9}, {`C:\ProgramData\Ubisoft\x`, 5100, 100}, {`C:\pagefile.sys`, 9700, 0}, {`C:\hiberfil.sys`, 6400, 0},
	} {
		put(x.p, x.mb, x.days)
	}
	f.from[low(dl+`Blender-5.2-windows-x64.msi`)], f.prod[low(dl+`Blender-5.2-windows-x64.msi`)] = "download.blender.org", "Blender"
	f.from[low(dl+`QQ_9.9.31_x64.exe`)], f.prod[low(dl+`QQ_9.9.31_x64.exe`)] = "im.qq.com", "QQ"
	f.from[low(dl+`obs-studio-32-installer.exe`)], f.prod[low(dl+`obs-studio-32-installer.exe`)] = "github.com", "OBS Studio"
	f.from[low(dl+`ubuntu-26.04-desktop-amd64.iso`)] = "releases.ubuntu.com"
	f.from[low(dl+`毕业典礼素材.zip`)] = "pan.baidu.com"
	ago := func(n int) int64 { return now.AddDate(0, 0, -n).Unix() }
	f.apps = []Soft{
		{ID: "ps", Name: "Adobe Photoshop 2026", Maker: "Adobe Inc.", Version: "27.1", Dir: `C:\Program Files\Adobe\Adobe Photoshop 2026`, Installed: ago(330), Used: ago(214)},
		{ID: "jy", Name: "剪映专业版", Maker: "深圳市脸萌科技有限公司", Version: "9.2.0", Dir: h + `AppData\Local\JianyingPro\Apps`, Installed: ago(300), Used: ago(1), Quiet: true},
		{ID: "of", Name: "Microsoft 365", Maker: "Microsoft Corporation", Version: "16.0", Dir: `C:\Program Files\Microsoft Office`, Installed: ago(500), Used: ago(0)},
		{ID: "st", Name: "Steam", Maker: "Valve Corporation", Version: "2.10", Dir: `C:\Program Files (x86)\Steam`, Installed: ago(420), Used: ago(48)},
		{ID: "qq", Name: "QQ", Maker: "腾讯科技(深圳)有限公司", Version: "9.9.31", Dir: `C:\Program Files\Tencent\QQNT`, Installed: ago(96), Used: ago(0)},
		{ID: "bl", Name: "Blender", Maker: "Blender Foundation", Version: "5.2.0", Dir: `C:\Program Files\Blender Foundation\Blender 5.2`, Installed: ago(12), Used: ago(6), Quiet: true},
		{ID: "obs", Name: "OBS Studio", Maker: "OBS Project", Version: "32.0", Dir: `C:\Program Files\obs-studio`, Installed: ago(201), Used: ago(180)},
		{ID: "xl", Name: "Xbox", Maker: "Microsoft Corporation", Version: "2611", Store: true, Installed: ago(500), Quiet: true, guess: 310 << 20},
		{ID: "7z", Name: "7-Zip 25.01 (x64)", Maker: "Igor Pavlov", Version: "25.01", Dir: `C:\Program Files\7-Zip`, Installed: ago(400), Used: ago(3), Quiet: true},
	}
	f.apps = append(f.apps, Soft{ID: "hs", Name: "炉石传说", Maker: "Blizzard Entertainment", Version: "31.4", Dir: `D:\Hearthstone`, Installed: ago(200), Used: ago(30)},
		Soft{ID: "cm", Name: "网易云音乐", Maker: "网易公司", Version: "3.1.9", Dir: `D:\CloudMusic`, Installed: ago(210), Used: ago(0), Quiet: true},
		Soft{ID: "wx", Name: "微信", Maker: "腾讯科技(深圳)有限公司", Version: "4.1.2", Dir: `D:\WeChat`, Installed: ago(260), Used: ago(0)})
	said := map[string]int64{"ps": 4100, "jy": 2300, "of": 3200, "st": 0, "qq": 990, "bl": 1240, "obs": 610, "7z": 5, "hs": 0, "cm": 520, "wx": 780}
	for i := range f.apps {
		f.apps[i].guess = max(f.apps[i].guess, said[f.apps[i].ID]<<20)
		f.apps[i].Icon = "a:" + f.apps[i].ID
	}
	return f
}

func (f *fake) Home() string { return fakeHome }
func (f *fake) Folders() []Folder {
	h := fakeHome + `\`
	return []Folder{{"下载", h + "Downloads"}, {"桌面", h + "Desktop"}, {"文档", h + "Documents"}, {"视频", h + "Videos"}, {"图片", h + "Pictures"}}
}
func (f *fake) DataRoots() []string {
	return []string{fakeHome + `\AppData\Local`, fakeHome + `\AppData\Roaming`, `C:\ProgramData`, fakeHome}
}
func (f *fake) ChatDirs() []string {
	return []string{fakeHome + `\Documents\xwechat_files`, `D:\WeChat Files`}
}
func (f *fake) Read(p string) ([]Node, error) {
	time.Sleep(15 * time.Millisecond)
	l, ok := f.tree[low(p)]
	if !ok && len(p) > 3 {
		return nil, errors.New("没有")
	}
	return append([]Node(nil), l...), nil
}
func (f *fake) Real(p string) (Node, error) {
	for _, n := range f.tree[low(parent(p))] {
		if strings.EqualFold(n.Name, base(p)) {
			return n, nil
		}
	}
	return Node{}, errors.New("已经不在了")
}
func (f *fake) Origin(p string) string          { return f.from[low(p)] }
func (f *fake) Product(p string) (string, bool) { n := f.prod[low(p)]; return n, n != "" }
func (f *fake) Reveal(string) error             { return nil }
func (f *fake) Browse(string) error             { return nil }
func (f *fake) drop(p string) Node {
	n, _ := f.Real(p)
	k := low(parent(p))
	var l []Node
	for _, x := range f.tree[k] {
		if !strings.EqualFold(x.Name, base(p)) {
			l = append(l, x)
		}
	}
	f.tree[k] = l
	return n
}
func (f *fake) Recycle(p string) (Moved, error) {
	time.Sleep(150 * time.Millisecond)
	f.bin[p] = f.drop(p)
	return Moved{From: p, Bin: p}, nil
}
func (f *fake) Restore(m Moved) error {
	f.tree[low(parent(m.From))] = append(f.tree[low(parent(m.From))], f.bin[m.Bin])
	return nil
}
func (f *fake) Erase(p string) CleanResult {
	n := f.drop(p)
	return CleanResult{Freed: n.Size, Files: 1}
}
func (f *fake) Apps() []Soft { return append([]Soft(nil), f.apps...) }
func (f *fake) Uninstall(s Soft) error {
	time.Sleep(2500 * time.Millisecond)
	for i, x := range f.apps {
		if x.ID == s.ID {
			f.apps = append(f.apps[:i:i], f.apps[i+1:]...)
			break
		}
	}
	if s.Dir != "" {
		f.drop(s.Dir)
	}
	return nil
}
func (f *fake) Icon(string) []byte { return nil }

func (d *demo) demoDisks(f *fake) {
	now := time.Now()
	const g, m = 1 << 30, 1 << 20
	for _, x := range []*demoVol{{v: "D:", label: "软件", total: 465 * g, on: true}, {v: "E:", label: "资料", total: 931 * g}} {
		x.b, x.l = NewBill(), NewLedger(x.v, 5)
		x.free = x.total - 300*m
		for b, n := range f.sum {
			if driveOf(b) == x.v {
				x.l.totals[b] = n
				x.free -= n
			}
		}
		for i := 7 * 24; i >= 0; i-- {
			x.b.Free(x.free+int64(float64(i)/(7*24)*31*g*float64(map[bool]int{true: 1}[x.on])), now.Add(-time.Duration(i)*time.Hour))
		}
		d.far = append(d.far, x)
	}
	b := d.far[0].b
	add := func(ago int, who, at string, n float64) { b.Add(gkey{who, at}, int64(n*g), now.AddDate(0, 0, -ago)) }
	add(5, "steam.exe", `D:\SteamLibrary\steamapps\common\ELDEN RING\`, 21.4)
	add(3, "Thunder.exe", `D:\迅雷下载\`, 7.9)
	add(2, "WeChat.exe", `D:\WeChat Files\`, 1.2)
	add(0, "steam.exe", `D:\SteamLibrary\steamapps\common\Cyberpunk 2077\`, 3.6)
	add(0, "WeChat.exe", `D:\WeChat Files\`, .4)
	add(0, "explorer.exe", `D:\视频素材\婚礼跟拍\`, -.7)
	add(0, "explorer.exe", `D:\$RECYCLE.BIN\`, .7)
	b.Note([]Event{{now.Add(-5 * time.Hour).Unix(), 3686 * m, "steam.exe", `D:\SteamLibrary\steamapps\common\Cyberpunk 2077\`}, {now.Add(-30 * time.Minute).Unix(), 212 * m, "WeChat.exe", `D:\WeChat Files\`}, {now.Add(-8 * time.Minute).Unix(), -716 * m, "explorer.exe", `D:\视频素材\婚礼跟拍\`}})
}

func runDemo() {
	d := &demo{t0: time.Now(), b: NewBill(), l: NewLedger("C:", 5), gone: map[string]bool{}, scan: hasArg("scan"), look: "auto"}
	now := time.Now()
	const g, m = 1 << 30, 1 << 20
	for b, n := range map[string]float64{`C:\Windows\WinSxS\`: 14, `C:\Windows\System32\`: 17, `C:\Windows\Installer\`: 3.3, `C:\pagefile.sys`: 9.5, `C:\hiberfil.sys`: 6.3, `C:\System Volume Information\`: 8.4, `C:\Program Files\WindowsApps\`: 9.4, `C:\Program Files\Microsoft Office\`: 4.3, `C:\Program Files\Adobe\`: 5.8, `C:\Program Files (x86)\Steam\`: 14.2, `C:\ProgramData\Ubisoft\`: 5.1,
		`~\AppData\Local\NVIDIA\DXCache\`: 26.2, `~\AppData\Local\Temp\`: 19.6, `~\AppData\Local\pip\cache\`: 18.4, `~\AppData\Local\uv\cache\`: 15.8, `~\AppData\Local\npm-cache\_cacache\`: 2, `~\AppData\Local\D3DSCache\`: 5.4,
		`~\.cache\huggingface\`: 21.8, `~\.cache\whisper\`: 2, `~\AppData\Local\wsl\x\`: 9.6, `~\.gradle\caches\`: 3.1, `~\AppData\Local\ms-playwright\x\`: 2.4, `~\Videos\`: 16.3, `~\Downloads\`: 10.5, `~\Pictures\`: 5.5, `C:\$Recycle.Bin\`: 3,
		`~\AppData\Local\JianyingPro\User Data\`: 10.3, `~\AppData\Local\JianyingPro\Apps\`: 5.3, `~\AppData\Roaming\Tencent\WXWork\`: 3.8, `~\Documents\xwechat_files\`: 11, `~\AppData\Roaming\kingsoft\x\`: 3.2, `~\AppData\Local\Microsoft\Edge\`: 4.9, `C:\老项目备份\`: 1.2, `~\AppData\Roaming\Godot\x\`: 1.9} {
		d.l.totals[b] = int64(n * g)
	}
	free := int64(174 * g)
	for i := 7 * 144; i >= 0; i-- {
		t := now.Add(-time.Duration(i) * 10 * time.Minute)
		d.b.Free(free-int64(float64(7*144-i)/(7*144)*20.3*g)+int64(math.Sin(float64(i)/9)*0.6*g), t)
	}
	add := func(ago int, who, b string, n float64) {
		d.b.Add(gkey{who, b}, int64(n*g), now.AddDate(0, 0, -ago))
	}
	add(5, "python.exe", `~\AppData\Local\pip\cache\`, 5.1)
	add(4, "cyberpunk2077.exe", `~\AppData\Local\NVIDIA\DXCache\`, 6.2)
	add(3, "TiWorker.exe", `C:\Windows\SoftwareDistribution\Download\`, -1.5)
	add(2, "JianyingPro.exe", `~\AppData\Local\JianyingPro\Apps\`, 2.4)
	add(1, "chrome.exe", `~\Downloads\`, 3.6)
	add(0, "python.exe", `~\AppData\Local\uv\cache\`, 1.8)
	add(0, "msiexec.exe", `~\AppData\Local\Temp\`, 1.4)
	add(0, "explorer.exe", `~\AppData\Local\Temp\`, -0.2)
	add(0, "WXWork.exe", `~\AppData\Roaming\Tencent\WXWork\`, .42)
	add(0, "msmpeng.exe", `C:\ProgramData\Microsoft\Windows Defender\`, .11)
	add(0, whoUnknown, `C:\老项目备份\`, .07)
	d.b.Note([]Event{{now.Add(-3 * time.Hour).Unix(), 1843 * m, "python.exe", `~\AppData\Local\uv\cache\`}, {now.Add(-40 * time.Minute).Unix(), 1434 * m, "msiexec.exe", `~\AppData\Local\Temp\`}, {now.Add(-9 * time.Minute).Unix(), -205 * m, "explorer.exe", `~\AppData\Local\Temp\`}, {now.Add(-2 * time.Minute).Unix(), 420 * m, "WXWork.exe", `~\AppData\Roaming\Tencent\WXWork\`}})
	f := newFake()
	for k := range f.tree {
		sort.Slice(f.tree[k], func(i, j int) bool { return f.tree[k][i].Name < f.tree[k][j].Name })
	}
	setFarSofts(f.apps)
	if !hasArg("single") { // -demo single：只有一个盘的电脑
		d.demoDisks(f)
	}
	same := func(b []byte) ([]byte, error) { return b, nil }
	w := NewWeb(d, d, f, NewAI("/tmp/cbill-ai", same, same, nil))
	w.mover, w.setup = newMover(w.desk), demoSetup{d}
	w.desk.canMove = true
	w.desk.far = func(v string) bool { return d.disk(v) != nil }
	u, err := w.Open("127.0.0.1:8791")
	if err != nil { // 已经开着一份演示了，换个门牌
		u, err = w.Open("127.0.0.1:0")
	}
	fmt.Println(u, err)
	os.WriteFile("/tmp/cbill.url", []byte(u), 0o600)
	select {}
}
