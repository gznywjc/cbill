package main

import (
	"cmp"
	"math/bits"
	"slices"
)

// 总账：C 盘上每个文件占多大，每个文件夹叫什么。
// 按 NTFS 的文件编号直接当下标存，每个文件只花 2 个字节，一百多万个文件也就几 MB。
// 文件夹自己不占空间，它的那一格只做个记号；叫什么、在谁里面，按编号顺序另外排成一列，数一数前面有几个就知道它排第几。

const (
	unit     = 4096
	recMask  = 1<<48 - 1 // 高 16 位是复用次数，不参与下标
	bigRec   = 1 << 27   // 编号特别大时改用备用表，正常用不到
	dirSlot  = 0xffff    // 这一格是文件夹
	hugeSlot = 0xfffe    // 太大，一格写不下，去 huge 里查（256 MB 以上的文件，没多少个）
)

type dirEnt struct{ parent, name uint32 }

type lateDir struct {
	rec uint32
	dirEnt
}

type Ledger struct {
	drive   string // "C:"
	root    uint64
	files   int
	slot    []uint16         // 下标是文件编号，内容是大小，单位 4 KB
	huge    map[uint32]int64 // 大文件，单位 4 KB
	big     map[uint64]int64 // 备用表
	bigDirs map[uint32]dirEnt

	dirs  []dirEnt          // 整理时就有的文件夹，按编号从小到大
	has   []uint64          // 每个编号一位：在 dirs 里有没有位置
	rank  []uint32          // 每 64 个编号记一个数：前面一共有几个
	late  map[uint32]dirEnt // 整理以后新出现的
	fresh []lateDir         // 扫描时先攒在这里，扫完一起整理
	count int

	names  pool
	keep   int // 上次整理时，名字一共多长
	intern map[string]uint32
	paths  map[uint32]string // 最近用过的文件夹，位置记着不用重算
	totals map[string]int64  // 每个位置现在一共占多少
	wait   []waiting         // 只在存盘和读盘时用，见 Engine.Unsettled
}

func NewLedger(drive string, root uint64) *Ledger {
	return &Ledger{drive: drive, root: root, huge: map[uint32]int64{}, big: map[uint64]int64{}, bigDirs: map[uint32]dirEnt{},
		late: map[uint32]dirEnt{}, paths: map[uint32]string{}, totals: map[string]int64{}}
}

func (l *Ledger) Get(frn uint64) int64 {
	r := frn & recMask
	if r < uint64(len(l.slot)) {
		switch v := l.slot[r]; v {
		case dirSlot:
			return 0
		case hugeSlot:
			return l.huge[uint32(r)] * unit
		default:
			return int64(v) * unit
		}
	}
	return l.big[r]
}

func (l *Ledger) grow(r uint64) {
	if r >= uint64(len(l.slot)) {
		n := make([]uint16, r+r/32+1024)
		copy(n, l.slot)
		l.slot = n
	}
}

func (l *Ledger) Set(frn uint64, bytes int64) {
	r := frn & recMask
	if r >= bigRec {
		if bytes < unit {
			delete(l.big, r)
		} else {
			l.big[r] = bytes - bytes%unit
		}
		return
	}
	v := bytes / unit // 特别小的文件存在目录里，不占额外空间
	if v == 0 && r >= uint64(len(l.slot)) {
		return
	}
	l.grow(r)
	switch l.slot[r] {
	case dirSlot: // 编号原来是个文件夹
		l.DelDir(frn)
	case hugeSlot:
		delete(l.huge, uint32(r))
	}
	if v >= hugeSlot {
		l.huge[uint32(r)] = v
		v = hugeSlot
	}
	l.slot[r] = uint16(v)
}

func (l *Ledger) addName(name string) uint32 {
	if off, ok := l.intern[name]; ok { // 扫描时，同名文件夹只存一份名字
		return off
	}
	off := uint32(l.names.Len())
	l.names.raw = l.intern != nil // 正在清点，名字马上还要用，等清点完再压缩
	l.names.Add(append([]byte{byte(len(name)), byte(len(name) >> 8)}, name...))
	if l.intern != nil {
		l.intern[name] = off
	}
	return off
}

// 编号 r 在 dirs 里排第几
func (l *Ledger) index(r uint64) (int, bool) {
	w := r / 64
	if w >= uint64(len(l.has)) || l.has[w]>>(r%64)&1 == 0 {
		return 0, false
	}
	return int(l.rank[w]) + bits.OnesCount64(l.has[w]&(1<<(r%64)-1)), true
}

func (l *Ledger) Dir(frn uint64) (dirEnt, bool) {
	r := frn & recMask
	if r >= bigRec {
		d, ok := l.bigDirs[uint32(r)]
		return d, ok
	}
	if r >= uint64(len(l.slot)) || l.slot[r] != dirSlot {
		return dirEnt{}, false
	}
	if i, ok := l.index(r); ok {
		return l.dirs[i], true
	}
	if len(l.fresh) > 0 { // 清点到一半就来问位置：先把攒着的排好
		l.line()
		return l.Dir(frn)
	}
	d, ok := l.late[uint32(r)]
	return d, ok
}

func (l *Ledger) SetDir(frn, parent uint64, name string) {
	if len(name) >= 65536 {
		return
	}
	r, d := frn&recMask, dirEnt{uint32(parent & recMask), l.addName(name)}
	if r >= bigRec {
		l.bigDirs[uint32(r)] = d
		clear(l.paths)
		return
	}
	l.grow(r)
	if l.slot[r] == dirSlot {
		clear(l.paths) // 改名或搬家，里面的位置全变了
	} else {
		if l.slot[r] == hugeSlot {
			delete(l.huge, uint32(r))
		}
		l.slot[r] = dirSlot
		l.count++
	}
	if i, ok := l.index(r); ok {
		l.dirs[i] = d
	} else if l.intern != nil {
		l.fresh = append(l.fresh, lateDir{uint32(r), d})
	} else {
		l.late[uint32(r)] = d
	}
}

func (l *Ledger) DelDir(frn uint64) {
	r := frn & recMask
	if r >= bigRec {
		delete(l.bigDirs, uint32(r))
	} else if r < uint64(len(l.slot)) && l.slot[r] == dirSlot {
		delete(l.late, uint32(r))
		l.slot[r] = 0
		l.count--
	}
	clear(l.paths)
}

func (l *Ledger) dirName(d dirEnt) string { return string(l.names.Name(d.name)) }

func (l *Ledger) DirCount() int { return l.count + len(l.bigDirs) }

// 按编号从小到大，每个文件夹一次
func (l *Ledger) eachDir(f func(r uint32, d *dirEnt)) {
	late := l.fresh
	for r, d := range l.late {
		late = append(late, lateDir{r, d})
	}
	slices.SortStableFunc(late, func(a, b lateDir) int { return cmp.Compare(a.rec, b.rec) })
	i := 0
	for r, v := range l.slot {
		for i < len(late) && late[i].rec < uint32(r) {
			i++
		}
		if v != dirSlot {
			continue
		}
		if k, ok := l.index(uint64(r)); ok {
			f(uint32(r), &l.dirs[k])
			continue
		}
		for i+1 < len(late) && late[i+1].rec == uint32(r) { // 同一个编号记了两次，以后一次为准
			i++
		}
		if i < len(late) && late[i].rec == uint32(r) {
			f(uint32(r), &late[i].dirEnt)
		} else { // 不该发生；也要占住位置，不然后面的全错位
			f(uint32(r), &dirEnt{})
		}
	}
}

// Trim 整理：后来的文件夹排进队里，用不到的名字丢掉，多申请的空间还回去
func (l *Ledger) Trim() {
	n := len(l.slot)
	for n > 0 && l.slot[n-1] == 0 {
		n--
	}
	l.slot = append(make([]uint16, 0, n+n/64), l.slot[:n]...)
	l.line()
	l.intern, l.paths, l.names.raw = nil, map[uint32]string{}, false
	l.squeeze()
	l.names.Trim()
	l.keep = l.names.Len()
}

// 把后来的、清点时攒着的文件夹，和原来的排成一列
func (l *Ledger) line() {
	dirs, has := make([]dirEnt, 0, l.count), make([]uint64, (len(l.slot)+63)/64)
	l.eachDir(func(r uint32, d *dirEnt) {
		has[r/64] |= 1 << (r % 64)
		dirs = append(dirs, *d)
	})
	l.adopt(dirs, has)
}

func (l *Ledger) adopt(dirs []dirEnt, has []uint64) {
	rank, sum := make([]uint32, len(has)), 0
	for i, w := range has {
		rank[i] = uint32(sum)
		sum += bits.OnesCount64(w)
	}
	l.dirs, l.has, l.rank, l.count = dirs, has, rank, len(dirs)
	l.fresh, l.late = nil, map[uint32]dirEnt{}
}

// 改名、删除以后，旧名字还占着地方。空洞超过一成就重新排一遍
func (l *Ledger) squeeze() {
	offs := make([]uint32, 0, len(l.dirs)+len(l.bigDirs))
	for _, d := range l.dirs {
		offs = append(offs, d.name)
	}
	for _, d := range l.bigDirs {
		offs = append(offs, d.name)
	}
	slices.Sort(offs)
	offs = slices.Compact(offs)
	used := 0
	for _, o := range offs {
		var h [2]byte
		l.names.Read(int(o), h[:])
		used += 2 + (int(h[0]) | int(h[1])<<8)
	}
	if used+used/10 >= l.names.Len() {
		return
	}
	var tidy pool
	to := make([]uint32, len(offs))
	for i, o := range offs {
		to[i] = uint32(tidy.Len())
		s := l.names.Name(o)
		tidy.Add(append([]byte{byte(len(s)), byte(len(s) >> 8)}, s...))
	}
	move := func(o uint32) uint32 { i, _ := slices.BinarySearch(offs, o); return to[i] }
	for i := range l.dirs {
		l.dirs[i].name = move(l.dirs[i].name)
	}
	for r, d := range l.bigDirs {
		d.name = move(d.name)
		l.bigDirs[r] = d
	}
	l.names = tidy
}

// Tidy 新来的、改名的攒多了才整理一次
func (l *Ledger) Tidy() {
	if len(l.late) > 4000 || l.names.Len()-l.keep > 1<<20 {
		l.Trim()
	}
}

func (l *Ledger) Path(parent uint64, name string) string {
	s, _ := l.dirPath(parent&recMask, 0)
	return s + `\` + name
}

// 一层一层往上找，每一层都记住：同一个文件夹里的东西常常一起变
func (l *Ledger) dirPath(p uint64, deep int) (s string, whole bool) {
	if p == l.root&recMask {
		return l.drive, true
	}
	if s, ok := l.paths[uint32(p)]; ok && p < bigRec {
		return s, true
	}
	d, ok := l.Dir(p)
	if !ok || deep > 200 {
		return l.drive + `\?`, false
	}
	s, whole = l.dirPath(uint64(d.parent), deep+1)
	s += `\` + l.dirName(d)
	if whole && p < bigRec { // 有一层不认识的不记，它的名字可能马上就到
		if len(l.paths) >= 512 {
			clear(l.paths)
		}
		l.paths[uint32(p)] = s
	}
	return s, whole
}
