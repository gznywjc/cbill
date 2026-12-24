//go:build !windows

package main

import (
	"strings"
	"testing"
	"time"
)

func wait(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 600; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等太久了")
}

func find(l Listing, name string) Item {
	for _, x := range l.Items {
		if x.Name == name {
			return x
		}
	}
	return Item{}
}

func TestDeskBrowseDeleteUndo(t *testing.T) {
	f := newFake()
	d := NewDesk(f)
	wait(t, func() bool { _, busy := d.Softs(); return !busy })
	dl := fakeHome + `\Downloads`
	var l Listing
	wait(t, func() bool { l = d.List(dl, false); return !l.Busy })
	if x := find(l, "QQ_9.9.31_x64.exe"); x.Desc != "QQ 的安装包，从 im.qq.com 下载" || !strings.Contains(x.Hint, "已经装好") || x.Guard.Level != canDelete {
		t.Errorf("%+v", x)
	}
	if x := find(l, "毕业典礼素材"); x.Size != 3399<<20 || !strings.Contains(x.Desc, "视频（2 个）") {
		t.Errorf("%+v", x)
	}
	if x := find(l, "操作系统课件(1).pdf"); x.Tag != "dup" {
		t.Errorf("%+v", x)
	}
	if l.Name != "Downloads" || len(l.Crumbs) != 4 || l.Crumbs[2].Name != "我的文件" || l.Desc != "你下载的文件" {
		t.Errorf("%+v %+v", l.Crumbs, l.Item)
	}
	root := d.List(`C:\`, false)
	if g := find(root, "Windows").Guard; g.Level != noDelete {
		t.Error(g)
	}
	if x := find(root, "pagefile.sys"); x.Desc != "Windows 的虚拟内存" || x.Guard.Level != noDelete {
		t.Errorf("%+v", x)
	}
	pf := d.List(`C:\Program Files`, false)
	if find(pf, "obs-studio").Guard.Level != isAppDir || find(pf, "Adobe").Guard.Level != isAppDir || find(pf, "老软件").Guard.Level != mindful {
		t.Errorf("%+v", pf.Items)
	}

	// 删两个好的，夹带一个不许删的和一个不存在的
	zip := dl + `\毕业典礼素材.zip`
	if err := d.Delete([]string{zip, dl + `\操作系统课件(1).pdf`, `C:\Windows\System32`, `C:\Program Files\obs-studio`, dl + `\没有这个`, `C:\Users\小林\Downloads\..\Desktop`}, false); err != nil {
		t.Fatal(err)
	}
	wait(t, func() bool { return !d.Task().Busy })
	if k := d.Task(); k.Count != 2 || len(k.Fail) != 4 || !k.Undo || k.Bytes != 3323<<20 {
		t.Fatalf("%+v", k)
	}
	if find(d.List(dl, false), "毕业典礼素材.zip").Name != "" {
		t.Error("没删掉")
	}
	if d.Undo() != nil {
		t.Fatal()
	}
	wait(t, func() bool { return !d.Task().Busy })
	if find(d.List(dl, false), "毕业典礼素材.zip").Name == "" || d.Undo() == nil {
		t.Error("撤销不对")
	}
	// 软件的数据不许彻底删除
	d.Delete([]string{fakeHome + `\AppData\Roaming\Godot`}, true)
	wait(t, func() bool { return !d.Task().Busy })
	if k := d.Task(); k.Count != 0 || len(k.Fail) != 1 {
		t.Fatalf("%+v", k)
	}
}

func TestDeskSoftsAndUninstall(t *testing.T) {
	d := NewDesk(newFake())
	var l []Soft
	wait(t, func() bool { b := false; l, b = d.Softs(); return !b })
	by := map[string]Soft{}
	for _, s := range l {
		by[s.ID] = s
	}
	if s := by["obs"]; s.Size != 760<<20 || s.Data != 38<<20 || len(s.DataDirs) != 1 {
		t.Errorf("%+v", s)
	}
	if s := by["bl"]; s.Data != 0 || by["xl"].Size != 310<<20 {
		t.Errorf("%+v", s)
	}
	if s := by["hs"]; s.Size != 0 || s.Drive != "D" || s.Away != 9802<<20 || s.Data != 310<<20 {
		t.Errorf("炉石：%+v", s)
	}
	if s := by["cm"]; s.Away != 640<<20 || s.Data != 1450<<20 {
		t.Errorf("网易云：%+v", s)
	}
	if s := by["wx"]; s.Away != (780+23400)<<20 || s.Data != 11300<<20 || len(s.DataDirs) != 2 {
		t.Errorf("微信：%+v", s)
	}
	if s := by["jy"]; s.Size != 5300<<20 || s.Data != 10300<<20 {
		t.Errorf("剪映：%+v", s)
	}
	if d.Uninstall("没有") == nil {
		t.Error("不该成功")
	}
	if err := d.Uninstall("obs"); err != nil {
		t.Fatal(err)
	}
	wait(t, func() bool { return !d.Task().Busy })
	if k := d.Task(); !k.Gone || len(k.Left) != 1 || k.Left[0].Path != fakeHome+`\AppData\Roaming\obs-studio` || k.Left[0].Guard.Level != mindful {
		t.Fatalf("%+v", k)
	}
}

func TestDeskFinds(t *testing.T) {
	d := NewDesk(newFake())
	var l []Find
	wait(t, func() bool { b := false; l, b = d.Finds(false); return !b })
	got := map[string]int{}
	for _, f := range l {
		got[f.ID] = f.Count
	}
	if got["installer"] != 3 || got["extracted"] != 1 || got["dup"] != 1 || got["partial"] != 1 || got["old"] != 2 {
		t.Fatal(got)
	}
}
