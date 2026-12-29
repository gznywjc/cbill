package main

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// 桌面上的活：翻文件夹、说明每样东西、删除、撤销、卸载、找出可以考虑删的文件。
// 与系统打交道的部分都在 Shell 后面，这里只管规矩。

type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// 移进回收站的东西，撤销时要用
type Moved struct {
	From, Bin string
	Size      int64
}

type Shell interface {
	Home() string
	Folders() []Folder                  // 下载、桌面、文档……有的可能被搬到了别的盘
	DataRoots() []string                // 软件放数据的几个文件夹
	ChatDirs() []string                 // 聊天软件存记录的文件夹，可能在别的盘
	Read(dir string) ([]Node, error)    // 只看一层
	Real(path string) (Node, error)     // 核对真实位置：不存在、被转接到别处都算错
	Origin(path string) string          // 从哪个网站下载的
	Product(path string) (string, bool) // 程序自带的产品名，以及它是不是安装程序
	Reveal(path string) error           // 在文件资源管理器里打开并选中
	Browse(url string) error            // 用平时的浏览器打开网页
	Recycle(path string) (Moved, error)
	Restore(m Moved) error
	Erase(path string) CleanResult
	Apps() []Soft
	Uninstall(s Soft) error // 等它卸完才返回
	Icon(key string) []byte // PNG；没有就返回空
}

type Item struct {
	Note
	Guard Guard  `json:"guard"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir,omitempty"`
	Link  bool   `json:"link,omitempty"`
	Size  int64  `json:"size"` // -1 表示还在算
	Mod   int64  `json:"mod,omitempty"`
	Icon  string `json:"icon"`
	Kind  string `json:"kind"`
	Clean string `json:"clean,omitempty"`
	From  string `json:"from,omitempty"`
	Move  string `json:"move,omitempty"` // 能搬到别的盘，用哪种搬法
	Stay  string `json:"stay,omitempty"` // 不能搬，但有话要说
}

type Listing struct {
	Item
	Up     string   `json:"up,omitempty"`
	Crumbs []Folder `json:"crumbs"`
	Items  []Item   `json:"items"`
	More   int      `json:"more,omitempty"` // 太多，没有全列出来
	Busy   bool     `json:"busy,omitempty"`
	Err    string   `json:"err,omitempty"`
}

// 装好的软件
type Soft struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Maker     string   `json:"maker,omitempty"`
	Version   string   `json:"version,omitempty"`
	Dir       string   `json:"dir,omitempty"`
	Size      int64    `json:"size"`            // 程序占 C 盘多少；-1 表示还在量
	Data      int64    `json:"data"`            // 它的数据占 C 盘多少
	Away      int64    `json:"away,omitempty"`  // 占别的盘多少，程序和数据加在一起
	Drive     string   `json:"drive,omitempty"` // 程序装在哪个别的盘
	With      string   `json:"with,omitempty"`  // 和另一个软件装在同一个文件夹，大小算在它头上
	Guess     bool     `json:"guess,omitempty"` // 找不到装在哪，大小是它登记时自己报的
	DataDirs  []string `json:"dataDirs,omitempty"`
	Installed int64    `json:"installed,omitempty"`
	Used      int64    `json:"used,omitempty"`
	Store     bool     `json:"store,omitempty"`
	Fixed     string   `json:"fixed,omitempty"`  // 不能卸载的原因
	Broken    bool     `json:"broken,omitempty"` // 登记还在，卸载程序没了：允许直接删文件夹
	Quiet     bool     `json:"quiet,omitempty"`  // 能直接卸，不弹它自己的窗口
	Icon      string   `json:"icon"`

	cmd   string // 卸载命令，只来自系统登记，不接受页面传入
	key   string // 登记的位置，用来判断卸完没有
	user  bool   // 登记在用户自己名下：以普通权限运行
	guess int64  // 软件自报的大小，量不到时用
	icon  string
	keys  []string // 它可能叫的几个名字
}

type Task struct {
	Kind  string   `json:"kind"` // delete uninstall undo
	Name  string   `json:"name"`
	Busy  bool     `json:"busy"`
	Count int      `json:"count"`
	Bytes int64    `json:"bytes"`
	Fail  []string `json:"fail,omitempty"`
	Undo  bool     `json:"undo,omitempty"`
	Gone  bool     `json:"gone,omitempty"` // 卸载成功
	Left  []Item   `json:"left,omitempty"` // 卸载后剩下的
	Seq   int      `json:"seq"`
	Ever  bool     `json:"forever,omitempty"`
}

type Find struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Why   string `json:"why"`
	Size  int64  `json:"size"`
	Count int    `json:"count"`
	Items []Item `json:"items"`
}

type sized struct {
	mix  *Mix
	size int64
	at   time.Time
}

type Desk struct {
	sh      Shell
	mu      sync.Mutex
	sizes   map[string]*sized // 键是小写路径
	notes   map[string]string // 下载来源、产品名，查过就记住
	gen     int               // 换了文件夹，前一个就不用再算
	busy    string
	canMove bool // 提供“搬到别的盘”
	softs   []Soft
	softT   time.Time
	softB   bool
	naming  sync.Mutex
	finds   []Find
	findT   time.Time
	findB   bool
	task    Task
	moved   []Moved
	once    sync.Once
	known   []Folder
	ai      *AI
	who     func(path string) []string // 账本里记的：是哪些程序在往这里写

	far     func(drive string) bool // 这个别的盘归不归我们管；空着就只管 C 盘
	farFind map[string]*findSet     // 别的盘上可以考虑删的

	quick func(path string) (size int64, dirs int, ok bool) // 账本里现成的大小，和里面有多少个文件夹，不用再量。Mac 和 Linux 才有
}

func NewDesk(sh Shell) *Desk {
	return &Desk{sh: sh, sizes: map[string]*sized{}, notes: map[string]string{}}
}

// 窗口关了就把这些都忘掉，不占内存
func (d *Desk) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gen++
	d.sizes, d.notes = map[string]*sized{}, map[string]string{}
	d.softs, d.finds, d.softT, d.findT, d.busy, d.farFind = nil, nil, time.Time{}, time.Time{}, "", nil
}

// Again 换了语言，写好的说明作废；量过的大小还留着
func (d *Desk) Again() {
	d.mu.Lock()
	d.finds, d.findT, d.farFind = nil, time.Time{}, nil
	d.mu.Unlock()
}

// 比较两个位置是不是同一个。Linux 分大小写，Foo 和 foo 是两个文件夹
func low(p string) string {
	p = strings.TrimRight(p, `\`)
	if sysKind == onLinux && len(p) >= 2 && p[1] == ':' {
		return strings.ToLower(p[:2]) + p[2:]
	}
	return strings.ToLower(p)
}

func join(dir, name string) string { return strings.TrimRight(dir, `\`) + `\` + name }

func base(p string) string {
	p = strings.TrimRight(p, `\`)
	return p[strings.LastIndexByte(p, '\\')+1:]
}

func parent(p string) string {
	p = strings.TrimRight(p, `\`)
	i := strings.LastIndexByte(p, '\\')
	if i < 0 {
		return ""
	}
	if i == 2 {
		return p[:3]
	}
	return p[:i]
}

func validPath(p string) bool {
	return validLocal(p) && strings.EqualFold(p[:2], "c:")
}

// 归我们管的盘上的完整路径：C 盘，和电脑里装着的别的盘
func (d *Desk) okPath(p string) bool {
	return validPath(p) || d.far != nil && isFar(p) && validLocal(p) && d.far(driveOf(p))
}

// 任何一个盘上的完整路径
func validLocal(p string) bool {
	if posix() { // Mac 和 Linux 的文件名里什么符号都能有
		return len(p) >= 3 && strings.EqualFold(p[:3], `c:\`) && len(p) < 8000 && !strings.ContainsAny(p, "/\x00") && !strings.Contains(p+`\`, `\..\`) && !strings.Contains(p+`\`, `\.\`) && !strings.Contains(p[3:], `\\`)
	}
	return len(p) >= 3 && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z' && p[1:3] == `:\` && len(p) < 8000 && !strings.ContainsAny(p[2:], "/:*?\"<>|\x00\r\n") && !strings.Contains(p+`\`, `\..\`) && !strings.Contains(p+`\`, `\.\`) && !strings.Contains(p[3:], `\\`)
}

func (d *Desk) installed(p string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := low(p)
	for _, s := range d.softs {
		if s.Dir != "" && !s.Broken && strings.HasPrefix(q, `c:\program files`) && strings.HasPrefix(q, low(s.Dir)+`\`) { // 装好的软件的一部分
			return true
		}
		if s.Dir != "" && !s.Broken && (q == low(s.Dir) || strings.HasPrefix(low(s.Dir), q+`\`)) { // 就是它，或者是包着它的那层
			return true
		}
		if s.Dir != "" && !s.Broken && isFar(q) && insideSoft(q, low(s.Dir)) && !tooWide(low(s.Dir)) {
			return true
		}
	}
	return false
}

func (d *Desk) guard(p string) Guard {
	g := GuardOf(p, d.sh.Home(), d.installed)
	if g.Level == noDelete {
		return g
	}
	for _, f := range d.allPlaces() { // 下载、桌面这些文件夹搬过家，也一样要留着
		if q := low(p); q == low(f.Path) || strings.HasPrefix(low(f.Path), q+`\`) {
			return Guard{noDelete, tr("这个文件夹本身要留着，可以进去删里面的东西。")}
		}
	}
	return g
}

func (d *Desk) allPlaces() []Folder {
	d.once.Do(func() { d.known = d.sh.Folders() })
	l := append([]Folder(nil), d.known...)
	for i := range l {
		l[i].Name = trMany(l[i].Name)
	}
	return l
}

func (d *Desk) places() []Folder { return d.placesOn("C:") } // 搬到别的盘的不算

func (d *Desk) placesOn(v string) (l []Folder) {
	for _, f := range d.allPlaces() {
		if driveOf(f.Path) == v {
			l = append(l, f)
		}
	}
	return
}

// ---------- 大小 ----------

const keepFor = 10 * time.Minute

func (d *Desk) cached(p string) *sized {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s := d.sizes[low(p)]; s != nil && time.Since(s.at) < keepFor {
		return s
	}
	return nil
}

// 从 p 往下全部加起来。前三层顺手记住，点进去时不用再等。
// seen 不为空时，挂了几个名字的同一个文件只算一次（Windows 文件夹里有很多）
func (d *Desk) measure(p string, depth int, into *Mix, alive func() bool, seen map[uint64]struct{}) (int64, bool) {
	if !alive() {
		return 0, false
	}
	nodes, _ := d.sh.Read(p)
	var sum int64
	for _, n := range nodes {
		if n.Link {
			continue
		}
		if !n.Dir {
			if seen != nil && n.ID != 0 {
				if _, dup := seen[n.ID]; dup {
					continue
				}
				seen[n.ID] = struct{}{}
			}
			into.Add(n.Name, n.Size, n.Mod)
			sum += n.Size
			continue
		}
		q := join(p, n.Name)
		if depth >= 3 || seen != nil {
			s, ok := d.measure(q, depth+1, into, alive, seen)
			if !ok {
				return 0, false
			}
			sum += s
			continue
		}
		c := d.cached(q)
		if c == nil {
			m := NewMix()
			s, ok := d.measure(q, depth+1, m, alive, nil)
			if !ok {
				return 0, false
			}
			if c = (&sized{m, s, time.Now()}); s >= 16<<20 { // 小的重新算也很快，不占内存记着
				d.remember(q, m, s)
			}
		}
		into.merge(c.mix)
		sum += c.size
	}
	return sum, true
}

func (d *Desk) remember(p string, m *Mix, size int64) *sized {
	c := &sized{m, size, time.Now()}
	d.mu.Lock()
	d.sizes[low(p)] = c
	d.mu.Unlock()
	return c
}

func (m *Mix) merge(o *Mix) {
	m.Files += o.Files
	for i := range o.Count {
		m.Count[i] += o.Count[i]
		m.Bytes[i] += o.Bytes[i]
	}
	if o.Last.After(m.Last) {
		m.Last = o.Last
	}
}

func (d *Desk) sizeOf(p string, alive func() bool) (*sized, bool) {
	if c := d.cached(p); c != nil {
		return c, true
	}
	m := NewMix()
	var seen map[uint64]struct{}
	if strings.HasPrefix(low(p)+`\`, `c:\windows\`) {
		seen = map[uint64]struct{}{}
	}
	s, ok := d.measure(p, 0, m, alive, seen)
	if !ok {
		return nil, false
	}
	return d.remember(p, m, s), true
}

// 后台算一个文件夹里每个子文件夹的大小；换到别的文件夹就停
func (d *Desk) fill(p string, dirs []string) {
	d.mu.Lock()
	if d.busy == low(p) {
		d.mu.Unlock()
		return
	}
	d.gen++
	gen := d.gen
	d.busy = low(p)
	d.mu.Unlock()
	alive := func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.gen == gen }
	go func() {
		ch := make(chan string)
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for q := range ch {
					d.sizeOf(q, alive)
				}
			}()
		}
		for _, q := range dirs {
			ch <- q
		}
		close(ch)
		wg.Wait()
		d.mu.Lock()
		if d.gen == gen {
			d.busy = ""
		}
		d.mu.Unlock()
	}()
}

// 删掉或恢复以后，相关的大小都要重算
func (d *Desk) forget(p string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := low(p)
	for k := range d.sizes {
		if k == q || strings.HasPrefix(k, q+`\`) || strings.HasPrefix(q, k+`\`) {
			delete(d.sizes, k)
		}
	}
	if d.findT = (time.Time{}); isFar(p) && d.farFind[driveOf(p)] != nil {
		d.farFind[driveOf(p)].at = time.Time{}
	}
}

// ---------- 说明 ----------

func (d *Desk) remembered(kind, p string, mod time.Time, f func(string) string) string {
	k := kind + p + mod.String()
	d.mu.Lock()
	v, ok := d.notes[k]
	d.mu.Unlock()
	if !ok {
		v = f(p)
		d.mu.Lock()
		d.notes[k] = v
		d.mu.Unlock()
	}
	return v
}

func (d *Desk) hasSoft(product string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := plainName(product)
	if len([]rune(p)) < 2 {
		return false
	}
	for _, s := range d.softs {
		for _, n := range append([]string{plainName(s.Name)}, s.keys...) {
			if n == p || len([]rune(n)) >= 3 && strings.HasPrefix(p, n) || len([]rune(p)) >= 3 && strings.HasPrefix(n, p) {
				return true
			}
		}
	}
	return false
}

// 一些固定的文件夹，名字本身就说明了用途
var fixedDirs = map[string]Note{
	`c:`:                       {Desc: "你的 C 盘"},
	`c:\users`:                 {Desc: "每个用户自己的文件"},
	`c:\program files`:         {Desc: "软件安装的地方"},
	`c:\program files (x86)`:   {Desc: "软件安装的地方（老一点的 32 位软件）"},
	`c:\programdata`:           {Desc: "软件放公用数据的地方"},
	`~`:                        {Desc: "你的用户文件夹，桌面、下载、文档都在里面"},
	`~\appdata`:                {Desc: "软件存设置、数据和缓存的地方，占地方的大头常在这里"},
	`~\appdata\local`:          {Desc: "软件存在这台电脑上的数据和缓存"},
	`~\appdata\locallow`:       {Desc: "软件存的数据，多半是游戏和浏览器插件的"},
	`~\appdata\roaming`:        {Desc: "软件存的设置和数据"},
	`~\.cache`:                 {Desc: "开发工具和 AI 工具下载的东西"},
	`~\appdata\local\programs`: {Desc: "装在你自己名下的软件"},
	`~\saved games`:            {Desc: "游戏存档"},
	`~\3d objects`:             {Desc: "Windows 自带的 3D 模型文件夹"},
	`~\favorites`:              {Desc: "老浏览器的收藏夹"},
	`~\contacts`:               {Desc: "Windows 自带的联系人文件夹"},
	`~\links`:                  {Desc: "文件资源管理器用的快捷方式"},
	`~\searches`:               {Desc: "保存过的搜索"},
}

func (d *Desk) short(p string) string { // 把用户文件夹换成 ~
	h := strings.TrimRight(d.sh.Home(), `\`)
	if low(p) == low(h) {
		return "~"
	}
	if len(p) > len(h) && strings.EqualFold(p[:len(h)+1], h+`\`) {
		return "~" + p[len(h):]
	}
	return p
}

func (d *Desk) item(dir string, n Node, beside map[string]Node, now time.Time, deep bool) Item {
	p := join(dir, n.Name)
	if dir == "" {
		p = n.Name
	}
	it := Item{Name: n.Name, Path: p, Dir: n.Dir, Link: n.Link, Size: n.Size, Guard: d.guard(p), Kind: "mine"}
	if n.Link {
		it.Guard = Guard{noDelete, tr("这是指向别处的入口，不占地方。")}
	}
	if !n.Mod.IsZero() {
		it.Mod = n.Mod.Unix()
	}
	if !n.Link && d.canMove {
		it.Move, it.Stay = MoveHow(p, d.sh.Home(), n.Dir, it.Guard)
	}
	s := d.short(p)
	a := Around{Beside: beside, Has: d.hasSoft, Now: now}
	probe := p
	if n.Dir {
		probe = p + `\x`
	}
	bk := Bucket(probe)
	w := Explain(bk)
	it.Kind = w.kind
	if it.Guard.Level == canDelete {
		it.Kind = "mine"
	}
	if !n.Dir {
		it.Icon = ext(n.Name)
		if it.Icon == "" {
			it.Icon = "."
		}
		if c := class(n.Name); deep && (c == "exe" || c == "installer") {
			it.Icon = "p:" + p
			a.Product, a.Setup = strings.CutPrefix(d.remembered("p", p, n.Mod, func(p string) string {
				name, setup := d.sh.Product(p)
				if setup {
					return "\x01" + name
				}
				return name
			}), "\x01")
		}
		if deep && it.Guard.Level == canDelete {
			it.From = d.remembered("o", p, n.Mod, d.sh.Origin)
			a.Origin = it.From
		}
		it.Note = DescribeFile(n, a)
		if low(bk) == low(p) && w.what != "" && w.kind != "unk" { // C 盘最外层的系统文件
			it.Note = Note{Desc: w.what, Hint: ""}
		}
		if r := cleanFile(s); r != nil { // 有清理规则专门管着的文件，比如蓝屏记录
			it.Note, it.Clean = Note{Desc: tr(r.Name)}, r.ID
		}
		if it.Guard.Level != canDelete {
			it.Hint, it.Tag = "", ""
		}
		return it
	}
	it.Icon = "dir"
	var mix *Mix
	it.Size = -1
	if c := d.cached(p); c != nil {
		it.Size, mix = c.size, c.mix
	}
	n.Size = it.Size
	if n.Link {
		it.Size = 0
	}
	key := strings.ToLower(s)
	if isFar(key) {
		key = "c:" + key[2:]
	}
	if f, ok := fixedDirs[key]; ok {
		it.Note = Note{Desc: tr(f.Desc)}
		if key == "c:" {
			it.Desc = sayDrive(it.Desc, driveOf(p))
		}
		return it
	}
	exact := low(strings.Replace(bk, "~", strings.TrimRight(d.sh.Home(), `\`), 1)) == low(p) // 这个文件夹正好是词典里的一条
	if !exact {
		if x, ok := explainHere(s); ok { // 比账本分得更细的地方，词典里也可能有
			w, exact = x, true
		}
	}
	if exact && isFar(p) {
		if exact = w.match != "" || w.kind != "mine"; exact && w.what == n.Name { // 名字已经写在那了，说点别的
			if w.what, w.advice = w.advice, ""; w.match == "game" {
				w.what = tr("一个游戏")
			}
		}
	}
	a.Soft = softSpot(strings.ToLower(s) + `\`)
	if a.Soft && it.Guard.Level == mindful && w.kind == "data" && w.match != "" && w.advice != tr(says[0].advice) {
		it.Guard.Why = w.advice + strings.TrimSpace(tr("。")) // 聊天记录、存档、草稿这些，删之前说清楚
	}
	if exact && w.kind == "data" && a.Soft && appFolders[strings.ToLower(n.Name)] != "" {
		_, exact = explainHere(s) // 说的是外面那层，而这一层的名字自己就说明了用途，比如“网页缓存”
	}
	if exact && !n.Link && w.kind != "unk" {
		it.Note, it.Clean = Note{Desc: w.what, Unsure: w.match == ""}, w.clean
		if in := Inside(mix); it.Unsure && in != "" { // 只知道名字，就再说说里面有什么
			it.Desc += tr("。") + in
		}
		if it.Guard.Level == canDelete || w.kind == "model" || w.kind == "cache" {
			it.Hint = w.advice
		}
		return it
	}
	it.Note = DescribeFolder(n, mix, a)
	if mix == nil && it.Desc == tr("空文件夹") {
		it.Desc = ""
	}
	if it.Guard.Level != canDelete && it.Tag != "dup" && hub(n.Name) == "" {
		it.Hint, it.Tag = "", ""
	}
	return it
}

const maxRows = 1000

func (d *Desk) List(p string, fresh bool) Listing {
	if p == "" {
		p = d.sh.Home()
	}
	if len(p) == 2 {
		p += `\`
	}
	if !d.okPath(p) {
		return Listing{Err: tr("只能看电脑里装着的硬盘。")}
	}
	if len(p) > 3 {
		p = strings.TrimRight(p, `\`)
	}
	if fresh {
		d.forget(p)
	}
	now := time.Now()
	l := Listing{Items: []Item{}}
	l.Item = d.item(parent(p), Node{Name: base(p), Dir: true}, nil, now, false)
	l.Path = p
	l.Up = parent(p)
	if len(p) == 3 {
		l.Up, l.Name = "", sayDrive(tr("C 盘"), driveOf(p))
	}
	for q := p; ; q = parent(q) {
		name := base(q)
		if len(q) == 3 {
			name = sayDrive(tr("C 盘"), driveOf(p))
		} else if low(q) == low(d.sh.Home()) {
			name = tr("我的文件")
		}
		l.Crumbs = append([]Folder{{name, q}}, l.Crumbs...)
		if len(q) <= 3 {
			break
		}
	}
	nodes, err := d.sh.Read(p)
	if err != nil {
		l.Err = tr("打不开这个文件夹，可能已经不在了。")
		return l
	}
	// 先知道装了哪些软件，才说得清安装包还有没有用。第一次列名单可能要几秒，不能让页面空着等
	known := make(chan struct{})
	go func() { d.Softs(); close(known) }()
	select {
	case <-known:
	case <-time.After(400 * time.Millisecond):
		l.Busy = true // 页面过一会儿会再来要一次
	}
	have, vast := map[string]int64{}, map[string]bool{}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Size > nodes[j].Size })
	beside := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		if n.Dir {
			if c := d.cached(join(p, n.Name)); c != nil {
				n.Size = c.size
			} else if d.quick != nil && !n.Link {
				var dirs int
				if n.Size, dirs, _ = d.quick(join(p, n.Name)); n.Size > 0 {
					have[n.Name] = n.Size
					vast[n.Name] = dirs > 20000
				}
			}
		}
		beside[strings.ToLower(n.Name)] = n
	}
	var missing []string
	var sum int64
	shown := 0
	for _, n := range nodes {
		if !n.Dir {
			sum += n.Size
			if shown++; shown > maxRows {
				l.More++
				continue
			}
		}
		it := d.item(p, n, beside, now, shown <= 200)
		if s, ok := have[n.Name]; ok && it.Size < 0 { // 大小先给出来；说得清是什么的，就不用再进去看了
			it.Size = s
			if (it.Desc == "" || it.Unsure) && !vast[n.Name] { // 里面东西太多的，不为了说得细一点把硬盘翻个遍
				missing = append(missing, it.Path)
			}
		}
		if it.Size < 0 {
			missing = append(missing, it.Path)
		} else if n.Dir {
			sum += it.Size
		}
		l.Items = append(l.Items, it)
	}
	if len(missing) > 0 {
		d.fill(p, missing)
		l.Busy = true
	}
	l.Size = sum
	return l
}

// ---------- 打开、删除、撤销 ----------

func (d *Desk) Reveal(p string) error {
	if !validLocal(p) {
		return errors.New(tr("位置不对，没有打开"))
	}
	return d.sh.Reveal(p)
}

func (d *Desk) Task() Task { d.mu.Lock(); defer d.mu.Unlock(); return d.task }

func (d *Desk) begin(t Task) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.task.Busy {
		return false
	}
	t.Busy, t.Seq = true, d.task.Seq+1
	d.task = t
	return true
}

func (d *Desk) step(f func(*Task)) { d.mu.Lock(); f(&d.task); d.mu.Unlock() }

// 每一项都重新核对真实位置和保护规则，页面说了不算
func (d *Desk) Delete(paths []string, forever bool) error {
	if len(paths) == 0 || len(paths) > 2000 {
		return errors.New(tr("没有选中东西"))
	}
	if !d.begin(Task{Kind: "delete", Ever: forever}) {
		return errors.New(tr("上一件事还没做完"))
	}
	go func() {
		var moved []Moved
		for _, p := range paths {
			name := base(p)
			d.step(func(t *Task) { t.Name = name })
			fail := func(s string) { d.step(func(t *Task) { t.Fail = append(t.Fail, name+tr("：")+s) }) }
			if !d.okPath(p) {
				fail(tr("位置不对"))
				continue
			}
			if isFar(p) { // 别的盘上哪些是软件，全靠这份名单
				d.Softs()
			}
			n, err := d.sh.Real(p)
			if err != nil {
				fail(err.Error())
				continue
			}
			g := d.guard(p)
			if isFar(p) && n.Dir && g.Level != noDelete && g.Level != isAppDir { // 文件夹名是用户自己起的，看不出里面装着游戏库或软件，进去看一眼
				in, _ := d.sh.Read(p)
				for _, x := range in {
					if y := d.guard(join(p, x.Name)); x.Dir && !x.Link && (y.Level == noDelete || y.Level == isAppDir) {
						g = y
						break
					}
				}
			}
			if g.Level == noDelete || g.Level == isAppDir {
				fail(g.Why)
				continue
			}
			size := n.Size
			if n.Dir {
				if c, ok := d.sizeOf(p, func() bool { return true }); ok {
					size = c.size
				}
			}
			if forever {
				if g.Level != canDelete {
					fail(tr("软件的数据只能先进回收站"))
					continue
				}
				r := d.sh.Erase(p)
				d.forget(p)
				d.step(func(t *Task) { t.Bytes += r.Freed })
				if r.Skipped > 0 || r.Note != "" {
					fail(tr("有文件正在用，没有删干净"))
					continue
				}
			} else {
				m, err := d.sh.Recycle(p)
				if err != nil {
					fail(err.Error())
					continue
				}
				m.Size = size
				moved = append(moved, m)
				d.forget(p)
				d.step(func(t *Task) { t.Bytes += size })
			}
			d.step(func(t *Task) { t.Count++ })
		}
		d.mu.Lock()
		if len(moved) > 0 {
			d.moved = moved
		}
		d.task.Busy, d.task.Undo = false, len(moved) > 0
		d.mu.Unlock()
	}()
	return nil
}

func (d *Desk) Undo() error {
	d.mu.Lock()
	moved := d.moved
	d.mu.Unlock()
	if len(moved) == 0 {
		return errors.New(tr("没有可以撤销的"))
	}
	if !d.begin(Task{Kind: "undo"}) {
		return errors.New(tr("上一件事还没做完"))
	}
	go func() {
		for _, m := range moved {
			err := d.sh.Restore(m)
			d.forget(m.From)
			d.step(func(t *Task) {
				t.Name = base(m.From)
				if err != nil {
					t.Fail = append(t.Fail, base(m.From)+tr("：")+err.Error())
				} else {
					t.Count++
					t.Bytes += m.Size
				}
			})
		}
		d.mu.Lock()
		d.moved = nil
		d.task.Busy = false
		d.mu.Unlock()
	}()
	return nil
}

// ---------- 软件 ----------

func plainName(s string) string {
	s = strings.ToLower(s)
	if i := strings.IndexAny(s, "(（"); i > 0 {
		s = s[:i]
	}
	var b strings.Builder
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t-_.,®™", r) }) {
		if strings.Trim(w, "0123456789v") == "" || w == "x64" || w == "x86" || w == "64bit" || w == "bit" || w == "version" || w == "setup" || w == "installer" || w == "版本" {
			continue
		}
		b.WriteString(w)
	}
	return b.String()
}

// 太笼统、几家共用的名字，不能算到某个软件头上
var shared = func() map[string]bool {
	m := map[string]bool{"": true}
	for _, w := range strings.Fields("microsoft google tencent adobe temp packages programs commonfiles nvidia nvidiacorporation intel amd windows common app apps data cache bin python java node oracle apple mozilla bytedance kingsoft cbill application current client programfiles programdata games game software soft tools install appdata local locallow roaming users steamapps netease blizzard desktop launcher lib resources code public default") {
		m[w] = true
	}
	return m
}()

// 名字对不上文件夹名的常见软件。左边是软件名（小写，去掉版本号和空格），右边是它放数据的地方。
// appnames.go 里有的会自动对上，这里只写对不上的：软件登记的名字和表里不一样，或者数据放在用户文件夹里
var dataOf = map[string][]string{
	// 腾讯
	"微信": {`Tencent\WeChat`, `Tencent\xwechat`, `xwechat_files`, `WeChat Files`}, "企业微信": {`Tencent\WXWork`, `WXWork`}, "tim": {`Tencent\TIM`},
	"qq": {`Tencent\QQ`, `Tencent\QQNT`, `QQ`, `QQEX`, `Tencent Files`}, "腾讯qq": {`Tencent\QQ`, `Tencent Files`}, "腾讯会议": {`Tencent\WeMeet`}, "qq音乐": {`Tencent\QQMusic`},
	"wegame": {`WeGame`, `Tencent\WeGame`}, "腾讯手游助手": {`Tencent\MobileGamePC`, `TxGameAssistant`}, "应用宝": {`Tencent\Androws`}, "腾讯应用宝": {`Tencent\Androws`},
	// 字节跳动、阿里、百度、网易
	"飞书": {`LarkShell`, `Feishu`}, "feishu": {`LarkShell`, `Feishu`}, "lark": {`LarkInternational`, `LarkShell`}, "剪映专业版": {`JianyingPro`}, "剪映": {`JianyingPro`}, "抖音": {`douyin`}, "直播伴侣": {`webcast_mate`}, "抖音直播伴侣": {`webcast_mate`},
	"钉钉": {`DingTalk`}, "阿里云盘": {`aDrive`}, "千牛工作台": {`AliWorkbench`, `aliim`}, "千牛": {`AliWorkbench`, `aliim`}, "夸克": {`Quark`}, "夸克浏览器": {`Quark`}, "夸克网盘": {`quark-cloud-drive`}, "优酷": {`youku-app`, `youku`}, "优酷客户端": {`youku-app`, `youku`},
	"百度网盘": {`baidu\BaiduNetdisk`, `BaiduNetdisk`, `BaiduYunKernel`, `BaiduYunGuanjia`}, "百度输入法": {`Baidu\BaiduPinyin`},
	"网易云音乐": {`NetEase\CloudMusic`}, "uu加速器": {`Netease\UU`}, "网易uu加速器": {`Netease\UU`}, "uu远程": {`GameViewer`, `Netease\GameViewer`}, "网易uu远程": {`GameViewer`, `Netease\GameViewer`}, "网易有道词典": {`Yodao`, `Youdao\Dict`}, "网易有道翻译": {`Yodao`, `Youdao\Dict`},
	// 听歌、看视频、下载
	"哔哩哔哩": {`bilibili`}, "哔哩哔哩直播姬": {`livehime`}, "必剪": {`BCUT`, `BcutBilibili`}, "酷狗音乐": {`KuGou8`, `KuGou`}, "酷我音乐": {`kuwodata`, `KWMUSIC`}, "爱奇艺": {`IQIYI Video`, `iQIYI`}, "芒果tv": {`MGTV`, `芒果TV`}, "汽水音乐": {`SodaMusic`, `Soda Music`},
	"迅雷": {`Thunder Network`, `thunder`, `Thunderx`}, "internetdownloadmanager": {`IDM`},
	// 办公、输入法
	"wpsoffice": {`kingsoft`}, "搜狗输入法": {`SogouInput`, `SogouPY`, `SogouPY.users`}, "搜狗拼音输入法": {`SogouInput`, `SogouPY`, `SogouPY.users`}, "搜狗高速浏览器": {`SogouExplorer`, `Sogou\SogouExplorer`}, "讯飞输入法": {`iFlytek\iFlyIME`}, "希沃白板5": {`Seewo\EasiNote5`}, "学习通": {`cxstudy`},
	"vivo办公套件": {`pcsuite`}, "oppo互联": {`O+Connect`}, "华为手机助手": {`HiSuite`}, "cajviewer": {`TTKN`},
	// 安全、管家、远程
	"腾讯电脑管家": {`Tencent\QQPCMgr`, `QQPCMgr`}, "360安全卫士": {`360safe`}, "360安全浏览器": {`360se6`}, "360极速浏览器": {`360Chrome`}, "360极速浏览器x": {`360ChromeX`}, "360压缩": {`360zip`}, "火绒安全软件": {`Huorong`}, "鲁大师": {`Ludashi`}, "2345加速浏览器": {`2345Explorer`}, "驱动人生": {`DriveTheLife`, `DTLSoft`},
	"联想电脑管家": {`Lenovo\PCManager`}, "华为电脑管家": {`Comms\PCManager`, `Huawei\PCManager`}, "向日葵远程控制": {`Oray`}, "向日葵": {`Oray`}, "雷神加速器": {`leigod`}, "雷神网游加速器": {`leigod`},
	// 游戏
	"炉石传说": {`Blizzard\Hearthstone`}, "暴雪战网": {`Battle.net`, `Blizzard Entertainment`}, "battlenet": {`Battle.net`}, "英雄联盟": {`Riot Games`}, "小黑盒": {`heybox-desktop`, `HeyboxDesktop`, `heybox-desktop-updater`}, "米哈游启动器": {`miHoYo`}, "hoyoplay": {`HoYoPlay`, `Cognosphere`},
	"epicgameslauncher": {`EpicGamesLauncher`, `Epic`}, "ubisoftconnect": {`Ubisoft Game Launcher`}, "eaapp": {`EADesktop`, `EA Desktop`, `Electronic Arts\EA Desktop`}, "rockstargameslauncher": {`Rockstar Games`}, "goggalaxy": {`GOG.com`}, "完美世界竞技平台": {`Wmpvp`, `perfectworldarena`},
	"雷电模拟器": {`XuanZhi9`, `leidian9`}, "雷电模拟器9": {`XuanZhi9`, `leidian9`}, "bluestacksappplayer": {`BlueStacks_nxt`, `BlueStacks_nxt_cn`, `BlueStacks`}, "mumu模拟器": {`Netease\MuMuPlayer`}, "mumu模拟器12": {`Netease\MuMuPlayer`},
	// 浏览器、聊天
	"googlechrome": {`Google\Chrome`}, "googledrive": {`Google\DriveFS`}, "microsoftedge": {`Microsoft\Edge`}, "mozillafirefox": {`Mozilla\Firefox`}, "mozillathunderbird": {`Thunderbird`}, "brave": {`BraveSoftware`}, "opera": {`Opera Software`}, "operastable": {`Opera Software`}, "operagxstable": {`Opera Software\Opera GX Stable`},
	"zoomworkplace": {`Zoom`}, "yy语音": {`duowan`}, "yy": {`duowan`}, "kook": {`KOOK`, `kaiheila`},
	// 设计、外设
	"adobepremierepro": {`Adobe\Premiere Pro`}, "adobeaftereffects": {`Adobe\After Effects`}, "adobelightroomclassic": {`Adobe\Lightroom`}, "adobeacrobat": {`Adobe\Acrobat`}, "davinciresolve": {`Blackmagic Design\DaVinci Resolve`},
	"logitechghub": {`LGHUB`}, "logicoolghub": {`LGHUB`}, "logioptions+": {`LogiOptionsPlus`}, "razersynapse": {`Razer`}, "corsairicuesoftware": {`Corsair`}, "steelseriesgg": {`SteelSeries`}, "nvidiaapp": {`NVIDIA Corporation\NVIDIA App`},
	// 开发和 AI 工具
	"microsoftvisualstudiocode": {`Code`, `.vscode`}, "microsoftvisualstudiocodeinsiders": {`Code - Insiders`, `.vscode-insiders`}, "trae": {`Trae`, `.trae`}, "traecn": {`Trae CN`, `.trae-cn`}, "cursor": {`Cursor`, `.cursor`}, "windsurf": {`Windsurf`, `.windsurf`, `.codeium`}, "qoder": {`Qoder`, `.qoder`}, "kiro": {`Kiro`, `.kiro`}, "codebuddy": {`CodeBuddy`, `.codebuddy`}, "codebuddycn": {`CodeBuddy CN`, `.codebuddycn`},
	"dockerdesktop": {`Docker`, `.docker`}, "ollama": {`Ollama`, `.ollama`}, "lmstudio": {`LM Studio`, `.lmstudio`}, "cherrystudio": {`CherryStudio`, `.cherrystudio`}, "unityhub": {`UnityHub`}, "oraclevirtualbox": {`.VirtualBox`}, "vmwareworkstation": {`VMware`}, "anaconda3": {`.anaconda`, `.conda`},
}

// 从安装位置里找出说得上名字的那一层，比如 D:\Games\Hearthstone\bin → hearthstone
func dirName(dir string) string {
	p := strings.Split(dir, `\`)
	for i := len(p) - 1; i > 0; i-- {
		if k := plainName(p[i]); len(k) >= 3 && !shared[k] {
			return k
		}
	}
	return ""
}

func within(p, dir string) bool { return strings.HasPrefix(low(p)+`\`, low(dir)+`\`) }

// 给每个软件找出它在各处存的数据。对不上的宁可不算，不乱认
func (d *Desk) match(softs []Soft) {
	owner := map[string]bool{}
	give := func(i int, p string) {
		s := &softs[i]
		if owner[low(p)] || s.Dir != "" && within(p, s.Dir) {
			return
		}
		for _, q := range s.DataDirs {
			if within(p, q) || within(q, p) {
				return
			}
		}
		owner[low(p)] = true
		s.DataDirs = append(s.DataDirs, p)
	}
	roots := d.sh.DataRoots()
	chats := d.sh.ChatDirs()
	by := map[string][]int{}
	for i := range softs {
		s := &softs[i]
		pre := s.keys // 苹果的软件有编号，它的数据文件夹就叫这个编号
		s.keys = nil
		for _, k := range append(pre[:len(pre):len(pre)], plainName(s.Name), dirName(s.Dir)) {
			if len(k) >= 3 && !shared[k] {
				s.keys = append(s.keys, k)
				by[k] = append(by[k], i)
			}
		}
		if s.Store {
			continue
		}
		for _, sub := range dataOf[plainName(s.Name)] {
			for _, r := range roots {
				if n, err := d.sh.Real(join(r, sub)); err == nil && n.Dir {
					give(i, join(r, sub))
				}
			}
			for _, c := range chats {
				if strings.EqualFold(base(c), sub) {
					give(i, c)
				}
			}
		}
	}
	try := func(p, name string) {
		best := -1
		for _, i := range by[plainName(name)] {
			if softs[i].Store {
				continue
			}
			if exact := plainName(softs[i].Name) == plainName(name); best < 0 || exact { // 同名的优先，装在同一处的靠后
				if best = i; exact {
					break
				}
			}
		}
		if best >= 0 {
			give(best, p)
		}
	}
	known := func(p string) { // 文件夹名和软件名不一样的，查一下 appnames.go：LarkShell 就是飞书
		b := strings.ToLower(d.short(p)) + `\`
		if n, e, _ := nameOf(b); n != nil && e == len(b)-1 && !sayOf(n.say).many {
			try(p, strings.Trim(n.zh, "《》"))
			try(p, n.en)
		}
	}
	for _, r := range roots {
		if low(r) == low(d.sh.Home()) { // 用户文件夹里的只按上面的对照表认，不按名字猜
			continue
		}
		l, _ := d.sh.Read(r)
		for _, n := range l {
			if !n.Dir || n.Link {
				continue
			}
			p := join(r, n.Name)
			try(p, bareID(n.Name))
			known(p)
			if k := plainName(n.Name); k == "packages" || k == "temp" || k == "microsoft" || k == "programs" {
				continue
			}
			sub, _ := d.sh.Read(p)
			for _, x := range sub {
				if x.Dir && !x.Link {
					try(join(p, x.Name), x.Name)
					known(join(p, x.Name))
				}
			}
		}
	}
	for i := range softs {
		sort.Strings(softs[i].DataDirs)
	}
}

func (d *Desk) Softs() ([]Soft, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.softB && time.Since(d.softT) > keepFor {
		if d.softs == nil { // 第一次：名单很快，先给出来，大小慢慢算
			d.mu.Unlock()
			d.naming.Lock() // 几个页面一起来问的，等同一份
			d.mu.Lock()
			if d.softs == nil {
				d.mu.Unlock()
				l := d.sh.Apps()
				d.mu.Lock()
				d.softs = l
				setFarSofts(l)
			}
			d.naming.Unlock()
		}
		if !d.softB {
			d.softB = true
			go d.weigh()
		}
	}
	l := append([]Soft(nil), d.softs...)
	for i := range l {
		l[i].Fixed = tr(l[i].Fixed)
	}
	return l, d.softB
}

func (d *Desk) weigh() {
	l := d.sh.Apps()
	d.match(l)
	for i := range l {
		l[i].Size = -1
	}
	put := func() { d.mu.Lock(); d.softs = append([]Soft(nil), l...); d.mu.Unlock() }
	put()
	setFarSofts(l)
	full := map[string]int64{}
	size := func(p string) int64 {
		k := low(p)
		if n, ok := full[k]; ok {
			return n
		}
		if d.quick != nil {
			if n, _, ok := d.quick(p); ok {
				full[k] = n
				return n
			}
		}
		if c, ok := d.sizeOf(p, func() bool { return true }); ok {
			full[k] = c.size
		}
		return full[k]
	}
	first := map[string]int{}
	for i, s := range l {
		if _, ok := first[low(s.Dir)]; !ok && s.Dir != "" {
			first[low(s.Dir)] = i
		}
	}
	// 装在里面的其他软件（比如 Steam 里的游戏）各算各的，只减最近的一层
	inner := func(i int, p, skip string) (n int64) {
		var in []string
		for q, j := range first {
			if j != i && q != low(p) && within(q, p) && !(skip != "" && within(q, skip)) {
				in = append(in, q)
			}
		}
		for _, q := range in {
			nested := false
			for _, o := range in {
				nested = nested || o != q && within(q, o)
			}
			if !nested {
				n += size(q)
			}
		}
		return n
	}
	add := func(s *Soft, p string, n int64, data bool) {
		switch n = max(0, n); {
		case low(p)[:2] != "c:":
			s.Away += n
		case data:
			s.Data += n
		default:
			s.Size += n
		}
	}
	for i := range l {
		s := &l[i]
		s.Size = 0
		if s.Dir != "" && low(s.Dir)[:2] != "c:" {
			s.Drive = strings.ToUpper(s.Dir[:1])
		}
		switch j := first[low(s.Dir)]; {
		case s.Dir == "":
			s.Size, s.Guess = s.guess, s.guess > 0
		case j != i:
			s.With = l[j].Name
		default:
			add(s, s.Dir, size(s.Dir)-inner(i, s.Dir, ""), false)
		}
		for _, p := range s.DataDirs {
			own := ""
			if s.Dir != "" && within(s.Dir, p) { // 程序就装在数据文件夹里面，前面已经算过
				own = s.Dir
			}
			n := size(p) - inner(i, p, own)
			if own != "" {
				n -= size(own)
			}
			add(s, p, n, true)
		}
		if i%6 == 5 {
			put()
		}
	}
	put()
	d.mu.Lock()
	d.softB, d.softT = false, time.Now()
	d.mu.Unlock()
}

func (d *Desk) Uninstall(id string) error {
	l, _ := d.Softs()
	for _, s := range l {
		if s.ID != id {
			continue
		}
		if s.Fixed != "" {
			return errors.New(tr(s.Fixed))
		}
		if !d.begin(Task{Kind: "uninstall", Name: s.Name}) {
			return errors.New(tr("上一件事还没做完"))
		}
		go func() {
			err := d.sh.Uninstall(s)
			var left []Item
			if err == nil {
				d.mu.Lock()
				rest := d.softs[:0:0]
				for _, x := range d.softs {
					if x.ID != id {
						rest = append(rest, x)
					}
				}
				d.softs = rest
				d.mu.Unlock()
				setFarSofts(rest)
				for i, p := range append([]string{s.Dir}, s.DataDirs...) {
					if p == "" {
						continue
					}
					d.forget(p)
					if n, e := d.sh.Real(p); e == nil && n.Dir {
						d.sizeOf(p, func() bool { return true })
						it := d.item(parent(p), Node{Name: base(p), Dir: true, Mod: n.Mod}, nil, time.Now(), false)
						if it.Tag = ""; i == 0 {
							it.Tag = "program"
						}
						if it.Guard.Level == canDelete || it.Guard.Level == mindful {
							left = append(left, it)
						}
					}
				}
			}
			d.step(func(t *Task) {
				t.Busy, t.Gone, t.Left = false, err == nil, left
				if err != nil {
					t.Fail = []string{err.Error()}
				}
			})
		}()
		return nil
	}
	return errors.New(tr("没找到这个软件，可能已经卸载了"))
}

// ---------- 你的文件里，哪些可以考虑删 ----------

var findKinds = []Find{
	{ID: "installer", Name: "安装包", Why: "软件装好以后就用不上了，要用可以重新下载"},
	{ID: "extracted", Name: "已经解压过的压缩包", Why: "旁边就有解压出来的同名文件夹"},
	{ID: "dup", Name: "重复的文件", Why: "同一个文件夹里有大小一模一样的另一份"},
	{ID: "partial", Name: "没下载完的文件", Why: "下载中断留下的，打不开"},
	{ID: "chat", Name: "聊天软件里一年以前的视频和文件", Why: "删了以后，聊天里会打不开这些视频和文件，文字还在"},
	{ID: "video", Name: "很大的视频和录屏", Why: "看过、传完了的可以删，想留的建议搬到别的盘"},
	{ID: "old", Name: "一年多没动过的大文件", Why: "不一定没用，先看看再决定"},
}

const bigVideo = 500 << 20

// 聊天软件把收到的视频和文件按月放，一个月一个文件夹，名字是 2024-05 这样。
// 只认下面这几个位置里的月份文件夹；聊天记录本身（数据库）不在这些位置里
var chatSpots = []struct {
	root, app string
	subs      []chatSub
}{
	{"wechat files", "微信", []chatSub{{`*\FileStorage\Video`, "%s收到的视频"}, {`*\FileStorage\File`, "%s收到的文件"}}}, // 3.x
	{"xwechat_files", "微信", []chatSub{{`*\msg\video`, "%s收到的视频"}, {`*\msg\file`, "%s收到的文件"}}},                // 4.x
	{"wxwork", "企业微信", []chatSub{{`*\Cache\Video`, "%s收到的视频"}, {`*\Cache\File`, "%s收到的文件"}}},
	{"tencent files", "QQ", []chatSub{{`*\nt_qq\nt_data\Video`, "%s收到的视频"}, {`nt_qq\*\nt_data\Video`, "%s收到的视频"}}},
}

type chatSub struct{ path, name string }

var monthDir = regexp.MustCompile(`^(20\d\d)-(0[1-9]|1[0-2])$`)

func (d *Desk) oldChats(now time.Time, v string) (out []Item) {
	limit := now.AddDate(-1, 0, 0)
	roots := append(d.sh.ChatDirs(), join(d.sh.Home(), "xwechat_files"))
	seen := map[string]bool{}
	for _, root := range roots {
		if !validLocal(root) || driveOf(root) != v || seen[low(root)] { // 一次只看一个盘
			continue
		}
		seen[low(root)] = true
		if n, err := d.sh.Real(root); err != nil || !n.Dir || n.Link {
			continue
		}
		for _, spot := range chatSpots {
			if spot.root != strings.ToLower(base(root)) {
				continue
			}
			var got []Item
			who := map[string]string{} // 哪个文件夹是哪个账号的
			for _, sub := range spot.subs {
				d.descend(root, strings.Split(sub.path, `\`), "", func(dir, account string) {
					l, _ := d.sh.Read(dir)
					for _, n := range l {
						if !n.Dir || n.Link || !monthDir.MatchString(n.Name) {
							continue
						}
						at, _ := time.ParseInLocation("2006-01", n.Name, now.Location())
						if at.AddDate(0, 1, 0).After(limit) {
							continue
						}
						p := join(dir, n.Name)
						c, ok := d.sizeOf(p, func() bool { return true })
						// 有人会直接打开收到的文档接着改，一年内动过的整个月都不列
						if !ok || c.size < 5<<20 || c.mix.Last.After(limit) {
							continue
						}
						if d.guard(p).Level != mindful { // 应该属于“只能进回收站”的那一类；不是的话，说明位置不对
							continue
						}
						g := Guard{mindful, tr("删了以后，聊天里会打不开这些视频和文件，文字还在。")}
						who[p] = account
						got = append(got, Item{Name: trf(sub.name, at.Format(tr("2006 年 1 月"))), Path: p, Dir: true, Size: c.size, Mod: c.mix.Last.Unix(), Icon: "dir", Kind: "data", Guard: g,
							Note: Note{Desc: tr(spot.app) + tr("：") + Inside(c.mix), Tag: "chat"}})
					}
				})
			}
			many := map[string]bool{}
			for _, a := range who {
				many[a] = true
			}
			if len(many) > 1 { // 登过几个账号时要分得清是哪个，但只露最后几位
				for i := range got {
					got[i].Name += trf("（账号 …%s）", tail(who[got[i].Path], 4))
				}
			}
			out = append(out, got...)
		}
	}
	return out
}

// 沿着写好的几层往下找；* 那一层是账号，每个都进去看。遇到链接就不走了
func (d *Desk) descend(dir string, path []string, account string, f func(dir, account string)) {
	if len(path) == 0 {
		f(dir, account)
		return
	}
	l, _ := d.sh.Read(dir)
	for _, n := range l {
		if !n.Dir || n.Link || !wild(path[0], n.Name) {
			continue
		}
		a := account
		if path[0] == "*" {
			a = n.Name
		}
		d.descend(join(dir, n.Name), path[1:], a, f)
	}
}

func tail(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-n):])
}

// 里面是一整套互相配合的文件，单独挑出来删会坏
var notYours = map[string]bool{"node_modules": true, "venv": true, "env": true, "site-packages": true, "envs": true, "pkgs": true, "build": true, "dist": true, "target": true, "blobs": true, "snapshots": true, "wps cloud files": true, "wechatprojects": true}

func (d *Desk) Finds(fresh bool) ([]Find, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.findB && (fresh || time.Since(d.findT) > keepFor) {
		d.findB = true
		go d.search()
	}
	return d.finds, d.findB
}

// 别的盘上找到的；还没找完也先给看
type findSet struct {
	list []Find
	at   time.Time
	busy bool
}

func (d *Desk) FindsOn(v string, fresh bool) ([]Find, bool) {
	if v == "C:" {
		return d.Finds(fresh)
	}
	if d.far == nil || !d.far(v) {
		return []Find{}, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.farFind == nil {
		d.farFind = map[string]*findSet{}
	}
	f := d.farFind[v]
	if f == nil {
		f = &findSet{list: []Find{}}
		d.farFind[v] = f
	}
	if !f.busy && (fresh || time.Since(f.at) > keepFor) {
		f.busy = true
		go d.searchOn(v, f)
	}
	return f.list, f.busy
}

const farLook = 90 * time.Second // 别的盘可能有几百万个文件，又是机械硬盘：翻到点就停，翻到多少算多少

func (d *Desk) searchOn(v string, f *findSet) {
	stop, told := time.Now().Add(farLook), time.Now()
	put := func(by map[string][]Item, busy bool) {
		l := findsOf(by)
		d.mu.Lock()
		if f.list, f.busy = l, busy; !busy {
			f.at = time.Now()
		}
		d.mu.Unlock()
	}
	put(d.gather([]string{v + `\`}, v, func(by map[string][]Item) bool {
		if time.Since(told) > 2*time.Second {
			told = time.Now()
			put(by, true)
		}
		return time.Now().Before(stop)
	}), false)
}

func (d *Desk) search() {
	var l []string
	for _, f := range d.places() {
		l = append(l, f.Path)
	}
	out := findsOf(d.gather(l, "C:", func(map[string][]Item) bool { return true }))
	d.mu.Lock()
	d.finds, d.findT, d.findB = out, time.Now(), false
	d.mu.Unlock()
}

// 别的盘上，软件、游戏、系统、聊天记录这些不翻：里面的东西不是一个一个删的
func skipFar(p string) bool {
	w, _ := lookFar(p)
	return w.kind != "mine"
}

func (d *Desk) gather(roots []string, v string, more func(map[string][]Item) bool) map[string][]Item {
	d.Softs()
	now := time.Now()
	by := map[string][]Item{}
	var walk func(p string, depth int)
	walk = func(p string, depth int) {
		if !more(by) {
			return
		}
		nodes, _ := d.sh.Read(p)
		beside := make(map[string]Node, len(nodes))
		for _, n := range nodes {
			beside[strings.ToLower(n.Name)] = n
		}
		for _, n := range nodes {
			if n.Link {
				continue
			}
			if n.Dir {
				if k := strings.ToLower(n.Name); depth < 8 && delicate[k] == "" && !notYours[k] && !strings.HasPrefix(k, ".") && packed[ext(k)] == "" && !(v != "C:" && (k[0] == '$' || depth < 4 && skipFar(join(p, n.Name)))) {
					walk(join(p, n.Name), depth+1)
				}
				continue
			}
			if n.Size < 5<<20 {
				continue
			}
			c := class(n.Name)
			if c == "exe" && depth > 1 { // 藏在深处的 setup.exe 多半是某个软件的一部分
				continue
			}
			big := c == "video" && n.Size >= bigVideo
			if c != "exe" && !big && DescribeFile(n, Around{Beside: beside, Now: now}).Tag == "" {
				continue
			}
			it := d.item(p, n, beside, now, true)
			if it.Tag == "" && big {
				it.Tag = "video"
			}
			if it.Tag != "" && it.Guard.Level == canDelete {
				by[it.Tag] = append(by[it.Tag], it)
			}
		}
	}
	for _, r := range roots {
		if v == "C:" {
			walk(r, 0)
		} else {
			walk(r, -1) // 从盘的最外层开始，多一层
		}
	}
	by["chat"] = d.oldChats(now, v)
	return by
}

func findsOf(by map[string][]Item) []Find {
	out := []Find{}
	for _, k := range findKinds {
		k.Items, k.Name, k.Why = append([]Item(nil), by[k.ID]...), trMany(k.Name), tr(k.Why)
		for _, x := range k.Items {
			k.Size += x.Size
		}
		if k.Count = len(k.Items); k.Count == 0 {
			continue
		}
		sort.Slice(k.Items, func(i, j int) bool { return k.Items[i].Size > k.Items[j].Size })
		if len(k.Items) > 300 {
			k.Items = k.Items[:300]
		}
		out = append(out, k)
	}
	return out
}

func sortBy[T any](l []T, less func(a, b T) bool) {
	sort.SliceStable(l, func(i, j int) bool { return less(l[i], l[j]) })
}
