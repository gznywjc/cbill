//go:build !windows

package main

import (
	"strings"
	"testing"
)

// 软件叫飞书，数据文件夹叫 LarkShell：对照表把它们对上；翻文件夹时也说得出来
func TestNamesOnDesk(t *testing.T) {
	f := newFake()
	h := fakeHome + `\`
	dir := func(p string) {
		for ; len(p) > 3; p = parent(p) {
			k := low(parent(p))
			had := false
			for _, n := range f.tree[k] {
				had = had || strings.EqualFold(n.Name, base(p))
			}
			if had {
				return
			}
			f.tree[k] = append(f.tree[k], Node{Name: base(p), Dir: true})
		}
	}
	for _, p := range []string{h + `AppData\Roaming\LarkShell`, h + `AppData\Roaming\Tencent\QQLive`, h + `AppData\Roaming\Tencent\WeChat`, h + `AppData\Local\discord`, h + `AppData\Local\discord\Code Cache`, h + `AppData\Local\nosuch`, h + `Documents\Code Cache`,
		`C:\Windows\System32\DriverStore`, `C:\Program Files\WindowsApps\Microsoft.Paint_11.2609.441.0_x64__8wekyb3d8bbwe`} {
		dir(p)
	}
	f.apps = append(f.apps, Soft{ID: "fs", Name: "飞书", Dir: `D:\Feishu`}, Soft{ID: "tv", Name: "腾讯视频 11.2", Dir: `D:\QQLive`}, Soft{ID: "wk", Name: "Black Myth: Wukong", Dir: `D:\SteamLibrary\steamapps\common\BlackMythWukong`})
	d := NewDesk(f)
	var l []Soft
	wait(t, func() bool { b := false; l, b = d.Softs(); return !b })
	for id, want := range map[string]string{"fs": h + `AppData\Roaming\LarkShell`, "tv": h + `AppData\Roaming\Tencent\QQLive`, "wk": h + `AppData\Local\b1`} {
		for _, s := range l {
			if s.ID == id && (len(s.DataDirs) != 1 || s.DataDirs[0] != want) {
				t.Errorf("%s 的数据：%v", s.Name, s.DataDirs)
			}
		}
	}
	for _, c := range []struct{ dir, name, desc, why string }{
		{h + `AppData\Roaming`, "LarkShell", "飞书的数据", "聊天记录"},
		{h + `AppData\Roaming\Tencent`, "WeChat", "微信的数据", "聊天记录"},
		{h + `AppData\Local`, "b1", "《黑神话：悟空》的存档和设置", "进度"},
		{h + `AppData\Local`, "nosuch", "nosuch 存的数据", "设置、登录状态"},
		{h + `AppData\Local\discord`, "Code Cache", "网页缓存，删了会重新生成", ""},
		{`C:\Program Files\Tencent`, "QQNT", "QQ 的程序", ""},
		{`C:\Windows\System32`, "DriverStore", "硬件驱动的安装文件", ""},
		{`C:\Program Files\WindowsApps`, "Microsoft.Paint_11.2609.441.0_x64__8wekyb3d8bbwe", "画图的程序", ""},
	} {
		var x Item
		wait(t, func() bool { r := d.List(c.dir, false); x = find(r, c.name); return !r.Busy })
		if !strings.HasPrefix(x.Desc, c.desc) || !strings.Contains(x.Guard.Why, c.why) {
			t.Errorf(`%s\%s => %s | %s`, c.dir, c.name, x.Desc, x.Guard.Why)
		}
	}
	if x := find(d.List(h+`Documents`, false), "Code Cache"); strings.Contains(x.Desc, "缓存") { // 你自己的文件夹，不按软件的那套认
		t.Error(x.Desc)
	}
	if x := find(d.List(h+`AppData\Local`, false), "nosuch"); !x.Unsure {
		t.Error("没听说过的软件，应该还能问 AI")
	}
}
