package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var hanzi = regexp.MustCompile(`[\x{4e00}-\x{9fff}]`)

func TestNamesTable(t *testing.T) {
	kind := map[string]bool{}
	for _, k := range kinds {
		kind[k.ID] = true
	}
	id := map[string]bool{}
	for _, s := range says {
		if id[s.id] || !kind[s.kind] || s.kind == "unk" || !strings.Contains("ask ok", s.verdict) || s.advice == "" {
			t.Errorf("说法写错：%+v", s)
		}
		id[s.id] = true
		for _, zh := range []string{s.tail, s.advice, s.prog} {
			if e, ok := inEnglish[zh]; zh != "" && (!ok || hanzi.MatchString(e)) {
				t.Errorf("缺英文：%q", zh)
			}
		}
	}
	if len(names) < 500 {
		t.Error("表太短：", len(names))
	}
	seen := map[string]string{}
	for _, n := range names {
		switch {
		case n.dir == "" || n.dir != strings.ToLower(n.dir) || strings.Trim(n.dir, `\ `) != n.dir || strings.Contains(n.dir, "/"):
			t.Errorf("文件夹名要全小写，不带多余的斜杠和空格：%q", n.dir)
		case strings.Contains(strings.TrimSuffix(n.dir, "*"), "*") || len(n.dir) < 2 || n.loose() && len(n.dir) < 4:
			t.Errorf("* 只能放在最后，前面至少三个字：%q", n.dir)
		case strings.Trim(n.at, "LWRPFKUDSC") != "":
			t.Errorf("%s：没有 %q 这种地方", n.dir, n.at)
		case n.zh == "" || n.en == "" || hanzi.MatchString(n.en) || strings.TrimSpace(n.zh) != n.zh:
			t.Errorf("%s：中文名和英文名都要写", n.dir)
		case !id[n.say]:
			t.Errorf("%s：没有 %q 这种说法", n.dir, n.say)
		}
		at := n.at
		if at == "" {
			at = "LWRPF"
		}
		for _, c := range at {
			k := string(c) + n.dir
			if o, ok := seen[k]; ok {
				t.Errorf("重复：%s 在 %c 里已经是“%s”，又写成“%s”", n.dir, c, o, n.zh)
			}
			seen[k] = n.zh
		}
	}
	// 词典的一条和对照表的一条说的是同一个地方，只会有一条起作用（能一键清理的归词典，不算）
	for _, w := range words {
		if w.clean != "" {
			continue
		}
		if m := strings.TrimPrefix(w.match, `\appdata\`); m != w.match {
			if n, e, _ := nameOf(`~\appdata\` + m + `\`); n != nil && e == len(`~\appdata\`+m) && !n.loose() && !sayOf(n.say).many && n.dir != "kingsoft" && n.dir != "jianyingpro" {
				t.Errorf("%s 在词典和对照表里都有", w.match)
			}
		}
	}
	// 分得更细的公司文件夹，表里要有
	for _, m := range strings.Fields("tencent bytedance alibaba baidu netease microsoft google adobe autodesk jetbrains ubisoft") {
		if n, _, _ := nameOf(`c:\program files\` + m + `\`); !isMaker(m) || n == nil || !sayOf(n.say).many {
			t.Error("公司文件夹对不上：", m)
		}
	}
}

func TestNamesKnowFolders(t *testing.T) {
	const L, R, W, P, F = `~\AppData\Local\`, `~\AppData\Roaming\`, `~\AppData\LocalLow\`, `C:\ProgramData\`, `C:\Program Files\`
	for in, want := range map[string][2]string{
		R + `LarkShell\`: {"飞书的数据", "data"}, L + `Feishu\app\`: {"飞书的数据", "data"}, L + `b1\Saved\`: {"《黑神话：悟空》的存档和设置", "data"},
		R + `Tencent\WeChat\`: {"微信的数据", "data"}, R + `Tencent\xwechat\`: {"微信的数据", "data"}, R + `Tencent\WXWork\`: {"企业微信的数据", "data"}, L + `Tencent\WeMeet\`: {"腾讯会议的数据", "data"}, R + `Tencent\Logs\`: {"腾讯软件的数据", "data"},
		F + `Tencent\QQNT\`: {"QQ 的程序", "app"}, F + `Tencent\WeMeet\`: {"腾讯会议的程序", "app"}, P + `Tencent\WXWork\`: {"企业微信的数据", "data"}, F + `Tencent\`: {"腾讯软件的程序", "app"}, F + `Tencent\NoSuch\`: {"NoSuch 的程序", "app"},
		R + `DingTalk\`: {"钉钉的数据", "data"}, R + `KuGou8\`: {"酷狗音乐的数据", "data"}, P + `kuwodata\`: {"酷我音乐的数据", "data"}, R + `IQIYI Video\LStyle\`: {"爱奇艺的数据", "data"}, L + `NetEase\CloudMusic\`: {"网易云音乐的数据", "data"},
		R + `BaiduNetdisk\`: {"百度网盘的数据", "data"}, R + `baidu\BaiduNetdisk\`: {"百度网盘的数据", "data"}, R + `kingsoft\office6\`: {"WPS 的数据和备份", "data"}, F + `Huorong\`: {"火绒安全软件的程序", "app"}, R + `360se6\User Data\`: {"360 安全浏览器的数据", "data"},
		W + `SogouPY.users\`: {"搜狗输入法的数据", "data"}, L + `Huawei\HiSuite\`: {"华为手机助手的数据", "data"}, P + `Comms\PCManager\`: {"华为或荣耀电脑管家的数据", "data"}, L + `Comms\UnistoreDB\`: {"Windows 邮件、日历和联系人的数据", "sys"},
		L + `Google\Chrome\`: {"Chrome 浏览器的数据", "data"}, L + `Google\DriveFS\`: {"Google 云端硬盘的数据", "data"}, L + `Microsoft\Edge\`: {"Edge 浏览器的数据", "data"}, F + `Microsoft\EdgeWebView\`: {"软件内嵌的浏览器 WebView2", "app"}, L + `Microsoft\Olk\`: {"新版 Outlook 邮件的数据", "data"},
		L + `Microsoft\Windows\`: {"Windows 和 Office 的数据", "data"}, P + `Microsoft\Windows\`: {"Windows 系统的数据", "data"}, R + `Mozilla\Firefox\`: {"火狐浏览器的数据", "data"},
		R + `Adobe\Common\`: {"Adobe 剪辑软件的数据", "data"}, F + `Adobe\Adobe Photoshop 2026\`: {"Photoshop 的程序", "app"}, F + `Adobe\Adobe Fresco\`: {"Adobe Fresco 的程序", "app"}, F + `Common Files\Adobe\`: {"Adobe 软件共用的程序文件", "app"},
		L + `NVIDIA\DXCache\`: {"显卡的画面加速文件", "cache"}, W + `NVIDIA\DXCache\`: {"NVIDIA 显卡的画面加速文件", "cache"}, P + `NVIDIA\`: {"NVIDIA 显卡的数据", "data"}, `C:\NVIDIA\DisplayDriver\`: {"NVIDIA 显卡驱动留下的安装文件", "cache"},
		L + `Packages\Microsoft.WindowsStore_8wekyb3d8bbwe\`: {"微软应用商店的数据", "data"}, L + `Packages\CanonicalGroupLimited.Ubuntu22.04LTS_79rhkp1fndgsc\`: {"WSL 里的 Ubuntu 系统", "model"}, L + `Packages\A1B2C3D4.SomeApp_abcdefgh12345\`: {"SomeApp 存的数据", "data"}, L + `Packages\`: {"应用商店软件的数据", "data"},
		R + `Apple Computer\MobileSync\`: {"iPhone 和 iPad 的备份", "data"}, `~\Apple\MobileSync\`: {"iPhone 和 iPad 的备份", "data"}, `~\Documents\HiSuite\`: {"华为手机的备份", "data"}, `~\Documents\Tencent Files\`: {"QQ 的聊天记录和文件", "data"},
		`~\Documents\My Games\`: {"好几个游戏的存档和设置", "data"}, `~\Documents\Rockstar Games\`: {"R 星游戏的存档和设置", "data"}, `~\Saved Games\CD Projekt Red\`: {"《赛博朋克 2077》的存档和设置", "data"}, W + `Team Cherry\Hollow Knight\`: {"《空洞骑士》的存档和设置", "data"},
		W + `Somebody\Some Game\`: {"Some Game 存的数据", "data"}, L + `MyUnreal\Saved\`: {"MyUnreal 存的数据", "data"}, L + `heybox-desktop-updater\pending\`: {"小黑盒更新时下载的安装包", "cache"}, L + `nosuch-updater\`: {"nosuch 更新时下载的安装包", "cache"},
		`~\.codex\sessions\`: {"Codex 的数据", "model"}, `~\.lmstudio\models\`: {"LM Studio 下载的模型", "model"}, `~\.nuget\packages\`: {"NuGet 下载的安装包", "model"}, `~\.nosuch\`: {"nosuch 存的数据", "model"}, `~\go\pkg\`: {"Go 下载的安装包", "model"},
		R + `io.github.somebody.cool-tool\`: {"cool-tool 存的数据", "data"}, L + `Programs\Obsidian\`: {"Obsidian 笔记的程序", "app"}, L + `Programs\Python\`: {"Python 的程序", "app"}, `C:\Python313\Lib\`: {"Python 和它装的包", "model"}, P + `anaconda3\`: {"Conda 的 Python 环境", "model"},
		F + `WindowsApps\`: {"应用商店装的软件", "app"}, F + `Windows Defender\`: {"Windows 安全中心", "sys"}, F + `dotnet\`: {"很多软件都要用的 .NET 运行库", "app"}, `C:\Windows\Fonts\`: {"电脑里装的字体", "sys"}, `C:\QMDownload\`: {"腾讯电脑管家下载的文件", "mine"},
	} {
		if w := Explain(in); w.what != want[0] || w.kind != want[1] {
			t.Errorf("%s => %s（%s），应为 %s（%s）", in, w.what, w.kind, want[0], want[1])
		}
	}
	// 只知道是哪家公司的、只是照着文件夹名猜的，都还可以再问 AI
	for in, sure := range map[string]bool{R + `Tencent\WeChat\`: true, R + `Tencent\Logs\`: false, L + `nosuch\`: false, R + `Tencent\`: true, W + `Somebody\Some Game\`: false} {
		if (Explain(in).match != "") != sure {
			t.Error("说得清说不清弄反了：", in)
		}
	}
	for _, c := range []struct{ in, keep string }{ // 删了要心疼的，话里得提到
		{R + `Tencent\xwechat\`, "聊天记录"}, {R + `LarkShell\`, "聊天记录"}, {L + `CapCut\User Data\`, "草稿"}, {R + `.minecraft\saves\`, "进度"}, {R + `EldenRing\`, "进度"}, {R + `Foxmail7\`, "邮件"},
		{R + `Microsoft\Word\`, "没来得及保存"}, {R + `Rime\`, "词库"}, {L + `Packages\Microsoft.MicrosoftStickyNotes_8wekyb3d8bbwe\`, "笔记"}, {R + `Apple Computer\`, "备份"}, {`~\VirtualBox VMs\`, "全没了"}, {`~\iCloudDrive\`, "云端"},
	} {
		if w := Explain(c.in); !strings.Contains(w.what+w.advice, c.keep) || w.verdict == "clean" {
			t.Errorf("%s 没提醒：%s，%s", c.in, w.what, w.advice)
		}
	}
}

// 你自己的文件夹起什么名字都行，不能被认成软件的
func TestNamesLeaveYoursAlone(t *testing.T) {
	const h = `C:\Users\Bob`
	for _, p := range []string{`~\Desktop\资料`, `~\Downloads\photos`, `~\Documents\photos`, `~\Documents\quark`, `~\Documents\Signal`, `~\Documents\discovery`, `~\Pictures\Adobe`, `~\Videos\bilibili`, `~\Music\KuGou8`, `~\Desktop\Tencent\WeChat`,
		`~\b1`, `~\zen`, `~\line`, `~\origin`, `~\source`, `~\steam`, `~\我的项目`, `C:\资料`, `C:\marvel`, `C:\discovery`, `C:\line`, `~\Desktop\music`, `~\Documents\论文\cache`} {
		b := strings.ToLower(p) + `\`
		if n, _, _ := nameOf(b); n != nil {
			t.Errorf("%s 被认成了 %s", p, n.zh)
		}
		if w, ok := explainHere(p); ok && w.kind != "mine" {
			t.Errorf("%s 被认成了 %s", p, w.what)
		}
		if strings.HasPrefix(p, "~") {
			if g := GuardOf(h+p[1:], h, nil); g.Level != canDelete {
				t.Errorf("%s 不让删：%s", p, g.Why)
			}
		}
	}
	// 名字开头一样的不算
	for _, p := range []string{`~\AppData\Local\b12\`, `~\AppData\Roaming\Coder\`, `~\AppData\Local\palette\`, `~\AppData\Roaming\Tencentish\`, `~\AppData\Local\zenith\`} {
		if n, _, _ := nameOf(strings.ToLower(p)); n != nil {
			t.Errorf("%s 被认成了 %s", p, n.zh)
		}
	}
	// 存档、同步的文件放在你自己的文件夹里，删之前要提醒
	for p, want := range map[string]string{`\Documents\Rockstar Games`: "进度", `\Saved Games\CD Projekt Red\a`: "进度", `\Dropbox\a.docx`: "云端", `\Apple\MobileSync\Backup`: "备份", `\VirtualBox VMs\win7`: "全没了", `\Documents\JianyingPro Drafts`: "草稿", `\.ssh`: "登不上"} {
		if g := GuardOf(h+p, h, nil); g.Level != mindful || !strings.Contains(g.Why, want) {
			t.Errorf("%s => %+v", p, g)
		}
	}
}

func TestNamesInEnglish(t *testing.T) {
	english.Store(true)
	defer english.Store(false)
	for in, want := range map[string]string{`~\AppData\Roaming\LarkShell\`: "Feishu (Lark) data", `C:\Program Files\Tencent\QQNT\`: "QQ app files", `~\AppData\Roaming\.minecraft\`: "Minecraft saves and settings", `C:\Windows\Fonts\`: "Installed fonts", `~\AppData\Local\apifox-updater\`: "Apifox update downloads"} {
		if g := Explain(in).what; g != want {
			t.Errorf("%s => %s，应为 %s", in, g, want)
		}
	}
	for i := range names {
		for _, at := range "LWRPFKAOUDSC" {
			for _, inner := range []bool{false, true} {
				if w := names[i].word(byte(at), inner); hanzi.MatchString(w.what + tr(w.advice)) {
					t.Fatalf("英文界面还有中文：%s %s", w.what, tr(w.advice))
				}
			}
		}
	}
}

func TestBucketsOfMakers(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\Tencent\QQNT\resources\a.dll`: `C:\Program Files\Tencent\QQNT\`, `C:\Program Files (x86)\Common Files\Adobe\x\a.dll`: `C:\Program Files (x86)\Common Files\Adobe\`, `C:\ProgramData\Adobe\ARM\a`: `C:\ProgramData\Adobe\ARM\`,
		`C:\Program Files\Tencent\a.dll`: `C:\Program Files\Tencent\`, `C:\Program Files\obs-studio\bin\a.dll`: `C:\Program Files\obs-studio\`, `C:\ProgramData\LGHUB\x\a`: `C:\ProgramData\LGHUB\`,
	} {
		if g := Bucket(in); g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
}

// 归类的分法变了以后，旧存档要重新扫描，但记过的流水不能丢
func TestOldRulesRescan(t *testing.T) {
	e, _, now := setup()
	e.add(gkey{"python.exe", `~\Downloads\`}, 5*mb, now)
	e.B.Free(1<<40, now)
	f := filepath.Join(t.TempDir(), "s.bin")
	if err := Save(f, e.L, e.B, Mark{77, 88}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(f)
	all, _ := io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
	all = bytes.Replace(all[:len(all)-4], []byte(`"Rules":1`), []byte(`"Rules":0`), 1)
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, 1)
	w.Write(all)
	binary.Write(w, binary.LittleEndian, crc32.ChecksumIEEE(all))
	w.Close()
	os.WriteFile(f, out.Bytes(), 0o600)
	_, b, m, err := Load(f)
	if err != nil || m != (Mark{}) || b.Sum(1, now).Net != 5*mb {
		t.Fatal(m, err)
	}
}

// 后台每隔一会儿就要把几千个位置过一遍：查表不能慢，也不能留下垃圾
func TestNamesLookupIsCheap(t *testing.T) {
	b := `~\appdata\roaming\nosuch thing\cache\`
	if n := testing.AllocsPerRun(100, func() { nameOf(b) }); n > 0 {
		t.Error("查表不该分配内存：", n)
	}
	t0 := time.Now()
	for i := 0; i < 5000; i++ {
		Explain(`~\AppData\Roaming\Nosuch Thing\Cache\`)
	}
	d := time.Since(t0)
	t.Logf("%d 条，查 5000 次 %s", len(names), d)
	if d > time.Second {
		t.Error("太慢：", d)
	}
}

// 位置写得再怪也不能崩：后台一崩，账就断了
func TestExplainNeverPanics(t *testing.T) {
	try := func(p string) {
		defer func() {
			if e := recover(); e != nil {
				t.Errorf("%q 崩了：%v", p, e)
			}
		}()
		Explain(p)
		explainHere(p)
		GuardOf(`C:\Users\Bob`+strings.TrimPrefix(p, "~"), `C:\Users\Bob`, nil)
		GuardOf(p, `C:\Users\Bob`, nil)
		if p != "" {
			Bucket(p)
		}
	}
	for _, s := range spots {
		for _, x := range []string{"", "a", ".", "..", "@", "-updater", "@-updater", "x-updater", "com.", "com.a.app", "com..app", "...", "_", "a_", ".a_b_c", "tencent", `tencent\`, `tencent\x`, `Saved`, `x\Saved`, " ", "《》", "*", `.cache`, `.cache\x`} {
			for _, tail := range []string{"", `\`, `\\`, `\x\`} {
				try(s.dir + x + tail)
			}
		}
		for i := range s.dir {
			try(s.dir[:i])
		}
	}
	for _, n := range names {
		try(`~\AppData\Local\` + n.dir)
		try(`C:\Program Files\` + n.dir + `\y\`)
	}
}
