package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMacImageReconnect(t *testing.T) {
	if os.Getenv("CBILL_TEST_IMAGES") != "1" {
		t.Skip("需要挂载 APFS、HFS+ 测试映像")
	}
	disks, clean := testDisks()
	defer clean()
	if len(disks) != 2 {
		t.Fatalf("只挂上了 %v", disks)
	}
	base := t.TempDir()
	d := newUnixDisk(base, base, extDisks)
	for _, at := range disks {
		t.Run(filepath.Base(at), func(t *testing.T) {
			var letter string
			for _, drive := range d.Drives() {
				if v, ok := d.vol(drive.Name); ok && v.At == at {
					letter = drive.Name
				}
			}
			if letter == "" {
				t.Fatal("找不到测试盘")
			}
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(at, link); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(link, "tiny.pt")
			want := bytes.Repeat([]byte{42}, 5<<20)
			if err := os.WriteFile(file, want, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := unplug(at); err != nil {
				t.Fatal(err)
			}
			if _, ok := d.vol(letter); ok || there(file) {
				t.Fatal("断开后仍能访问测试盘")
			}
			if err := plugIn(at); err != nil {
				t.Fatal(err)
			}
			if v, ok := d.vol(letter); !ok || v.At != at {
				t.Fatal("重连后没认出原来的盘")
			}
			if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("重连后文件不一致：%v", err)
			}
		})
	}
}
