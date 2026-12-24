package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 搬家的自测：只在给它的那个新建的测试文件夹里自己造文件，在真的文件系统上完整走一遍。
// 有别的硬盘时，再到那边建一个 cbill_test 文件夹跨盘走一遍，结束清掉。

// 能在指定的动作上停掉（当作断电），或顺手做点别的
type testDisk struct {
	*winDisk
	drive string
	op    func(name, path string)
}

func (d *testDisk) hit(name, path string) {
	if d.op != nil {
		d.op(name, path)
	}
}
func (d *testDisk) Drives() []MoveDrive {
	n, _ := freeBytes(d.drive + `\`)
	return []MoveDrive{{Name: "X", Label: "测试", Free: n, Total: n}}
}
func (d *testDisk) Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) error {
	d.hit("copy", from)
	return d.winDisk.Copy(from, to, e, top, private, tick)
}
func (d *testDisk) Rename(p, name string) error { d.hit("rename", p); return d.winDisk.Rename(p, name) }
func (d *testDisk) Link(p, to string) error     { d.hit("link", p); return d.winDisk.Link(p, to) }
func (d *testDisk) Drop(p string, dir bool) error {
	d.hit("drop", p)
	return d.winDisk.Drop(p, dir)
}

type stopHere struct{}

type moveTest struct {
	dir, home, into string
	wine            bool
	tell            func(bool, string)
	at              time.Time
	seed            *rand.Rand
}

func inWine() bool { return ntdll.NewProc("wine_get_version").Find() == nil }

// moveTests 完整走一遍，每一项过没过随时告诉 tell。dir 必须是自测自己新建的、在 C 盘上的文件夹
func moveTests(dir string, tell func(bool, string)) {
	os.MkdirAll(dir, 0o755)
	dir = longName(dir)
	t := &moveTest{dir: dir, home: dir + `\假装这里是用户的 主文件夹`, into: dir + `\另 盘`, wine: inWine(), seed: rand.New(rand.NewSource(1)), tell: tell, at: time.Now()}
	t.all("同一块盘")
	for _, d := range newWinDisk(dir).Drives() {
		far := d.Name + `:\cbill_test`
		if _, err := os.Lstat(far); !os.IsNotExist(err) || os.Mkdir(far, 0o755) != nil {
			continue
		}
		t.home, t.into = dir+`\假装这里是用户的 主文件夹2`, far+`\那边`
		t.all("跨盘")
		os.RemoveAll(far)
		break
	}
	os.RemoveAll(dir)
}

func (t *moveTest) mark(ok bool, f string, a ...any) {
	t.tell(ok, fmt.Sprintf("搬家：%s（%.1f 秒）", strings.TrimSpace(fmt.Sprintf(f, a...)), time.Since(t.at).Seconds()))
	t.at = time.Now()
}

func (t *moveTest) mover(op func(name, path string)) *Mover {
	d := &testDisk{newWinDisk(t.dir + `\记录`), t.into[:2], op}
	m := NewMover(d, t.home, func(p string) Guard { return GuardOf(p, t.home, nil) }, nil)
	m.into = t.into
	return m
}

// 造一棵什么都有一点的树
func (t *moveTest) plant(root string) {
	put := func(r string, n int, old bool) string {
		p := root + `\` + r
		os.MkdirAll(long(parent(p)), 0o755)
		b := make([]byte, n)
		t.seed.Read(b)
		os.WriteFile(long(p), b, 0o644)
		if old {
			at := time.Date(2020, 5, 4, 3, 2, 1, 123456700, time.Local)
			os.Chtimes(long(p), at, at)
		}
		return p
	}
	put("大 文件.bin", 3<<20+123, true)
	put(`里层\1.txt`, 4096, true)
	put(`里层\更里\2.txt`, 1, false)
	put("空文件", 0, true)
	os.MkdirAll(root+`\空文件夹\也空`, 0o755)
	syscall.SetFileAttributes(u16(put(`里层\只读.txt`, 100, true)), 1)
	deep := 14  // 超过 260 个字
	if t.wine { // Wine 的“真实位置”最多只答 260 个字
		deep = 3
	}
	put(strings.Repeat(`很长的名字很长的名字很长的名字很长的名字\`, deep)+"到底.txt", 9000, false)
	if t.wine {
		return
	}
	syscall.SetFileAttributes(u16(put("隐藏.txt", 100, false)), 2)
	os.WriteFile(put("带来源.zip", 5000, false)+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\nHostUrl=https://example.com/\r\n"), 0o644)
	p := root + `\有空洞.bin` // 看着 64 MB，其实只占一点点
	if h, err := syscall.CreateFile(u16(p), 0xC0000000, 0, nil, syscall.CREATE_NEW, 0x80, 0); err == nil {
		ctl(h, 0x900C4, nil, 0)
		var n uint32
		syscall.WriteFile(h, []byte("开头"), &n, nil)
		syscall.Seek(h, 64<<20, 0)
		syscall.WriteFile(h, []byte("结尾"), &n, nil)
		syscall.CloseHandle(h)
	}
	if h, err := syscall.CreateFile(u16(put("压缩过.txt", 100000, false)), 0xC0000000, 0, nil, syscall.OPEN_EXISTING, 0x80, 0); err == nil {
		one := uint16(1)
		ctl(h, 0x9C040, unsafe.Pointer(&one), 2)
		syscall.CloseHandle(h)
	}
}

// 一个位置下所有东西的内容、时间、属性，写成可以比较的样子；会顺着最外层的入口进去
func (t *moveTest) shot(p string) string {
	d := newWinDisk(t.dir)
	if d.Kind(p) == linkDir {
		p = d.Target(p)
	}
	l, err := d.Walk(p, true, func() bool { return false })
	if err != nil {
		return "读不了：" + err.Error()
	}
	var b strings.Builder
	for i, e := range l {
		if e.dir {
			fmt.Fprintf(&b, "%s\\ %x\n", l.rel(i), e.attr&attrKeep&^0x20)
			continue
		}
		s, n, err := d.Sum(p+l.rel(i), quiet)
		fmt.Fprintf(&b, "%s %x %d %d %d %x %v\n", l.rel(i), s, n, e.mod, e.made, e.attr&(attrKeep|attrSparse|attrPacked), err)
	}
	return b.String()
}

func (t *moveTest) kind(p string) place { return newWinDisk(t.dir).Kind(p) }

func (t *moveTest) start(m *Mover, p string) (state MoveState, dead bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stopHere); !ok {
				panic(r)
			}
			dead = true
		}
	}()
	if err := m.begin(base(p), false); err != nil {
		return MoveState{Err: err.Error()}, false
	}
	m.out(p, "X")
	return m.State(), false
}

func (t *moveTest) back(m *Mover) (state MoveState, dead bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stopHere); !ok {
				panic(r)
			}
			dead = true
		}
	}()
	if len(m.log.Done) == 0 {
		return MoveState{Err: "没有搬走的东西"}, false
	}
	m.begin("", true)
	m.in(m.log.Done[len(m.log.Done)-1])
	return m.State(), false
}

// 除了 keep，测试的两边不该剩下任何我们的临时东西
func (t *moveTest) clean(m *Mover) string {
	bad := ""
	for _, root := range []string{t.home, t.into} {
		filepath.WalkDir(long(root), func(p string, _ os.DirEntry, _ error) error {
			if strings.Contains(p, tr(asideZh)) || strings.Contains(p, tr(halfZh)) {
				bad = p
				return filepath.SkipAll
			}
			return nil
		})
	}
	if n := len(m.log.Jobs) + len(m.log.Left); n > 0 {
		bad += fmt.Sprint(" 没收拾完 ", n)
	}
	return bad
}

func (t *moveTest) all(tag string) {
	os.MkdirAll(t.into, 0o755)
	vid, one, soft := t.home+`\Videos\素材 一`, t.home+`\Videos\单个.mp4`, t.home+`\AppData\Local\JianyingPro\User Data`
	t.plant(vid)
	t.plant(soft)
	os.WriteFile(one, []byte("single file"), 0o644)
	was, was1, wasS := t.shot(vid), t.shot(one), t.shot(soft)
	disk := newWinDisk(t.dir)
	if !strings.Contains(was, "到底.txt") {
		t.mark(false, "%s：造不出测试文件（%s）", tag, was)
		return
	}

	// 搬走、搬回来
	m := t.mover(nil)
	c := m.Check(vid, "X")
	t.mark(c.OK && c.How == moveFolder && c.Files >= 6, "%s：看得出能搬（%s %d 个文件）", tag, c.Why, c.Files)
	s, _ := t.start(m, vid)
	t.mark(s.OK && t.kind(vid) == noThing && t.shot(c.To) == was && t.clean(m) == "", "%s：文件夹搬走，内容、时间、属性、附带信息都一样 %s%s", tag, s.Err, t.clean(m))
	t.mark(openToUser(c.To), "%s：搬过去以后普通身份也能读写", tag)
	s, _ = t.back(m)
	t.mark(s.OK && t.kind(c.To) == noThing && t.shot(vid) == was && t.clean(m) == "", "%s：再搬回来，还是一样 %s%s", tag, s.Err, t.clean(m))
	c = m.Check(one, "X")
	s, _ = t.start(m, one)
	ok := s.OK && t.kind(one) == noThing && t.shot(c.To) == was1
	s, _ = t.back(m)
	t.mark(ok && s.OK && t.shot(one) == was1 && t.clean(m) == "", "%s：单个文件搬走再搬回 %s", tag, s.Err)

	// 软件的数据：留一个入口
	c = m.Check(soft, "X")
	s, _ = t.start(m, soft)
	if t.wine { // Wine 建不了入口，正好看看这一步失败时退不退得回去
		t.mark(!s.OK && t.kind(soft) == realDir && t.shot(soft) == wasS && t.clean(m) == "" && t.kind(c.To) == noThing, "%s：建不了入口时原样退回 %s", tag, s.Err)
	} else {
		t.mark(s.OK && t.kind(soft) == linkDir && t.shot(c.To) == wasS && t.clean(m) == "", "%s：软件数据搬走，原位置留了入口 %s%s", tag, s.Err, t.clean(m))
		b, e1 := os.ReadFile(soft + `\里层\1.txt`)
		e2 := os.WriteFile(soft+`\新草稿.txt`, []byte("new"), 0o644)
		b2, e3 := os.ReadFile(c.To + `\新草稿.txt`)
		e4 := os.Rename(soft+`\新草稿.txt`, soft+`\里层\改过名.txt`)
		t.mark(len(b) == 4096 && e1 == nil && e2 == nil && string(b2) == "new" && e3 == nil && e4 == nil, "%s：从原来的位置照常读、写、改名（%v %v %v %v）", tag, e1, e2, e3, e4)
		_, ds, _ := readDir(long(parent(soft))+`\`, make([]uint64, 8192), true)
		t.mark(len(ds) == 1 && !ds[0].walk, "%s：记账和量大小时不会跟着入口跑到别的盘", tag)
		t.mark(!m.Check(soft, "X").OK && !m.Check(soft+`\里层`, "X").OK, "%s：搬过的不会再搬一次", tag)
		l := m.List()
		t.mark(len(l) == 1 && l[0].OK && l[0].How == moveLink, "%s：列表里有它", tag)
		now := t.shot(c.To)
		s, _ = t.back(m)
		t.mark(s.OK && t.kind(soft) == realDir && t.kind(c.To) == noThing && t.shot(soft) == now && strings.Contains(now, "改过名") && t.clean(m) == "", "%s：软件数据搬回来，入口去掉了，新写的也带回来了 %s", tag, s.Err)
		wasS = now
	}

	// 有谁正开着
	h, _ := syscall.CreateFile(u16(vid+`\里层\1.txt`), syscall.GENERIC_READ, 7, nil, syscall.OPEN_EXISTING, 0x80, 0)
	c = m.Check(vid, "X")
	s, _ = t.start(m, vid)
	t.mark(!c.OK && len(c.Busy) > 0 && !s.OK && t.shot(vid) == was, "%s：里面有文件正开着就不搬（%s）", tag, c.Why)
	syscall.CloseHandle(h)
	h = 0
	m = t.mover(func(name, p string) {
		if name == "rename" && p == vid && h == 0 {
			h, _ = syscall.CreateFile(u16(vid+`\里层\1.txt`), syscall.GENERIC_READ, 7, nil, syscall.OPEN_EXISTING, 0x80, 0)
		}
	})
	s, _ = t.start(m, vid)
	if t.wine { // Wine 允许这时候改名；那就应当照常搬成，内容不少
		t.mark(s.OK || t.shot(vid) == was, "%s：换过去的那一刻有人打开 %s", tag, s.Err)
	} else {
		t.mark(!s.OK && t.shot(vid) == was && t.clean(m) == "", "%s：换过去的那一刻有人打开，也原样退回 %s", tag, s.Err)
	}
	syscall.CloseHandle(h)
	if s.OK {
		t.back(m)
	}

	// 复制到一半，原来的变了
	m = t.mover(func(name, p string) {
		if name == "rename" && strings.Contains(p, tr(halfZh)) {
			f, _ := os.OpenFile(vid+`\里层\1.txt`, os.O_APPEND|os.O_WRONLY, 0)
			f.WriteString("changed")
			f.Close()
		}
	})
	s, _ = t.start(m, vid)
	b, _ := os.ReadFile(vid + `\里层\1.txt`)
	t.mark(!s.OK && strings.HasSuffix(string(b), "changed") && t.clean(m) == "", "%s：搬的时候文件变了，不搬，改过的内容还在 %s", tag, s.Err)
	was = t.shot(vid)

	// 取消
	n := 0
	m = t.mover(func(name, p string) {
		if n++; name == "copy" && n == 3 {
			m.Cancel()
		}
	})
	s, _ = t.start(m, vid)
	t.mark(!s.OK && t.shot(vid) == was && t.clean(m) == "", "%s：取消以后原样在原处 %s", tag, s.Err)

	// 断在半路，再打开时收拾
	for _, x := range []struct{ op, has, src, name string }{
		{"copy", "2.txt", vid, "复制到一半"}, {"rename", tr(halfZh), vid, "刚核对完"}, {"rename", vid, vid, "目标刚改成正式名字"}, {"drop", tr(asideZh), vid, "删让开的那份之前"},
		{"copy", "2.txt", soft, "软件数据复制到一半"}, {"link", soft, soft, "软件数据刚让开、入口还没建"}, {"drop", tr(asideZh), soft, "软件数据的入口刚建好"},
	} {
		want := was
		if x.src == soft {
			want = wasS
		}
		seen := 0
		m = t.mover(func(name, p string) {
			if name == x.op && strings.Contains(p, x.has) && (x.has != vid || p == vid) {
				if seen++; x.op != "drop" || seen == 4 { // 删了几个再停
					panic(stopHere{})
				}
			}
		})
		s, dead := t.start(m, x.src)
		if !dead {
			if t.wine && x.src == soft {
				continue
			}
			t.mark(false, "%s：中断（%s）没停住 %s", tag, x.name, s.Err)
			continue
		}
		m = t.mover(nil)
		m.Recover()
		if l := m.List(); len(l) > 0 { // 已经换好了的，接着做完
			t.mark(x.op == "drop" && l[0].OK && t.shot(l[0].To) == want && t.clean(m) == "", "%s：断在“%s”，再打开时接着做完 %s", tag, x.name, t.clean(m))
			if s, _ = t.back(m); !s.OK || t.shot(x.src) != want {
				t.mark(false, "%s：断过以后搬不回来 %s", tag, s.Err)
			}
			continue
		}
		t.mark(x.op != "drop" && t.kind(x.src) == realDir && t.shot(x.src) == want && t.clean(m) == "", "%s：断在“%s”，再打开时原样退回 %s", tag, x.name, t.clean(m))
	}
	if !t.wine { // 搬回来的时候也断一次
		m = t.mover(nil)
		t.start(m, soft)
		m = t.mover(func(name, p string) {
			if name == "rename" && strings.HasPrefix(p, t.home) {
				panic(stopHere{})
			}
		})
		_, dead := t.back(m)
		m = t.mover(nil)
		m.Recover()
		t.mark(dead && t.kind(soft) == linkDir && t.shot(soft) == wasS && t.clean(m) == "", "%s：搬回来时断在入口刚去掉，再打开时入口还在、软件照常用 %s", tag, t.clean(m))
		t.back(m)

		// 里面有链接
		os.MkdirAll(t.dir+`\别处`, 0o755)
		os.WriteFile(t.dir+`\别处\keep.txt`, []byte("keep"), 0o644)
		err := disk.Link(vid+`\入口`, t.dir+`\别处`)
		c = m.Check(vid, "X")
		t.mark(err == nil && !c.OK && strings.Contains(c.Why, "入口"), "%s：里面有指向别处的入口就不搬（%s）", tag, c.Why)
		disk.Unlink(vid + `\入口`)
		b, _ := os.ReadFile(t.dir + `\别处\keep.txt`)
		t.mark(string(b) == "keep" && t.kind(vid+`\入口`) == noThing, "%s：去掉入口不碰它指向的东西", tag)
	}
	bad := ""
	for _, p := range []string{`C:\Windows`, `C:\Program Files`, `C:\ProgramData`, t.home, t.home + `\Videos`, t.home + `\AppData`, t.home + `\AppData\Local`, t.home + `\AppData\Local\JianyingPro`} {
		if m.Check(p, "X").OK || m.Start(p, "X") == nil {
			bad = p
		}
	}
	t.mark(bad == "", "%s：系统文件夹和几个主文件夹不许搬 %s", tag, bad)
	os.RemoveAll(long(t.home))
}
