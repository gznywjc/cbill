package main

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Mac 和 Linux 上的总账。
//
// 那边没有 NTFS 那样的变更日志，系统只会说“这个文件夹里有东西变了”。所以按文件夹记：每个文件夹记住直接放在里面的文件一共多大。
// 说哪个文件夹变了，就把那一个文件夹重新看一眼，和记着的一减，就知道多了多少、少了多少。不用把整个硬盘再数一遍。
// 每个文件夹 20 个字节加上名字，三十万个文件夹也就十来 MB。

type branch struct {
	kid, next int32  // 里面的第一个文件夹；同一层的下一个。没有下一个的，记着上一层是谁（见 upper）
	name, id  uint32 // id 是系统给它的编号：名字没变、编号变了，说明整个被换成了另一个
	size      uint32 // 直接放在里面的文件，不含下级，单位 512 字节。太大写不下的在 huge 里
}

const (
	sector   = 512
	tooBig   = 1<<32 - 1
	goneName = 1<<32 - 1 // 这一格空着
)

func upper(up int32) int32 { return -up - 2 } // 上一层的编号写成负数，正反都是它。最外层没有上一层，是 -1

type Tree struct {
	n     []branch // 0 号是最外层
	huge  map[int32]int64
	names []byte
	gone  int   // 删掉的有几个，攒多了就重新排一遍
	free  int32 // 空出来的格子，串成一串；-1 是没有
	files int64

	jobs chan func()                    // 数的时候也会来的请求：界面要看现在的情况
	read func(dir string) (Look, error) // 看一个文件夹。路径是系统自己的写法
	book func(bucket string, delta int64, dir string)

	fresh func(dir string) // 冒出来一个新文件夹，刚数完
	halt  bool             // 要退出了，数到一半也停下
	calm  func()           // 在后台慢慢数的时候，每个线程开头先叫一声：让别的程序先用硬盘
}

// 看一眼某个文件夹得到的结果
type Look struct {
	Size  int64
	Files int
	Dirs  []Sub
}

type Sub struct {
	Name string
	ID   uint32
}

var errGone = errors.New("已经不在了")

func NewTree(read func(string) (Look, error)) *Tree {
	t := &Tree{read: read, free: -1}
	t.n = append(t.n, branch{kid: -1, next: upper(-1), name: t.addName("")})
	return t
}

func (t *Tree) size(i int32) int64 {
	if v := t.n[i].size; v != tooBig {
		return int64(v) * sector
	}
	return t.huge[i]
}

func (t *Tree) setSize(i int32, v int64) {
	if t.n[i].size == tooBig {
		delete(t.huge, i)
	}
	if v/sector < tooBig {
		t.n[i].size = uint32(v / sector)
		return
	}
	if t.huge == nil {
		t.huge = map[int32]int64{}
	}
	t.n[i].size, t.huge[i] = tooBig, v
}

// 上一层是谁：顺着这一层走到头就知道了
func (t *Tree) up(i int32) int32 {
	for i = t.n[i].next; i >= 0; i = t.n[i].next {
	}
	return upper(i)
}

func (t *Tree) addName(s string) uint32 {
	off := uint32(len(t.names))
	t.names = append(append(t.names, byte(len(s)), byte(len(s)>>8)), s...)
	return off
}

func (t *Tree) name(i int32) string {
	o := t.n[i].name
	l := uint32(t.names[o]) | uint32(t.names[o+1])<<8 // Mac 上的长名字会超过 255 个字节
	return string(t.names[o+2 : o+2+l])
}

func (t *Tree) is(i int32, s string) bool {
	o := t.n[i].name
	l := uint32(t.names[o]) | uint32(t.names[o+1])<<8
	return int(l) == len(s) && string(t.names[o+2:o+2+l]) == s
}

func (t *Tree) Dirs() int { return len(t.n) - t.gone }

func (t *Tree) add(up int32, name string) int32 {
	b := branch{kid: -1, next: t.n[up].kid, name: t.addName(name)}
	if b.next < 0 {
		b.next = upper(up)
	}
	i := t.free
	if i >= 0 {
		t.free = t.n[i].next
		t.n[i] = b
		t.gone--
	} else {
		i = int32(len(t.n))
		t.n = append(t.n, b)
	}
	t.n[up].kid = i
	return i
}

func (t *Tree) child(up int32, name string) int32 {
	for i := t.n[up].kid; i >= 0; i = t.n[i].next {
		if t.is(i, name) {
			return i
		}
	}
	return -1
}

// 找到记着的这个文件夹；没记着的返回 -1 和最近的那一层
func (t *Tree) find(dir string) (at, near int32) {
	for _, s := range strings.Split(strings.Trim(dir, "/"), "/") {
		if s == "" {
			continue
		}
		i := t.child(near, s)
		if i < 0 {
			return -1, near
		}
		near = i
	}
	return near, near
}

func (t *Tree) path(i int32) string {
	var p []string
	for ; i > 0; i = t.up(i) {
		p = append(p, t.name(i))
	}
	var b strings.Builder
	for k := len(p) - 1; k >= 0; k-- {
		b.WriteByte('/')
		b.WriteString(p[k])
	}
	if b.Len() == 0 {
		return "/"
	}
	return b.String()
}

func under(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}

func (t *Tree) put(i int32, dir string, size int64) {
	size -= size % sector
	if d := size - t.size(i); d != 0 {
		t.setSize(i, size)
		t.book(Bucket(inner(under(dir, "x"))), d, dir)
	}
}

type found struct {
	at   int32
	dir  string
	look Look
	err  error
}

// Count 从 dir 往下全部数一遍，和记着的对上：多了的加，少了的减。progress 随时能看数到多少了
func (t *Tree) Count(dir string, workers int, progress *atomic.Int64, pause func()) {
	at, near := t.find(dir)
	if at < 0 { // 一层一层补上
		at = near
		if rest := strings.TrimPrefix(dir, t.path(near)); rest != "" {
			for _, s := range strings.Split(strings.Trim(rest, "/"), "/") {
				at = t.add(at, s)
			}
		}
	}
	todo, done := make(chan found), make(chan found, 64)
	var wg sync.WaitGroup
	for range max(1, workers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if t.calm != nil {
				t.calm()
			}
			for f := range todo {
				f.look, f.err = t.read(f.dir)
				if pause != nil {
					pause()
				}
				done <- f
			}
		}()
	}
	line, busy := []found{{at: at, dir: dir}}, 0
	for len(line) > 0 || busy > 0 {
		var out chan found
		var next found
		if len(line) > 0 {
			out, next = todo, line[len(line)-1] // 后来的先看，排队的就不会越积越多
		}
		select {
		case out <- next:
			line = line[:len(line)-1]
			busy++
		case f := <-done:
			if busy--; t.halt {
				line = nil
				continue
			}
			if progress != nil {
				progress.Add(int64(f.look.Files))
			}
			t.match(f.at, f.dir, f.look, f.err)
			if f.err == nil && len(f.look.Dirs) > 0 { // 新的旧的都要进去看
				for i := t.n[f.at].kid; i >= 0; i = t.n[i].next {
					line = append(line, found{at: i, dir: under(f.dir, t.name(i))})
				}
			}
		case f := <-t.jobs:
			if f(); t.halt { // 存盘时重新排过号，手上记着的位置都作废了
				line = nil
			}
		}
	}
	close(todo)
	wg.Wait()
}

// match 把看到的和记着的对上，返回新出现的文件夹
func (t *Tree) match(i int32, dir string, l Look, err error) (fresh []int32) {
	if errors.Is(err, errGone) {
		t.drop(i, dir)
		return nil
	}
	if err != nil { // 没权限看的，记着的照旧
		return nil
	}
	t.put(i, dir, l.Size)
	// 里面少了哪些文件夹、多了哪些。大多数时候一样多而且都对得上
	have := make(map[string]uint32, len(l.Dirs))
	for _, s := range l.Dirs {
		have[s.Name] = s.ID
	}
	for k := t.n[i].kid; k >= 0; {
		next, name := t.n[k].next, t.name(k)
		if id, ok := have[name]; ok && (id == t.n[k].id || t.n[k].id == 0) {
			t.n[k].id = id
			delete(have, name)
		} else {
			t.drop(k, under(dir, name))
		}
		k = next
	}
	for _, s := range l.Dirs {
		if _, ok := have[s.Name]; ok {
			delete(have, s.Name)
			k := t.add(i, s.Name)
			t.n[k].id = s.ID
			fresh = append(fresh, k)
		}
	}
	return fresh
}

// 里面的都不单独记了，只留它自己
func (t *Tree) bare(i int32, dir string) {
	for k := t.n[i].kid; k >= 0; k = t.n[i].kid {
		t.drop(k, under(dir, t.name(k)))
	}
}

// 整个文件夹没了：里面的全部减掉，格子空出来
func (t *Tree) drop(i int32, dir string) {
	if i == 0 {
		return
	}
	up := t.up(i)
	for p := &t.n[up].kid; *p >= 0; p = &t.n[*p].next {
		if *p == i {
			*p = t.n[i].next
			break
		}
	}
	type one struct {
		at  int32
		dir string
	}
	for stack := []one{{i, dir}}; len(stack) > 0; {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for k := t.n[x.at].kid; k >= 0; k = t.n[k].next {
			stack = append(stack, one{k, under(x.dir, t.name(k))})
		}
		t.put(x.at, x.dir, 0)
		t.n[x.at] = branch{kid: -1, next: t.free, name: goneName}
		t.free = x.at
		t.gone++
	}
}

// Check 系统说 dir 里有变化：重新看一眼。新出现的文件夹整个数一遍
func (t *Tree) Check(dir string) {
	i, near := t.find(dir)
	if i < 0 { // 它自己都是新的：从认得的那一层看起
		i, dir = near, t.path(near)
	}
	l, err := t.read(dir)
	if errors.Is(err, errGone) {
		up := t.up(i)
		t.drop(i, dir)
		if up >= 0 {
			t.Check(t.path(up))
		}
		return
	}
	for _, k := range t.match(i, dir, l, err) {
		if t.halt { // 数上一个的时候存盘退出了，手上这几个号也作废了
			return
		}
		p := under(dir, t.name(k))
		t.Count(p, min(4, runtime.NumCPU()), nil, nil)
		if t.fresh != nil {
			t.fresh(p)
		}
	}
}

// Sum 这个文件夹连同里面，记着的一共多大
func (t *Tree) Sum(dir string) (n int64, ok bool) {
	n, _, ok = t.Total(dir)
	return
}

func (t *Tree) Total(dir string) (n int64, dirs int, ok bool) {
	i, _ := t.find(dir)
	if i < 0 {
		return 0, 0, false
	}
	stack := []int32{i}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n += t.size(x)
		dirs++
		for k := t.n[x].kid; k >= 0; k = t.n[k].next {
			stack = append(stack, k)
		}
	}
	return n, dirs, true
}

// Tidy 删掉的多了，重新排一遍，名字里的空洞也挤掉
func (t *Tree) Tidy(always bool) {
	if !always && t.gone < 2000 && t.gone < len(t.n)/8 {
		return
	}
	to, n, names, seen := make([]int32, len(t.n)), make([]branch, 0, t.Dirs()), make([]byte, 0, len(t.names)/2), map[string]uint32{}
	for i := range t.n {
		if to[i] = -1; t.n[i].name == goneName {
			continue
		}
		to[i] = int32(len(n))
		b, o := t.n[i], t.n[i].name
		l := uint32(t.names[o]) | uint32(t.names[o+1])<<8
		s := t.names[o : o+2+l]
		at, ok := seen[string(s)] // 很多文件夹重名，Contents、Resources、src……只存一份
		if !ok {
			at = uint32(len(names))
			seen[string(s)] = at
			names = append(names, s...)
		}
		b.name = at
		n = append(n, b)
	}
	for i := range n {
		if k := n[i].kid; k >= 0 {
			n[i].kid = to[k]
		}
		if k := n[i].next; k >= 0 {
			n[i].next = to[k]
		} else if up := upper(k); up >= 0 {
			n[i].next = upper(to[up])
		}
	}
	huge := map[int32]int64{}
	for i, v := range t.huge {
		huge[to[i]] = v
	}
	t.n, t.names, t.huge, t.gone, t.free = n, bytes.Clone(names), huge, 0, -1
}

// ---------- 存盘 ----------

const (
	treeMagic = "CBILLT02"
	treeOld   = "CBILLT01" // 0.12：每个文件夹 28 个字节
)

type treeSaved struct {
	Totals map[string]int64
	Series []Point
	Events []Event
	Since  int64
	Days   []savedDay
	Mark   string // 上次听到哪了
	Cut    int
	Huge   map[int32]int64 `json:",omitempty"`
}

func SaveTree(path string, t *Tree, totals map[string]int64, b *Bill, mark string) error {
	t.Tidy(true)
	s := treeSaved{Totals: totals, Series: b.Series, Events: b.Events, Since: b.Since, Days: b.saved(), Mark: mark, Cut: cut, Huge: t.huge}
	meta, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	h := crc32.NewIEEE()
	z, _ := flate.NewWriter(f, flate.BestSpeed)
	w := bufio.NewWriterSize(io.MultiWriter(z, h), 1<<16)
	le := binary.LittleEndian
	io.WriteString(w, treeMagic)
	for _, p := range [][]byte{meta, t.names} {
		binary.Write(w, le, uint32(len(p)))
		w.Write(p)
	}
	binary.Write(w, le, uint32(len(t.n)))
	var x [20]byte
	for _, b := range t.n {
		for i, v := range [5]uint32{uint32(b.kid), uint32(b.next), b.name, b.id, b.size} {
			le.PutUint32(x[i*4:], v)
		}
		w.Write(x[:])
	}
	err = w.Flush()
	binary.Write(z, le, h.Sum32())
	if err = errors.Join(err, z.Close(), f.Sync(), f.Close()); err != nil { // 真写到硬盘上了才换掉旧的，不然断电会两头空
		os.Remove(path + ".new")
		return err
	}
	return os.Rename(path+".new", path)
}

// 边读边放好，不先把整个存档摊开在内存里：存档摊开有二三十 MB
func LoadTree(path string, read func(string) (Look, error)) (t *Tree, totals map[string]int64, b *Bill, mark string, err error) {
	raw, err := os.Open(path)
	if err != nil {
		return
	}
	defer raw.Close()
	broken, le := errors.New("存档损坏"), binary.LittleEndian
	bad := func(b *Bill, err error) (*Tree, map[string]int64, *Bill, string, error) { return nil, nil, b, "", err }
	z := bufio.NewReaderSize(flate.NewReader(bufio.NewReaderSize(raw, 1<<16)), 1<<16)
	h := crc32.NewIEEE()
	r := io.TeeReader(z, h)
	head := make([]byte, len(treeMagic))
	if _, err := io.ReadFull(r, head); err != nil || string(head) != treeMagic && string(head) != treeOld {
		return bad(nil, broken)
	}
	size := func(most uint32) (n uint32) {
		if err == nil {
			if err = binary.Read(r, le, &n); err == nil && n > most {
				err = broken
			}
		}
		return
	}
	take := func(most uint32) []byte {
		n := size(most)
		if err != nil {
			return nil
		}
		var p bytes.Buffer // 不按写着的长度先要一大块：那个数字可能是坏的
		if _, err = io.CopyN(&p, r, int64(n)); err != nil {
			return nil
		}
		return p.Bytes()
	}
	meta := take(1 << 28)
	names := bytes.Clone(take(1 << 30))
	n := size(1 << 28)
	if err != nil {
		return bad(nil, broken)
	}
	t = &Tree{read: read, free: -1, names: names, n: make([]branch, 0, min(n, 1<<20))}
	fine := func(i int32) bool { return i >= -1 && i < int32(n) }
	one, old := make([]byte, 20), string(head) == treeOld
	if old {
		one = make([]byte, 28)
	}
	for i := range int32(n) {
		if _, err := io.ReadFull(r, one); err != nil {
			return bad(nil, broken)
		}
		v := func(k int) uint32 { return le.Uint32(one[k*4:]) }
		c, up := branch{int32(v(0)), int32(v(1)), v(2), v(3), v(4)}, int32(-1)
		if old {
			c, up = branch{int32(v(1)), int32(v(2)), v(3), v(6), 0}, int32(v(0))
			if c.next < 0 {
				c.next = upper(up)
			}
		} else if c.next < 0 {
			up = upper(c.next)
		}
		if !fine(up) || c.kid >= int32(n) || c.next >= int32(n) || int(c.name)+2 > len(names) || i == 0 && c.next != upper(-1) || i > 0 && c.next == upper(-1) {
			return bad(nil, broken)
		}
		c.kid = max(c.kid, -1)
		t.n = append(t.n, c)
		if old {
			t.setSize(i, int64(le.Uint64(one[16:])))
		}
	}
	want, sum := h.Sum32(), uint32(0)
	var s treeSaved
	if binary.Read(z, le, &sum) != nil || sum != want || json.Unmarshal(meta, &s) != nil {
		return bad(nil, broken)
	}
	if t.n = slices.Clip(t.n); !old {
		t.huge = s.Huge
	}
	b = NewBill()
	b.Series, b.Events, b.Since = s.Series, s.Events, s.Since
	b.restore(s.Days)
	if s.Cut != cut {
		return bad(b, errors.New("归类方法变了，要重新数"))
	}
	if s.Totals == nil {
		s.Totals = map[string]int64{}
	}
	return t, s.Totals, b, s.Mark, nil
}

// ---------- 有变化的文件夹，攒一会儿再看 ----------

// Dirty 一个文件夹连着变的时候，等它消停一下再看，不然下载一个大文件要看几千次
type Dirty struct {
	at   map[string]*lull
	from map[string]time.Time // 刚取走的这一批，各是从什么时候开始变的
	hold map[string]time.Time // 里面东西特别多、看一次很久的，隔久一点再看
}

type lull struct {
	first, last time.Time
	who         string
}

const (
	settle  = 2 * time.Second  // 安静这么久就看
	longest = 10 * time.Second // 一直在变的，最多等这么久
)

func (d *Dirty) Add(dir, who string, now time.Time) {
	if d.at == nil {
		d.at = map[string]*lull{}
	}
	w := d.at[dir]
	if w == nil {
		w = &lull{first: now}
		d.at[dir] = w
	}
	if w.last = now; who != "" {
		w.who = who
	}
}

// Due 该看的。上级先看，免得刚数完的新文件夹又数一遍
func (d *Dirty) Due(now time.Time, all bool) (dirs []string, who map[string]string) {
	who, d.from = map[string]string{}, map[string]time.Time{}
	for p, w := range d.at {
		if all || now.After(d.hold[p]) && (now.Sub(w.last) >= settle || now.Sub(w.first) >= longest) {
			dirs, who[p], d.from[p] = append(dirs, p), w.who, w.first
			delete(d.at, p)
		}
	}
	sortBy(dirs, func(a, b string) bool { return a < b })
	return
}

// Took 看 dir 花了多久：最多拿百分之二的时间来看它
func (d *Dirty) Took(dir string, cost time.Duration, now time.Time) {
	if cost < 20*time.Millisecond {
		delete(d.hold, dir)
		return
	}
	if d.hold == nil || len(d.hold) > 1000 {
		d.hold = map[string]time.Time{}
	}
	d.hold[dir] = now.Add(min(50*cost, 10*time.Minute))
}
