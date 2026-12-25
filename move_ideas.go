package main

import (
	"net/http"
	"sort"
	"time"
)

// 哪些东西值得搬走：占地方、不能删、但不用非得放在 C 盘的
func (w *Web) ideas() []Item {
	out := []Item{}
	if w.mover == nil || len(w.mover.Drives()) == 0 { // 没有别的盘，说了也没用
		return out
	}
	d, home := w.desk, w.desk.sh.Home()
	seen := map[string]bool{}
	add := func(dir string, n Node, least int64) {
		p := join(dir, n.Name)
		if seen[low(p)] || n.Link {
			return
		}
		seen[low(p)] = true
		how, why := MoveHow(p, home, n.Dir, d.guard(p))
		if how == "" && why == "" || n.Name[0] == '.' && how == "" && low(n.Name) != ".ollama" {
			return
		}
		if n.Dir {
			c, ok := d.sizeOf(p, func() bool { return true })
			if !ok {
				return
			}
			n.Size = c.size
		}
		if n.Size < least {
			return
		}
		it := d.item(dir, n, nil, time.Now(), false)
		if who := linkOwner(homeShort(p, home)); who != "" { // 文件夹叫 User Data，要说清是谁的
			it.Name = Explain(Bucket(p + `\x`)).what
		} else if how == "" {
			it.Name = Explain(Bucket(p + `\x`)).what
		}
		out = append(out, it)
	}
	at := func(p string, least int64) {
		if n, err := d.sh.Real(p); err == nil {
			add(parent(p), n, least)
		}
	}
	for _, x := range linkables() {
		at(home+x.at[1:], 500<<20)
	}
	at(home+`\.ollama`, 500<<20)
	for _, f := range d.sh.Folders() {
		if low(f.Path)[:2] != "c:" { // 已经放在别的盘了
			continue
		}
		l, _ := d.sh.Read(f.Path)
		for _, n := range l {
			add(f.Path, n, 1<<30)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out[:min(len(out), 12)]
}

func (w *Web) ideaRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/move/ideas", func(rw http.ResponseWriter, r *http.Request) { reply(rw, w.ideas()) })
}
