package main

import (
	"os"
	"strings"
	"testing"
	"unsafe"
)

// 和自测是同一套，在真的文件系统上走。Wine 里建不了入口，那几项会改成看“失败时退不退得回去”
func TestMoveOnDisk(t *testing.T) {
	home, _ := os.UserHomeDir() // 放在用户文件夹下面，不放临时文件夹：那里的东西算缓存，本来就不给搬
	dir, err := os.MkdirTemp(home, "cbill_test")
	if err != nil {
		t.Fatal(err)
	}
	dir = longName(dir)
	if !validPath(dir) {
		t.Skip("临时文件夹不在 C 盘")
	}
	defer os.RemoveAll(long(dir))
	moveTests(dir+`\move`, func(ok bool, name string) {
		if ok {
			t.Log("通过", name)
		} else {
			t.Error("没通过", name)
		}
	})
}

func TestUserCan(t *testing.T) {
	me := "S-1-5-21-1-2-3-1001"
	for s, want := range map[string]bool{
		"D:(A;OICIID;0x1301bf;;;AU)(A;OICIIOID;SDGXGWGR;;;AU)": true,
		"D:AI(A;ID;FA;;;BA)(A;OICIIO;GA;;;AU)":                 false,
		"D:(A;;FA;;;" + me + ")":                               true,
		"D:(A;;0x1200a9;;;BU)":                                 false,
		"D:(D;;FA;;;AU)(A;;FA;;;AU)":                           false,
		"":                                                     false,
	} {
		if userCan(s, me) != want {
			t.Error(s)
		}
	}
}

func TestUserCanBuiltIn(t *testing.T) { // 直接用 Administrator 登录的电脑
	if s := "D:(A;OICIID;FA;;;LA)"; !userCan(s, "S-1-5-21-1-2-3-500") || userCan(s, "S-1-5-21-1-2-3-1001") {
		t.Error("认不出自带的管理员")
	}
}

// 对着文档核一遍入口的格式：Wine 建不了入口，格式错了也看不出来
func TestLinkData(t *testing.T) {
	w, err := linkData(`D:\a`)
	if err != nil {
		t.Fatal(err)
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), len(w)*2)
	want := "\x03\x00\x00\xa0" + "\x24\x00\x00\x00" + "\x00\x00\x10\x00" + "\x12\x00\x08\x00" + // 标记；后面 36 字节；目标从 0 开始 16 字节；显示名从 18 开始 8 字节
		"\\\x00?\x00?\x00\\\x00D\x00:\x00\\\x00a\x00\x00\x00" + "D\x00:\x00\\\x00a\x00\x00\x00"
	if string(b) != want || linkTo(b) != `D:\a` {
		t.Fatalf("%q", b)
	}
	for _, s := range []string{`D:\MovedFromC\AppData\Local\JianyingPro\User Data`, `E:\中文 路径`} {
		w, _ := linkData(s)
		if g := linkTo(unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), len(w)*2)); g != s {
			t.Error(g)
		}
	}
	if linkTo(b[:20]) != "" || linkTo(nil) != "" {
		t.Error("残缺的也认了")
	}
}

func TestDrivesHere(t *testing.T) {
	d := newWinDisk(t.TempDir())
	for _, x := range d.Drives() {
		t.Logf("%+v", x)
		if x.Name == "C" || x.Total == 0 || d.Kind(x.Name+`:\`) != realDir {
			t.Error(x)
		}
	}
	if d.Kind(`Q:\没有`) != noDrive || d.Kind(`C:\没有这个\x`) != noThing || !strings.EqualFold(d.dir[:1], "c") {
		t.Error("看不出盘在不在")
	}
}
