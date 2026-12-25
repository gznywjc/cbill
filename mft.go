package main

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"unicode/utf16"
)

// 第一次清点，直接按顺序读一遍 NTFS 的总目录（$MFT）。
// 一个个文件夹打开看，在机械硬盘上要来回寻道，几十万个文件夹得十来分钟；
// 总目录是连着放的，从头读到尾，一两百万个文件也就几秒到几十秒。只读，不改盘上任何东西。
// 哪里和预想的不一样就报错，由调用的人换回老办法。

const (
	mftRoot   = 5  // 根目录
	mftExtend = 11 // $Extend，里面是文件系统自己的东西
	mftFirst  = 24 // 前面这些编号留给文件系统自己
	noBucket  = ^uint32(0)

	spareParts = `C:\Windows\WinSxS\`
)

type mftRun struct{ vcn, lcn, n int64 }

type mft struct {
	vol     io.ReaderAt
	cluster int64
	rec     int64 // 每条记录多长
	runs    []mftRun
}

func openMFT(vol io.ReaderAt) (*mft, error) {
	b := make([]byte, 4096)
	if _, err := vol.ReadAt(b, 0); err != nil {
		return nil, err
	}
	if string(b[3:11]) != "NTFS    " {
		return nil, errors.New("不是 NTFS")
	}
	size := func(v byte, unit int64) int64 {
		if v > 0x80 {
			return 1 << (256 - int(v))
		}
		return int64(v) * unit
	}
	sector := int64(binary.LittleEndian.Uint16(b[11:]))
	m := &mft{vol: vol, cluster: size(b[13], sector)}
	m.rec = size(b[64], m.cluster)
	if sector < 256 || m.cluster < 512 || m.cluster > 2<<20 || m.rec < 512 || m.rec > 65536 || m.rec%512 != 0 {
		return nil, errors.New("盘的参数不认识")
	}
	// 总目录的第 0 条记录写着总目录自己放在哪
	first := make([]byte, max(m.rec, 4096))
	if _, err := vol.ReadAt(first, int64(binary.LittleEndian.Uint64(b[48:]))*m.cluster); err != nil {
		return nil, err
	}
	r := first[:m.rec]
	if !fixup(r) {
		return nil, errors.New("总目录的第一条记录是坏的")
	}
	var more []uint64 // 总目录太碎时，后面的位置写在别的记录里
	bad := attrs(r, func(kind uint32, a []byte) {
		if kind == 0x80 && a[9] == 0 && a[8] == 1 {
			m.add(a)
		}
	})
	if bad || len(m.runs) == 0 {
		return nil, errors.New("找不到总目录放在哪")
	}
	attrs(r, func(kind uint32, a []byte) {
		if kind != 0x20 {
			return
		}
		l := m.value(a)
		for len(l) >= 26 {
			n := int(binary.LittleEndian.Uint16(l[4:]))
			if n < 26 || n > len(l) {
				bad = true
				return
			}
			if ref := binary.LittleEndian.Uint64(l[16:]) & recMask; binary.LittleEndian.Uint32(l) == 0x80 && l[6] == 0 && ref != 0 {
				more = append(more, ref)
			}
			l = l[n:]
		}
	})
	for _, ref := range more {
		if r := m.record(int64(ref)); r == nil {
			bad = true
		} else if attrs(r, func(kind uint32, a []byte) {
			if kind == 0x80 && a[9] == 0 && a[8] == 1 {
				m.add(a)
			}
		}) {
			bad = true
		}
	}
	var at int64
	for _, x := range m.runs { // 要能头尾相接
		if x.vcn != at || x.lcn <= 0 {
			bad = true
		}
		at = x.vcn + x.n
	}
	if bad {
		return nil, errors.New("总目录的位置对不上")
	}
	return m, nil
}

func (m *mft) add(a []byte) {
	l, _ := runList(a)
	m.runs = append(m.runs, l...)
}

// 每个扇区末尾两个字节被换成了校验号，读出来要先换回去；对不上说明这条正写到一半
func fixup(r []byte) bool {
	if string(r[:4]) != "FILE" {
		return false
	}
	off, n := int(binary.LittleEndian.Uint16(r[4:])), int(binary.LittleEndian.Uint16(r[6:]))
	if n < 2 || off+n*2 > len(r) || (n-1)*512 > len(r) {
		return false
	}
	for i := 1; i < n; i++ {
		end := i*512 - 2
		if r[end] != r[off] || r[end+1] != r[off+1] {
			return false
		}
		copy(r[end:end+2], r[off+i*2:])
	}
	return true
}

// 挨个看一条记录里的属性，结构不对就返回 true
func attrs(r []byte, f func(kind uint32, a []byte)) (bad bool) {
	at := int(binary.LittleEndian.Uint16(r[20:]))
	for at+8 <= len(r) {
		kind := binary.LittleEndian.Uint32(r[at:])
		if kind == 0xffffffff {
			return false
		}
		n := int(binary.LittleEndian.Uint32(r[at+4:]))
		if n < 24 || n%8 != 0 || at+n > len(r) || r[at+8] == 1 && n < 64 {
			return true
		}
		f(kind, r[at:at+n])
		at += n
	}
	return true
}

// 属性的内容，存在记录里的那种
func inside(a []byte) []byte {
	n, off := int(binary.LittleEndian.Uint32(a[16:])), int(binary.LittleEndian.Uint16(a[20:]))
	if a[8] != 0 || off+n > len(a) || n < 0 {
		return nil
	}
	return a[off : off+n]
}

func (m *mft) value(a []byte) []byte {
	if a[8] == 0 {
		return inside(a)
	}
	l, ok := runList(a)
	n := int64(binary.LittleEndian.Uint64(a[48:]))
	if !ok || n > 1<<20 {
		return nil
	}
	var out []byte
	for _, x := range l {
		b := make([]byte, x.n*m.cluster)
		if x.lcn <= 0 {
			return nil
		}
		if _, err := m.vol.ReadAt(b, x.lcn*m.cluster); err != nil {
			return nil
		}
		out = append(out, b...)
	}
	return out[:min(int64(len(out)), n)]
}

func runList(a []byte) (out []mftRun, ok bool) {
	vcn, lcn := int64(binary.LittleEndian.Uint64(a[16:])), int64(0)
	off := int(binary.LittleEndian.Uint16(a[32:]))
	for off < len(a) && a[off] != 0 {
		nl, no := int(a[off]&15), int(a[off]>>4)
		off++
		if nl == 0 || nl > 8 || no > 8 || off+nl+no > len(a) {
			return out, false
		}
		num := func(b []byte, signed bool) (v int64) {
			for i := len(b) - 1; i >= 0; i-- {
				v = v<<8 | int64(b[i])
			}
			if signed && len(b) > 0 && len(b) < 8 && b[len(b)-1]&0x80 != 0 {
				v -= 1 << (8 * len(b))
			}
			return
		}
		n := num(a[off:off+nl], false)
		if n <= 0 {
			return out, false
		}
		x := mftRun{vcn, -1, n}
		if no > 0 {
			lcn += num(a[off+nl:off+nl+no], true)
			x.lcn = lcn
		}
		out = append(out, x)
		vcn, off = vcn+n, off+nl+no
	}
	return out, true
}

// 按编号读一条
func (m *mft) record(i int64) []byte {
	at := i * m.rec
	for _, x := range m.runs {
		if lo := x.vcn * m.cluster; at >= lo && at+m.rec <= lo+x.n*m.cluster {
			b := make([]byte, max(m.rec, 4096)) // 直接读盘，位置和长度都要凑整
			where := x.lcn*m.cluster + at - lo
			skip := where % 4096
			if skip+m.rec > 4096 {
				b = make([]byte, m.rec+skip)
			}
			if _, err := m.vol.ReadAt(b, where-skip); err != nil {
				return nil
			}
			if r := b[skip : skip+m.rec]; fixup(r) {
				return r
			}
			return nil
		}
	}
	return nil
}

// 从头到尾每条都看一遍
func (m *mft) each(f func(i uint32, r []byte)) error {
	last := m.runs[len(m.runs)-1]
	step := max(1<<20, m.rec)
	buf := make([]byte, step)
	have, i := 0, uint32(0)
	for _, x := range m.runs {
		for at, end := x.lcn*m.cluster, (x.lcn+x.n)*m.cluster; at < end; {
			n := min(int64(step)-int64(have), end-at)
			if _, err := m.vol.ReadAt(buf[have:have+int(n)], at); err != nil {
				return err
			}
			at, have = at+n, have+int(n)
			if have < int(m.rec) || have < int(step) && (at < end || x != last) && have%int(m.rec) != 0 {
				continue // 一条记录可能跨在两段里
			}
			done := have / int(m.rec) * int(m.rec)
			for o := 0; o < done; o, i = o+int(m.rec), i+1 {
				if r := buf[o : o+int(m.rec)]; fixup(r) {
					f(i, r)
				}
			}
			have = copy(buf, buf[done:have])
		}
	}
	return nil
}

func utf16Text(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return string(utf16.Decode(u))
}

// scanMFT 清点整个盘，结果和一个个文件夹走一遍一样
func scanMFT(vol io.ReaderAt, drive string, tick func(files int)) (*Ledger, error) {
	m, err := openMFT(vol)
	if err != nil {
		return nil, err
	}
	var count int64
	for _, x := range m.runs {
		count += x.n * m.cluster / m.rec
	}
	if count >= bigRec {
		return nil, errors.New("文件太多")
	}
	const folder, live = 1 << 31, 1 << 30 // 和上级文件夹的编号放在一起
	up := make([]uint32, count)
	size := make([]uint32, count) // 单位 4 KB
	led := NewLedger(drive, mftRoot)
	led.intern = map[string]uint32{}
	type named struct {
		up   uint32
		name string
	}
	tops, late := map[uint32]string{}, map[uint32]named{} // 直接放在盘根目录下的；名字写在别处的
	alts := map[uint32][]uint32{}                         // 同一个文件还放在哪几个文件夹里（硬链接）
	seen, files, broken := 0, 0, 0
	put := func(i, parent uint32, name string) {
		up[i] |= parent | live
		if up[i]&folder != 0 {
			led.SetDir(uint64(i), uint64(parent), name)
		} else if parent == mftRoot {
			tops[i] = name
		}
	}
	err = m.each(func(i uint32, r []byte) {
		flags := binary.LittleEndian.Uint16(r[22:])
		if flags&1 == 0 || int64(i) >= count {
			return
		}
		base := binary.LittleEndian.Uint64(r[32:]) & recMask
		if i == mftRoot && base == 0 {
			led.root = uint64(binary.LittleEndian.Uint16(r[16:]))<<48 | mftRoot
		}
		at := i // 放不下的部分写在另外的记录里，要算回本来的文件头上
		if base != 0 {
			if base >= uint64(count) {
				return
			}
			at = uint32(base)
		}
		if at < mftFirst {
			return
		}
		if base == 0 {
			if flags&2 != 0 {
				up[i] |= folder
			} else if seen++; seen%20000 == 0 {
				tick(seen)
			}
		}
		var parent uint32
		var name []byte
		if attrs(r, func(kind uint32, a []byte) {
			switch kind {
			case 0x30:
				v := inside(a)
				if len(v) < 66 || v[65] == 2 || len(v) < 66+int(v[64])*2 { // 2 是给老程序看的短名字
					return
				}
				if p := binary.LittleEndian.Uint64(v) & recMask; p < uint64(count) {
					if parent == 0 {
						parent, name = uint32(p), v[66:66+int(v[64])*2]
					} else if uint32(p) != parent && len(alts[at]) < 8 {
						alts[at] = append(alts[at], uint32(p))
					}
				}
			case 0x80:
				if a[8] == 0 || binary.LittleEndian.Uint64(a[16:]) != 0 { // 小得存在记录里，不另占地方；后续片段的大小已经算在第一段里
					return
				}
				if n := int(a[9]); n != 0 { // 系统自己压缩过的文件，真正的内容在这个名字下
					o := int(binary.LittleEndian.Uint16(a[10:]))
					if n != 17 || o+34 > len(a) || utf16Text(a[o:o+34]) != "WofCompressedData" {
						return
					}
				}
				n := binary.LittleEndian.Uint64(a[40:])
				if binary.LittleEndian.Uint16(a[34:]) != 0 && len(a) >= 72 { // 压缩的、中间有空洞的，真正占的写在后面
					n = binary.LittleEndian.Uint64(a[64:])
				}
				size[at] += uint32(min(n/unit, 1<<30))
			}
		}) {
			broken++
		}
		switch {
		case parent == 0:
		case base == 0:
			put(i, parent, utf16Text(name))
		default:
			if x, ok := late[at]; ok && x.up != parent && len(alts[at]) < 8 {
				alts[at] = append(alts[at], x.up)
			}
			late[at] = named{parent, utf16Text(name)}
		}
	})
	if err != nil {
		return nil, err
	}
	for i, x := range late {
		if up[i]&live == 0 && (up[i]&folder != 0 || size[i] > 0) {
			put(i, x.up, x.name)
		} else if up[i]&folder == 0 && up[i]&^live != x.up { // 文件头里已经有名字了，这是它的另一个名字
			alts[i] = append(alts[i], x.up)
		}
	}
	if broken > seen/100 {
		return nil, errors.New("读不懂的记录太多")
	}

	// 每个文件夹归到哪一类：从上往下，太深的跟着上一层
	names, index := []string{}, map[string]uint32{}
	intern := func(s string) uint32 {
		k, ok := index[s]
		if !ok {
			k = uint32(len(names))
			names, index[s] = append(names, s), k
		}
		return k
	}
	kind := make([]uint32, count) // 0 还没算；否则是序号加一
	deep := make([]uint8, count)
	kind[mftRoot], kind[mftExtend] = 1, noBucket
	intern("")
	var stack []uint32
	place := func(d uint32) uint32 {
		stack = stack[:0]
		for kind[d] == 0 {
			if up[d]&(live|folder) != live|folder || len(stack) > 1000 { // 上级已经没了，或者绕成了圈
				kind[d] = noBucket
				break
			}
			stack = append(stack, d)
			d = up[d] &^ (live | folder)
		}
		for i := len(stack) - 1; i >= 0; i-- {
			c := stack[i]
			switch p := kind[d]; {
			case p == noBucket:
				kind[c] = noBucket
			default:
				deep[c] = min(deep[d]+1, 250)
				if kind[c] = p; follow(int(deep[c]), names[p-1]) {
					kind[c] = 1 + intern(Bucket(led.Path(uint64(c), "x")))
				}
			}
			d = c
		}
		return kind[d]
	}
	sums := make([]int64, 0, 4096)
	for i := uint32(mftFirst); int64(i) < count; i++ {
		if up[i]&live == 0 {
			continue
		}
		if up[i]&folder != 0 {
			if place(i) == noBucket { // 文件系统自己的，或者上级没了
				led.DelDir(uint64(i))
			}
			continue
		}
		p := up[i] &^ live
		k := place(p)
		if k == noBucket {
			continue
		}
		if files++; size[i] == 0 {
			continue
		}
		// 系统文件同时放在 WinSxS 和它真正的位置，算在真正的位置上；这样 WinSxS 里剩下的才是换下来的旧东西
		if l := alts[i]; l != nil && strings.HasPrefix(names[k-1], spareParts) {
			for _, q := range l {
				if o := place(q); o != noBucket && q != mftRoot && !strings.HasPrefix(names[o-1], spareParts) {
					k = o
					break
				}
			}
		}
		if p == mftRoot {
			k = 1 + intern(Bucket(drive+`\`+tops[i]))
		}
		n := int64(size[i]) * unit
		led.Set(uint64(i), n)
		for len(sums) < len(names) {
			sums = append(sums, 0)
		}
		sums[k-1] += n
	}
	for i, n := range sums {
		if n != 0 {
			led.totals[names[i]] += n
		}
	}
	led.files = files
	led.Trim()
	return led, nil
}

// 第几层的文件夹还要自己归类。再深的，和上一层一样；除非里面还有要单独记的缓存
func follow(depth int, above string) bool { return depth <= 7 || hasDeeper(above) }
