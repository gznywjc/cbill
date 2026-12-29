package main

import (
	"bufio"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"unsafe"
)

// 存盘：下次开机接着记，不用重新扫描。
// 总账和流水存在同一个文件里，要么都是新的，要么都是旧的，不会记重。

type Mark struct {
	Usn int64
	ID  uint64
}

type saved struct {
	Drive  string
	Root   uint64
	Files  int
	Mark   Mark
	Totals map[string]int64
	Big    map[uint64]int64
	Series []Point
	Events []Event
	Since  int64
	Days   []savedDay
	Cut    int
	Wait   []waiting `json:",omitempty"`
}

type savedDay struct {
	Day          int
	Free0, Free1 int64
	From, Last   int64
	G            []savedG
}

type savedG struct {
	W, B string
	V    int64
}

const (
	magic = "CBILL007"
	isDir = 1 << 31 // 存档里的一格：文件夹
)

// 位置的归类方法（Bucket）改了就加一：旧总账的分类对不上新的，要重新扫一遍，流水照样留着
var cut = 1

// 别的盘归类的办法另外写（words_far.go），改了只重新清点它们，C 盘不动
var cutFar = 1

func cutOf(drive string) int {
	if isFar(drive) {
		return cutFar
	}
	return cut
}

func Save(path string, l *Ledger, b *Bill, m Mark) error {
	s := saved{Drive: l.drive, Root: l.root, Files: l.files, Mark: m, Totals: l.totals, Big: l.big, Series: b.Series, Events: b.Events, Since: b.Since, Cut: cutOf(l.drive), Wait: l.wait}
	s.Days = b.saved()
	meta, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := crc32.NewIEEE()
	bw, _ := flate.NewWriter(f, flate.BestSpeed)
	w := io.MultiWriter(bw, h)
	io.WriteString(w, magic)
	binary.Write(w, binary.LittleEndian, uint32(len(meta)))
	w.Write(meta)
	// 全都分块写，不为存盘再复制一份总账
	page := make([]uint32, 0, 16384)
	flush := func(least int) {
		if len(page) > least {
			w.Write(asBytes(page))
			page = page[:0]
		}
	}
	// 文件夹的顺序和总账里的“文件夹”格子一一对应，编号就不用再存一遍
	n := 0
	for _, v := range l.slot {
		if v == dirSlot {
			n++
		}
	}
	binary.Write(w, binary.LittleEndian, uint32(n*8))
	l.eachDir(func(_ uint32, d *dirEnt) {
		page = append(page, d.parent, d.name)
		flush(cap(page) - 2)
	})
	flush(0)
	binary.Write(w, binary.LittleEndian, uint32(l.names.Len()))
	l.names.WriteTo(w)
	binary.Write(w, binary.LittleEndian, uint32(len(l.slot)))
	for r, v := range l.slot {
		x := uint32(v)
		switch v {
		case dirSlot:
			x = isDir
		case hugeSlot:
			x = uint32(min(l.huge[uint32(r)], isDir-1))
		}
		page = append(page, x)
		flush(cap(page) - 1)
	}
	flush(0)
	binary.Write(bw, binary.LittleEndian, h.Sum32())
	err = errors.Join(bw.Close(), f.Close())
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func Load(path string) (*Ledger, *Bill, Mark, error) {
	bad := func(err error) (*Ledger, *Bill, Mark, error) { return nil, nil, Mark{}, err }
	f, err := os.Open(path)
	if err != nil {
		return bad(err)
	}
	defer f.Close()
	h := crc32.NewIEEE()
	br := bufio.NewReaderSize(flate.NewReader(bufio.NewReaderSize(f, 1<<16)), 1<<16)
	r := io.TeeReader(br, h)
	head := make([]byte, len(magic))
	if _, err := io.ReadFull(r, head); err != nil || string(head) != magic {
		return bad(errors.New("存档版本不对"))
	}
	size := func(most uint32, align int) (n uint32) {
		if err == nil {
			err = binary.Read(r, binary.LittleEndian, &n)
		}
		if err == nil && (n > most || int(n)%align != 0) {
			err = errors.New("存档损坏")
		}
		if err != nil {
			return 0
		}
		return n
	}
	read := func(p []byte) {
		if err == nil {
			_, err = io.ReadFull(r, p)
		}
	}
	meta := make([]byte, size(1<<30, 1))
	read(meta)
	dirs := make([]dirEnt, size(1<<30, 8)/8)
	read(asBytes(dirs))
	var names pool
	if n := size(1<<30, 1); err == nil {
		err = names.ReadN(r, int(n))
	}
	// 存档里每格 4 个字节，读进来换成紧凑的样子
	count := size(bigRec*2, 1)
	slot, has, huge := make([]uint16, count, int(count)+int(count)/64), make([]uint64, (int(count)+63)/64), map[uint32]int64{}
	page, found := make([]uint32, 16384), 0
	for at := 0; at < len(slot) && err == nil; at += len(page) {
		page = page[:min(len(page), len(slot)-at)]
		read(asBytes(page))
		for i, v := range page {
			switch k := at + i; {
			case v&isDir != 0:
				slot[k] = dirSlot
				has[k/64] |= 1 << (k % 64)
				found++
			case v >= hugeSlot:
				slot[k], huge[uint32(k)] = hugeSlot, int64(v)
			default:
				slot[k] = uint16(v)
			}
		}
	}
	if err == nil && found != len(dirs) {
		err = errors.New("存档损坏")
	}
	for _, d := range dirs {
		if int(d.name)+2 > names.Len() {
			err = errors.New("存档损坏")
		}
	}
	if err != nil {
		return bad(err)
	}
	want := h.Sum32()
	var sum uint32
	if err := binary.Read(br, binary.LittleEndian, &sum); err != nil || sum != want {
		return bad(errors.New("存档校验不对"))
	}
	var s saved
	if err := json.Unmarshal(meta, &s); err != nil {
		return bad(err)
	}
	l := NewLedger(s.Drive, s.Root)
	l.files, l.slot, l.huge, l.names = s.Files, slot, huge, names
	if s.Totals != nil {
		l.totals = s.Totals
	}
	if s.Big != nil {
		l.big = s.Big
	}
	l.adopt(dirs, has)
	l.squeeze()
	l.names.Trim()
	l.keep = l.names.Len()
	b := NewBill()
	b.Series, b.Events, b.Since = s.Series, s.Events, s.Since
	b.restore(s.Days)
	l.wait = s.Wait
	if s.Cut != cutOf(s.Drive) {
		return nil, b, Mark{}, errors.New("归类方法变了，要重新扫描")
	}
	return l, b, s.Mark, nil
}

func (b *Bill) saved() (out []savedDay) {
	for k, d := range b.Days {
		x := savedDay{Day: k, Free0: d.Free0, Free1: d.Free1, From: d.from, Last: d.last}
		for g, v := range d.G {
			x.G = append(x.G, savedG{g.who, g.bucket, v})
		}
		out = append(out, x)
	}
	return
}

func (b *Bill) restore(days []savedDay) {
	for _, d := range days {
		x := &Day{G: map[gkey]int64{}, Free0: d.Free0, Free1: d.Free1, from: d.From, last: d.Last}
		for _, g := range d.G {
			x.G[gkey{g.W, g.B}] = g.V
		}
		b.Days[d.Day] = x
	}
}

func asBytes[T uint32 | dirEnt](u []T) []byte {
	if len(u) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*int(unsafe.Sizeof(u[0])))
}

// 盘符变了（D 盘变成 E 盘）：盘还是那个盘，把记着的位置都换成新的盘符
func relabel(l *Ledger, b *Bill, to string) {
	from := l.drive
	if from == to || from == "" {
		return
	}
	fix := func(s string) string {
		if rest, ok := strings.CutPrefix(s, from); ok {
			return to + rest
		}
		return s
	}
	totals := make(map[string]int64, len(l.totals))
	for k, v := range l.totals {
		totals[fix(k)] += v
	}
	l.drive, l.totals = to, totals
	clear(l.paths)
	for _, d := range b.Days {
		g := make(map[gkey]int64, len(d.G))
		for k, v := range d.G {
			g[gkey{k.who, fix(k.bucket)}] += v
		}
		d.G = g
	}
	for i := range b.Events {
		b.Events[i].Bucket = fix(b.Events[i].Bucket)
	}
	for i := range l.wait {
		l.wait[i].P = fix(l.wait[i].P)
	}
}
