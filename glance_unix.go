//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// 你自己的文件夹（下载、视频、桌面）谁都可能写，看位置看不出是谁。换个办法：
// 有动静的时候看一眼每个程序到现在一共写了多少，和上一眼一减，就知道这段时间谁写了多少。
//   那一刻正开着这里的文件在写的，就是它；
//   写的量和多出来的量对得上、而且只有它一个对得上的，多半是它；
//   别的都算不知道。
// 看一眼要一两毫秒，所以只在说不清是谁的地方有动静时才看，一直有动静就越看越稀。

type tally struct {
	pid         int
	born, wrote uint64
}

type tallied struct {
	born, wrote uint64
	at          time.Time // 从什么时候算起
	seen        time.Time
}

type burst struct { // 一个程序写了一阵
	from, to time.Time
	who      string
	n        int64
	in       []string // 正开着在写的文件，都在哪些文件夹里
}

type Glance struct {
	mu   sync.Mutex
	read func([]tally) []tally // 自己名下的每个程序写了多少；空着就是这台电脑上用不着
	open func(pid int) []string
	name func(pid int) string
	saw  func(dir string) // 看到有人正往这里写

	was   map[int]tallied
	list  []burst
	buf   []tally
	last  time.Time
	event time.Time // 最近一次文件夹变化，和定时取样分开算
	gap   time.Duration
	retry bool // 刚看到新文件，还没写够一兆，下一拍补看一次
	live  bool // 上一眼看到有人正往说不清的地方写，得接着看
	looks int
	spent time.Duration
}

const (
	glanceLeast = 1 << 20          // 写得比这少的，不值得记
	glanceIdle  = 30 * time.Second // 没动静时，隔这么久对一次底数
	glanceKeep  = 3 * time.Minute
)

// Wake 说不清是谁的地方有动静了，看一眼。mine 问的就是“说不清是谁吗”，刚看过就不用问了
func (g *Glance) Wake(now time.Time, mine func() bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.read == nil {
		return
	}
	// 上一阵写入已经停了，新的一阵不能沿用之前长达五秒的间隔。
	// 刚创建文件时还没写够一兆，下一秒的写入通知也要接得住。
	rested := now.Sub(g.event) >= 2*time.Second
	g.event = now
	if !rested && now.Sub(g.last) < g.gap || !mine() {
		return
	}
	if rested {
		g.gap = 0
	}
	g.look(now)
	g.retry = rested && !g.live
	g.gap = min(5*time.Second, max(time.Second, g.gap*3/2))
}

// Tick 每秒来一次。Mac 上一个文件从头写到尾，系统只在新建和关上的时候各说一声，中间写了多少得自己接着看
func (g *Glance) Tick(now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	quiet := now.Sub(g.last)
	if g.read == nil || quiet < glanceIdle && !(g.live && quiet >= g.gap) && !(g.retry && quiet >= 500*time.Millisecond) {
		return
	}
	g.look(now)
	if g.live {
		g.gap = min(5*time.Second, max(time.Second, g.gap*3/2))
	}
}

func (g *Glance) look(now time.Time) {
	t0 := time.Now()
	first, before := g.was == nil, g.last
	g.live, g.retry = false, false
	if first {
		g.was = map[int]tallied{}
	}
	g.buf = g.read(g.buf[:0])
	for _, t := range g.buf {
		w, ok := g.was[t.pid]
		if !ok || w.born != t.born {
			if w = (tallied{born: t.born, at: before}); first { // 头一回看，只记个底数
				w.wrote, w.at = t.wrote, now
			}
		}
		w.seen = now
		if n := int64(t.wrote - w.wrote); n >= glanceLeast {
			if who := g.name(t.pid); who != "" {
				in := g.open(t.pid)
				g.list = append(g.list, burst{w.at, now, who, n, in})
				for i, d := range in {
					if i < 8 && !slices.Contains(in[:i], d) && placeOwner(d) == "" {
						if g.live = true; g.saw != nil {
							g.saw(d)
						}
					}
				}
			}
			w.wrote, w.at = t.wrote, now
		} else if n <= 0 || now.Sub(w.at) > glanceIdle {
			w.wrote, w.at = t.wrote, now
		}
		g.was[t.pid] = w
	}
	for pid, w := range g.was {
		if !w.seen.Equal(now) {
			delete(g.was, pid)
		}
	}
	old := 0
	for old < len(g.list) && (now.Sub(g.list[old].to) > glanceKeep || len(g.list)-old > 300) {
		old++
	}
	g.list = append(g.list[:0:0], g.list[old:]...)
	g.last = now
	g.looks++
	g.spent += time.Since(t0)
}

// Who 从 from 开始，area 里多了 n，是谁写的。确定的直接是名字，对得上的前面加个问号，说不清的是空的
func (g *Glance) Who(area string, from time.Time, n int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.read == nil || n < glanceLeast {
		return ""
	}
	sum, here := map[string]int64{}, map[string]int64{}
	for _, b := range g.list {
		if b.to.Before(from) {
			continue
		}
		sum[b.who] += b.n
		for _, d := range b.in {
			if area != "" && beneath(d, area) {
				here[b.who] += b.n
				break
			}
		}
	}
	if len(here) == 1 {
		for w, v := range here {
			if v >= n/8 { // 写得太少的，多半只是顺手记了点什么；没看全也不要紧，开着这里的文件在写的就它一个
				return w
			}
		}
	}
	fit, near := "", 0
	for w, v := range sum {
		if v < n*7/10 {
			continue
		}
		if near++; v <= n*8/5 {
			fit = w
		}
	}
	if near == 1 && fit != "" {
		return "?" + fit
	}
	return ""
}

func beneath(p, dir string) bool { return p == dir || dir == "/" || strings.HasPrefix(p, dir+"/") }

// ---------- 一批一批地认 ----------

// 一处说不清是谁的变化
type loose struct {
	from        time.Time
	plus, minus int64
	by          map[string]int64 // 归到哪些位置，各多少
	dir         string           // 变得最多的那个文件夹
	most        int64
}

// 同一个地方一直在变多的：从头到尾加起来再对一次，免得硬盘上的数字晚到几秒就对不上
type steadily struct {
	from, last time.Time
	n          int64
}

// 说不清的先攒着，这一批都看完了再一起认：解压一个包会散在几百个文件夹里，得加起来才对得上
func (a *App) later(bucket, dir string, delta int64) {
	area := areaOf(dir)
	l := a.loose[area]
	if l == nil {
		if a.loose == nil {
			a.loose = map[string]*loose{}
		}
		l = &loose{from: a.since, by: map[string]int64{}}
		a.loose[area] = l
	}
	if a.since.Before(l.from) {
		l.from = a.since
	}
	l.by[bucket] += delta
	if delta > 0 {
		l.plus += delta
	} else {
		l.minus -= delta
	}
	if abs(delta) > l.most {
		l.most, l.dir = abs(delta), dir
	}
}

// 用户文件夹里分到第二层：下载里的两个文件夹，可能是两个程序在写
func areaOf(dir string) string {
	n := 2
	if h := homeDirOnce(); beneath(dir, h) {
		n = strings.Count(h, "/") + 2
	}
	for i := 1; i < len(dir); i++ {
		if dir[i] == '/' {
			if n--; n == 0 {
				return dir[:i]
			}
		}
	}
	return dir
}

const early = 3 * time.Second // 系统告诉我们有变化，比真的开始写要晚一两秒

func (a *App) sortOut(now time.Time) {
	if len(a.loose) == 0 {
		return
	}
	batch := a.loose
	a.loose = nil
	var rest []*loose
	var plus int64 // 靠写入量认的，这一批一共多少
	from := now
	for area, l := range batch {
		who := ""
		if l.plus > l.minus {
			who = a.glance.Who(area, l.from.Add(-early), l.plus)
			r := a.runs[area]
			if r == nil || now.Sub(r.last) > 25*time.Second {
				r = &steadily{from: l.from.Add(-early)}
				if a.runs == nil || len(a.runs) > 200 {
					a.runs = map[string]*steadily{}
				}
				a.runs[area] = r
			}
			r.last, r.n = now, r.n+l.plus
			if who == "" && r.n > l.plus && now.Sub(r.from) < glanceKeep {
				who = a.glance.Who(area, r.from, r.n)
			}
			if who == "" {
				who = fromTag(l.dir, now, l.plus)
			}
		} else if t := a.trashed; t > 0 && l.minus > t*9/10 && l.minus < t*11/10 { // 这里少的，正好是废纸篓里多的
			who = "?finder"
		}
		if l.plus > l.minus && (who == "" || who[0] == '?') {
			if plus += l.plus; l.from.Before(from) {
				from = l.from
			}
		}
		if who == "" && l.plus > l.minus {
			rest = append(rest, l)
			continue
		}
		a.settleLoose(l, who, now)
	}
	who := ""
	if len(rest) > 0 && len(batch) > 1 { // 一个程序同时往几处写的，合起来再对一次
		who = a.glance.Who("", from.Add(-early), plus)
	}
	for _, l := range rest {
		a.settleLoose(l, who, now)
	}
	a.trashed = 0
}

func (a *App) settleLoose(l *loose, who string, now time.Time) {
	if who == "" {
		who = whoUnknown
	}
	for b, v := range l.by {
		a.post(who, b, v, now)
	}
}

// 刚下载完的文件上，浏览器会记一笔是谁下载的。只认刚刚记的：解压出来的文件会把压缩包上的旧记号带过来
func fromTag(dir string, now time.Time, n int64) string {
	if n < 5<<20 {
		return ""
	}
	d, err := os.Open(dir)
	if err != nil {
		return ""
	}
	l, _ := d.ReadDir(500)
	d.Close()
	file, size := "", n/2
	for _, e := range l {
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && now.Sub(fi.ModTime()) < time.Minute && sizeOnDisk(fi) > size {
			file, size = e.Name(), sizeOnDisk(fi)
		}
	}
	if file == "" {
		return ""
	}
	if who, at := downloader(under(dir, file)); who != "" && now.Sub(at) < 2*time.Minute {
		return "?" + who
	}
	return ""
}

// 程序的位置 → 软件的名字：/Applications/Slack.app/Contents/… → Slack
func appOf(exe string) string {
	if i := strings.Index(exe, ".app/"); i > 0 {
		return filepath.Base(exe[:i])
	}
	return filepath.Base(exe)
}
