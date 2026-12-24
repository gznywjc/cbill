package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-shell" { // 测试程序自己当帮手
		runShell()
		return
	}
	os.Exit(m.Run())
}

func TestFarShell(t *testing.T) {
	s := newWinShell()
	s.far = newFar()
	s.far.hold = 400 * time.Millisecond
	defer s.far.quit()
	near := newWinShell()
	pid := func() bool { s.far.mu.Lock(); defer s.far.mu.Unlock(); return s.far.now != nil }
	size := func(b []byte) string { // 两个进程里画出来的，个别像素会差一点，只比有没有、多大
		if len(b) == 0 {
			return "没有"
		}
		c, err := png.DecodeConfig(bytes.NewReader(b))
		return fmt.Sprint(c.Width, c.Height, err)
	}
	want := map[string]string{}
	for _, k := range []string{"dir", ".txt", ".", "a:没有"} {
		want[k] = size(near.Icon(k))
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ { // 同时要很多图标，各拿各的
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := []string{"dir", ".txt", ".", "a:没有"}[i%4]
			if a := size(s.Icon(k)); a != want[k] {
				t.Error(k, a, want[k])
			}
		}()
	}
	wg.Wait()
	a, b := s.Apps(), near.Apps()
	if len(a) != len(b) {
		t.Fatal(len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].cmd != b[i].cmd || a[i].key != b[i].key || a[i].icon != b[i].icon || a[i].user != b[i].user || a[i].guess != b[i].guess || a[i].Dir != b[i].Dir {
			t.Errorf("%+v\n%+v", a[i], b[i])
		}
	}
	d := t.TempDir()
	if _, err := s.Recycle(filepath.Join(d, "没有这个文件")); err == nil {
		t.Error("该报错")
	}
	if err := s.Restore(Moved{From: d, Bin: `C:\x`}); err == nil || !strings.Contains(err.Error(), "回收站") {
		t.Error(err)
	}
	if err := s.Uninstall(Soft{Name: "没有"}); err == nil {
		t.Error("该报错")
	}
	if !pid() {
		t.Fatal("帮手没起来")
	}
	for i := 0; i < 40 && pid(); i++ { // 闲下来自己走
		time.Sleep(100 * time.Millisecond)
	}
	if pid() {
		t.Error("闲着还不走")
	}
	if size(s.Icon("dir")) != want["dir"] || !pid() { // 再要用，重新起一个
		t.Error("没有重新起来")
	}
	// 干到一半它没了：等着的要收到失败，不能一直等
	s.far.mu.Lock()
	p := s.far.now
	ch := make(chan farReply, 1)
	p.wait[-1] = ch
	p.in.Close()
	s.far.mu.Unlock()
	select {
	case r := <-ch:
		if r.err() == nil {
			t.Error("该报错")
		}
	case <-time.After(5 * time.Second):
		t.Error("一直等着")
	}
}

func TestMemDetail(t *testing.T) {
	keep := make([]byte, 20<<20)
	for i := range keep {
		keep[i] = 1
	}
	t.Log("\n" + memDetail())
	if m := memNow(); m.Now < 20<<20 {
		t.Errorf("%+v", m)
	}
	_ = keep[5]
}
