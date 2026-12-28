package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestCountWrites(t *testing.T) {
	buf := make([]byte, 2*320)
	for _, b := range [][]byte{buf, buf[320:]} {
		binary.LittleEndian.PutUint16(b, 1)
		binary.LittleEndian.PutUint32(b[4:], 320)
		binary.LittleEndian.PutUint32(b[20:], 1<<31)
		binary.LittleEndian.PutUint32(b[44:], 13) // 元数据写入不算用户写文件
	}
	if n, ok := countWrites(buf); !ok || n != 1<<32 {
		t.Fatalf("两个处理器合计 %d，ok=%v", n, ok)
	}
	for _, b := range [][]byte{nil, buf[:63], buf[:319], buf[:321], make([]byte, 64), {0: 1, 63: 0}} {
		if _, ok := countWrites(b); ok {
			t.Error("不能拿不完整的统计判断盘没动过")
		}
	}
}

func TestQuietVolume(t *testing.T) {
	now := time.Now()
	q := quietVolume{7, now.Add(10 * time.Minute)}
	if !q.unchanged(now, 7, true) || q.unchanged(now, 8, true) || q.unchanged(now, 0, true) ||
		q.unchanged(now, 7, false) || q.unchanged(q.until, 7, true) || (quietVolume{}).unchanged(now, 0, true) {
		t.Fatal("只有上次查过日志、计数没变且没到复核时间才能跳过")
	}
}
