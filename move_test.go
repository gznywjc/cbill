//go:build !windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// 搬家的故障测试：在每一个动作前后让它出错、被杀、断电（各个盘没落盘的部分可能丢、可能不丢），
// 重新启动收拾以后，原来的文件一个字节都不能少。

const (
	tHome = `C:\Users\小林`
	tVid  = tHome + `\Videos\毕业素材`
	tJY   = tHome + `\AppData\Local\JianyingPro\User Data`
)

type killed struct{}

func moveWorld() *memDisk {
	d := newMemDisk()
	n := int64(0)
	put := func(p, data string) {
		var mk func(string)
		mk = func(q string) {
			if len(q) > 3 {
				mk(parent(q))
				d.put(q, &memNode{dir: true, kids: map[string]*memNode{}})
			}
		}
		mk(parent(p))
		n++
		if data != "" {
			d.put(p, &memNode{data: data, size: int64(len(data)), mod: n * 1000, chg: n * 1000})
		} else {
			mk(p)
		}
	}
	for _, r := range []string{tVid, tJY} {
		put(r+`\a.mp4`, "first "+r)
		put(r+`\里层\b.mov`, "second "+r)
		put(r+`\里层\更里\c.txt`, "third")
		put(r+`\空的`, "")
	}
	put(tHome+`\Videos\单个.mp4`, "single")
	put(tHome+`\Videos\别动.mp4`, "other")
	put(`D:\别人的\x.txt`, "mine")
	d.op = func(string, string) error { return nil }
	for v := range d.vol {
		d.Flush(v)
	}
	return d
}

func mover(d *memDisk) *Mover {
	m := NewMover(d, tHome, func(p string) Guard { return GuardOf(p, tHome, nil) }, nil)
	m.pause = 0
	return m
}

// 把一个位置下所有的文件读出来，会顺着入口走
func (d *memDisk) read(p string) map[string]string {
	out := map[string]string{}
	var f func(n *memNode, r string)
	f = func(n *memNode, r string) {
		if n.link != "" {
			n, _ = d.at(n.link, true)
			if n == nil {
				return
			}
		}
		if !n.dir {
			out[r] = n.data
			return
		}
		out[r+`\`] = ""
		for _, k := range n.kids {
			f(k, r+`\`+k.name)
		}
	}
	if n, _ := d.at(p, true); n != nil {
		f(n, "")
	}
	return out
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func run1(f func()) (dead bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(killed); !ok {
				panic(r)
			}
			dead = true
		}
	}()
	f()
	return false
}

func moveOut(m *Mover, p string) {
	if err := m.begin(base(p), false); err != nil {
		panic(err)
	}
	m.out(p, "D")
}

func moveBack(m *Mover) {
	m.mu.Lock()
	it := m.log.Done[0]
	m.mu.Unlock()
	if err := m.begin(it.Name, true); err != nil {
		panic(err)
	}
	m.in(it)
}

// 断电：每个盘各自可能停在“上次落盘”或“最后一刻”；没落盘的文件，名字在而内容没了
func (d *memDisk) reboot(power bool, revert string) *memDisk {
	n := newMemDisk()
	n.next, n.files = d.next, map[string][]byte{}
	for k, v := range d.files {
		n.files[k] = v
	}
	var rot func(x *memNode)
	rot = func(x *memNode) {
		if x.wet {
			x.data, x.wet = strings.Repeat("\x00", len(x.data)), false
		}
		for _, y := range x.kids {
			rot(y)
		}
	}
	for v := range d.vol {
		if power && strings.Contains(revert, v[:1]) {
			n.vol[v] = d.safe[v].clone()
		} else {
			n.vol[v] = d.vol[v].clone()
		}
		if power {
			rot(n.vol[v])
		}
		n.safe[v] = n.vol[v].clone()
	}
	n.op = func(string, string) error { return nil }
	return n
}

type moveCase struct {
	name, src string
	back      bool
}

var moveCases = []moveCase{{"文件夹搬走", tVid, false}, {"单个文件搬走", tHome + `\Videos\单个.mp4`, false}, {"软件数据搬走", tJY, false},
	{"文件夹搬回", tVid, true}, {"单个文件搬回", tHome + `\Videos\单个.mp4`, true}, {"软件数据搬回", tJY, true}}

func (c moveCase) prepare(t *testing.T) (*memDisk, map[string]string) {
	d := moveWorld()
	want := d.read(c.src)
	if c.back {
		m := mover(d)
		moveOut(m, c.src)
		if s := m.State(); !s.OK {
			t.Fatal(c.name, s.Err)
		}
	}
	return d, want
}

func (c moveCase) do(m *Mover) {
	if c.back {
		moveBack(m)
	} else {
		moveOut(m, c.src)
	}
}

// 无论停在哪一刻，每个文件至少有一份完好的
func (c moveCase) alive(d *memDisk, want map[string]string) string {
	places := []map[string]string{d.read(c.src), d.read(c.src + asideZh), d.read(c.dst()), d.read(c.dst() + asideZh)}
	for r, v := range want {
		ok := false
		for _, p := range places {
			w, has := p[r]
			ok = ok || has && w == v
		}
		if !ok {
			return r
		}
	}
	return ""
}

func (c moveCase) dst() string {
	if c.src == tJY {
		return `D:\MovedFromC` + strings.TrimPrefix(c.src, tHome)
	}
	return `D:\从 C 盘搬来的` + strings.TrimPrefix(c.src, tHome)
}

// 收拾完以后：要么整个在原处，要么整个在新位置而且列表里有；不多不少
func (c moveCase) settled(d *memDisk, m *Mover, want map[string]string) error {
	if len(m.log.Jobs) != 0 || len(m.log.Left) != 0 {
		return fmt.Errorf("还有没收拾完的：%+v %+v", m.log.Jobs, m.log.Left)
	}
	k := d.Kind(c.src)
	listed := len(m.log.Done) == 1
	switch {
	case k.real():
		if listed || !sameMap(d.read(c.src), want) {
			return fmt.Errorf("原处不完整：%v 列表 %v", d.read(c.src), m.log.Done)
		}
	case c.src == tJY && k == linkDir || c.src != tJY && k == noThing:
		l := m.List()
		if !listed || !sameMap(d.read(c.dst()), want) || !l[0].OK {
			return fmt.Errorf("新位置不完整：%v 列表 %+v", d.read(c.dst()), l)
		}
		if k == linkDir && !sameMap(d.read(c.src), want) {
			return errors.New("顺着入口读不到")
		}
	default:
		return fmt.Errorf("原处的状态不对：%v", k)
	}
	// 没有多余的，也没碰别的
	c1, d1 := d.read(tHome), d.read(`D:\`)
	base0 := moveWorld()
	for r := range d1 {
		if !strings.HasPrefix(r, `\别人的`) && !strings.HasSuffix(r, `\`) && (k.real() || !within(`D:`+r, c.dst())) {
			return fmt.Errorf("D 盘多了 %s", r)
		}
		if strings.Contains(r, asideZh) || strings.Contains(r, halfZh) {
			return fmt.Errorf("D 盘剩了 %s", r)
		}
	}
	for r, v := range base0.read(tHome) {
		if w, ok := c1[r]; !within(tHome+r, c.src) && (!ok || w != v) {
			return fmt.Errorf("碰了别的文件 %s", r)
		}
		delete(c1, r)
	}
	if len(c1) != 0 {
		return fmt.Errorf("C 盘多了 %v", c1)
	}
	if d1[`\别人的\x.txt`] != "mine" {
		return errors.New("碰了 D 盘原有的文件")
	}
	return nil
}

func TestMoveRoundTrip(t *testing.T) {
	for _, c := range moveCases {
		d, want := c.prepare(t)
		m := mover(d)
		c.do(m)
		if s := m.State(); !s.OK || s.Busy || s.Step != "done" || s.Back != c.back {
			t.Fatal(c.name, s)
		}
		if err := c.settled(d, m, want); err != nil {
			t.Fatal(c.name, err)
		}
		if c.back != d.Kind(c.src).real() {
			t.Fatal(c.name, "没有真的搬")
		}
	}
}

// 在第 k 个动作之前停掉；power 时再分别考虑各个盘丢不丢没落盘的
func TestMoveKilledAnywhere(t *testing.T) {
	runs, full := 0, os.Getenv("CBILL_FULL") != "" // 平时抽着测；CBILL_FULL=1 时两次断电的每一种组合都试
	for _, c := range moveCases {
		for k := 1; ; k++ {
			d, want := c.prepare(t)
			n, at := 0, ""
			d.op = func(name, path string) error {
				if n++; n == k {
					at = name + " " + path
					panic(killed{})
				}
				return nil
			}
			if !run1(func() { c.do(mover(d)) }) {
				if k < 25 {
					t.Fatal(c.name, "动作太少，测试没测到东西", k)
				}
				break
			}
			for _, how := range []string{"被杀", "断电", "断电 C", "断电 D", "断电 CD"} {
				tag := fmt.Sprintf("%s，第 %d 步（%s）%s", c.name, k, at, how)
				e := d.reboot(how != "被杀", how)
				if r := c.alive(e, want); r != "" {
					t.Fatal(tag, "丢了", r)
				}
				m := mover(e)
				m.Recover()
				if err := c.settled(e, m, want); err != nil {
					t.Fatal(tag, err)
				}
				// 收拾的时候又断一次
				for q := 1; ; q++ {
					e := d.reboot(how != "被杀", how)
					i := 0
					e.op = func(string, string) error {
						if i++; i == q {
							panic(killed{})
						}
						return nil
					}
					if !run1(func() { mover(e).Recover() }) {
						break
					}
					if !full && (q+k)%7 != 0 {
						continue
					}
					again := []string{"被杀", "断电", "断电 C", "断电 D", "断电 CD"}
					for _, h2 := range again {
						runs++
						g := e.reboot(h2 != "被杀", h2)
						if r := c.alive(g, want); r != "" {
							t.Fatal(tag, "收拾第", q, "步又", h2, "丢了", r)
						}
						m := mover(g)
						m.Recover()
						if err := c.settled(g, m, want); err != nil {
							t.Fatal(tag, "收拾第", q, "步又", h2, err)
						}
					}
				}
			}
		}
	}
	t.Log("两次断电的组合", runs)
}

// 第 k 个动作起连着失败 n 次
func TestMoveErrorsAnywhere(t *testing.T) {
	for _, c := range moveCases {
		for _, times := range []int{1, 2, 7, 1 << 30} {
			for k := 1; ; k++ {
				d, want := c.prepare(t)
				n, at := 0, ""
				d.op = func(name, path string) error {
					if n++; n >= k && n < k+times {
						if at == "" {
							at = name + " " + path
						}
						return errors.New("坏了")
					}
					return nil
				}
				m := mover(d)
				c.do(m)
				if n < k {
					break
				}
				tag := fmt.Sprintf("%s，第 %d 步（%s）起失败 %d 次", c.name, k, at, times)
				s := m.State()
				if s.Busy || !s.OK && s.Err == "" {
					t.Fatal(tag, s)
				}
				if r := c.alive(d, want); r != "" {
					t.Fatal(tag, "丢了", r)
				}
				// 说“还在原处”，就必须真的在原处
				if strings.Contains(s.Err, "东西都还在原处") {
					at := c.src
					if c.back {
						at = c.dst()
					}
					if d.op = nil; !d.Kind(at).real() || !sameMap(d.read(at), want) {
						t.Fatal(tag, "说在原处，其实不在", s.Err)
					}
				}
				d.op = nil
				m = mover(d)
				m.Recover()
				if err := c.settled(d, m, want); err != nil {
					t.Fatal(tag, err)
				}
			}
		}
	}
}

func TestMoveCancelAnywhere(t *testing.T) {
	for _, c := range moveCases {
		stopped := 0
		for k := 1; ; k++ {
			d, want := c.prepare(t)
			m := mover(d)
			n := 0
			d.op = func(string, string) error {
				if n++; n == k {
					m.Cancel()
				}
				return nil
			}
			c.do(m)
			if n < k {
				break
			}
			if !m.State().OK {
				stopped++
				if d.Kind(c.src).real() == c.back || !strings.Contains(m.State().Err, "取消") {
					t.Fatal(c.name, k, m.State())
				}
			}
			if err := c.settled(d, m, want); err != nil {
				t.Fatal(c.name, k, err)
			}
		}
		if stopped < 10 {
			t.Fatal(c.name, "没能取消", stopped)
		}
	}
}

// 搬的过程中有人改了原来的文件：不管怎么改，都不能搬，改过的内容要留着
func TestMoveSourceChanges(t *testing.T) {
	for _, src := range []string{tVid, tJY} {
		for _, how := range []string{"内容和时间", "只改内容，大小时间一样", "多一个文件", "少一个文件"} {
			for _, when := range []string{"flush", "rename"} {
				d := moveWorld()
				m := mover(d)
				done := false
				var want map[string]string
				d.op = func(name, path string) error {
					if done || name != when {
						return nil
					}
					done = true
					n, _ := d.at(src+`\里层`, false)
					switch how {
					case "内容和时间":
						b := n.kids["b.mov"]
						b.data, b.size, b.mod, b.chg = "changed!", 8, 999999, 999999
					case "只改内容，大小时间一样":
						b := n.kids["b.mov"]
						b.data, b.chg = strings.Repeat("?", len(b.data)), 999999
					case "多一个文件":
						n.kids["new"] = &memNode{name: "new", data: "n", size: 1}
					default:
						delete(n.kids, "b.mov")
					}
					want = d.read(src)
					return nil
				}
				moveOut(m, src)
				if s := m.State(); s.OK || !strings.Contains(s.Err, "文件变了") || !sameMap(d.read(src), want) || !d.Kind(src).real() {
					t.Fatal(src, how, when, s, d.read(src))
				}
				if l := m.List(); len(l) != 0 && (how != "少一个文件" || !l[0].Left) { // 原来那边忽然没了的，我们这份先留着
					t.Fatal(how, l)
				}
			}
		}
	}
	// 单个文件，内容变了大小时间没变
	one := tHome + `\Videos\单个.mp4`
	d := moveWorld()
	m := mover(d)
	d.op = func(name, path string) error {
		if name == "flush" {
			if n, _ := d.at(one, false); n != nil {
				n.data, n.chg = "SINGLE", 5
			}
		}
		return nil
	}
	if moveOut(m, one); m.State().OK || d.read(one)[""] != "SINGLE" {
		t.Fatal(m.State(), d.read(one))
	}
	// 编号变了、内容没变，照样能搬
	d = moveWorld()
	m = mover(d)
	d.op = func(name, path string) error {
		if name == "flush" {
			n, _ := d.at(tVid+`\a.mp4`, false)
			if n != nil {
				n.chg++
			}
		}
		return nil
	}
	if moveOut(m, tVid); !m.State().OK {
		t.Fatal(m.State())
	}
}

// 目标盘写坏了：要能发现
func TestMoveBadDisk(t *testing.T) {
	d := moveWorld()
	m := mover(d)
	want := d.read(tVid)
	d.op = func(name, path string) error {
		if name == "sum" && strings.HasPrefix(path, "D:") && strings.HasSuffix(path, "c.txt") {
			n, _ := d.at(path, false)
			n.data = "thirD"
		}
		return nil
	}
	moveOut(m, tVid)
	if s := m.State(); s.OK || !strings.Contains(s.Err, "对不上") || !sameMap(d.read(tVid), want) {
		t.Fatal(s)
	}
}

func TestMoveHeldOpen(t *testing.T) {
	d := moveWorld()
	m := mover(d)
	want := d.read(tJY)
	d.busy = []string{"剪映"}
	if c := m.Check(tJY, "D"); c.OK || c.Busy[0] != "剪映" || !strings.Contains(c.Why, "剪映") {
		t.Fatal(c)
	}
	d.busy = nil
	d.held[tJY+`\a.mp4`] = true // 看的时候没开，换的时候开着
	moveOut(m, tJY)
	if s := m.State(); s.OK || !sameMap(d.read(tJY), want) || !d.Kind(tJY).real() || len(d.read(`D:\MovedFromC`)) != 0 {
		t.Fatal(s, d.read(`D:\`))
	}
}

// 断电以后、账本再打开之前，软件或用户又动过东西：谁的都不能丢
func TestMoveMeddledAfterCrash(t *testing.T) {
	crash := func(src, name, path string, back bool) *memDisk {
		c := moveCase{"", src, back}
		d, _ := c.prepare(t)
		d.op = func(n, p string) error {
			if n == name && strings.HasSuffix(p, path) {
				panic(killed{})
			}
			return nil
		}
		if !run1(func() { c.do(mover(d)) }) {
			t.Fatal("没停在", name, path)
		}
		return d.reboot(false, "")
	}
	add := func(d *memDisk, p, s string) {
		if err := d.put(p, &memNode{data: s, size: int64(len(s)), mod: 7}); err != nil {
			t.Fatal(err)
		}
	}
	// 原来的刚让开、入口还没建，软件就自己建了个新的
	d := crash(tJY, "mklink", "User Data", false)
	want := d.read(tJY + asideZh)
	d.put(tJY, &memNode{dir: true, kids: map[string]*memNode{}})
	add(d, tJY+`\新草稿`, "fresh")
	m := mover(d)
	m.Recover()
	l := m.List()
	if d.read(tJY)[`\新草稿`] != "fresh" || !sameMap(d.read(tJY+asideZh), want) || len(l) != 2 || !l[0].Left || !l[1].Left || len(m.log.Jobs) != 0 {
		t.Fatalf("%v %+v", d.read(tJY), l)
	}
	// 建的是空的，就直接放回去
	d = crash(tJY, "mklink", "User Data", false)
	d.put(tJY, &memNode{dir: true, kids: map[string]*memNode{}})
	m = mover(d)
	m.Recover()
	if err := (moveCase{"", tJY, false}).settled(d, m, want); err != nil {
		t.Fatal(err)
	}
	// 入口已经建好、还没记下来，软件接着用了：新的算数，旧的也留着
	d = crash(tJY, "flush", "D:", false)
	d = crash(tJY, "sum", `JianyingPro\User Data\a.mp4`, false)
	if d.Kind(tJY) != linkDir {
		t.Skip("没停在入口建好以后")
	}
	add(d, tJY+`\新草稿`, "fresh")
	m = mover(d)
	m.Recover()
	if l = m.List(); d.read(tJY)[`\新草稿`] != "fresh" || !sameMap(d.read(tJY+asideZh), want) || len(l) != 2 || !l[1].OK {
		t.Fatalf("%v %+v", d.read(tJY), l)
	}
	// 搬走一半，用户自己把原来的删了：没搬完的那份不能再删
	d = crash(tVid, "copy", "c.txt", false)
	n, _ := d.at(parent(tVid), false)
	delete(n.kids, low(base(tVid)))
	m = mover(d)
	m.Recover()
	if l = m.List(); len(l) != 1 || !l[0].Left || d.read(l[0].To)[`\a.mp4`] == "" {
		t.Fatalf("%+v", l)
	}
	// 多出来的文件不是我们放的，不删
	d = crash(tVid, "copy", "c.txt", false)
	add(d, `D:\从 C 盘搬来的\Videos\毕业素材`+halfZh+`\别人放的`, "x")
	want = d.read(tVid)
	m = mover(d)
	m.Recover()
	if l = m.List(); len(l) != 1 || d.read(l[0].To)[`\别人放的`] != "x" || !sameMap(d.read(tVid), want) {
		t.Fatalf("%+v", l)
	}
	// 搬走时那个盘拔掉了：先把原来的放回去，盘回来了再清多余的
	d = crash(tVid, "walk", asideZh, false)
	gone := d.vol["D:"]
	delete(d.vol, "D:")
	m = mover(d)
	m.Recover()
	if !sameMap(d.read(tVid), want) || len(m.List()) != 1 {
		t.Fatal(d.read(tVid), m.List())
	}
	d.vol["D:"] = gone
	m = mover(d)
	m.Recover()
	if err := (moveCase{"", tVid, false}).settled(d, m, want); err != nil {
		t.Fatal(err)
	}
}

func TestMoveRefuses(t *testing.T) {
	d := moveWorld()
	m := mover(d)
	for _, p := range []string{`C:\Windows`, `C:\`, `C:`, tHome, tHome + `\Videos`, tHome + `\Downloads`, tHome + `\Documents`, tHome + `\AppData`, tHome + `\AppData\Local`, tHome + `\AppData\Local\JianyingPro`,
		`C:\Program Files\x`, `C:\ProgramData\x`, `C:\Users\别人\Videos\a`, `D:\别人的`, tHome + `\.ssh`, tHome + `\.ollama`, tHome + `\Documents\xwechat_files`, tHome + `\Documents\Tencent Files\1`, tHome + `\OneDrive\a`, tHome + `\anaconda3`,
		tHome + `\Videos\..\AppData`, tHome + `\Documents\My Games`, ``, `\\server\a`} {
		if err := m.Start(p, "D"); err == nil {
			t.Errorf("不该让搬：%s", p)
			for m.Busy() {
				time.Sleep(time.Millisecond)
			}
		}
		if c := m.Check(p, "D"); c.OK || c.Why == "" {
			t.Errorf("不该让搬：%s %+v", p, c)
		}
	}
	if c := m.Check(tHome+`\Documents\xwechat_files`, "D"); c.OK {
		t.Error(c)
	}
	for _, v := range []string{"C", "Z", "", "D:\\x", "1"} {
		if c := m.Check(tVid, v); c.OK {
			t.Errorf("不该能搬到 %q", v)
		}
	}
	d.free["D:"] = 2 << 30
	if c := m.Check(tVid, "D"); c.OK || !strings.Contains(c.Why, "放不下") {
		t.Error(c)
	}
	d.free["D:"] = 100 << 30
	for p, want := range map[string]string{tHome + `\.cache\huggingface`: moveLink, tHome + `\.GRADLE`: moveLink, tHome + `\Downloads\a`: moveFolder, tHome + `\Documents\微信截图`: moveFolder, tHome + `\my-website`: moveFolder} {
		if how, why := MoveHow(p, tHome, true, GuardOf(p, tHome, nil)); how != want {
			t.Errorf("%s => %q %s", p, how, why)
		}
	}
	if how, _ := MoveHow(tHome+`\Downloads\a.iso`, tHome, false, Guard{Level: canDelete}); how != moveFile {
		t.Error(how)
	}
	if _, why := MoveHow(tHome+`\Documents\xwechat_files`, tHome, true, Guard{Level: mindful}); !strings.Contains(why, "存储位置") {
		t.Error(why)
	}
	c := m.Check(tVid, "D")
	if !c.OK || c.To != `D:\从 C 盘搬来的\Videos\毕业素材` || c.How != moveFolder || c.Files != 3 || len(c.Tips) == 0 {
		t.Errorf("%+v", c)
	}
	d.Parents(c.To, false)
	if c = m.Check(tVid, "d:"); c.To != `D:\从 C 盘搬来的\Videos\毕业素材 (2)` {
		t.Error(c.To)
	}
	d.Parents(`D:\从 C 盘搬来的\Videos\单个.mp4`, false)
	if c = m.Check(tHome+`\Videos\单个.mp4`, "D"); c.To != `D:\从 C 盘搬来的\Videos\单个 (2).mp4` || c.How != moveFile {
		t.Error(c)
	}
	// 名字太长
	deep := tVid + `\` + strings.Repeat("长", 230)
	d.put(deep, &memNode{data: "x", size: 1})
	if c = m.Check(tVid, "D"); !c.OK { // 254 和 258 个字，都放得下
		t.Error(c.Why)
	}
	n, _ := d.at(tVid, false)
	delete(n.kids, low(base(deep)))
	d.put(tVid+`\`+strings.Repeat("长", 233), &memNode{data: "x", size: 1})
	if c = m.Check(tVid, "D"); c.OK || !strings.Contains(c.Why, "太长") {
		t.Error(c)
	}
}

func TestMoveList(t *testing.T) {
	d := moveWorld()
	m := mover(d)
	moveOut(m, tJY)
	moveOut(m, tVid)
	l := m.List()
	if len(l) != 2 || !l[0].OK || l[0].Name != "毕业素材" || l[1].Name != "剪映" || l[1].How != moveLink || l[1].Size == 0 {
		t.Fatalf("%+v", l)
	}
	if c := m.Check(tJY, "D"); c.OK || !strings.Contains(c.Why, "入口") {
		t.Error(c)
	}
	if m.Forget(l[1].ID) == nil {
		t.Error("软件还在用，不该能去掉")
	}
	// 盘不在
	gone := d.vol["D:"]
	delete(d.vol, "D:")
	for _, x := range m.List() {
		if x.OK || !strings.Contains(x.Why, "D 盘现在不在") || m.Back(x.ID) == nil {
			t.Errorf("%+v", x)
		}
	}
	d.vol["D:"] = gone
	// 原来的位置被占了
	d.put(tVid, &memNode{dir: true, kids: map[string]*memNode{}})
	for i := range m.log.Done {
		if m.log.Done[i].Name == "毕业素材" {
			m.begin("", true)
			m.in(m.log.Done[i])
			break
		}
	}
	if s := m.State(); s.OK || !strings.Contains(s.Err, "同名") {
		t.Error(s)
	}
	// C 盘放不下
	d.free["C:"] = 5 << 30
	m.begin("", true)
	m.in(m.log.Done[0])
	if s := m.State(); s.OK || !strings.Contains(s.Err, "放不下") || d.Kind(tJY) != linkDir {
		t.Error(s)
	}
	// 入口被删了，照样能搬回来
	d.free["C:"] = 50 << 30
	d.Unlink(tJY)
	if x := m.List()[1]; x.OK || !strings.Contains(x.Why, "入口没有了") {
		t.Errorf("%+v", x)
	}
	moveBack(m)
	if s := m.State(); !s.OK || !d.Kind(tJY).real() || !sameMap(d.read(tJY), moveWorld().read(tJY)) {
		t.Error(s)
	}
	// 用户自己删了搬走的，列表如实说，也能去掉
	l = m.List()
	n, _ := d.at(parent(l[0].To), false)
	delete(n.kids, low(base(l[0].To)))
	if l = m.List(); len(l) != 1 || l[0].OK || !strings.Contains(l[0].Why, "不在了") {
		t.Errorf("%+v", l)
	}
	if err := m.Forget(l[0].ID); err != nil || len(m.List()) != 0 {
		t.Error(err)
	}
}

// 软件数据被删了、只剩个空入口：去掉记录时把入口也去掉，不然软件连新文件夹都建不了
func TestMoveForgetDangling(t *testing.T) {
	d := moveWorld()
	m := mover(d)
	moveOut(m, tJY)
	x := m.List()[0]
	n, _ := d.at(parent(x.To), false)
	delete(n.kids, low(base(x.To)))
	if err := m.Forget(x.ID); err != nil || d.Kind(tJY) != noThing || len(m.List()) != 0 {
		t.Fatal(err, d.Kind(tJY))
	}
}

// 记录文件是别的程序也能改的：写了出格的路径，一个都不能碰
func TestMoveForgedLog(t *testing.T) {
	for _, j := range []moveJob{
		{Src: `C:\Windows\System32`, Dst: `D:\从 C 盘搬来的\x`, Tmp: `D:\从 C 盘搬来的\x` + halfZh, Aside: `C:\Windows\System32` + asideZh},
		{Src: tVid, Dst: `D:\别人的`, Tmp: `D:\别人的` + halfZh, Aside: tVid + asideZh},
		{Src: tVid, Dst: `D:\从 C 盘搬来的\x`, Tmp: `D:\从 C 盘搬来的\x` + halfZh, Aside: tHome + `\Videos\别动.mp4`},
		{Src: tVid, Dst: `D:\从 C 盘搬来的\x`, Tmp: `D:\别人的\x.txt`, Aside: tVid + asideZh},
		{Src: `D:\别人的`, Dst: `C:\Windows\x`, Tmp: `C:\Windows\x` + halfZh, Aside: `D:\别人的` + asideZh, Back: true},
	} {
		for _, ph := range []string{doCopy, doSwap, doDrop} {
			d := moveWorld()
			j.ID, j.How, j.Phase = "x", moveFolder, ph
			b, _ := json.Marshal(moveLog{Jobs: []moveJob{j}})
			d.files[moveLogName] = b
			d.op = func(name, path string) error {
				if name == "drop" || name == "rename" || name == "mklink" || name == "unlink" {
					t.Error("照着动手了", j, name, path)
				}
				return nil
			}
			mover(d).Recover()
		}
	}
	d := moveWorld()
	d.files[moveLogName] = []byte("{坏了")
	if m := mover(d); len(m.List()) != 0 || len(d.files["move-broken.json"]) == 0 {
		t.Error("坏记录没留底")
	}
}

// 删了账本的数据再装：软件的入口还能认回来，能搬回去
func TestMoveAdopt(t *testing.T) {
	d := moveWorld()
	want := d.read(tJY)
	moveOut(mover(d), tJY)
	delete(d.files, moveLogName)
	m := mover(d)
	m.Recover()
	l := m.List()
	if len(l) != 1 || !l[0].OK || l[0].Name != "剪映" || l[0].Size == 0 {
		t.Fatalf("%+v", l)
	}
	moveBack(m)
	if !m.State().OK || !sameMap(d.read(tJY), want) {
		t.Fatal(m.State())
	}
}

// 演示用的假实现，从网页接口走一遍
func TestMoveWeb(t *testing.T) {
	f := newFake()
	w := &Web{desk: NewDesk(f)}
	w.mover = newMover(w.desk)
	w.mover.fs.(*demoDisk).pace = nil
	mux := http.NewServeMux()
	w.moveRoutes(mux)
	call := func(method, path, body string, out any) int {
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, httptest.NewRequest(method, "/api/move/"+path, strings.NewReader(body)))
		if out != nil {
			if err := json.Unmarshal(r.Body.Bytes(), out); err != nil {
				t.Fatal(path, err, r.Body.String())
			}
		}
		return r.Code
	}
	var ds []MoveDrive
	if call("GET", "drives", "", &ds); len(ds) != 2 || ds[0].Name != "D" || ds[0].Free == 0 {
		t.Fatal(ds)
	}
	var st MoveState
	done := func() {
		wait(t, func() bool { call("GET", "state", "", &st); return !st.Busy })
	}
	jy := fakeHome + `\AppData\Local\JianyingPro\User Data`
	js := func(m map[string]string) string { b, _ := json.Marshal(m); return string(b) }
	var c MoveCheck
	call("POST", "check", js(map[string]string{"Path": jy, "Drive": "D"}), &c)
	if !c.OK || c.How != moveLink || c.To != `D:\MovedFromC\AppData\Local\JianyingPro\User Data` || c.Size != 10300<<20 || len(c.Tips) < 3 || c.Busy == nil {
		t.Fatalf("%+v", c)
	}
	if code := call("POST", "start", js(map[string]string{"Path": `C:\Windows`, "Drive": "D"}), nil); code != 409 {
		t.Fatal(code)
	}
	if code := call("POST", "start", js(map[string]string{"Path": jy, "Drive": "D"}), &st); code != 200 {
		t.Fatal(code)
	}
	if done(); !st.OK || st.Name != "剪映" || st.Step != "done" {
		t.Fatalf("%+v", st)
	}
	n, err := f.Real(jy)
	if err != nil || !n.Link {
		t.Fatal(n, err)
	}
	var l []MovedItem
	if call("GET", "list", "", &l); len(l) != 1 || !l[0].OK || l[0].From != jy {
		t.Fatalf("%+v", l)
	}
	call("POST", "back", js(map[string]string{"ID": l[0].ID}), &st)
	if done(); !st.OK || !st.Back {
		t.Fatalf("%+v", st)
	}
	if n, err = f.Real(jy); err != nil || n.Link || len(f.tree[low(jy)]) != 1 {
		t.Fatal(n, err)
	}
	v := fakeHome + `\Videos\剪辑成片`
	call("POST", "start", js(map[string]string{"Path": v, "Drive": "E"}), &st)
	if done(); st.OK || !strings.Contains(st.Err, "放不下") {
		t.Fatalf("%+v", st)
	}
	call("POST", "start", js(map[string]string{"Path": v, "Drive": "D"}), &st)
	if done(); !st.OK {
		t.Fatalf("%+v", st)
	}
	if _, err = f.Real(v); err == nil {
		t.Fatal("还在原处")
	}
	if code := call("POST", "back", js(map[string]string{"ID": "没有"}), nil); code != 409 {
		t.Fatal(code)
	}
}
