package main

import (
	"strings"
	"sync"
	"time"
)

// 归因：谁写的、谁删的（来自 Windows 事件跟踪）

const (
	prSystem = iota // 系统进程代写，参考价值最低
	prOpen
	prNew
	prWrite
)

type mark struct {
	who string
	pr  int
	t   time.Time
}

type Attr struct {
	mu      sync.Mutex
	writers map[string]mark
	killers map[string]mark
	Name    func(string) string // 把进程号换成名字
}

func NewAttr() *Attr { return &Attr{writers: map[string]mark{}, killers: map[string]mark{}} }

func (a *Attr) Wrote(path, who string, pr int, now time.Time) {
	if who == "System" {
		pr = prSystem
	}
	k := strings.ToLower(path)
	a.mu.Lock()
	if o, ok := a.writers[k]; !ok || pr >= o.pr || now.Sub(o.t) > 10*time.Minute {
		a.writers[k] = mark{who, pr, now}
	}
	a.mu.Unlock()
}

func (a *Attr) Deleted(path, who string, now time.Time) {
	a.mu.Lock()
	a.killers[strings.ToLower(path)] = mark{who, prWrite, now}
	a.mu.Unlock()
}

// 有些删除只报文件名，不报完整路径，单独记，只在一分钟内有效
func (a *Attr) DeletedName(name, who string, now time.Time) {
	a.Deleted(`*\`+name[strings.LastIndexByte(name, '\\')+1:], who, now)
}

func (a *Attr) Find(paths []string, deleted bool) string {
	who := a.find(paths, deleted)
	if a.Name != nil {
		who = a.Name(who)
	}
	return who
}

func (a *Attr) find(paths []string, deleted bool) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	best := mark{pr: -1}
	for _, p := range paths {
		k := strings.ToLower(p)
		if deleted {
			if m, ok := a.killers[k]; ok {
				return m.who
			}
			if m, ok := a.killers[`*`+k[strings.LastIndexByte(k, '\\'):]]; ok && time.Since(m.t) < time.Minute {
				return m.who
			}
			continue
		}
		if m, ok := a.writers[k]; ok && m.pr > best.pr {
			best = m
		}
	}
	return best.who
}

// 用过的线索几分钟后就没用了，及时丢掉省内存
func (a *Attr) Prune(now time.Time) {
	a.mu.Lock()
	for _, m := range []*map[string]mark{&a.writers, &a.killers} {
		keep := make(map[string]mark, 64)
		for k, v := range *m {
			if now.Sub(v.t) < 3*time.Minute {
				keep[k] = v
			}
		}
		*m = keep // 换新表，旧表占的空间才会还回去
	}
	a.mu.Unlock()
}
