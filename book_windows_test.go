package main

import (
	"testing"
	"time"
)

func TestQuietVolume(t *testing.T) {
	now := time.Now()
	old := volumeActivity{3, 7}
	q := quietVolume{old, now.Add(10 * time.Minute)}
	if !q.unchanged(now, old, true) || q.unchanged(now, volumeActivity{3, 8}, true) ||
		q.unchanged(now, volumeActivity{4, 7}, true) || q.unchanged(now, volumeActivity{3, 0}, true) ||
		q.unchanged(now, old, false) || q.unchanged(q.until, old, true) || (quietVolume{}).unchanged(now, volumeActivity{}, true) {
		t.Fatal("只有同一设备、计数没变且没到复核时间才能跳过")
	}
}
