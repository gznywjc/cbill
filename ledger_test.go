package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPool(t *testing.T) {
	var p pool
	var raw []byte
	check := func(when string) {
		t.Helper()
		if p.Len() != len(raw) {
			t.Fatal(when, p.Len(), len(raw))
		}
		for i := 0; i < 3000; i++ {
			off := rand.Intn(len(raw))
			b := make([]byte, min(rand.Intn(300), len(raw)-off))
			if p.Read(off, b); !bytes.Equal(b, raw[off:off+len(b)]) {
				t.Fatal(when, off, len(b))
			}
		}
		var out bytes.Buffer
		if n, err := p.WriteTo(&out); err != nil || int(n) != len(raw) || !bytes.Equal(out.Bytes(), raw) {
			t.Fatal(when, n, err)
		}
	}
	for i := 0; i < 60000; i++ {
		s := fmt.Appendf(nil, "文件夹 %d-%x", i%700, rand.Uint32())
		raw = append(raw, s...)
		p.Add(s)
		if i == 100 || i == 30000 {
			check("边加边读")
		}
	}
	p.Trim()
	check("整理后")
	raw = append(raw, "新的"...)
	p.Add([]byte("新的"))
	check("整理后又加")
	var q pool
	if err := q.ReadN(bytes.NewReader(raw), len(raw)); err != nil {
		t.Fatal(err)
	}
	p = q
	check("从存档读")
	if q.ReadN(bytes.NewReader(raw), len(raw)+1) == nil {
		t.Fatal("短了没发现")
	}
	p.Read(p.Len()-1, make([]byte, 9)) // 超出范围不能崩
	p.Read(p.Len()+99, make([]byte, 9))
}

// 清点到一半就要问位置，问完接着清点
func TestPathWhileScanning(t *testing.T) {
	l := NewLedger("C:", 5)
	l.intern = map[string]uint32{}
	for i := uint64(100); i < 30000; i++ {
		l.SetDir(i, map[bool]uint64{true: 5, false: i / 2}[i < 200], fmt.Sprint("夹", i%50))
		if i%7000 == 0 {
			if g := l.Path(i, "x"); !strings.HasPrefix(g, `C:\夹`) || !strings.HasSuffix(g, fmt.Sprintf(`\夹%d\x`, i%50)) || strings.Contains(g, "?") {
				t.Fatal(g)
			}
			l.DelDir(i - 1)
		}
	}
	a, b := l.Path(29000, "x"), l.DirCount()
	l.Trim()
	if g := l.Path(29000, "x"); g != a || l.DirCount() != b || b != 29900-4 || l.names.Len() > 1000 {
		t.Fatal(a, g, b, l.DirCount(), l.names.Len())
	}
}

// 随便折腾一阵，和一本最笨的账对照，每一步都要一样
func TestLedgerAgainstPlain(t *testing.T) {
	type ent struct {
		up   uint64
		name string
	}
	l, size, dir := NewLedger("C:", 5), map[uint64]int64{}, map[uint64]ent{}
	r := rand.New(rand.NewSource(7))
	path := func(p uint64) string {
		s := ""
		for i := 0; p != 5; i++ {
			d, ok := dir[p]
			if !ok || i > 200 {
				return `C:\?` + s
			}
			s, p = `\`+d.name+s, d.up
		}
		return "C:" + s
	}
	f := filepath.Join(t.TempDir(), "l")
	for i := 0; i < 60000; i++ {
		id := uint64(100 + r.Intn(9000))
		full := id | uint64(r.Intn(9))<<48
		switch k := r.Intn(100); {
		case k < 45:
			n := r.Int63n(1 << uint(12+r.Intn(24)))
			l.Set(full, n)
			delete(dir, id)
			size[id] = n - n%unit
		case k < 75: // 上级的编号总比自己小，不会绕圈
			up := uint64(5)
			if id > 200 && r.Intn(3) > 0 {
				up = 100 + uint64(r.Intn(int(id-100)))
			}
			n := fmt.Sprintf("名字%d", r.Intn(4000))
			l.SetDir(full, up|uint64(r.Intn(9))<<48, n)
			delete(size, id)
			dir[id] = ent{up, n}
		case k < 85:
			if _, ok := dir[id]; ok {
				l.DelDir(full)
				delete(dir, id)
			}
		case k < 99:
			if g := l.Get(id); g != size[id] {
				t.Fatal(i, "大小", id, g, size[id])
			}
			if g, w := l.Path(id, "x"), path(id)+`\x`; g != w && !strings.Contains(w, "?") {
				t.Fatal(i, "位置", id, g, w)
			}
		case i%7 == 0:
			l.Trim()
		case i%7 == 1:
			l.Tidy()
		case i%35 == 2:
			if err := Save(f, l, NewBill(), Mark{}); err != nil {
				t.Fatal(err)
			}
			var err error
			if l, _, _, err = Load(f); err != nil {
				t.Fatal(i, err)
			}
		}
		if i%5000 == 0 && l.DirCount() != len(dir) {
			t.Fatal(i, "个数", l.DirCount(), len(dir))
		}
	}
	l.Trim()
	if n := l.names.Len(); n > len(dir)*20 {
		t.Fatal("旧名字没丢掉", n, len(dir))
	}
	for id := range dir {
		if g, w := l.Path(id, "x"), path(id)+`\x`; g != w && !strings.Contains(w, "?") {
			t.Fatal(id, g, w)
		}
	}
}

// 0.9.5 和更早的版本写的存档：照原来的写法造一份，要一字不差地读回来
func TestOldArchive(t *testing.T) {
	type d struct {
		up   uint32
		name string
	}
	dirs, slot := map[uint32]d{}, make([]uint32, 40000)
	var recs []uint32
	var names []byte
	at := map[string]uint32{}
	for r := range slot {
		if r%5 == 0 && r > 0 {
			x := d{uint32(r / 5), fmt.Sprintf("老文件夹 %d", r%3000)}
			if r < 30 {
				x.up = 5
			}
			dirs[uint32(r)] = x
			off, ok := at[x.name]
			if !ok {
				off = uint32(len(names))
				at[x.name] = off
				names = append(append(names, byte(len(x.name)), byte(len(x.name)>>8)), x.name...)
			}
			recs = append(recs, x.up, off)
			slot[r] = 1 << 31
		} else {
			slot[r] = uint32(rand.Int63n(1 << uint(1+rand.Intn(26))))
		}
	}
	write := func(slot, recs []uint32, names []byte) string {
		meta, _ := json.Marshal(map[string]any{"Drive": "C:", "Root": 5, "Cut": cut, "Files": 77, "Mark": Mark{3, 4}, "Totals": map[string]int64{`~\Downloads\`: 9}, "Big": map[uint64]int64{1 << 40: 8 * mb}, "Days": []savedDay{{Day: 20261224, G: []savedG{{"msedgewebview2.exe", `~\Downloads\`, 5}}}}})
		var out bytes.Buffer
		h := crc32.NewIEEE()
		z, _ := flate.NewWriter(&out, flate.BestSpeed)
		w := io.MultiWriter(z, h)
		io.WriteString(w, "CBILL007")
		for _, p := range [][]byte{meta, asBytes(recs), names} {
			binary.Write(w, binary.LittleEndian, uint32(len(p)))
			w.Write(p)
		}
		binary.Write(w, binary.LittleEndian, uint32(len(slot)))
		w.Write(asBytes(slot))
		binary.Write(z, binary.LittleEndian, h.Sum32())
		z.Close()
		f := filepath.Join(t.TempDir(), "old.bin")
		os.WriteFile(f, out.Bytes(), 0o600)
		return f
	}
	f := write(slot, recs, names)
	for _, again := range []bool{false, true} { // 第二遍：新版再存一次，读回来还得一样
		l, b, m, err := Load(f)
		if err != nil || m != (Mark{3, 4}) || l.files != 77 || l.totals[`~\Downloads\`] != 9 || l.Get(1<<40) != 8*mb || b.Days[20261224].G[gkey{"msedgewebview2.exe", `~\Downloads\`}] != 5 {
			t.Fatal(again, err, m)
		}
		if l.DirCount() != len(dirs) {
			t.Fatal(l.DirCount(), len(dirs))
		}
		for r, v := range slot {
			if v>>31 == 0 && l.Get(uint64(r)) != int64(v)*unit {
				t.Fatal(again, r, l.Get(uint64(r)), v)
			}
			if x, ok := dirs[uint32(r)]; ok {
				if e, ok := l.Dir(uint64(r)); !ok || e.parent != x.up || string(l.names.Name(e.name)) != x.name {
					t.Fatal(again, r, e)
				}
			}
		}
		if again {
			break
		}
		if err := Save(f, l, b, m); err != nil {
			t.Fatal(err)
		}
		// 新版写的，旧版的读法也要能读：退回旧版不用重新扫描
		raw, _ := os.ReadFile(f)
		z := flate.NewReader(bytes.NewReader(raw))
		all, _ := io.ReadAll(z)
		p := all[8:]
		next := func(k int) []byte {
			n := int(binary.LittleEndian.Uint32(p)) * k
			x := p[4 : 4+n]
			p = p[4+n:]
			return x
		}
		next(1)
		gr, gn, gs := next(1), next(1), next(4)
		if string(all[:8]) != "CBILL007" || len(gr) != len(recs)*4 || !bytes.Equal(gn, names) || !bytes.Equal(gr, asBytes(recs)) || !bytes.Equal(gs, asBytes(slot)) || len(p) != 4 {
			t.Fatal("存档的样子变了", len(gr), len(gn), len(gs), len(p))
		}
	}
	for _, bad := range []string{write(slot, recs[2:], names), write(slot, append([]uint32{1, 1 << 30}, recs[2:]...), names)} { // 校验对、内容不对的
		if _, _, _, err := Load(bad); err == nil {
			t.Fatal("坏存档没被发现")
		}
	}
}
