package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// 流水：按天存，每天按“谁 + 位置”合并

type gkey struct{ who, bucket string }

type Day struct {
	G          map[gkey]int64
	Free0      int64 // 当天开始时的剩余空间
	Free1      int64 // 最近一次的剩余空间
	from, last int64
}

type Point struct {
	T    int64 `json:"t"`
	Free int64 `json:"f"`
}

type Bill struct {
	Days   map[int]*Day
	Series []Point
	Events []Event
	Since  int64
}

func NewBill() *Bill { return &Bill{Days: map[int]*Day{}} }

func dayOf(t time.Time) int { return t.Year()*10000 + int(t.Month())*100 + t.Day() }

func (b *Bill) day(now time.Time) *Day {
	k := dayOf(now)
	d := b.Days[k]
	if d == nil {
		d = &Day{G: map[gkey]int64{}, from: now.Unix()}
		if p := b.lastDay(k); p != nil {
			d.Free0, d.Free1 = p.Free1, p.Free1
		}
		b.Days[k] = d
		limit := dayOf(now.AddDate(0, 0, -45))
		for x := range b.Days {
			if x < limit {
				delete(b.Days, x)
			}
		}
	}
	return d
}

func (b *Bill) lastDay(before int) *Day {
	best := 0
	for k := range b.Days {
		if k < before && k > best {
			best = k
		}
	}
	return b.Days[best]
}

func (b *Bill) Add(k gkey, delta int64, now time.Time) {
	d := b.day(now)
	if v := d.G[k] + delta; v == 0 {
		delete(d.G, k)
	} else {
		d.G[k] = v
	}
}

func (b *Bill) Free(free int64, now time.Time) {
	d := b.day(now)
	if d.Free0 == 0 {
		d.Free0 = free
	}
	d.Free1, d.last = free, now.Unix()
	if b.Since == 0 {
		b.Since = now.Unix()
	}
	if n := len(b.Series); n == 0 || now.Unix()-b.Series[n-1].T >= 600 {
		b.Series = append(b.Series, Point{now.Unix(), free})
		if len(b.Series) > 6500 { // 45 天
			b.Series = append([]Point(nil), b.Series[500:]...)
		}
	}
}

func (b *Bill) Note(ev []Event) {
	b.Events = append(b.Events, ev...)
	if n := len(b.Events); n > 60 {
		b.Events = append([]Event(nil), b.Events[n-60:]...)
	}
}

// 最近一次看到还剩多少
func (b *Bill) Left() int64 {
	if d := b.lastDay(1 << 30); d != nil {
		return d.Free1
	}
	return 0
}

// 哪些程序往某个位置写过东西
func (b *Bill) Writers(bucket string) map[string]int64 {
	m := map[string]int64{}
	for _, d := range b.Days {
		for g, v := range d.G {
			if g.who == whoUnknown || g.who == whoOffline || g.who == whoSelf {
				continue
			}
			if k := strings.ToLower(g.bucket); k == bucket || strings.HasPrefix(k, bucket) || strings.HasPrefix(bucket, k) {
				m[Program(g.who)] += abs(v)
			}
		}
	}
	return m
}

func topNames(m map[string]int64, n int) []string {
	var l []string
	for k := range m {
		l = append(l, k)
	}
	sort.Slice(l, func(i, j int) bool { return m[l[i]] > m[l[j]] || m[l[i]] == m[l[j]] && l[i] < l[j] })
	return l[:min(n, len(l))]
}

type Part struct {
	Name  string `json:"name"`
	Delta int64  `json:"d"`
}

type Row struct {
	What    string `json:"what"`
	Advice  string `json:"advice"`
	Verdict string `json:"v"`
	Kind    string `json:"k"`
	Clean   string `json:"clean,omitempty"`
	Bucket  string `json:"b"`
	Delta   int64  `json:"d"`
	Who     []Part `json:"who"`
}

type Sheet struct {
	Rows  []Row `json:"rows"`
	Used  int64 `json:"used"`  // C 盘实际少了多少
	Net   int64 `json:"net"`   // 能对上文件的
	Small int64 `json:"small"` // 零碎
	Even  int   `json:"even"`  // 先增后减、抵消掉的
}

// 汇总最近 n 天。同一个用途合并，只看净变化。
func (b *Bill) Sum(n int, now time.Time) Sheet {
	var s Sheet
	limit := dayOf(now.AddDate(0, 0, 1-n))
	type acc struct {
		row Row
		who map[string]int64
		big int64 // 占比最大的那个位置，用来显示
	}
	by := map[string]*acc{}
	place := map[string]int64{}
	seen := map[string]Word{} // 同一个位置天天都有，说明只查一次
	for k, d := range b.Days {
		if k < limit {
			continue
		}
		s.Used += d.Free0 - d.Free1
		for g, v := range d.G {
			s.Net += v
			w, ok := seen[g.bucket]
			if !ok {
				w = Explain(g.bucket)
				seen[g.bucket] = w
			}
			a := by[w.what]
			if a == nil {
				a = &acc{row: Row{What: w.what, Advice: w.advice, Verdict: w.verdict, Kind: w.kind, Clean: w.clean}, who: map[string]int64{}}
				by[w.what] = a
			}
			a.row.Delta += v
			a.who[Program(g.who)] += v
			place[g.bucket] += v
			if x := abs(place[g.bucket]); a.row.Bucket == "" || x > a.big {
				a.row.Bucket, a.big = g.bucket, x
			}
		}
	}
	for _, a := range by {
		var gross int64
		for n, v := range a.who {
			gross += abs(v)
			a.row.Who = append(a.row.Who, Part{n, v})
		}
		if abs(a.row.Delta) < 1<<20 {
			s.Small += a.row.Delta
			if gross >= 10<<20 {
				s.Even++
			}
			continue
		}
		w := a.row.Who
		sort.Slice(w, func(i, j int) bool { return abs(w[i].Delta) > abs(w[j].Delta) })
		for i := range w {
			if i == 4 || i > 0 && abs(w[i].Delta) < 1<<20 {
				w = w[:i]
				break
			}
		}
		a.row.Who = w
		s.Rows = append(s.Rows, a.row)
	}
	sort.Slice(s.Rows, func(i, j int) bool { return abs(s.Rows[i].Delta) > abs(s.Rows[j].Delta) })
	return s
}

// 最近 n 天 C 盘实际少了多少，不看是谁写的
func (b *Bill) Used(n int, now time.Time) (sum int64) {
	limit := dayOf(now.AddDate(0, 0, 1-n))
	for k, d := range b.Days {
		if k >= limit {
			sum += d.Free0 - d.Free1
		}
	}
	return
}

func (s Sheet) Text() string {
	var b strings.Builder
	switch {
	case s.Used >= 1<<20:
		fmt.Fprintf(&b, "C 盘空间少了 %s\n\n", Plain(s.Used))
	case s.Used <= -(1 << 20):
		fmt.Fprintf(&b, "C 盘空间多出 %s\n\n", Plain(-s.Used))
	default:
		b.WriteString("C 盘空间基本没变\n\n")
	}
	for _, r := range s.Rows {
		var who []string
		for _, p := range r.Who {
			if len(r.Who) == 1 {
				who = append(who, p.Name)
			} else {
				who = append(who, p.Name+" "+Size(p.Delta))
			}
		}
		fmt.Fprintf(&b, "%10s  %s\n            谁：%s\n            位置：%s\n", Size(r.Delta), r.What, strings.Join(who, "，"), r.Bucket)
		if r.Delta > 0 {
			fmt.Fprintf(&b, "            建议：%s\n", r.Advice)
		}
	}
	if s.Even > 0 {
		fmt.Fprintf(&b, "            另有 %d 处先增后减，已经抵消\n", s.Even)
	}
	if abs(s.Small) >= 1<<20 {
		fmt.Fprintf(&b, "%10s  零碎小变化\n", Size(s.Small))
	}
	fmt.Fprintf(&b, "\n对账：文件流水合计 %s，C 盘实际变化 %s，没说清 %s\n", Size(s.Net), Size(s.Used), Size(s.Used-s.Net))
	return b.String()
}

func Plain(n int64) string {
	f := float64(n)
	switch {
	case abs(n) >= 1<<30:
		return fmt.Sprintf("%.2f GB", f/(1<<30))
	case abs(n) >= 1<<20:
		return fmt.Sprintf("%.1f MB", f/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", f/1024)
}

func Size(n int64) string {
	if n > 0 {
		return "+" + Plain(n)
	}
	return Plain(n)
}
