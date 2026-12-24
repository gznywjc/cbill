package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	order := []string{"", "0.9", "0.9.1", "0.9.5-beta", "0.9.5", "0.10.0", "v1.0-beta", "1.0-rc", "1.0", "1.0.1", "2"}
	for i, a := range order {
		for j, b := range order {
			if g := compareVersion(a, b); (g > 0) != (i > j) || (g < 0) != (i < j) {
				t.Errorf("%q %q => %d", a, b, g)
			}
		}
	}
	for _, p := range [][2]string{{"1.0", "1.0.0"}, {"v0.9.5", "0.9.5"}, {"0.9.5\r\n", "0.9.5"}} {
		if g := compareVersion(p[0], p[1]); g != 0 {
			t.Error(p, g)
		}
	}
}

func TestWhichToRun(t *testing.T) {
	for _, c := range []struct {
		mine string
		s    SetupState
		want int
	}{
		{"0.9.5", SetupState{Can: true}, runThis},
		{"0.9.6", SetupState{Can: true, Installed: true, Version: "0.9.5"}, upgradeOne},
		{"0.9.5", SetupState{Can: true, Installed: true, Version: "0.9.5"}, runOther},
		{"0.9.4", SetupState{Can: true, Installed: true, Version: "0.9.5"}, runOther},
		{"0.9.5", SetupState{Can: true, Installed: true, Here: true, Version: "0.9.5"}, runThis},
		{"0.9.9", SetupState{Installed: true, Version: "0.9.5"}, runThis}, // 自测版：永远只跑自己
	} {
		if g := whichToRun(c.mine, c.s); g != c.want {
			t.Errorf("%+v => %d", c, g)
		}
	}
}

func TestTaskCommand(t *testing.T) {
	for in, want := range map[string]string{
		`<Exec><Command>C:\Program Files\CBill\cbill.exe</Command><Arguments>-background</Arguments></Exec>`: `C:\Program Files\CBill\cbill.exe`,
		`<Command>"C:\a &amp; b\cbill.exe"</Command>`:                                                        `C:\a & b\cbill.exe`,
		`<Command>C:\x`: ``,
		``:              ``,
	} {
		if g := taskCommand(in); g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
}

type fakeSetup struct {
	s   SetupState
	did []string
	err error
}

func (f *fakeSetup) State() SetupState { return f.s }
func (f *fakeSetup) Install(d bool) error {
	f.did = append(f.did, map[bool]string{true: "装+桌面", false: "装"}[d])
	return f.err
}
func (f *fakeSetup) InstallAuto(d bool) error {
	f.Install(d)
	f.did = append(f.did, "开机启动")
	return f.err
}
func (f *fakeSetup) Remove(keep bool) error {
	f.did = append(f.did, map[bool]string{true: "卸，留记录", false: "卸"}[keep])
	return f.err
}

func TestSetupRoutes(t *testing.T) {
	do := func(w *Web, method, path, body string) (int, string) {
		m := http.NewServeMux()
		w.setupRoutes(m)
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	none := &Web{}
	if c, b := do(none, "GET", "/api/setup", ""); c != 200 || !strings.Contains(b, `"can":false`) {
		t.Error(c, b)
	}
	if c, _ := do(none, "POST", "/api/setup/install", `{}`); c != 409 {
		t.Error(c)
	}
	f := &fakeSetup{s: SetupState{Can: true, Path: `C:\x`}}
	w := &Web{setup: f}
	for _, x := range [][2]string{{"install", `{"Desktop":true}`}, {"install", `{"Desktop":true,"Auto":true}`}, {"install", `{}`}, {"remove", `{"Keep":true}`}, {"remove", `{}`}} {
		if c, b := do(w, "POST", "/api/setup/"+x[0], x[1]); c != 200 {
			t.Error(x, c, b)
		}
	}
	if g := strings.Join(f.did, "，"); g != "装+桌面，装+桌面，开机启动，装，卸，留记录，卸" {
		t.Error(g)
	}
	if c, _ := do(w, "POST", "/api/setup/remove", `坏的`); c != 400 {
		t.Error(c)
	}
	f.err = errors.New("不行")
	if c, b := do(w, "POST", "/api/setup/install", `{}`); c != 409 || b != "不行" {
		t.Error(c, b)
	}
}
