//go:build !windows

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// 内存里的假硬盘：不在 Windows 上时给演示用，测试也靠它模拟出错、断电和被杀。

func newMover(d *Desk) *Mover {
	f, ok := d.sh.(*fake)
	if !ok {
		return nil
	}
	disk := &demoDisk{newMemDisk(), f, map[string]string{}}
	disk.free["C:"], disk.free["D:"], disk.free["E:"] = 154<<30, 212<<30, 9<<30
	disk.drives = []MoveDrive{{Name: "D", Label: "软件", Total: 465 << 30}, {Name: "E", Label: "资料", Total: 931 << 30, slow: true}}
	disk.pace = func(n int64) { time.Sleep(time.Duration(float64(n) / (2 << 30) * float64(time.Second))) }
	return NewMover(disk, f.Home(), d.guard, func(p string) { disk.show(p); d.forget(p) })
}

type memNode struct {
	name     string
	dir      bool
	link     string
	kids     map[string]*memNode
	data     string // 内容；演示时只是个记号
	size     int64
	mod, chg int64
	id       uint64
	wet      bool // 还没真正写到盘上
}

type memDisk struct {
	mu     sync.Mutex
	vol    map[string]*memNode
	safe   map[string]*memNode // 上次真正写到盘上时的样子
	free   map[string]int64
	drives []MoveDrive
	files  map[string][]byte
	busy   []string
	held   map[string]bool // 正被别的程序开着，改不了名也删不掉
	next   uint64
	pace   func(n int64)
	op     func(name, path string) error // 每个动作之前先问一声：可以报错，也可以直接断电
}

func newMemDisk() *memDisk {
	d := &memDisk{vol: map[string]*memNode{}, safe: map[string]*memNode{}, free: map[string]int64{}, files: map[string][]byte{}, held: map[string]bool{}, next: 100}
	for _, v := range []string{"C:", "D:", "E:"} {
		d.vol[v], d.free[v] = &memNode{dir: true, kids: map[string]*memNode{}}, 100<<30
		d.safe[v] = d.vol[v].clone()
	}
	d.drives = []MoveDrive{{Name: "D", Label: "软件"}, {Name: "E", Label: "资料"}}
	return d
}

func (n *memNode) clone() *memNode {
	c := *n
	if n.kids != nil {
		c.kids = make(map[string]*memNode, len(n.kids))
		for k, x := range n.kids {
			c.kids[k] = x.clone()
		}
	}
	return &c
}

func (n *memNode) sync() {
	n.wet = false
	for _, x := range n.kids {
		x.sync()
	}
}

func (d *memDisk) do(name, path string) error {
	if d.op != nil {
		return d.op(name, path)
	}
	return nil
}

// 顺着入口往里找；最后一层是入口时不跟进去，除非 follow
func (d *memDisk) at(p string, follow bool) (n *memNode, linked bool) {
	s := strings.Split(strings.TrimRight(p, `\`), `\`)
	n = d.vol[strings.ToUpper(s[0])]
	for i, x := range s[1:] {
		if n == nil {
			return nil, linked
		}
		if n = n.kids[strings.ToLower(x)]; n != nil && n.link != "" {
			if i == len(s)-2 && !follow {
				return n, linked
			}
			n, _ = d.at(n.link, true)
			linked = true
		}
	}
	return n, linked
}

func (d *memDisk) put(p string, n *memNode) error {
	up, _ := d.at(parent(p), true)
	if up == nil || !up.dir {
		return errors.New("上一级不在")
	}
	if up.kids[low(base(p))] != nil {
		return errors.New("已经有同名的了")
	}
	n.name = base(p)
	if n.id == 0 {
		d.next++
		n.id = d.next
	}
	up.kids[low(base(p))] = n
	return nil
}

func (d *memDisk) Drives() []MoveDrive {
	var out []MoveDrive
	for _, x := range d.drives {
		if d.vol[x.Name+":"] != nil {
			x.Free = d.free[x.Name+":"]
			out = append(out, x)
		}
	}
	return out
}

func (d *memDisk) Free(v string) (int64, error) { return d.free[v], d.do("free", v) }

func (d *memDisk) Kind(p string) place {
	if d.do("kind", p) != nil {
		return unsure
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.vol[strings.ToUpper(p[:2])] == nil {
		return noDrive
	}
	switch n, _ := d.at(p, false); {
	case n == nil:
		return noThing
	case n.link != "":
		return linkDir
	case n.dir:
		return realDir
	}
	return realFile
}

func (d *memDisk) Real(p string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, linked := d.at(p, false)
	if n == nil {
		return "", errors.New("已经不在了")
	}
	if linked {
		return "", errors.New("它实际在别的地方，没有动")
	}
	return p, d.do("real", p)
}

func (d *memDisk) Target(p string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if n, _ := d.at(p, false); n != nil {
		return n.link
	}
	return ""
}

func (d *memDisk) Walk(p string, exact bool, stop func() bool) (t moveTree, err error) {
	if err = d.do("walk", p); err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	n, _ := d.at(p, false)
	if n == nil {
		return nil, errors.New("已经不在了")
	}
	var add func(n *memNode, up int32) error
	add = func(n *memNode, up int32) error {
		if n.link != "" {
			return errors.New("里面有指向别处的入口，没有动")
		}
		i := int32(len(t))
		t = append(t, moveEnt{name: n.name, up: up, dir: n.dir, size: n.size, room: n.size, mod: n.mod, chg: n.chg, id: n.id})
		keys := make([]string, 0, len(n.kids))
		for k := range n.kids {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := add(n.kids[k], i); err != nil {
				return err
			}
		}
		return nil
	}
	return t, add(n, 0)
}

func (d *memDisk) Busy(string, moveTree, time.Duration, func() bool) []string { return d.busy }

func (d *memDisk) Parents(dir string, note bool) error {
	if len(dir) <= 3 {
		return nil
	}
	if err := d.Parents(parent(dir), false); err != nil {
		return err
	}
	if err := d.do("parents", dir); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if n, _ := d.at(dir, true); n != nil {
		return nil
	}
	return d.put(dir, &memNode{dir: true, kids: map[string]*memNode{}})
}

func (d *memDisk) Sweep(dir string) {
	for ; len(dir) > 3 && !validPath(dir) && d.Drop(dir, true) == nil; dir = parent(dir) {
	}
}

func (d *memDisk) MakeDir(p string, top, private bool) error {
	if err := d.do("mkdir", p); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.put(p, &memNode{dir: true, kids: map[string]*memNode{}})
}

func (d *memDisk) Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) error {
	if err := d.do("copy", from); err != nil {
		return err
	}
	d.mu.Lock()
	n, _ := d.at(from, true)
	if n == nil || n.dir {
		d.mu.Unlock()
		return errors.New("已经不在了")
	}
	c := &memNode{data: n.data[:len(n.data)/2], size: n.size / 2, mod: 1, wet: true}
	if err := d.put(to, c); err != nil {
		d.mu.Unlock()
		return err
	}
	e.size, e.mod, e.chg, e.id, e.sum = n.size, n.mod, n.chg, n.id, sha256.Sum256([]byte(n.data))
	data := n.data
	d.mu.Unlock()
	if err := d.do("half", to); err != nil { // 写到一半
		return err
	}
	if err := d.run(e.size, tick); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c.data, c.size, c.mod = data, e.size, e.mod
	return nil
}

func (d *memDisk) run(size int64, tick func(int64) error) error {
	for size > 0 {
		n := size
		if d.pace != nil {
			n = min(n, 256<<20)
			d.pace(n)
		}
		if err := tick(n); err != nil {
			return err
		}
		size -= n
	}
	return nil
}

func (d *memDisk) Dress(from, to string, e *moveEnt) error { return d.do("dress", to) }

func (d *memDisk) Sum(p string, tick func(int64) error) (sum [32]byte, size int64, err error) {
	if err = d.do("sum", p); err != nil {
		return
	}
	d.mu.Lock()
	n, _ := d.at(p, true)
	d.mu.Unlock()
	if n == nil || n.dir {
		return sum, 0, errors.New("已经不在了")
	}
	return sha256.Sum256([]byte(n.data)), n.size, d.run(n.size, tick)
}

func (d *memDisk) Rename(p, name string) error {
	if err := d.do("rename", p); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for k := range d.held {
		if within(k, p) {
			return errors.New("里面有东西正开着，请先关掉")
		}
	}
	up, _ := d.at(parent(p), true)
	n := up.kids[low(base(p))]
	if n == nil {
		return errors.New("已经不在了")
	}
	if up.kids[low(name)] != nil {
		return errors.New("已经有同名的了")
	}
	delete(up.kids, low(base(p)))
	if n.name = name; !n.dir {
		n.chg++ // 和 NTFS 一样，改名会动文件自己的登记
	}
	up.kids[low(name)] = n
	return nil
}

func (d *memDisk) Link(p, target string) error {
	if err := d.do("mklink", p); err != nil {
		return err
	}
	d.mu.Lock()
	n := &memNode{dir: true, kids: map[string]*memNode{}}
	err := d.put(p, n) // 和真的一样分两步：先有个空文件夹，再变成入口
	d.mu.Unlock()
	if err == nil {
		if err = d.do("setlink", p); err != nil {
			d.Drop(p, true)
			return err
		}
		n.link = target
	}
	return err
}

func (d *memDisk) Unlink(p string) error {
	if err := d.do("unlink", p); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if n, _ := d.at(p, false); n == nil || n.link == "" {
		return errors.New("不是入口")
	}
	up, _ := d.at(parent(p), true)
	delete(up.kids, low(base(p)))
	return nil
}

func (d *memDisk) Drop(p string, dir bool) error {
	if err := d.do("drop", p); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	n, linked := d.at(p, false)
	if n == nil || linked || n.link != "" || n.dir != dir || len(n.kids) > 0 || d.held[p] {
		return fmt.Errorf("删不掉 %s", p)
	}
	up, _ := d.at(parent(p), true)
	delete(up.kids, low(base(p)))
	return nil
}

func (d *memDisk) Flush(v string) error {
	if err := d.do("flush", v); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.vol[v] == nil {
		return errors.New("盘不在")
	}
	if d.op != nil { // 演示时用不着
		d.vol[v].sync()
		d.safe[v] = d.vol[v].clone()
	}
	return nil
}

func (d *memDisk) Load(name string) ([]byte, error) { return d.files[name], nil }

func (d *memDisk) Save(name string, b []byte) error {
	if err := d.do("save", name); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.files[name] = append([]byte(nil), b...)
	if d.op != nil { // NTFS 的日志按先后写，这一条落了盘，C 盘上先前的改名、新建也都落了
		d.safe["C:"] = d.vol["C:"].clone()
	}
	return nil
}

func (d *memDisk) Enter() func() { return func() {} }

// ---------- 演示：和那棵编造的文件树对上 ----------

type demoDisk struct {
	*memDisk
	f     *fake
	links map[string]string
}

func (d *demoDisk) Real(p string) (string, error) { d.load(); return d.memDisk.Real(p) }

func (d *demoDisk) load() {
	c := &memNode{dir: true, kids: map[string]*memNode{}}
	var fill func(n *memNode, p string)
	fill = func(n *memNode, p string) {
		for _, x := range d.f.tree[low(p)] {
			q := join(p, x.Name)
			d.next++
			k := &memNode{name: x.Name, dir: x.Dir, size: x.Size, data: q, mod: x.Mod.UnixNano(), id: d.next, link: d.links[low(q)]}
			if x.Dir {
				k.kids = map[string]*memNode{}
				if k.link == "" {
					fill(k, q)
				}
			}
			n.kids[low(x.Name)] = k
		}
	}
	fill(c, `C:\`)
	d.mu.Lock()
	d.vol["C:"] = c
	d.mu.Unlock()
}

func (d *demoDisk) show(p string) {
	if !validPath(p) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for k := range d.f.tree {
		if within(k, p) {
			delete(d.f.tree, k)
		}
	}
	node := func(n *memNode) Node {
		return Node{Name: n.name, Dir: n.dir, Link: n.link != "", Size: n.size, Mod: time.Unix(0, n.mod)}
	}
	var list func(n *memNode, p string)
	list = func(n *memNode, p string) {
		if n == nil || !n.dir || n.link != "" {
			return
		}
		for _, x := range n.kids {
			d.f.tree[low(p)] = append(d.f.tree[low(p)], node(x))
			list(x, join(p, x.name))
		}
	}
	n, _ := d.at(p, false)
	list(n, p)
	var up []Node
	for _, x := range d.f.tree[low(parent(p))] {
		if !strings.EqualFold(x.Name, base(p)) {
			up = append(up, x)
		}
	}
	delete(d.links, low(p))
	if n != nil {
		up = append(up, node(n))
		if n.link != "" {
			d.links[low(p)] = n.link
		}
	}
	d.f.tree[low(parent(p))] = up
}
