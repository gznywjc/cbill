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
	Rules  int // 归类办法的版本，见 words.go 的 bucketRules
	Root   uint64
	Files  int
	Mark   Mark
	Totals map[string]int64
	Big    map[uint64]int64
	Series []Point
	Events []Event
	Since  int64
	Days   []savedDay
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

const magic = "CBILL007"

func Save(path string, l *Ledger, b *Bill, m Mark) error {
	s := saved{Drive: l.drive, Rules: bucketRules, Root: l.root, Files: l.files, Mark: m, Totals: l.totals, Big: l.big, Series: b.Series, Events: b.Events, Since: b.Since}
	for k, d := range b.Days {
		x := savedDay{Day: k, Free0: d.Free0, Free1: d.Free1, From: d.from, Last: d.last}
		for g, v := range d.G {
			x.G = append(x.G, savedG{g.who, g.bucket, v})
		}
		s.Days = append(s.Days, x)
	}
	meta, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// 文件夹名只写还在用的，顺便把改名留下的空洞挤掉
	// 顺序和总账里的“文件夹”格子一一对应，编号就不用再存一遍
	recs := make([]uint32, 0, len(l.dirs)*2)
	names := make([]byte, 0, len(l.names))
	at := make(map[uint32]uint32, len(l.dirs)/2)
	put1 := func(d dirEnt) {
		off, ok := at[d.name]
		if !ok {
			off = uint32(len(names))
			at[d.name] = off
			names = append(names, l.names[d.name:int(d.name)+2+(int(l.names[d.name])|int(l.names[d.name+1])<<8)]...)
		}
		recs = append(recs, d.parent, off)
	}
	for _, v := range l.slot {
		if v&isDir != 0 {
			put1(l.dirs[v&^isDir])
		}
	}
	tmp := path + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := crc32.NewIEEE()
	bw, _ := flate.NewWriter(f, flate.BestSpeed)
	w := io.MultiWriter(bw, h)
	put := func(p []byte) {
		binary.Write(w, binary.LittleEndian, uint32(len(p)))
		w.Write(p)
	}
	io.WriteString(w, magic)
	put(meta)
	put(asBytes(recs))
	put(names)
	page := make([]uint32, 0, 16384) // 分块写，不为存盘再复制一份总账
	binary.Write(w, binary.LittleEndian, uint32(len(l.slot)))
	for i, v := range l.slot {
		if v&isDir != 0 {
			v = isDir
		}
		if page = append(page, v); len(page) == cap(page) || i == len(l.slot)-1 {
			w.Write(asBytes(page))
			page = page[:0]
		}
	}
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
	get := func(align int) []byte {
		var n uint32
		if err != nil {
			return nil
		}
		if err = binary.Read(r, binary.LittleEndian, &n); err != nil {
			return nil
		}
		if int64(n) > 1<<30 || int(n)%align != 0 {
			err = errors.New("存档损坏")
			return nil
		}
		p := asBytes(make([]uint32, (n+3)/4))[:n]
		_, err = io.ReadFull(r, p)
		return p
	}
	meta, recs, names := get(1), asU32(get(4)), get(1)
	var count uint32
	if err == nil {
		err = binary.Read(r, binary.LittleEndian, &count)
	}
	var slot []uint32
	if err == nil && count <= bigRec*2 {
		slot = make([]uint32, count, int(count)+int(count)/64)
		_, err = io.ReadFull(r, asBytes(slot))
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
	if s.Rules != bucketRules { // 归类的分法变了，每个位置的总数对不上：当成没接上，重新扫一遍，流水照样留着
		s.Mark = Mark{}
	}
	l := NewLedger(s.Drive, s.Root)
	l.files, l.slot, l.names = s.Files, slot, names
	if s.Totals != nil {
		l.totals = s.Totals
	}
	if s.Big != nil {
		l.big = s.Big
	}
	l.dirs = make([]dirEnt, 0, len(recs)/2)
	for i, v := range slot {
		if v&isDir != 0 {
			n := len(l.dirs)
			if n*2+1 >= len(recs) {
				return bad(errors.New("存档损坏"))
			}
			slot[i] = isDir | uint32(n)
			l.dirs = append(l.dirs, dirEnt{recs[n*2], recs[n*2+1]})
		}
	}
	b := NewBill()
	b.Series, b.Events, b.Since = s.Series, s.Events, s.Since
	for _, d := range s.Days {
		x := &Day{G: map[gkey]int64{}, Free0: d.Free0, Free1: d.Free1, from: d.From, last: d.Last}
		for _, g := range d.G {
			x.G[gkey{g.W, g.B}] = g.V
		}
		b.Days[d.Day] = x
	}
	return l, b, s.Mark, nil
}

func asBytes(u []uint32) []byte {
	if len(u) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*4)
}

func asU32(b []byte) []uint32 {
	if len(b) < 4 {
		return nil
	}
	return unsafe.Slice((*uint32)(unsafe.Pointer(&b[0])), len(b)/4)
}
