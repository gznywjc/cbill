//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func farDemo(t *testing.T) (*demo, *Web) {
	t.Helper()
	old := farSofts.Load()
	t.Cleanup(func() { farSofts.Store(old) })
	f := newFake()
	d := &demo{b: NewBill(), l: NewLedger("C:", 5), gone: map[string]bool{}, look: "auto"}
	d.b.Free(gb, time.Now())
	d.demoDisks(f)
	w := NewWeb(d, d, f, nil)
	w.desk.far = func(v string) bool { return d.disk(v) != nil }
	return d, w
}

func TestDisksOverWeb(t *testing.T) {
	d, w := farDemo(t)
	srv := w.guard("127.0.0.1:9")
	do := func(method, url, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Host = "127.0.0.1:9"
		r.AddCookie(&http.Cookie{Name: "cbill", Value: w.key})
		r.Header.Set("X-CBill", "1")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		return rec
	}
	get := func(url string, want ...string) {
		t.Helper()
		s := do("GET", url, "").Body.String()
		for _, x := range want {
			if !strings.Contains(s, x) {
				t.Errorf("%s 里没有 %s：%.300s", url, x, s)
			}
		}
	}
	get("/api/state?days=1", `"phase":"run"`, `"disks":[{"v":"C"`, `"v":"D"`, `"v":"E"`)
	get("/api/state?days=1&drive=D", `"drive":"D"`, `"phase":"run"`, "Cyberpunk 2077")
	get("/api/state?days=1&drive=E", `"drive":"E"`, `"phase":"off"`)
	get("/api/clean?drive=D", `"id":"recycle"`)
	if s := do("GET", "/api/clean?drive=D", "").Body.String(); strings.Contains(s, "temp") || strings.Contains(s, "chrome") {
		t.Error("别的盘上只该有回收站", s)
	}
	get("/api/shortcuts?drive=D", "[]")
	get(`/api/ls?p=D:\`, "SteamLibrary", `"name":"D 盘"`)
	get(`/api/ls?p=F:\`, `"err":"`) // 没有的盘
	if c := do("POST", "/api/clean", `{"IDs":["temp","chrome"],"Drive":"D"}`).Code; c != 409 {
		t.Error("清别的盘时，C 盘的规则不能跟着跑", c)
	}
	if c := do("POST", "/api/disk/start", `{"Drive":"E"}`).Code; c != 200 || !d.disk("E:").on {
		t.Error("没开始记", c)
	}
	get("/api/state?days=1&drive=E", `"phase":"scan"`)
	if c := do("POST", "/api/disk/stop", `{"ID":"E:"}`).Code; c != 200 || d.disk("E:").on {
		t.Error("没停掉", c)
	}
}

// 只有一个盘：回给界面的和以前一样，没有多出来的东西
func TestOneDiskStaysTheSame(t *testing.T) {
	_, w := farDemo(t)
	w.host.(*demo).far = nil
	if s := w.state("C:", 1); s.Disks != nil || s.Drive != "" {
		t.Errorf("%+v", s)
	}
	w2 := NewWeb(&fakeHost{}, &fakeCleaner{}, homeOnly{}, nil) // Mac 和 Linux 的主机不认识“别的盘”
	if s := w2.state("D:", 1); s.Disks != nil || s.Drive != "" || s.Phase != "run" {
		t.Errorf("%+v", s)
	}
}

func TestDeskOnOtherDrives(t *testing.T) {
	_, w := farDemo(t)
	d := w.desk
	wait(t, func() bool { _, busy := d.Softs(); return !busy })
	var l Listing
	wait(t, func() bool { l = d.List(`D:\`, false); return !l.Busy })
	for name, want := range map[string][2]string{"SteamLibrary": {"Steam 游戏", noDelete}, "Hearthstone": {"《炉石传说》", isAppDir}, "WeChat": {"微信的程序", isAppDir}, "WeChat Files": {"微信的聊天记录和文件", mindful}, "照片": {"", canDelete}, "从 C 盘搬来的": {"", noDelete}, "$RECYCLE.BIN": {"回收站", noDelete}} {
		x := find(l, name)
		if want[0] != "" && x.Desc != want[0] || x.Guard.Level != want[1] {
			t.Errorf("%s：%+v", name, x)
		}
	}
	if x := find(l, "照片"); !strings.Contains(x.Desc, "图片") || x.Size == 0 {
		t.Errorf("%+v", x)
	}
	// 名字看不出来，里面却是游戏库的，也不让删
	f := d.sh.(*fake)
	f.tree[`d:`] = append(f.tree[`d:`], Node{Name: "杂物", Dir: true})
	f.tree[`d:\杂物`] = []Node{{Name: "steamapps", Dir: true}}
	d.Delete([]string{`D:\杂物`}, false)
	wait(t, func() bool { return !d.Task().Busy })
	if k := d.Task(); k.Count != 0 || len(k.Fail) != 1 {
		t.Fatalf("%+v", k)
	}
	// 夹带不许删的；软件里面的东西也不行
	if err := d.Delete([]string{`D:\视频素材\片头.mov`, `D:\SteamLibrary\steamapps\common\ELDEN RING`, `D:\Hearthstone\Data\x.unity3d`, `D:\$RECYCLE.BIN\S-1-5-21\$R1.mp4`, `F:\x`}, false); err != nil {
		t.Fatal(err)
	}
	wait(t, func() bool { return !d.Task().Busy })
	if k := d.Task(); k.Count != 1 || len(k.Fail) != 4 {
		t.Fatalf("%+v", k)
	}
	d.Undo()
	wait(t, func() bool { return !d.Task().Busy })
	var fs []Find
	wait(t, func() bool { b := false; fs, b = d.FindsOn("D:", false); return !b })
	got := map[string]int{}
	for _, f := range fs {
		got[f.ID] = f.Count
		for _, x := range f.Items {
			if !strings.HasPrefix(x.Path, `D:\`) || strings.Contains(x.Path, "steamapps") || strings.Contains(x.Path, "WeChat Files") {
				t.Error("不该翻到这里：", x.Path)
			}
		}
	}
	if got["installer"] != 1 || got["extracted"] != 1 || got["old"] == 0 || got["video"] == 0 {
		t.Error(got)
	}
	if l, busy := d.FindsOn("F:", false); len(l) != 0 || busy {
		t.Error(l)
	}
}
