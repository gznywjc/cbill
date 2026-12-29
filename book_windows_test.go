package main

import (
	"testing"
	"time"
)

func TestQuietVolume(t *testing.T) {
	now := time.Now()
	old := volumeActivity{3, 7, 10}
	q := quietVolume{old, now.Add(10 * time.Minute)}
	for _, activity := range []volumeActivity{old, {3, 8, 10}, {3, 7, 11}, {3, 7 + minLive - 1, 20}} {
		if !q.canWait(now, activity, true) {
			t.Error("无文件事件的零星读写不应唤醒卷", activity)
		}
	}
	for _, activity := range []volumeActivity{{3, 7 + minLive, 10}, {3, 7 + minLive, 11}, {4, 7, 10}, {3, 0, 10}} {
		if q.canWait(now, activity, true) {
			t.Error("该查日志了", activity)
		}
	}
	if q.canWait(now, old, false) || q.canWait(q.until, old, true) || (quietVolume{}).canWait(now, old, true) {
		t.Fatal("不能跳过取数失败、到期或首次检查")
	}
}
