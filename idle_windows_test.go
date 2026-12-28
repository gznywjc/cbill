package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// 只在一次性机器上用新建的虚拟盘，分开量每个查询引起的读盘次数。
func TestIdleVolumeIO(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" || os.Getenv("CBILL_IDLE_TEST") != "1" {
		t.Skip("只在 GitHub 托管的空闲盘测试中运行")
	}
	mask, _, _ := pDrives.Call()
	if mask == 0 || mask&(1<<('V'-'A')) != 0 {
		t.Fatal("V 盘不可用")
	}
	img := filepath.Join(longName(t.TempDir()), "idle.vhdx")
	if e := diskpart(`create vdisk file="`+img+`" maximum=4096 type=expandable`, "attach vdisk", "create partition primary", "format fs=ntfs label=cbill quick", "assign letter=V"); e != "" {
		t.Fatal(e)
	}
	created := time.Now()
	defer func() {
		// 微软要求两次 diskpart 脚本至少间隔 15 秒，等上一轮服务退出。
		time.Sleep(time.Until(created.Add(15 * time.Second)))
		if e := diskpart(`select vdisk file="`+img+`"`, "detach vdisk"); e != "" {
			t.Log("diskpart 卸载结果", e)
			// 只查询本次建立的镜像，仍挂载才请求卸载。最后以下面的文件清理结果为准。
			t.Setenv("CBILL_TEST_IMAGE", img)
			out, err := hidden("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
				`$ErrorActionPreference = 'Stop'; $d = Get-DiskImage -ImagePath $env:CBILL_TEST_IMAGE; if ($d.Attached) { Dismount-DiskImage -ImagePath $env:CBILL_TEST_IMAGE }`)
			if err != nil {
				t.Error("卸载测试盘", err, string(out))
			}
		}
		// diskpart 返回后系统有时还没松手。只对本次创建的镜像重试，免得 TempDir 提前清理。
		deadline := time.Now().Add(15 * time.Second)
		for {
			err := os.Remove(img)
			if err == nil || os.IsNotExist(err) {
				return
			}
			if !errors.Is(err, syscall.Errno(32)) || time.Now().After(deadline) {
				t.Error("清理测试盘", err)
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
	j, err := openFarJournal("V:")
	if err != nil {
		t.Fatal(err)
	}
	var info [12]byte
	var got uint32
	if e := syscall.DeviceIoControl(j.vol, 0x2d1080, nil, 0, &info[0], 12, &got, nil); e != nil || got < 12 {
		t.Fatal("虚拟盘编号", e)
	}
	device := fmt.Sprintf("PhysicalDrive%d", le32(info[:], 4))
	t.Log(device)
	id, err := volumeID(j.vol)
	j.close()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	measure := func(name string, fn func()) uint32 {
		t.Helper()
		h, err := syscall.CreateFile(u16(`\\.\V:`), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 3, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var n uint32
		for _, code := range []uint32{0x90018, 0x9001c} {
			if err := syscall.DeviceIoControl(h, code, nil, 0, nil, 0, &n, nil); err != nil {
				syscall.CloseHandle(h)
				t.Fatal(err)
			}
		}
		syscall.CloseHandle(h)
		time.Sleep(250 * time.Millisecond)
		before, ok := diskReads(device)
		if !ok {
			t.Fatal("无法读取计数")
		}
		fn()
		time.Sleep(150 * time.Millisecond)
		after, ok := diskReads(device)
		if !ok {
			t.Fatal("无法复查计数")
		}
		t.Log(name, after-before)
		return after - before
	}
	measure("空白对照", func() {})
	if measure("对照真读一次", func() {
		h, err := syscall.CreateFile(u16(`\\.\V:`), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0x20000000, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.CloseHandle(h)
		if _, err := volume(h).ReadAt(aligned()[:4096], 1<<30); err != nil {
			t.Fatal(err)
		}
	}) == 0 {
		t.Fatal("计数器没有测到对照读取")
	}
	w, ok := diskActivity("V:")
	t.Log("缓存清空前", w, ok)
	app := App{tr: &Trace{}}
	b := book{v: "V:", id: id, j: j, idle: calmAfter, eng: NewEngine(NewLedger("V:", 0), nil, NewBill(), nil), quiet: quietVolume{w, time.Now().Add(10 * time.Minute)}}
	reads := measure("空闲盘检查 100 次", func() {
		a, valid := diskActivity("V:")
		t.Log("缓存清空后", a, valid)
		if !b.quiet.canWait(time.Now(), a, valid) {
			t.Error("没有用户活动却触发查日志")
			return
		}
		for range 100 {
			app.visit(&b, time.Now(), 30)
		}
	})
	if !ok || reads != 0 {
		t.Error("空闲盘不应读盘", reads)
	}
	// 不给事件提示，也应该能从累计写入量发现真正的大文件。
	f, err := os.CreateTemp(`V:\`, "cbill_write")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := f.Write(make([]byte, minLive+4096)); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	a, valid := diskActivity("V:")
	if !valid || b.quiet.canWait(time.Now(), a, valid) {
		t.Fatal("漏掉了实际写入", a)
	}
	t.Log("实际写入后需要核查日志", a)
}
