package main

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

// 按 143 万个文件、30 万个文件夹的规模量内存和存盘速度
func TestRealScaleMemory(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	debug.SetGCPercent(40)
	l := NewLedger("C:", 5)
	const recs = 2_000_000
	for i := uint64(100); i < recs; i++ {
		switch {
		case i%7 == 0:
			l.SetDir(i, 5+(i/50)*7%recs, fmt.Sprintf("folder-name-%d", i))
		case i%7 < 6:
			l.Set(i, rand.Int63n(1<<20))
		}
	}
	for i := 0; i < 5000; i++ {
		l.totals[fmt.Sprintf(`~\AppData\Local\App%d\Data\`, i)] = int64(i) << 20
	}
	debug.FreeOSMemory()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	f := filepath.Join(t.TempDir(), "s")
	t0 := time.Now()
	if err := Save(f, l, NewBill(), Mark{}); err != nil {
		t.Fatal(err)
	}
	t1 := time.Now()
	if _, _, _, err := Load(f); err != nil {
		t.Fatal(err)
	}
	t.Logf("账本占内存 %s，存盘 %s，读回 %s", Plain(int64(m.HeapAlloc)), t1.Sub(t0).Round(time.Millisecond), time.Since(t1).Round(time.Millisecond))
	if m.HeapAlloc > 40<<20 {
		t.Fatal("太占内存")
	}
	runtime.KeepAlive(l)
}
