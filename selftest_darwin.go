package main

import (
	"os"
	"path/filepath"
	"strings"
)

func neverTouch(home string) []string {
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	return []string{"/", "/System", "/usr/bin/env", "/etc/hosts", "/Users", "/Applications", home, filepath.Join(home, ".ssh"), filepath.Join(home, "Library"), filepath.Join(home, "Library/Keychains"), filepath.Join(home, "Library/Application Support"), filepath.Join(home, "Library/Preferences")}
}

func fakeApp() string {
	d := filepath.Join(homeDir(), "Applications/CBill Fake.app/Contents")
	os.MkdirAll(d+"/MacOS", 0o755)
	os.WriteFile(d+"/MacOS/fake", make([]byte, 3<<20), 0o755)
	os.WriteFile(d+"/Info.plist", []byte(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.cbill.fake</string><key>CFBundleName</key><string>CBill Fake</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleExecutable</key><string>fake</string><key>CFBundleShortVersionString</key><string>1.0</string></dict></plist>`), 0o644)
	return "CBill Fake"
}

func fakeThere() bool { return there(filepath.Join(homeDir(), "Applications/CBill Fake.app")) }

func sweepTest() { // 自测丢进废纸篓的，自己收走
	for _, p := range binned {
		if strings.HasPrefix(p, homeDir()+"/.Trash/") {
			os.RemoveAll(p)
		}
	}
}
