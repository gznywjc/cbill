package main

import (
	"strings"
	"testing"
	"time"
)

func TestFullBand(t *testing.T) {
	for _, c := range []struct {
		free, total int64
		want        int
	}{
		{60 * gb, 1000 * gb, 0}, {19 * gb, 1000 * gb, 1}, {7 * gb, 1000 * gb, 2},
		{13 * gb, 120 * gb, 0}, {11 * gb, 120 * gb, 1}, {5 * gb, 120 * gb, 2}, {0, 0, 0},
	} {
		if g := fullBand(c.free, c.total); g != c.want {
			t.Errorf("剩 %d GB / %d GB：%d，应该是 %d", c.free/gb, c.total/gb, g, c.want)
		}
	}
}

// 记了 n 天，每天少 day
func used(now time.Time, n int, free, day int64) *Bill {
	b := NewBill()
	for i := n; i >= 0; i-- {
		t := now.AddDate(0, 0, -i)
		b.Free(free+int64(i+1)*day, t.Add(-time.Hour))
		b.Free(free+int64(i)*day, t)
		b.Add(gkey{"WeChat.exe", `~\Documents\xwechat_files\`}, day, t)
	}
	return b
}

func TestRemind(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.Local)

	// 每天少 2 GB：满一周说一次，之后一周内不再说
	b, m := used(now, 8, 100*gb, 2*gb), Memo{}
	if n := m.Next(b, 100*gb, 476*gb, now, false); n != nil {
		t.Error("人不在也提醒了")
	}
	n := m.Next(b, 100*gb, 476*gb, now, true)
	if n == nil || n.Go != "bill:7" || !strings.Contains(n.Title, "14.00 GB") || !strings.Contains(n.Text, "50 天后") {
		t.Fatalf("没有给每周小结：%+v", n)
	}
	if n := m.Next(b, 100*gb, 476*gb, now.Add(72*time.Hour), true); n != nil {
		t.Errorf("一周内说了两次：%+v", n)
	}
	// 才记了三天，不够一周
	b, m = used(now, 3, 100*gb, 4*gb), Memo{}
	if n := m.Next(b, 100*gb, 476*gb, now, true); n != nil {
		t.Errorf("不到一周就给了小结：%+v", n)
	}
	// 几乎没变化就不说
	b, m = used(now, 9, 100*gb, gb/10), Memo{}
	if n := m.Next(b, 100*gb, 476*gb, now, true); n != nil {
		t.Errorf("没什么变化也说了：%+v", n)
	}

	// 快满了：进一档说一次；在边上来回不重复；真腾出来以后才重新算
	b, m = NewBill(), Memo{}
	b.Free(15*gb, now)
	say := func(free int64, after time.Duration) *Notice { return m.Next(b, free, 476*gb, now.Add(after), true) }
	if n := say(15*gb, 0); n == nil || n.Go != "clean" {
		t.Fatal("快满了没说")
	}
	if say(21*gb, time.Hour) != nil || say(19*gb, 2*time.Hour) != nil {
		t.Error("在边上来回，重复提醒了")
	}
	if n := say(6*gb, 3*time.Hour); n == nil || !strings.Contains(n.Text, "更新") {
		t.Error("更满了没有再说")
	}
	if say(60*gb, 4*time.Hour); m.Band != 0 {
		t.Error("腾出来以后没有解除")
	}
	if say(12*gb, 5*time.Hour) == nil {
		t.Error("又快满了没说")
	}

	// 一小时少了 8 GB
	b, m = NewBill(), Memo{}
	b.Free(108*gb, now.Add(-30*time.Minute))
	b.Note([]Event{{now.Unix() - 60, 8 * gb, "steam.exe", `~\AppData\Local\Temp\`}})
	if n := m.Next(b, 100*gb, 476*gb, now, true); n == nil || n.Go != "bill:1" {
		t.Error("突然少了没说")
	}
	if m.Next(b, 100*gb, 476*gb, now.Add(10*time.Minute), true) != nil {
		t.Error("刚说过又说")
	}

	// 关掉以后什么都不说
	m = Memo{Off: true}
	if m.Next(b, 5*gb, 476*gb, now, true) != nil {
		t.Error("关了还说")
	}
}
