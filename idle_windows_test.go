package main

import (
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
	id, err := volumeID(j.vol)
	j.close()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	measure := func(name string, fn func(syscall.Handle)) uint32 {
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
		if name == "空闲盘检查 100 次" {
			time.Sleep(500 * time.Millisecond)
		}
		before, ok := diskReads("V:")
		if !ok {
			t.Fatal("无法读取计数")
		}
		h, err = syscall.CreateFile(u16(`\\.\V:`), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.CloseHandle(h)
		fn(h)
		after, ok := diskReads("V:")
		if !ok {
			t.Fatal("无法复查计数")
		}
		t.Log(name, after-before)
		return after - before
	}
	measure("空白对照（只等，不查）", func(syscall.Handle) { time.Sleep(250 * time.Millisecond) })
	measure("只读性能计数器 100 次", func(syscall.Handle) {
		for range 100 {
			diskReads("V:")
		}
		time.Sleep(100 * time.Millisecond)
	})
	measure("卷编号", func(h syscall.Handle) {
		if got, e := volumeID(h); e != nil || got != id {
			t.Fatal(got, e)
		}
	})
	measure("NTFS 统计", func(h syscall.Handle) {
		buf := make([]byte, 1024*numCPU)
		var n uint32
		e := syscall.DeviceIoControl(h, 0x90060, nil, 0, &buf[0], uint32(len(buf)), &n, nil)
		w, ok := countWrites(buf[:n])
		t.Log("写入次数", w, ok, n, e)
	})
	measure("日志", func(syscall.Handle) {
		vol, e := openVolume("V:")
		if e != nil {
			t.Fatal(e)
		}
		vol.close()
		time.Sleep(100 * time.Millisecond)
	})
	w, ok := fileWrites("V:", id)
	t.Log("缓存清空前", w, ok)
	reads := measure("空闲盘检查 100 次", func(syscall.Handle) {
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
