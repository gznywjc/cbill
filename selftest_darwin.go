package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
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

// 没有“完全磁盘访问权限”时：会弹窗来问的地方一概不碰，别的照常看；密钥能存进钥匙串再读出来
func (x *exam) more() {
	was := full.ok.Load()
	full.ok.Store(false)
	testShut = true
	h := homeDir()
	sh := newShell()
	a, e1 := readDir(h + "/Downloads")
	b, _ := readDir(h + "/Library")
	_, e2 := sh.Read(inner(h + "/Documents"))
	x.check(!allowed() && hidden(h+"/Downloads") && hidden(h+"/Library/Containers/x") && !hidden(h+"/Movies") && e1 == nil && a.Files+len(a.Dirs) == 0 && len(b.Dirs) > 3 && e2 != nil, "没有权限时：受保护的地方不碰，别的照常")
	testShut = false
	full.ok.Store(was)

	k, err := seal([]byte("sk-test"))
	keychain.key = nil // 装作重新打开了一次
	p, err2 := unseal(k)
	x.check(err == nil && err2 == nil && string(p) == "sk-test" && !strings.Contains(string(k), "sk-test"), "AI 密钥：加密存、读得回来 %v %v", err, err2)
	forgetKey()
	keychain.key = nil
	_, err = unseal(k)
	x.check(err != nil, "钥匙删了以后就读不出来了")
}

func moreWriting(url string) (l []writing) {
	l = append(l,
		writing{"访达里复制", `osascript -e "tell application \"Finder\" to duplicate (POSIX file \"$BIG\" as alias) to (POSIX file \"$PWD\" as alias)" >/dev/null`, "访达 Finder", false},
		writing{"归档实用工具解压", `ditto -c -k "$(dirname "$BIG")" a.zip && open -g -a "Archive Utility" a.zip; sleep 12; pkill -x "Archive Utility"; true`, "归档 Archive 复制 copying", false},
	)
	if there("/Applications/Google Chrome.app") {
		// 真机试跑时没人能确认首次打开，弹窗还会挡住后面的窗口测试。
		if _, err := ask(5*time.Second, "/usr/bin/xattr", "-p", "com.apple.quarantine", "/Applications/Google Chrome.app"); err == nil && os.Getenv("GITHUB_ACTIONS") == "true" {
			fmt.Println("    Chrome 下载：测试机上的 Chrome 带有隔离标记，跳过")
		} else {
			l = append(l, writing{"Chrome 下载", `open -g -a "Google Chrome" --args --no-first-run --no-default-browser-check --user-data-dir=/tmp/cbill_test_chrome "` + url + `"; sleep 25; pkill -x "Google Chrome"; true`, "Chrome", false})
		}
	}
	return append(l, writing{"Safari 下载", `open -g -a Safari "` + url + `"; sleep 25; pkill -x Safari; true`, "Safari", false})
}

var images = map[string]string{}

// 自己做两个映像文件当硬盘：现在的格式和老的格式各一个
func testDisks() (out []string, clean func()) {
	d, err := os.MkdirTemp("", "cbill_test")
	if err != nil {
		fmt.Println("    做不了临时文件夹：", err)
		return nil, func() {}
	}
	for _, k := range [][2]string{{"APFS", "cbill_test_a"}, {"HFS+", "cbill_test_h"}} {
		name := k[1] + "_" + strings.TrimPrefix(filepath.Base(d), "cbill_test")
		at := "/Volumes/" + name
		var img string
		for attempt := 1; attempt <= 3; attempt++ {
			img = filepath.Join(d, fmt.Sprintf("%s-%d.sparseimage", name, attempt))
			_, err = ask(2*time.Minute, "/usr/bin/hdiutil", "create", "-size", "6g", "-fs", k[0], "-volname", name, "-type", "SPARSE", img)
			if err == nil || attempt == 3 {
				break
			}
			time.Sleep(time.Duration(5*attempt) * time.Second)
		}
		if err != nil {
			fmt.Println("    做不了映像文件：", err)
			continue
		}
		images[at] = img
		if err := plugIn(at); err != nil {
			fmt.Println("    挂不上：", err)
			continue
		}
		out = append(out, at)
	}
	testDrives = out
	// hdiutil 返回时，diskutil 有时还查不到新卷。让测试走和界面刷新相同的路径。
	pending := make(map[string]bool)
	for _, at := range out {
		pending[at] = true
	}
	for attempt := 1; len(pending) > 0 && attempt <= 3; attempt++ {
		for _, v := range extDisks() {
			delete(pending, v.At)
		}
		if len(pending) > 0 {
			fmt.Printf("    等待系统识别测试盘（第 %d 次）：%v\n", attempt, pending)
			time.Sleep(2 * time.Second)
		}
	}
	return out, func() {
		for _, at := range out {
			unplug(at)
		}
		testDrives = nil
		os.RemoveAll(d)
	}
}

var unplug = func(at string) error {
	// HFS+ 可能已卸载，映像设备还在忙。挂载点消失后不再用旧设备号重试。
	for attempt := 1; ; attempt++ {
		time.Sleep(time.Duration(attempt) * time.Second)
		_, err := ask(time.Minute, "/usr/bin/hdiutil", "detach", at)
		if err == nil {
			return nil
		}
		if _, statErr := os.Lstat(at); os.IsNotExist(statErr) {
			return nil // 后面还要验证原入口失效、重新挂载后读到同一份文件
		}
		if attempt == 3 {
			return err
		}
	}
}

var plugIn = func(at string) error {
	for attempt := 1; ; attempt++ {
		_, err := ask(time.Minute, "/usr/bin/hdiutil", "attach", "-owners", "on", "-mountpoint", at, images[at])
		if err == nil || attempt == 3 {
			return err
		}
		time.Sleep(time.Duration(3*attempt) * time.Second)
	}
}
