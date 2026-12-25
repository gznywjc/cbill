package main

import (
	"strings"
	"testing"
	"time"
)

func TestDescribeOwnFiles(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	beside := map[string]Node{"素材": {Name: "素材", Dir: true}, "report.pdf": {Name: "report.pdf", Size: 5}, "时间线01-副本01": {Name: "时间线01-副本01", Dir: true, Size: 9}}
	has := func(p string) bool { return p == "QQ" }
	for _, c := range []struct {
		n         Node
		a         Around
		desc, tag string
		hint      string
	}{
		{Node{Name: "QQ_9.9_x64.exe"}, Around{Product: "QQ", Setup: true, Origin: "im.qq.com", Has: has}, "QQ 的安装包，从 im.qq.com 下载", "installer", "已经装好"},
		{Node{Name: "Blender.msi"}, Around{Product: "Blender", Has: has}, "Blender 的安装包", "installer", "重新下载"},
		{Node{Name: "素材.zip"}, Around{}, "压缩包", "extracted", "解压过"},
		{Node{Name: "report(1).pdf", Size: 5}, Around{}, "PDF 文档", "dup", "report.pdf"},
		{Node{Name: "report (2).pdf", Size: 6}, Around{}, "PDF 文档", "", ""},
		{Node{Name: "movie.mkv.crdownload"}, Around{}, "没下载完的文件", "partial", "打不开"},
		{Node{Name: "毕业.mp4", Size: 3 << 30, Mod: now.AddDate(-2, 0, -9)}, Around{}, "视频", "old", "2 年前"},
		{Node{Name: "x.gguf"}, Around{}, "AI 模型", "", ""},
		{Node{Name: "rufus_x64.exe"}, Around{Product: "Rufus"}, "程序：Rufus", "", ""},
		{Node{Name: "剪映安装.exe"}, Around{}, "软件的安装包", "installer", "重新下载"},
		{Node{Name: "什么.xyz"}, Around{}, "XYZ 文件", "", ""},
	} {
		c.a.Now, c.a.Beside = now, beside
		d := DescribeFile(c.n, c.a)
		if d.Desc != c.desc || d.Tag != c.tag || !strings.Contains(d.Hint, c.hint) || (c.hint == "") != (d.Hint == "") {
			t.Errorf("%s => %+v", c.n.Name, d)
		}
	}
	m := NewMix()
	for i := 0; i < 1400; i++ {
		m.Add("a.mp4", 1<<20, now)
	}
	m.Add("b.zip", 200<<20, now)
	if s := Inside(m); s != "里面主要是视频（1,400 个）和压缩包（1 个）" {
		t.Error(s)
	}
	if d := DescribeFolder(Node{Name: "models--BAAI--bge-m3", Dir: true}, m, Around{Now: now}); d.Desc != "Hugging Face 上的模型 BAAI/bge-m3" {
		t.Error(d)
	}
	if d := DescribeFolder(Node{Name: "时间线01-副本01(1)", Dir: true, Size: 9}, m, Around{Now: now, Beside: beside}); d.Tag != "dup" {
		t.Error(d)
	}
	if d := DescribeFolder(Node{Name: "空的", Dir: true}, NewMix(), Around{Now: now}); d.Desc != "空文件夹" {
		t.Error(d)
	}
}

func TestGuard(t *testing.T) {
	inst := func(p string) bool { return strings.HasPrefix(strings.ToLower(p), `c:\program files\obs`) }
	for p, want := range map[string]string{
		`C:\`: noDelete, `C:`: noDelete, `D:\x`: canDelete, `\\server\x`: noDelete, `C:\Windows`: noDelete, `c:\windows\Temp\a`: noDelete, `C:\Users`: noDelete,
		`C:\Users\Bob`: noDelete, `C:\Users\Bob\`: noDelete, `C:\Users\Bob\Downloads`: noDelete, `C:\Users\Bob\AppData`: noDelete, `C:\Users\Bob\AppData\Local`: noDelete,
		`C:\Users\Bob\AppData\Local\Microsoft\Edge`: noDelete, `C:\Users\Bob\AppData\Local\CBill\x`: noDelete, `C:\Users\Bob\NTUSER.DAT`: noDelete, `C:\Users\Bob\AppData\Local\Temp`: noDelete,
		`C:\Users\Bob\Downloads\..\..\..\Windows`: noDelete, `C:\Users\Bob\Downloads\a.txt:stream`: noDelete, `C:\Users\Alice`: noDelete, `C:\Users\Bobby`: noDelete,
		`C:\pagefile.sys`: noDelete, `C:\$Recycle.Bin\S-1`: noDelete, `C:\Program Files`: noDelete, `C:\Program Files\WindowsApps\x`: noDelete, `C:\Program Files\Common Files\x`: noDelete,
		`C:\ProgramData\Microsoft\x`: noDelete, `C:\ProgramData\Package Cache\x`: noDelete,
		`C:\Program Files\obs-studio`: isAppDir, `C:\Program Files\OldThing`: mindful, `C:\ProgramData\LGHUB`: mindful, `C:\Python313`: mindful, `C:\Users\Alice\Desktop\x`: mindful,
		`C:\Users\Bob\AppData\Roaming\Godot`: mindful, `C:\Users\Bob\.cache\huggingface`: mindful,
		`C:\Users\Bob\OneDrive`: noDelete, `C:\Users\Bob\OneDrive\a.docx`: mindful, `C:\Users\Bob\Documents\xwechat_files\wxid`: mindful,
		`C:\Users\Bob\Downloads\a.zip`: canDelete, `C:\Users\Bob\Videos\旧\b.mp4`: canDelete, `C:\Users\Bob\my-website`: canDelete,
	} {
		if g := GuardOf(p, `C:\Users\Bob`, inst); g.Level != want {
			t.Errorf("%s => %s，应为 %s", p, g.Level, want)
		}
	}
}
