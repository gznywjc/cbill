package main

import "strings"

// 总账：C 盘上每个文件占多大，每个文件夹叫什么。
// 按 NTFS 的文件编号直接当下标存，每个文件只花 4 个字节，一百多万个文件也就几 MB。
// 文件夹自己不占空间，它的那一格就用来放“第几个文件夹”，不需要另建索引。

const (
	unit    = 4096
	isDir   = 1 << 31
	recMask = 1<<48 - 1 // 高 16 位是复用次数，不参与下标
	bigRec  = 1 << 27   // 编号特别大时改用备用表，正常用不到
)

type dirEnt struct{ parent, name uint32 }

type Ledger struct {
	drive   string // "C:"
	root    uint64
	files   int
	slot    []uint32         // 下标是文件编号。文件：大小，单位 4 KB；文件夹：isDir | 序号
	big     map[uint64]int64 // 备用表
	bigDirs map[uint32]dirEnt
	dirs    []dirEnt // 按序号存
	free    []uint32 // 空出来的序号
	names   []byte   // 文件夹名集中存放：长度 2 字节 + 内容
	intern  map[string]uint32
	totals  map[string]int64 // 每个位置现在一共占多少
}

func NewLedger(drive string, root uint64) *Ledger {
	return &Ledger{drive: drive, root: root, big: map[uint64]int64{}, bigDirs: map[uint32]dirEnt{}, totals: map[string]int64{}}
}

func (l *Ledger) Get(frn uint64) int64 {
	r := frn & recMask
	if r < uint64(len(l.slot)) {
		if v := l.slot[r]; v&isDir == 0 {
			return int64(v) * unit
		}
		return 0
	}
	return l.big[r]
}

func (l *Ledger) grow(r uint64) {
	if r >= uint64(len(l.slot)) {
		n := make([]uint32, r+r/32+1024)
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
	v := uint32(min(bytes/unit, isDir-1)) // 特别小的文件存在目录里，不占额外空间
	if v == 0 && r >= uint64(len(l.slot)) {
		return
	}
	l.grow(r)
	if l.slot[r]&isDir != 0 { // 编号原来是个文件夹
		l.DelDir(frn)
	}
	l.slot[r] = v
}

func (l *Ledger) addName(name string) uint32 {
	if off, ok := l.intern[name]; ok { // 扫描时，同名文件夹只存一份名字
		return off
	}
	off := uint32(len(l.names))
	l.names = append(l.names, byte(len(name)), byte(len(name)>>8))
	l.names = append(l.names, name...)
	if l.intern != nil {
		l.intern[name] = off
	}
	return off
}

func (l *Ledger) Dir(frn uint64) (dirEnt, bool) {
	r := frn & recMask
	if r >= bigRec {
		d, ok := l.bigDirs[uint32(r)]
		return d, ok
	}
	if r < uint64(len(l.slot)) && l.slot[r]&isDir != 0 {
		return l.dirs[l.slot[r]&^isDir], true
	}
	return dirEnt{}, false
}

func (l *Ledger) putDir(r uint64, d dirEnt) {
	if r >= bigRec {
		l.bigDirs[uint32(r)] = d
		return
	}
	l.grow(r)
	if v := l.slot[r]; v&isDir != 0 {
		l.dirs[v&^isDir] = d
		return
	}
	var i uint32
	if n := len(l.free); n > 0 {
		i, l.free = l.free[n-1], l.free[:n-1]
		l.dirs[i] = d
	} else {
		i = uint32(len(l.dirs))
		l.dirs = append(l.dirs, d)
	}
	l.slot[r] = isDir | i
}

func (l *Ledger) SetDir(frn, parent uint64, name string) {
	if len(name) < 65536 {
		l.putDir(frn&recMask, dirEnt{uint32(parent & recMask), l.addName(name)})
	}
}

func (l *Ledger) DelDir(frn uint64) {
	r := frn & recMask
	if r >= bigRec {
		delete(l.bigDirs, uint32(r))
	} else if r < uint64(len(l.slot)) && l.slot[r]&isDir != 0 {
		l.free = append(l.free, l.slot[r]&^isDir)
		l.slot[r] = 0
	}
}

func (l *Ledger) DirCount() int { return len(l.dirs) - len(l.free) + len(l.bigDirs) }

func (l *Ledger) dirName(d dirEnt) string {
	n := int(l.names[d.name]) | int(l.names[d.name+1])<<8
	return string(l.names[d.name+2 : int(d.name)+2+n])
}

// 扫描完成后，把多申请的空间还回去
func (l *Ledger) Trim() {
	l.intern = nil
	l.names = append([]byte(nil), l.names...)
	l.dirs = append([]dirEnt(nil), l.dirs...)
	n := len(l.slot)
	for n > 0 && l.slot[n-1] == 0 {
		n--
	}
	l.slot = append(make([]uint32, 0, n+n/64), l.slot[:n]...)
}

func (l *Ledger) Path(parent uint64, name string) string {
	parts := make([]string, 1, 12)
	parts[0] = name
	p, root := parent&recMask, l.root&recMask
	for i := 0; p != root && i < 200; i++ {
		d, ok := l.Dir(p)
		if !ok {
			parts = append(parts, "?")
			break
		}
		parts = append(parts, l.dirName(d))
		p = uint64(d.parent)
	}
	var b strings.Builder
	b.WriteString(l.drive)
	for i := len(parts) - 1; i >= 0; i-- {
		b.WriteByte('\\')
		b.WriteString(parts[i])
	}
	return b.String()
}
