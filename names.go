package main

import (
	"bytes"
	"compress/flate"
	"io"
)

// 文件夹的名字，几十万个，加起来有十来 MB，绝大多数一整天都用不到一次。
// 所以按 4 KB 一块压缩着放，用到哪块解开哪块，最近用过的几块留着。
// 位置照原文算：第几个字节就是第几个字节，和存档里的完全一样。

const (
	nameBlock = 4 << 10
	nameTail  = 32 * nameBlock // 新加的名字先不压缩，它们马上还要用
)

type pool struct {
	data []byte   // 压缩后的各块，首尾相接
	ends []uint32 // 每一块到哪里结束
	tail []byte   // 还没压缩的
	raw  bool     // 先都不压缩

	hot  [16]hotBlock // 最近解开的几块
	tick uint32
	r    io.ReadCloser
	src  bytes.Reader
	w    *flate.Writer
	out  bytes.Buffer
}

type hotBlock struct {
	no   int // 第几块，从 1 数起
	used uint32
	b    []byte
}

func (p *pool) packed() int { return len(p.ends) * nameBlock }

func (p *pool) Len() int { return p.packed() + len(p.tail) }

func (p *pool) Add(s []byte) {
	p.tail = append(p.tail, s...)
	if !p.raw && len(p.tail) >= nameTail+nameBlock {
		p.pack(nameTail / 2)
	}
}

// 把攒下的压缩起来，最后不满一块的、以及 keep 个字节留着不动
func (p *pool) pack(keep int) {
	n := (len(p.tail) - keep) / nameBlock
	if n <= 0 {
		return
	}
	if p.w == nil {
		p.w, _ = flate.NewWriter(&p.out, 6)
	}
	for i := 0; i < n; i++ {
		p.out.Reset()
		p.w.Reset(&p.out)
		p.w.Write(p.tail[i*nameBlock : (i+1)*nameBlock])
		p.w.Close()
		p.data = append(p.data, p.out.Bytes()...)
		p.ends = append(p.ends, uint32(len(p.data)))
	}
	p.tail = append([]byte(nil), p.tail[n*nameBlock:]...)
}

// 收拾干净：能压缩的都压缩，多申请的还回去
func (p *pool) Trim() {
	p.pack(0)
	p.data = append([]byte(nil), p.data...)
	p.ends = append([]uint32(nil), p.ends...)
	p.w, p.out = nil, bytes.Buffer{}
}

func (p *pool) block(i int) []byte {
	p.tick++
	old := &p.hot[0]
	for k := range p.hot {
		h := &p.hot[k]
		if h.no == i+1 {
			h.used = p.tick
			return h.b
		}
		if h.used < old.used {
			old = h
		}
	}
	from := uint32(0)
	if i > 0 {
		from = p.ends[i-1]
	}
	p.src.Reset(p.data[from:p.ends[i]])
	if p.r == nil {
		p.r = flate.NewReader(&p.src)
	} else {
		p.r.(flate.Resetter).Reset(&p.src, nil)
	}
	if old.b == nil {
		old.b = make([]byte, nameBlock)
	}
	old.no, old.used = i+1, p.tick
	io.ReadFull(p.r, old.b)
	return old.b
}

// Read 从 off 开始取 len(b) 个字节；超出范围的留空
func (p *pool) Read(off int, b []byte) {
	for len(b) > 0 && off < p.Len() {
		var n int
		if i := off / nameBlock; i < len(p.ends) {
			n = copy(b, p.block(i)[off%nameBlock:])
		} else {
			n = copy(b, p.tail[off-p.packed():])
		}
		b, off = b[n:], off+n
	}
}

// Name 取出一个名字：长度 2 字节 + 内容
func (p *pool) Name(off uint32) []byte {
	var h [2]byte
	p.Read(int(off), h[:])
	b := make([]byte, int(h[0])|int(h[1])<<8)
	p.Read(int(off)+2, b)
	return b
}

// 按原文写出去
func (p *pool) WriteTo(w io.Writer) (n int64, err error) {
	for i := range p.ends {
		if _, err = w.Write(p.block(i)); err != nil {
			return
		}
	}
	_, err = w.Write(p.tail)
	return int64(p.Len()), err
}

// 读进来，边读边压缩，不用先把原文整个放进内存
func (p *pool) ReadN(r io.Reader, n int) error {
	for n > 0 {
		b := make([]byte, min(n, nameBlock))
		if _, err := io.ReadFull(r, b); err != nil {
			return err
		}
		p.tail = append(p.tail, b...)
		p.pack(0)
		n -= len(b)
	}
	return nil
}
