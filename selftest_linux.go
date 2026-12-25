package main

import (
	"os"
	"path/filepath"
	"strings"
)

func neverTouch(home string) []string {
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	return []string{"/", "/usr", "/usr/bin/env", "/etc/passwd", "/boot", "/home", home, filepath.Join(home, ".ssh"), filepath.Join(home, ".config"), filepath.Join(home, ".local/share")}
}

func fakeApp() string {
	d := filepath.Join(homeDir(), "cbill_test")
	os.WriteFile(filepath.Join(d, "Fake.AppImage"), make([]byte, 3<<20), 0o755)
	p := filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications", "cbill_test.desktop")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nName=CBill Fake\nExec="+filepath.Join(d, "Fake.AppImage")+"\n"), 0o644)
	return "CBill Fake"
}

func fakeThere() bool {
	return there(filepath.Join(homeDir(), "cbill_test/Fake.AppImage")) || there(filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "applications", "cbill_test.desktop"))
}

func sweepTest() { // 自测丢进回收站的，自己收走
	l, _ := filepath.Glob(filepath.Join(trashDir(), "info", "*.trashinfo"))
	for _, p := range l {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), "/cbill_test") {
			os.RemoveAll(filepath.Join(trashDir(), "files", strings.TrimSuffix(filepath.Base(p), ".trashinfo")))
			os.Remove(p)
		}
	}
}

func (x *exam) more() {}

func moreWriting(string) []writing { return nil }

// 要管理员才挂得上硬盘，所以由试跑脚本先挂好
func testDisks() ([]string, func()) {
	x := strings.Fields(os.Getenv("CBILL_TEST_DISKS"))
	testDrives = x
	return x, func() { testDrives = nil }
}

var unplug, plugIn func(string) error
