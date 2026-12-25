package main

import (
	"sort"
	"strings"
	"time"
)

const (
	rExtend   = 0x2
	rCreate   = 0x100
	rDelete   = 0x200
	rRenameO  = 0x1000
	rRenameN  = 0x2000
	rClose    = 0x80000000
	rSizeMask = 0x1 | 0x2 | 0x4 | 0x10 | 0x20 | 0x40 | 0x100 | 0x200 | 0x1000 | 0x2000 | 0x10000 | 0x20000 | 0x100000
	attrDir   = 0x10

	whoOffline = "账本没运行的时候"
	whoSelf    = "C 盘账本（你点的清理）"
	whoUnknown = "未知程序"
)

type Rec struct {
	frn, parent   uint64
	reason, attrs uint32
	name          string
}

type pend struct {
	paths           []string
	next            time.Time
	who             string
	old             int64 // 删除时：原来多大
	deleted, closed bool
}

// 搬家：空间没变，但要从一个位置转到另一个位置
type move struct {
	path, from, to string
	size           int64
	due            time.Time
}

type deadDir struct {
	rec uint64
	ent dirEnt
	at  time.Time
}

type SysFile struct {
	frn  uint64
	path string
	size int64
}

type Event struct {
	T      int64  `json:"t"`
	Delta  int64  `json:"d"`
	Who    string `json:"who"`
	Bucket string `json:"b"`
}

type fresh struct {
	v           int64
	first, last time.Time
}

type Engine struct {
	L       *Ledger
	A       *Attr
	B       *Bill
	pend    map[uint64]*pend
	oldPath map[uint64]string // 改名前的位置
	moves   []move
	dead    []deadDir         // 刚删掉的文件夹，名字多留一会儿
	sys     map[uint64]string // 不写变更日志的系统文件，靠定时查看
	fresh   map[gkey]*fresh   // 还没播报的变化
	noRead  int
	counted bool // 记期初余额时只更新总账，不计入流水
	offline bool // 补记没运行期间的变化

	Own    string // 自己存盘的位置
	Stat   func(frn uint64) (size int64, exists, ok bool)
	Holder func(path string) string // 归因落空时，问系统现在谁开着这个文件
	Walk   func(dir string, known func(uint64) int64) map[string]int64
}

func NewEngine(l *Ledger, a *Attr, b *Bill, stat func(uint64) (int64, bool, bool)) *Engine {
	return &Engine{L: l, A: a, B: b, Stat: stat, pend: map[uint64]*pend{}, oldPath: map[uint64]string{},
		sys: map[uint64]string{}, fresh: map[gkey]*fresh{}}
}

func (e *Engine) Feed(r Rec, now time.Time) {
	switch {
	case r.reason&(rRenameO|rRenameN) == rRenameO:
		e.oldPath[r.frn] = e.L.Path(r.parent, r.name)
	case r.reason&rRenameN != 0 && e.oldPath[r.frn] != "":
		old := e.oldPath[r.frn]
		delete(e.oldPath, r.frn)
		defer e.moved(r, old, now) // 等文件夹表更新后再算
	}
	if r.attrs&attrDir != 0 {
		switch {
		case r.reason&rDelete != 0:
			// 里面文件的删除记录可能晚到，立刻丢掉名字就不知道它们在哪了
			if d, ok := e.L.Dir(r.frn); ok {
				e.dead = append(e.dead, deadDir{r.frn, d, now})
			}
		case r.reason&(rCreate|rRenameN) != 0:
			e.L.SetDir(r.frn, r.parent, r.name)
		}
		return
	}
	p := e.pend[r.frn]
	if p == nil {
		if r.reason&rSizeMask == 0 {
			return
		}
		p = &pend{}
		e.pend[r.frn] = p
	}
	path := e.L.Path(r.parent, r.name)
	if n := len(p.paths); n == 0 || p.paths[n-1] != path {
		if n >= 4 {
			p.paths = p.paths[n-3:]
		}
		p.paths = append(p.paths, path)
	}
	p.closed = r.reason&rClose != 0
	if r.reason&rDelete != 0 && !p.deleted {
		// 立刻取走余额：文件编号马上可能分给新文件
		p.deleted, p.old = true, e.L.Get(r.frn)
		e.L.Set(r.frn, 0)
	}
	wait := 3 * time.Second
	if !p.closed {
		wait = 5 * time.Second // 还开着的文件也要定期看，否则长时间下载不会入账
	}
	p.next = now.Add(wait)
}

func (e *Engine) moved(r Rec, old string, now time.Time) {
	path := e.L.Path(r.parent, r.name)
	add := func(o, n string, size int64) {
		if from, to := Bucket(o), Bucket(n); from != to && size != 0 {
			e.moves = append(e.moves, move{path, from, to, size, now.Add(3 * time.Second)})
		}
	}
	if r.attrs&attrDir == 0 {
		add(old, path, e.L.Get(r.frn))
	} else if e.Walk != nil && Bucket(old+`\x`) != Bucket(path+`\x`) {
		for sub, size := range e.Walk(path, e.L.Get) {
			add(old+sub+`\x`, path+sub+`\x`, size)
		}
	}
}

// 启动前就开着、正在写的文件：没有新日志，只能定时去看
func (e *Engine) WatchOpen(r Rec, now time.Time) {
	if r.attrs&attrDir == 0 && e.pend[r.frn] == nil {
		e.pend[r.frn] = &pend{paths: []string{e.L.Path(r.parent, r.name)}, next: now}
	}
}

// 盘突然不在了，还没看清的几个文件。跟着总账存下来，等盘回来再看
type waiting struct {
	F uint64
	P string
}

func (e *Engine) Unsettled() (l []waiting) {
	for frn, p := range e.pend {
		if !p.deleted {
			l = append(l, waiting{frn, p.paths[len(p.paths)-1]})
		}
	}
	return
}

func (e *Engine) Recall(l []waiting, now time.Time) {
	for _, w := range l {
		if e.pend[w.F] == nil {
			e.pend[w.F] = &pend{paths: []string{w.P}, next: now}
		}
	}
}

// 安静了一阵又有动静：还开着的文件马上看一眼
func (e *Engine) Hurry(now time.Time) {
	for _, p := range e.pend {
		if soon := now.Add(3 * time.Second); p.next.After(soon) {
			p.next = soon
		}
	}
}

func (e *Engine) System(list []SysFile, now time.Time) {
	seen := map[uint64]bool{}
	set := func(frn uint64, path string, size int64) {
		old := e.L.Get(frn)
		e.L.Set(frn, size)
		e.add(gkey{"System", Bucket(path)}, e.L.Get(frn)-old, now)
	}
	for _, f := range list {
		seen[f.frn] = true
		delete(e.pend, f.frn)
		e.sys[f.frn] = f.path
		set(f.frn, f.path, f.size)
	}
	for frn, path := range e.sys {
		if !seen[frn] {
			set(frn, path, 0)
			delete(e.sys, frn)
		}
	}
}

func (e *Engine) add(k gkey, delta int64, now time.Time) {
	if delta == 0 {
		return
	}
	if v := e.L.totals[k.bucket] + delta; v == 0 {
		delete(e.L.totals, k.bucket)
	} else {
		e.L.totals[k.bucket] = v
	}
	if !e.counted {
		return
	}
	if e.offline {
		k.who = whoOffline
	}
	e.B.Add(k, delta, now)
	f := e.fresh[k]
	if f == nil {
		f = &fresh{first: now}
		e.fresh[k] = f
	}
	f.v += delta
	f.last = now
}

func (e *Engine) bury(now time.Time) {
	i := 0
	for ; i < len(e.dead) && now.Sub(e.dead[i].at) > 2*time.Minute; i++ {
		d := e.dead[i]
		if cur, ok := e.L.Dir(d.rec); ok && cur == d.ent { // 编号没被新的拿去用
			e.L.DelDir(d.rec)
		}
	}
	e.dead = append([]deadDir(nil), e.dead[i:]...)
}

func (e *Engine) Settle(now time.Time, force bool) {
	rest := e.moves[:0]
	for _, m := range e.moves {
		if !force && now.Before(m.due) {
			rest = append(rest, m)
			continue
		}
		who := e.A.Find([]string{m.path}, false)
		if who == "" {
			who = whoUnknown
		}
		e.add(gkey{who, m.from}, -m.size, now)
		e.add(gkey{who, m.to}, m.size, now)
	}
	e.moves = rest
	for frn, p := range e.pend {
		if !force && now.Before(p.next) {
			continue
		}
		if p.deleted {
			e.book(p, -p.old, now)
			delete(e.pend, frn)
			continue
		}
		size, exists, ok := e.Stat(frn)
		if !ok {
			e.noRead++
		}
		if !ok || !exists { // 不存在的，删除记录稍后会到
			if p.closed || !ok {
				delete(e.pend, frn)
			} else {
				p.next = now.Add(30 * time.Second)
			}
			continue
		}
		old := e.L.Get(frn)
		e.L.Set(frn, size)
		e.book(p, e.L.Get(frn)-old, now)
		if p.closed {
			delete(e.pend, frn)
		} else {
			p.next = now.Add(10 * time.Second)
		}
	}
}

func (e *Engine) book(p *pend, delta int64, now time.Time) {
	path := p.paths[len(p.paths)-1]
	who := ""
	if strings.HasPrefix(path, e.Own) && e.Own != "" {
		who = "C 盘账本"
	} else if !e.offline {
		who = e.A.Find(p.paths, p.deleted)
	}
	if !p.deleted {
		if who != "" {
			p.who = who
		} else {
			who = p.who
		}
	}
	if delta == 0 {
		return
	}
	if who == "" && !p.deleted && e.counted && !e.offline && e.Holder != nil && abs(delta) >= 1<<20 {
		who = e.Holder(path)
		p.who = who
	}
	if who == "" {
		who = whoUnknown
	}
	e.add(gkey{who, Bucket(path)}, delta, now)
}

// 攒够一笔再报：安静 8 秒，或已经连续变化了 1 分钟
func (e *Engine) Live(now time.Time, min int64) []Event {
	var out []Event
	for k, f := range e.fresh {
		if now.Sub(f.last) < 8*time.Second && now.Sub(f.first) < time.Minute {
			continue
		}
		if abs(f.v) >= min {
			out = append(out, Event{now.Unix(), f.v, k.who, k.bucket})
		}
		delete(e.fresh, k)
	}
	sort.Slice(out, func(i, j int) bool { return abs(out[i].Delta) > abs(out[j].Delta) })
	e.B.Note(out)
	return out
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
