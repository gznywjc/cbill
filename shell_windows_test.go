package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginAndRot(t *testing.T) {
	for in, want := range map[string]string{
		"[ZoneTransfer]\r\nZoneId=3\r\nReferrerUrl=https://www.blender.org/download/\r\nHostUrl=https://mirror.x.cn/a.msi\r\n": "blender.org",
		"[ZoneTransfer]\r\nZoneId=3\r\nHostUrl=https://dl.qq.com/x\r\n":                                                        "dl.qq.com",
		"[ZoneTransfer]\r\nZoneId=3\r\nHostUrl=about:internet\r\n":                                                             "",
	} {
		if g := originOf(in); g != want {
			t.Errorf("%q => %q", in, g)
		}
	}
	if rot13("P:\\Cebtenz") != `C:\Program` {
		t.Error(rot13("P:\\Cebtenz"))
	}
}

func TestResolveCmd(t *testing.T) {
	d := filepath.Join(t.TempDir(), "My App")
	os.MkdirAll(d, 0o755)
	exe := filepath.Join(d, "unins000.exe")
	os.WriteFile(exe, nil, 0o644)
	q := `"` + exe + `"`
	for in, want := range map[string]string{
		exe:                        q,
		exe + " /SILENT":           q + " /SILENT",
		q + " /S":                  q + " /S",
		filepath.Join(d, "no.exe"): "",
		`"` + filepath.Join(d, "no.exe") + `" /S`: "",
		"": "",
	} {
		if g := resolveCmd(in); g != want {
			t.Errorf("%s => %s，应为 %s", in, g, want)
		}
	}
	if g := resolveCmd("MsiExec.exe /X{A}"); !strings.HasSuffix(strings.ToLower(g), `msiexec.exe" /x{a}`) {
		t.Error(g)
	}
	if f, i := iconSpec(`"C:\a b\x.exe",-3`); f != `C:\a b\x.exe` || i != -3 {
		t.Error(f, i)
	}
}

func TestShellReadRealErase(t *testing.T) {
	s := &winShell{home: os.Getenv("USERPROFILE"), soft: map[string]Soft{}}
	d := longName(t.TempDir())
	os.MkdirAll(filepath.Join(d, "甲", "乙"), 0o755)
	os.WriteFile(filepath.Join(d, "甲", "乙", "1.bin"), make([]byte, 9000), 0o644)
	os.WriteFile(filepath.Join(d, "2.txt"), []byte("x"), 0o644)
	l, err := s.Read(d)
	if err != nil || len(l) != 2 {
		t.Fatal(l, err)
	}
	for _, n := range l {
		if n.Mod.Year() < 2020 || n.Name == "2.txt" && (n.Exact != 1 || n.Dir) || n.Name == "甲" && !n.Dir {
			t.Errorf("%+v", n)
		}
	}
	if n, err := s.Real(filepath.Join(d, "甲")); err != nil || !n.Dir {
		t.Error(n, err)
	}
	if _, err := s.Real(filepath.Join(d, "没有")); err == nil {
		t.Error("不该有")
	}
	r := s.Erase(filepath.Join(d, "甲"))
	if _, err := os.Stat(filepath.Join(d, "甲")); err == nil || r.Files != 1 {
		t.Errorf("%+v", r)
	}
	if r = s.Erase(filepath.Join(d, "2.txt")); r.Files != 1 || r.Skipped != 0 {
		t.Errorf("%+v", r)
	}
	apps := s.Apps()
	t.Log(len(apps), len(s.Icon("dir")), len(s.Icon(".txt")), s.Folders(), s.DataRoots())
}

func TestPickProxy(t *testing.T) {
	for _, c := range [][4]string{
		{"127.0.0.1:7890", "localhost;127.*;<local>", "api.x.com", "http://127.0.0.1:7890"},
		{"http=a:1;https=b:2", "", "api.x.com", "http://b:2"},
		{"socks=c:3", "", "api.x.com", "socks5://c:3"},
		{"127.0.0.1:7890", "*.x.com", "api.x.com", ""},
		{"", "", "api.x.com", ""},
	} {
		u, err := pickProxy(c[0], c[1], c[2])
		g := ""
		if u != nil {
			g = u.String()
		}
		if err != nil || g != c[3] {
			t.Errorf("%v => %s %v", c, g, err)
		}
	}
	b, err := seal([]byte("abc"))
	if c, e := unseal(b); err != nil || e != nil || string(c) != "abc" {
		t.Error(err, e)
	}
}

func TestSoftDir(t *testing.T) {
	here, _ := os.Getwd() // 系统的临时文件夹按规则本来就不算，所以在别处建
	d, err := os.MkdirTemp(here, "softdir")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	d = longName(d)
	if p := softDir(longName(t.TempDir()), "", ""); strings.Contains(strings.ToLower(p), `\appdata\local\temp`) {
		t.Error(p)
	}
	g := filepath.Join(d, "Games", "Hearthstone", "bin")
	os.MkdirAll(g, 0o755)
	os.MkdirAll(filepath.Join(d, "Package Cache", "{1}"), 0o755)
	if p := softDir(g, "", ""); p != g || dirName(p) != "hearthstone" {
		t.Error(p, dirName(p))
	}
	if p := softDir(filepath.Join(d, "Package Cache", "{1}"), "", ""); p != "" {
		t.Error(p)
	}
	for _, p := range []string{`C:\`, `C:\Program Files`, `C:\windows\system32`, `C:\users`} {
		if g := softDir(p, "", ""); g != "" {
			t.Error(p, g)
		}
	}
}
