package main

import (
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
	img := filepath.Join(t.TempDir(), "idle.vhdx")
	if e := diskpart(`create vdisk file="`+img+`" maximum=4096 type=expandable`, "attach vdisk", "create partition primary", "format fs=ntfs label=cbill quick", "assign letter=V"); e != "" {
		t.Fatal(e)
	}
	defer diskpart(`select vdisk file="`+img+`"`, "detach vdisk")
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
	measure("只读卷性能计数器", func() { diskReads("V:") })
	for _, access := range []uint32{0, syscall.GENERIC_READ} {
		for _, op := range []string{"只打开卷", "卷编号", "写入统计", "日志"} {
			measure(fmt.Sprint(op, " access=", access), func() {
				h, err := syscall.CreateFile(u16(`\\.\V:`), access, 3, nil, syscall.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer syscall.CloseHandle(h)
				var n uint32
				buf := make([]byte, 1024*numCPU)
				switch op {
				case "卷编号":
					_, err = volumeID(h)
				case "写入统计":
					err = syscall.DeviceIoControl(h, 0x90060, nil, 0, &buf[0], uint32(len(buf)), &n, nil)
				case "日志":
					err = syscall.DeviceIoControl(h, 0x900f4, nil, 0, &buf[0], 56, &n, nil)
				}
				if err != nil {
					t.Log(op, access, err)
				}
			})
		}
	}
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
	w, ok := fileWrites("V:", id)
	t.Log("缓存清空前", w, ok)
	reads := measure("空闲盘检查 100 次", func() {
		for i := 0; i < 100; i++ {
			a, valid := fileWrites("V:", id)
			if i == 0 {
				t.Log("缓存清空后", a, valid)
			}
			if !valid || a != w {
				t.Error("计数异常", a, valid)
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	})
	if !ok || reads != 0 {
		t.Error("空闲盘不应读盘", reads)
	}
}
