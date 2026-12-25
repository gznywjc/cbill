package main

import (
	"encoding/json"
	"math"
	"os"
	"time"
)

// 提醒。平时不打扰，只在三种时候说话：
//   一小时里突然少了很多；快满了；慢慢少掉的积攒起来不是小数目。
// 最后一种没有固定钟点，够一周了、人又正坐在电脑前，才说。

const gb = 1 << 30

// Memo 记着上次说到哪了，存在本机
type Memo struct {
	Off  bool  `json:"off,omitempty"`  // 用户关掉了提醒
	Met  int64 `json:"met,omitempty"`  // 看过第一次的体检结果
	Fast int64 `json:"fast,omitempty"` // 上次说“突然少了”
	Full int64 `json:"full,omitempty"` // 上次说“快满了”
	Band int   `json:"band,omitempty"` // 快满的程度说到了第几档
	Week int64 `json:"week,omitempty"` // 上次给每周小结

	far bool // 说的是别的盘
}

type Notice struct{ Title, Text, Go string } // Go 是点开以后去哪一页

func loadMemo(path string) (m Memo) {
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &m)
	}
	return
}

func (m Memo) save(path string) {
	b, _ := json.Marshal(m)
	os.WriteFile(path, b, 0o600)
}

// 快满的两档。大盘按绝对数算：1 TB 的盘剩 60 GB 不用着急
func fullBand(free, total int64) int {
	switch {
	case free <= 0 || total <= 0:
		return 0
	case free < min(total/20, 8*gb):
		return 2
	case free < min(total/10, 20*gb):
		return 1
	}
	return 0
}

// Next 看看现在有没有话要说。here 表示人正在用电脑，而且没有全屏玩游戏或放映
func (m *Memo) Next(b *Bill, free, total int64, now time.Time, here bool) *Notice {
	t := now.Unix()
	band := fullBand(free, total)
	if band < m.Band && fullBand(free*4/5, total) < m.Band { // 腾出一截才算解除，免得在边上来回提醒
		m.Band = band
	}
	if m.Off || !here {
		return nil
	}
	if band > 0 && (band > m.Band || t-m.Full > 7*86400) {
		m.Band, m.Full = max(band, m.Band), t
		text := tr("点开看看哪些可以清掉")
		if band == 2 && !m.far {
			text = tr("再满下去，软件可能打不开、系统更新也装不上。") + text
		}
		return &Notice{trf("C 盘快满了，只剩 %s", Plain(free)), text, "clean"}
	}
	if n := m.fast(b, free, now); n != nil {
		return n
	}
	if t-max(m.Week, b.Since) < 7*86400 {
		return nil
	}
	if b.Used(7, now) < 3*gb { // 每分钟都会问到这里，先看总数，免得白算
		return nil
	}
	w := b.Week(free, now)
	m.Week = t
	text := ""
	if len(w.Rows) > 0 {
		text = trf("主要是%s，%s", w.Rows[0].What, Size(w.Rows[0].Delta)) + tr("。")
	}
	if w.Full > 0 {
		text += trf("照这样下去，大约 %d 天后会满", w.Full)
	}
	return &Notice{trf("这一周 C 盘少了 %s", Plain(w.Used)), text, "bill:7"}
}

// 一小时内少了 5 GB 以上，六小时内最多说一次
func (m *Memo) fast(b *Bill, free int64, now time.Time) *Notice {
	t := now.Unix()
	if t-m.Fast < 6*3600 {
		return nil
	}
	var before int64
	for i := len(b.Series) - 1; i >= 0 && t-b.Series[i].T <= 3900; i-- {
		before = max(before, b.Series[i].Free)
	}
	if before-free < 5*gb {
		return nil
	}
	by, top := map[string]int64{}, ""
	for _, e := range b.Events {
		if t-e.T <= 3900 {
			w := Explain(e.Bucket).what
			if by[w] += e.Delta; by[w] > by[top] {
				top = w
			}
		}
	}
	text := tr("点开看看是怎么回事")
	if top != "" {
		text = trf("主要是%s，%s", top, Size(by[top]))
	}
	m.Fast = t
	return &Notice{trf("C 盘一小时内少了 %s", Plain(before-free)), text, "bill:1"}
}

// Week 最近七天的小结
type Week struct {
	Used int64 `json:"used"`
	Rows []Row `json:"rows"`           // 长得最多的几样
	Full int   `json:"full,omitempty"` // 照这个速度，多少天后会满；太远就不说
	Days int   `json:"days"`           // 这一周里记了几天
}

func (b *Bill) Week(free int64, now time.Time) Week {
	s := b.Sum(7, now)
	w := Week{Used: s.Used, Days: 7}
	if b.Since > 0 {
		w.Days = min(7, 1+int(now.Unix()-b.Since)/86400)
	}
	for _, r := range s.Rows {
		if r.Delta >= 100<<20 && len(w.Rows) < 3 {
			w.Rows = append(w.Rows, r)
		}
	}
	if w.Days >= 5 && w.Used > 0 {
		if d := math.Ceil(float64(free) / (float64(w.Used) / float64(w.Days))); d <= 120 {
			w.Full = max(1, int(d))
		}
	}
	return w
}
