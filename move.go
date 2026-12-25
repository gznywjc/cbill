package main

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 搬到别的盘。动的是用户最重要的文件，所以只有一条规矩：
// 新的那份一个字节一个字节核对过、真正写到盘上以后，才动原来的；在那之前出任何事，原来的都原样留在原处。
//
// 顺序（每一步之前先把打算写进 move.json，断电以后靠它收拾）：
//   1. 看：能不能搬，放不放得下，有没有谁正开着
//   2. 复制到目标旁边的临时名字，边读边算每个文件的指纹；让系统把它们真正写到盘上
//   3. 从盘上重新读回来，逐个文件比对指纹
//   4. 换：目标改成正式名字 → 原来的改名让开（有谁开着就改不动，等于最后一道检查）→
//      再看一遍原来的有没有变过 → 软件的数据还要在原位置留一个入口，并确认从那里读得到
//   5. 最后才删让开的那份
// 第 4 步做完之前出错或断电，一律改回去；第 5 步开始以后，新的那份就是正本，接着删完就行。
// 收拾的时候拿不准，就两份都留着，告诉用户在哪，绝不猜。

// ---------- 能不能搬、怎么搬 ----------

const (
	moveFile   = "file"
	moveFolder = "folder"
	moveLink   = "link" // 软件的数据：搬走后在原位置留一个入口，软件照常用
)

// 可以留入口搬走的软件数据，只认这里写着的。想加一条，先查清楚这个软件认不认“入口”（目录联接）：
//   - 剪映 / CapCut：有人这样搬过，照常能用
//   - 几个模型文件夹：Python 工具，会顺着入口找到真实位置，官方也支持把它们放在别处
//   - Gradle、Maven：官方支持放在别处，也有人用入口搬过
//
// Ollama 不行：0.40 起，模型放在入口后面它就一个都认不出来（github.com/ollama/ollama/pull/18949）
var linkable = []struct{ at, who string }{
	{`~\AppData\Local\JianyingPro\User Data`, "剪映"}, {`~\AppData\Local\CapCut\User Data`, "CapCut"},
	{`~\.cache\huggingface`, "Hugging Face"}, {`~\.cache\modelscope`, "ModelScope"}, {`~\.modelscope`, "ModelScope"}, {`~\.cache\whisper`, "Whisper"},
	{`~\.gradle`, "Gradle"}, {`~\.m2`, "Maven"},
}

func linkOwner(s string) string { // 是哪个软件的；空的就是不在上面
	for _, x := range linkables() {
		if strings.EqualFold(x.at, s) {
			return tr(x.who)
		}
	}
	return ""
}

// 软件自己就能换位置的，让它自己换最稳妥，这里不插手
var ownMove = map[string]string{
	"xwechat_files": "微信自己就能换地方存：打开微信的“设置 → 账号与存储 → 存储位置”，点“更改”",
	"wechat files":  "微信自己就能换地方存：在微信的“设置”里找“文件管理”或“账号与存储”，点“更改”",
	"wxwork":        "请在企业微信自己的设置里改存放位置，这样最稳妥",
	"tencent files": "QQ 自己就能换地方存：打开 QQ 的“设置 → 存储管理”，在那里改保存位置",
	".ollama":       "Ollama 的模型搬走后它会认不出来，请按它官网的说明换位置（设置 OLLAMA_MODELS）",
	"onedrive":      "这里和云端同步，搬走会影响同步",
	"dropbox":       "这里和云端同步，搬走会影响同步",
	"iclouddrive":   "这里和云端同步，搬走会影响同步",
}

func homeShort(p, home string) string { // 用户文件夹换成 ~，全小写
	q, h := low(p), low(home)
	if h != "" && (q == h || strings.HasPrefix(q, h+`\`)) {
		return "~" + q[len(h):]
	}
	return q
}

// MoveHow 这一项能不能搬、用哪种搬法。只看路径，不碰硬盘，列文件夹时可以每一项都问。
// how 为空就是不能搬；这时 why 要是有话，就是值得告诉用户的（比如“微信自己就能换地方存”）
func MoveHow(p, home string, dir bool, g Guard) (how, why string) {
	if !validPath(p) || low(home) == "" {
		return "", ""
	}
	s := homeShort(p, home)
	if dir && linkOwner(s) != "" {
		return moveLink, ""
	}
	for _, x := range strings.Split(strings.ToLower(s), `\`) {
		if strings.HasPrefix(x, "onedrive - ") { // 单位的 OneDrive，后面跟着单位名
			x = "onedrive"
		}
		if w := ownMove[x]; w != "" && strings.HasPrefix(s, "~") {
			return "", tr(w)
		}
	}
	if posix() {
		if why = stayUnix(s, dir); why != "" {
			return "", why
		}
	}
	if g.Level != canDelete || !strings.HasPrefix(s, `~\`) {
		return "", ""
	}
	if !dir {
		return moveFile, ""
	}
	if k := Explain(Bucket(p + `\x`)).kind; k != "mine" && k != "unk" { // 比如装在用户文件夹里的 Anaconda
		return "", tr("这是软件要用的文件夹，搬走以后它就用不了了")
	}
	return moveFolder, ""
}

// ---------- 和界面说话用的 ----------

type MoveDrive struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
	slow  bool   // 机械硬盘
	out   bool   // 外接的，会被拔掉
	loose bool   // 不是一开机就接上的，软件的数据不能放
}

func (d *MoveDrive) say() string { // Mac 和 Linux 上没有盘符，说硬盘的名字
	if posix() {
		return d.Label
	}
	return d.Name
}

type MoveState struct {
	Busy  bool   `json:"busy"`
	Name  string `json:"name"`
	Step  string `json:"step"` // look 看 / copy 复制 / check 核对 / switch 换过去 / done 完了
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	OK    bool   `json:"ok"`
	Err   string `json:"err"`
	Back  bool   `json:"back"`
}

type MoveCheck struct {
	OK    bool     `json:"ok"`
	Why   string   `json:"why"`
	Size  int64    `json:"size"`
	Files int      `json:"files"`
	To    string   `json:"to"`
	How   string   `json:"how"`
	Tips  []string `json:"tips"`
	Busy  []string `json:"busy"`
}

type MovedItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
	How  string `json:"how"`
	OK   bool   `json:"ok"`
	Why  string `json:"why"`
	Left bool   `json:"left,omitempty"` // 不是搬走的东西，是出过意外后多留下的一份，To 是它在哪
}

// ---------- 文件系统 ----------

// 一棵文件树，上级总在下级前面；第 0 个是它自己
type moveTree []moveEnt

type moveEnt struct {
	name           string
	up             int32
	dir            bool
	attr           uint32
	size           int64 // 内容有多长
	room           int64 // 要占多少地方；中间有大段空洞的文件比 size 小
	made, mod, chg int64
	id             uint64
	sum            [32]byte // 内容的指纹，含附带的数据流
}

func (t moveTree) rel(i int) string { // 开头带 \；自己是空的
	if i == 0 {
		return ""
	}
	return t.rel(int(t[i].up)) + `\` + t[i].name
}

func (t moveTree) count() (files int, size int64) {
	for _, e := range t {
		if !e.dir {
			files++
			size += e.size
		}
	}
	return
}

type place int

const (
	noThing  place = iota // 确实没有
	realFile              // 真正的文件
	realDir               // 真正的文件夹
	linkDir               // 指向别处的入口
	noDrive               // 那个盘现在不在
	unsure                // 问不出来，当作“可能有”
)

func (x place) real() bool { return x == realFile || x == realDir }

// 路径都是完整的 Windows 路径。任何一步拿不准都要报错，不能装作没事
type moveFS interface {
	Drives() []MoveDrive // 能搬去的盘，不含 C 盘
	Free(drive string) (int64, error)
	Kind(p string) place
	Real(p string) (string, error)                                             // 核对真实位置，返回写法统一的路径
	Sweep(dir string)                                                          // 从这里往外，把我们建的空文件夹收掉
	Target(p string) string                                                    // 入口指向哪
	Walk(p string, exact bool, stop func() bool) (moveTree, error)             // 遇到不能搬的东西就报错；exact 时逐个打开看，不信目录里的登记
	Busy(p string, t moveTree, limit time.Duration, stop func() bool) []string // 谁正开着里面的东西
	Parents(dir string, note bool) error                                       // 建好外层文件夹；note 为真时放一张“别删”的说明
	MakeDir(p string, top, private bool) error                                 // 已经有了就报错
	Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) error
	Dress(from, to string, e *moveEnt) error // 文件夹：里面都放好以后，补上时间和属性
	Sum(p string, tick func(int64) error) ([32]byte, int64, error)
	Rename(p, name string) error   // 在同一个文件夹里改名；有同名的就报错
	Link(p, target string) error   // 建入口
	Unlink(p string) error         // 只去掉入口本身
	Drop(p string, dir bool) error // 删一个文件，或一个空文件夹
	Flush(drive string) error      // 让系统把写过的都真正放到盘上
	Load(name string) ([]byte, error)
	Save(name string, b []byte) error // 要么全是新的，要么全是旧的，回来时已经在盘上
	Enter() (leave func())            // 干活时放低优先级，别让电脑睡着
}

// ---------- 记录 ----------

const (
	doCopy = "copy" // 正在复制，原来的还没动
	doSwap = "swap" // 新的已经核对好，正在换
	doDrop = "drop" // 换好了，正在删让开的那份
)

type moveJob struct {
	ID, Name, How string
	Back          bool   `json:",omitempty"`
	Src, Dst      string // 从哪到哪
	Tmp, Aside    string // 没搬完时的名字；原来的让开后的名字
	Phase         string
	Size          int64
	Item          string `json:",omitempty"` // 搬回来的是哪一条
}

func (j *moveJob) link() bool { return j.How == moveLink }

type moveLog struct {
	Jobs []moveJob   // 没做完的
	Done []MovedItem // 搬走了的
	Left []MovedItem // 出过意外多留下的
}

const moveLogName = "move.json"

type Mover struct {
	fs    moveFS
	home  string
	guard func(string) Guard
	moved func(string) // 位置变了，让文件页重新量
	now   func() time.Time
	pause time.Duration // 重试之前等多久
	into  string        // 自测时改成自己的测试文件夹；平时是空的，搬到选中那个盘的最外层
	work  sync.Mutex    // 一次只做一件
	stop  atomic.Bool
	mu    sync.Mutex
	st    MoveState
	log   moveLog
}

func NewMover(fs moveFS, home string, guard func(string) Guard, moved func(string)) *Mover {
	m := &Mover{fs: fs, home: home, guard: guard, moved: moved, now: time.Now, pause: 300 * time.Millisecond}
	if b, err := fs.Load(moveLogName); err == nil && len(b) > 0 {
		if json.Unmarshal(b, &m.log) != nil { // 正常不会坏；真坏了就留着备查，东西本身都还在
			fs.Save("move-broken.json", b)
			m.log = moveLog{}
		}
	}
	return m
}

// 改记录：先写到盘上，写成了才算数
func (m *Mover) note(f func(l *moveLog)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := moveLog{append([]moveJob(nil), m.log.Jobs...), append([]MovedItem(nil), m.log.Done...), append([]MovedItem(nil), m.log.Left...)}
	f(&l)
	b, err := json.MarshalIndent(l, "", " ")
	if err == nil {
		err = m.fs.Save(moveLogName, b)
	}
	if err != nil {
		return errors.New(tr("C 盘满得连记录都写不下，请先清出一点空间"))
	}
	m.log = l
	return nil
}

func (m *Mover) phase(j *moveJob, p string, more func(l *moveLog)) error {
	next := *j
	next.Phase = p
	err := m.note(func(l *moveLog) {
		found := false
		for i := range l.Jobs {
			if l.Jobs[i].ID == j.ID {
				l.Jobs[i], found = next, true
			}
		}
		if !found {
			l.Jobs = append(l.Jobs, next)
		}
		if more != nil {
			more(l)
		}
	})
	if err == nil {
		*j = next
	}
	return err
}

func (m *Mover) over(j *moveJob, more func(l *moveLog)) error { // 这件事了结了
	return m.note(func(l *moveLog) {
		for i := range l.Jobs {
			if l.Jobs[i].ID == j.ID {
				l.Jobs = append(l.Jobs[:i:i], l.Jobs[i+1:]...)
				break
			}
		}
		if more != nil {
			more(l)
		}
	})
}

// 多留下的一份，记下来给用户看
func (m *Mover) leave(l *moveLog, j *moveJob, at, why string) {
	for _, x := range l.Left {
		if low(x.To) == low(at) {
			return
		}
	}
	l.Left = append(l.Left, MovedItem{ID: j.ID + "-" + strconv.Itoa(len(l.Left)), Name: j.Name, From: j.Src, To: at, Size: j.Size, At: m.now().Unix(), How: j.How, Why: why, Left: true})
}

// ---------- 名字 ----------

const (
	rootZh   = "从 C 盘搬来的"
	rootEn   = "Moved from C"
	rootSoft = "MovedFromC" // 软件的数据：有些软件会顺着入口拿到真实位置，路径里有中文或空格就出错
	asideZh  = ".搬家前的原件"
	halfZh   = ".没搬完"
)

// 放在别的盘最外层的两个文件夹。zh 是你自己的东西，soft 是软件的数据
func rootNames() (zh, en, soft string) {
	if posix() {
		return "从这台电脑搬来的", "Moved from this computer", "MovedFromComputer"
	}
	return rootZh, rootEn, rootSoft
}

func both(zh string) []string { return []string{zh, inEnglish[zh]} }

func wide(s string) int { // Windows 按这个数算长度
	n := 0
	for _, r := range s {
		if n++; r > 0xffff {
			n++
		}
	}
	return n
}

// 临时名字要让人一眼看懂：万一记录丢了，用户自己也认得出来
func (m *Mover) spare(p, tail string) (string, error) {
	tail, name := tr(tail), base(p)
	for nameSize(name+tail)+4 > 255 {
		r := []rune(name)
		name = string(r[:len(r)-1])
	}
	for i := 1; i < 100; i++ {
		q := join(parent(p), name+tail)
		if i > 1 {
			q += " " + strconv.Itoa(i)
		}
		if k := m.fs.Kind(q); k == noThing {
			return q, nil
		} else if k == unsure || k == noDrive {
			break
		}
	}
	return "", errors.New(tr("那个盘现在打不开"))
}

func (m *Mover) unused(p string, dir bool) (string, error) { // 已经有同名的，就叫“名字 (2)”
	stem, tail := p, ""
	if !dir {
		if i := strings.LastIndexByte(p, '.'); i > strings.LastIndexByte(p, '\\')+1 {
			stem, tail = p[:i], p[i:]
		}
	}
	for i := 1; i < 1000; i++ {
		q := p
		if i > 1 {
			q = stem + " (" + strconv.Itoa(i) + ")" + tail
		}
		if k := m.fs.Kind(q); k == noThing && !m.taken(q) {
			return q, nil
		} else if k == unsure || k == noDrive {
			break
		}
	}
	return "", errors.New(tr("那个盘现在打不开"))
}

func (m *Mover) taken(p string) bool { // 那个盘临时不在，或东西被删了，名字也先留着
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.log.Done {
		if low(x.To) == low(p) {
			return true
		}
	}
	return false
}

func (m *Mover) goal(p, drive, how string) string {
	root, _, soft := rootNames()
	if root = tr(root); how == moveLink {
		root = soft
	}
	rel := strings.TrimPrefix(p[2:], `\`)
	if h := strings.TrimRight(m.home, `\`); len(p) > len(h) && strings.EqualFold(p[:len(h)+1], h+`\`) {
		rel = p[len(h)+1:]
	}
	if m.into != "" {
		drive = m.into
	}
	return drive + `\` + root + `\` + rel
}

// 目标必须在我们自己建的文件夹里
func (m *Mover) ourPlace(p string) bool {
	if !validDrive(p) {
		return false
	}
	if m.into != "" {
		if !within(p, m.into) {
			return false
		}
		p = "X:" + p[len(m.into):]
	} else if validPath(p) {
		return false
	}
	s := strings.Split(p, `\`)
	zh, en, soft := rootNames()
	return len(s) >= 3 && (strings.EqualFold(s[1], zh) || strings.EqualFold(s[1], en) || strings.EqualFold(s[1], soft))
}

// 任何一个盘上的完整路径。Mac 和 Linux 上别的硬盘也给个字母，只在这里面用，见 move_unix.go
func validDrive(p string) bool {
	if posix() && len(p) > 2 && p[0] >= 'A' && p[0] <= 'Z' {
		return validLocal("C" + p[1:])
	}
	return validLocal(p)
}

func isSpare(p, of, tail string) bool {
	if low(parent(p)) != low(parent(of)) {
		return false
	}
	for _, t := range both(tail) {
		if t != "" && strings.Contains(base(p), t) {
			return true
		}
	}
	return false
}

// 记录文件就在用户自己的文件夹里，别的程序也能改；照着它动手之前，按同样的规矩再核对一遍
func (m *Mover) sane(j *moveJob) bool {
	in, out := j.Src, j.Dst
	if j.Back {
		in, out = out, in
	}
	return m.mine(in) && m.ourPlace(out) && isSpare(j.Aside, j.Src, asideZh) && isSpare(j.Tmp, j.Dst, halfZh)
}

// 只要是用户自己文件夹里、不是系统要用的，就可以放回去。
// 不用 MoveHow：以后规则改了，以前搬走的也得能搬回来
func (m *Mover) mine(p string) bool {
	return validPath(p) && strings.HasPrefix(homeShort(p, m.home), `~\`) && GuardOf(p, m.home, nil).Level != noDelete
}

// ---------- 看一遍 ----------

const (
	spareD    = 2 << 30 // 目标盘搬完至少还剩这么多
	spareC    = 5 << 30 // C 盘要多留一点，太满了 Windows 会出毛病
	maxMove   = 400000  // 文件再多就不搬了：核对要花太久，记着它们也太占内存
	lookLimit = 4 * time.Second
)

func (m *Mover) Drives() []MoveDrive {
	if m == nil {
		return []MoveDrive{}
	}
	return append([]MoveDrive{}, m.fs.Drives()...)
}

func driveName(s string) string { // "D"、"D:"、"D:\" 都认
	s = strings.TrimSuffix(strings.TrimSuffix(strings.ToUpper(s), `\`), ":")
	if len(s) != 1 || s[0] < 'A' || s[0] > 'Z' || s == "C" {
		return ""
	}
	return s + ":"
}

// Check 搬之前看一眼，不动任何东西
func (m *Mover) Check(p, drive string) MoveCheck {
	c, _, _ := m.look(p, drive, true)
	return c
}

func (m *Mover) look(p, drive string, quick bool) (c MoveCheck, j *moveJob, t moveTree) {
	c.Tips, c.Busy = []string{}, []string{}
	no := func(s string) (MoveCheck, *moveJob, moveTree) { c.OK, c.Why = false, s; return c, nil, nil }
	stop := m.stop.Load
	if quick {
		stop = func() bool { return false }
	}
	p = strings.TrimRight(p, `\`)
	if !validPath(p + `\`) {
		return no(tr("位置不对"))
	}
	p, err := m.fs.Real(p)
	if err != nil {
		return no(err.Error())
	}
	kind := m.fs.Kind(p)
	if kind == linkDir {
		return no(tr("这里已经是指向别处的入口了，不占地方"))
	} else if !kind.real() {
		return no(tr("已经不在了"))
	}
	how, why := MoveHow(p, m.home, kind == realDir, m.guard(p))
	if how == "" {
		if why == "" {
			why = tr("这个不能搬，搬走了系统或者软件会出问题")
		}
		return no(why)
	}
	c.How = how
	drive = driveName(drive)
	var to *MoveDrive
	for _, d := range m.fs.Drives() {
		if drive != "" && driveName(d.Name) == drive {
			to = &d
		}
	}
	if to == nil {
		return no(tr("这个盘不能放：只能搬到电脑里装着的、NTFS 格式的硬盘"))
	}
	if how == moveLink && to.loose {
		return no(trf("“%s”不是一开机就接上的。软件的数据放过去，软件一打开就找不到它了", to.say()))
	}
	m.mu.Lock()
	for _, x := range m.log.Done {
		if within(x.From, p) && x.How == moveLink { // 里面有一部分已经搬走，留着入口
			why = trf("里面的“%s”已经搬走了，请先把它搬回来", x.Name)
		}
	}
	m.mu.Unlock()
	if why != "" {
		return no(why)
	}
	if t, err = m.fs.Walk(p, false, stop); err != nil {
		return no(err.Error())
	}
	c.Files, c.Size = t.count()
	if c.Files > maxMove {
		return no(tr("里面的文件太多了，搬起来太久，没有动"))
	}
	if c.To, err = m.unused(m.goal(p, drive, how), kind == realDir); err != nil {
		return no(err.Error())
	}
	if need := t.room(); to.Free < need+spareD {
		return no(trf("%s 盘放不下：要 %s，还要给它留 2 GB，现在只剩 %s", to.say(), Plain(need), Plain(to.Free)))
	}
	if (posix() || how != moveLink) && tooLong(p, c.To, t) {
		return no(tr("里面的文件夹套得太深、名字太长，搬过去会打不开"))
	}
	limit := time.Duration(0)
	if quick {
		limit = lookLimit
		defer func() { c.To = m.show(c.To) }()
	}
	c.Busy = append(c.Busy, m.fs.Busy(p, t, limit, stop)...)
	c.Tips = m.tips(p, how, to)
	if len(c.Busy) > 0 {
		return no(inUseBy(c.Busy))
	}
	c.OK = true
	j = &moveJob{ID: strings.ToLower(secret()[:12]), Name: base(p), How: how, Src: p, Dst: c.To, Size: c.Size, Phase: doCopy}
	if how == moveLink {
		j.Name = linkOwner(homeShort(p, m.home))
	}
	if j.Aside, err = m.spare(j.Src, asideZh); err == nil {
		j.Tmp, err = m.spare(j.Dst, halfZh)
	}
	if err != nil {
		return no(err.Error())
	}
	return c, j, t
}

func (t moveTree) room() (n int64) {
	for _, e := range t {
		n += (e.room + 4095) &^ 4095
		if e.dir || e.room < 4096 {
			n += 4096
		}
	}
	return
}

// 路径超过 259 个字，很多软件就打不开了。原来就超的不算，它本来就这样
func tooLong(from, to string, t moveTree) bool {
	if posix() {
		return deepUnix(to, t)
	}
	more := wide(to) - wide(from)
	if more <= 0 {
		return false
	}
	long := make([]int32, len(t))
	for i, e := range t {
		limit := 259
		if i == 0 {
			long[i] = int32(wide(from))
		} else {
			long[i] = long[e.up] + 1 + int32(wide(e.name))
		}
		if e.dir {
			limit = 247
		}
		if n := int(long[i]); n <= limit && n+more > limit {
			return true
		}
	}
	return false
}

func (m *Mover) tips(p, how string, d *MoveDrive) []string {
	var out []string
	if how == moveLink {
		who := linkOwner(homeShort(p, m.home))
		out = append(out, trf("搬之前先退出%s，搬的时候也别打开它", spaced2(who)), trf("搬走以后软件照常用，以后新存的也直接进 %s 盘。原来的位置会留一个入口，别删它", d.say()), trf("以后 %s 盘坏了或者拆了，这些东西就打不开了", d.say()))
		if d.slow {
			out = append(out, trf("%s 盘是机械硬盘，搬过去以后打开会慢一些", d.say()))
		}
		return out
	}
	if d.out {
		out = append(out, trf("拔了“%s”就打不开它，插回来就好", d.say()))
	}
	s := strings.Split(strings.ToLower(homeShort(p, m.home)), `\`)
	if len(s) == 2 && how == moveFolder || len(s) == 3 && s[1] == "documents" && how == moveFolder {
		out = append(out, tr("如果它是某个软件自己建的文件夹，先别搬，搬走后那个软件会找不到它"))
	}
	return append(out, tr("要是有软件正用着这些文件，比如剪映草稿里的素材，搬走后它会找不到，要重新指一下位置"), tr("原来的快捷方式和“最近打开”会失效，以后到新的位置找"))
}

func inUseBy(l []string) string {
	s := strings.Join(l, tr("、"))
	if s[len(s)-1] < 0x80 && !english.Load() {
		s += " "
	}
	return trf("%s正开着里面的东西，请先把它退出", s)
}

func spaced2(name string) string { // 中文后面接英文名时空一格
	if name != "" && name[0] < 0x80 {
		return " " + name
	}
	return name
}

// ---------- 搬走、搬回来 ----------

var errStop = errors.New("stop")

func (m *Mover) State() MoveState {
	if m == nil {
		return MoveState{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

func (m *Mover) Busy() bool { return m != nil && m.State().Busy }

func (m *Mover) set(f func(*MoveState)) { m.mu.Lock(); f(&m.st); m.mu.Unlock() }

func (m *Mover) begin(name string, back bool) error {
	if !m.work.TryLock() {
		return errors.New(tr("上一件事还没做完"))
	}
	m.stop.Store(false)
	m.set(func(s *MoveState) { *s = MoveState{Busy: true, Name: name, Step: "look", Back: back} })
	return nil
}

func (m *Mover) end(ok bool, text string) {
	m.set(func(s *MoveState) { s.Busy, s.Step, s.OK, s.Err = false, "done", ok, text })
	m.work.Unlock()
}

// Start 开始搬走。马上返回，进度看 State
func (m *Mover) Start(p, drive string) error {
	how, why := MoveHow(p, m.home, true, m.guard(p)) // 先挡掉明显不行的；是文件还是文件夹，到 look 里再认
	if how == "" {
		if why == "" {
			why = tr("这个不能搬，搬走了系统或者软件会出问题")
		}
		return errors.New(why)
	}
	if driveName(drive) == "" {
		return errors.New(tr("没有选搬到哪个盘"))
	}
	name := base(p)
	if how == moveLink {
		name = linkOwner(homeShort(p, m.home))
	}
	if err := m.begin(name, false); err != nil {
		return err
	}
	go m.out(p, drive)
	return nil
}

func (m *Mover) out(p, drive string) {
	defer m.fs.Enter()()
	m.settle()
	c, j, t := m.look(p, drive, false)
	if m.stop.Load() {
		m.end(false, tr("已经取消，东西都在原处"))
	} else if !c.OK {
		m.end(false, c.Why)
	} else {
		m.carry(j, t)
	}
}

// Back 搬回原来的位置
func (m *Mover) Back(id string) error {
	it, ok := m.find(id)
	if !ok {
		return errors.New(tr("列表里没有这一条"))
	}
	if _, why := m.standing(it); !m.fs.Kind(it.To).real() {
		return errors.New(why)
	}
	if err := m.begin(it.Name, true); err != nil {
		return err
	}
	go m.in(it)
	return nil
}

func (m *Mover) in(it MovedItem) {
	defer m.fs.Enter()()
	m.settle()
	j, t, err := m.lookBack(it)
	if m.stop.Load() {
		m.end(false, tr("已经取消，东西都在原处"))
	} else if err != nil {
		m.end(false, err.Error())
	} else {
		m.carry(j, t)
	}
}

func (m *Mover) lookBack(it MovedItem) (*moveJob, moveTree, error) {
	no := func(s string) (*moveJob, moveTree, error) { return nil, nil, errors.New(s) }
	if !m.mine(it.From) || !m.ourPlace(it.To) {
		return no(tr("这一条记录不对，没有动"))
	}
	src, err := m.fs.Real(it.To)
	if err != nil {
		return nil, nil, err
	}
	if !m.fs.Kind(src).real() {
		return no(tr("那边的东西已经不在了"))
	}
	switch m.fs.Kind(it.From) {
	case noThing:
	case linkDir:
		if it.How != moveLink || low(m.fs.Target(it.From)) != low(it.To) {
			return no(tr("原来的位置现在指向了别的地方，没有动"))
		}
	default:
		return no(tr("原来的位置已经有同名的东西了，请先给它换个名字"))
	}
	t, err := m.fs.Walk(src, false, m.stop.Load)
	if err != nil {
		return nil, nil, err
	}
	free, err := m.fs.Free("C:")
	if need := t.room(); err != nil || free < need+spareC {
		return no(trf("C 盘放不下：要 %s，还要给它留 5 GB，现在只剩 %s", Plain(need), Plain(free)))
	}
	if b := m.fs.Busy(src, t, 0, m.stop.Load); len(b) > 0 {
		return no(inUseBy(b))
	}
	_, size := t.count()
	j := &moveJob{ID: strings.ToLower(secret()[:12]), Name: it.Name, How: it.How, Back: true, Src: src, Dst: it.From, Size: size, Phase: doCopy, Item: it.ID}
	if err = m.fs.Parents(parent(j.Dst), false); err != nil {
		return nil, nil, err
	}
	if j.Aside, err = m.spare(j.Src, asideZh); err == nil {
		j.Tmp, err = m.spare(j.Dst, halfZh)
	}
	return j, t, err
}

func (m *Mover) Cancel() {
	if m != nil {
		m.stop.Store(true)
	}
}

// Stop 程序要退出了：正在复制就停下来收拾好，最多等一会儿；来不及也没关系，下次打开会接着收拾
func (m *Mover) Stop() {
	if m == nil {
		return
	}
	m.stop.Store(true)
	for i := 0; i < 50 && m.Busy(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

func (m *Mover) carry(j *moveJob, t moveTree) {
	err := m.transfer(j, t)
	if err == nil {
		err = m.swap(j, t)
	}
	if err == nil {
		text := ""
		if m.clean(j) != nil {
			text = tr("已经搬好了，只是原来的那份还有几个文件没删掉，下次打开时会接着删")
		}
		m.tell(j)
		m.end(true, text)
		return
	}
	why := err.Error() + tr("。东西都还在原处，一点没动")
	if err == errStop {
		why = tr("已经取消，东西都在原处")
	}
	for try := 0; m.tidy(j) != nil && m.fs.Kind(j.Aside) != noThing && try < 20; try++ { // 改名还回去时可能刚好有谁开着，多试几次
		time.Sleep(m.pause)
	}
	if j.Phase == doDrop { // 其实已经换好了，只是差最后记一笔，刚才补上了
		m.tell(j)
		m.end(true, "")
		return
	}
	if !m.fs.Kind(j.Src).real() || m.fs.Kind(j.Aside).real() { // 还是没还回去：东西没丢，但要说清楚在哪
		why = err.Error() + trf("。东西都还在，一点没少，现在在：%s，下次打开账本时会自动放回去", j.Aside)
	}
	m.tell(j)
	m.end(false, why)
}

func (m *Mover) tell(j *moveJob) {
	if j.Back {
		m.fs.Sweep(parent(j.Src))
	} else if !m.fs.Kind(j.Dst).real() {
		m.fs.Sweep(parent(j.Dst))
	}
	if m.moved != nil {
		m.moved(j.Src)
		m.moved(j.Dst)
	}
}

func (m *Mover) step(name string, total int64) func(int64) error {
	m.set(func(s *MoveState) { s.Step, s.Done, s.Total = name, 0, total })
	return func(n int64) error {
		m.set(func(s *MoveState) { s.Done += n })
		if m.stop.Load() {
			return errStop
		}
		return nil
	}
}

// 第 2、3 步：复制过去并核对。这期间原来的东西只读不写
func (m *Mover) transfer(j *moveJob, t moveTree) error {
	_, size := t.count()
	tick := m.step("copy", size)
	if err := m.phase(j, doCopy, nil); err != nil {
		return err
	}
	if err := m.fs.Parents(parent(j.Dst), j.link() && !j.Back); err != nil {
		return err
	}
	private := j.link() && !j.Back // 软件的数据原来只有你自己能看，搬过去也一样
	for i := range t {
		if err := tick(0); err != nil {
			return err
		}
		e, r := &t[i], t.rel(i)
		var err error
		if e.dir {
			err = m.fs.MakeDir(j.Tmp+r, i == 0, private)
		} else {
			err = m.fs.Copy(j.Src+r, j.Tmp+r, e, i == 0, private, tick)
		}
		if err != nil {
			return err
		}
	}
	for i := len(t) - 1; i >= 0; i-- { // 往里放东西会改动文件夹的时间，所以最后从里往外补
		if r := t.rel(i); t[i].dir {
			if err := m.fs.Dress(j.Src+r, j.Tmp+r, &t[i]); err != nil {
				return err
			}
		}
	}
	if err := m.fs.Flush(j.Tmp[:2]); err != nil {
		return err
	}
	_, size = t.count() // 复制时量到的才是准的
	tick = m.step("check", size)
	got, err := m.fs.Walk(j.Tmp, false, m.stop.Load)
	if err != nil {
		return err
	}
	if !alike(got, t) {
		return errors.New(tr("复制过去的和原来的对不上"))
	}
	for i := range t {
		if t[i].dir {
			continue
		}
		sum, n, err := m.fs.Sum(j.Tmp+t.rel(i), tick)
		if err != nil {
			return err
		}
		if sum != t[i].sum || n != t[i].size {
			return errors.New(trf("复制过去的“%s”和原来的对不上，那个盘可能有问题", base(j.Src+t.rel(i))))
		}
	}
	return tick(0)
}

// 两棵树的名字、大小、修改时间都一样。文件夹的时间不算数
func alike(a, b moveTree) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.dir != y.dir || i > 0 && (x.name != y.name && sameName(x.name) != sameName(y.name) || x.up != y.up) || !x.dir && (x.size != y.size || x.mod != y.mod) {
			return false
		}
	}
	return true
}

// 原来的那份从复制到现在有没有被改过
func (m *Mover) untouched(j *moveJob, at string, t moveTree) error {
	changed := errors.New(tr("搬的时候里面有文件变了，请关掉正在用它的软件再试"))
	now, err := m.fs.Walk(at, true, func() bool { return false })
	if err != nil {
		return err
	}
	if !alike(now, t) {
		return changed
	}
	for i := range now {
		if i == 0 && at != j.Src { // 刚改过名，登记当然变了；改名之前已经比过
			continue
		}
		// 大小和时间都没变，但文件的编号或登记变过：杀毒软件会这样，也可能是谁改了内容又把时间改回去。再读一遍才放心
		if x, y := &now[i], &t[i]; !x.dir && (x.id != y.id || x.chg != y.chg) {
			if sum, _, err := m.fs.Sum(at+t.rel(i), func(int64) error { return nil }); err != nil {
				return err
			} else if sum != y.sum {
				return changed
			}
		}
	}
	return nil
}

// 第 4 步：换。任何一步不成就返回，由 tidy 退回去
func (m *Mover) swap(j *moveJob, t moveTree) error {
	m.step("switch", 0)
	if err := m.phase(j, doSwap, nil); err != nil {
		return err
	}
	fs := m.fs
	out := !(j.link() && j.Back)
	undo := func(err error) error { // 入口还没建，没人碰得到新的那份：直接改回“没搬完”，当作多余的删掉
		if out {
			fs.Rename(j.Dst, base(j.Tmp))
		}
		return err
	}
	if out {
		if err := fs.Rename(j.Tmp, base(j.Dst)); err != nil {
			return err
		}
	}
	if len(t) == 1 { // 单个文件：改名本身会动它的登记，所以改名之前先比一次
		if err := m.untouched(j, j.Src, t); err != nil {
			return undo(err)
		}
	}
	if err := fs.Rename(j.Src, base(j.Aside)); err != nil {
		return undo(err)
	}
	if posix() { // Mac 和 Linux 上有人开着也改得了名，得再问一遍：谁还开着它，后面写的就全丢了
		if l := fs.Busy(j.Aside, t, 0, func() bool { return false }); len(l) > 0 {
			return undo(errors.New(inUseBy(l)))
		}
	}
	if err := m.untouched(j, j.Aside, t); err != nil {
		return undo(err)
	}
	if !out {
		if fs.Kind(j.Dst) == linkDir {
			if err := fs.Unlink(j.Dst); err != nil {
				return err
			}
		}
		if err := fs.Rename(j.Tmp, base(j.Dst)); err != nil {
			return err
		}
	} else if j.link() {
		if err := fs.Link(j.Src, j.Dst); err != nil {
			return undo(err)
		}
		if err := m.through(j, t); err != nil {
			return err
		}
	}
	if err := m.settled(j); err != nil {
		return err
	}
	if k := fs.Kind(j.Dst); t[0].dir && k != realDir || !t[0].dir && k != realFile {
		return errors.New(tr("新的位置看不到搬过去的东西"))
	}
	return m.commit(j, nil)
}

// 两边的改名都要在盘上了，才能记“换好了”
func (m *Mover) settled(j *moveJob) error {
	if err := m.fs.Flush(j.Dst[:2]); err != nil {
		return err
	}
	return m.fs.Flush(j.Src[:2])
}

// 从原来的路径真的能读到新位置的东西
func (m *Mover) through(j *moveJob, t moveTree) error {
	bad := errors.New(tr("入口建好了却读不到东西"))
	if m.fs.Kind(j.Src) != linkDir || low(m.fs.Target(j.Src)) != low(j.Dst) {
		return bad
	}
	tried := 0
	for i := range t {
		if t[i].dir || t[i].size > 64<<20 {
			continue
		}
		if sum, _, err := m.fs.Sum(j.Src+t.rel(i), func(int64) error { return nil }); err != nil || sum != t[i].sum {
			return bad
		}
		if tried++; tried == 3 {
			break
		}
	}
	return nil
}

// 从这一刻起，新的那份就是正本
func (m *Mover) commit(j *moveJob, more func(l *moveLog)) error {
	return m.phase(j, doDrop, func(l *moveLog) {
		if j.Back {
			for i := range l.Done {
				if l.Done[i].ID == j.Item {
					l.Done = append(l.Done[:i:i], l.Done[i+1:]...)
					break
				}
			}
		} else {
			l.Done = append(l.Done, MovedItem{ID: j.ID, Name: j.Name, From: j.Src, To: j.Dst, Size: j.Size, At: m.now().Unix(), How: j.How})
		}
		if more != nil {
			more(l)
		}
	})
}

var errLater = errors.New("later")

// 第 5 步：删掉让开的那份。新的那份必须在，不在就先不删
func (m *Mover) clean(j *moveJob) error {
	if !m.fs.Kind(j.Dst).real() {
		return errLater
	}
	if err := m.wipe(j.Aside, nil); err != nil {
		return err
	}
	return m.over(j, nil)
}

// 整个删掉；keep 返回真的留着。删干净落了盘才算数，不然记录划掉了，断电后它又冒出来
func (m *Mover) wipe(p string, keep func(rel string) bool) error {
	switch m.fs.Kind(p) {
	case noThing: // 上次已经删完、没来得及记
		return m.fs.Flush(p[:2])
	case realFile, realDir:
	default:
		return errLater
	}
	var err error
	for try := 0; try < 4; try++ {
		if try > 0 {
			time.Sleep(m.pause)
		}
		var t moveTree
		if t, err = m.fs.Walk(p, false, func() bool { return false }); err != nil {
			continue
		}
		held := false
		for i := len(t) - 1; i >= 0; i-- { // 先里后外
			r := t.rel(i)
			if keep != nil && !t[i].dir && keep(r) {
				held = true
			} else if e := m.fs.Drop(p+r, t[i].dir); e != nil && !(held && t[i].dir) { // 留了东西的文件夹本来就删不掉
				err = e
			}
		}
		if err == nil || m.fs.Kind(p) == noThing {
			return m.fs.Flush(p[:2])
		}
	}
	return err
}

// ---------- 收拾没做完的 ----------

// Recover 程序启动时调用：上次断电、被关掉时没做完的，接着做完或者退回原样
func (m *Mover) Recover() {
	if m == nil {
		return
	}
	m.work.Lock()
	defer m.work.Unlock()
	m.settle()
	m.adopt()
}

func (m *Mover) settle() {
	m.mu.Lock()
	jobs := append([]moveJob(nil), m.log.Jobs...)
	m.mu.Unlock()
	for i := range jobs {
		// 对不上规矩的不照着做，也不擦掉，列表里会显示出来
		if j := &jobs[i]; m.sane(j) && m.tidy(j) == nil {
			m.tell(j)
		}
	}
}

// 收拾一件。可以反复做：做到一半再断电，下次从头来，结果一样。
// 返回错误表示现在还收拾不了（比如那个盘不在），记录留着，下次再来
func (m *Mover) tidy(j *moveJob) error {
	fs := m.fs
	switch j.Phase {
	case doDrop:
		return m.clean(j)
	case doCopy:
		return m.discard(j)
	}
	src, dst, tmp, aside := fs.Kind(j.Src), fs.Kind(j.Dst), fs.Kind(j.Tmp), fs.Kind(j.Aside)
	if src == unsure || dst == unsure || tmp == unsure || aside == unsure || src == noDrive {
		return errLater
	}
	ours := func(p, to string) bool { return fs.Kind(p) == linkDir && low(fs.Target(p)) == low(to) }
	if j.link() && (!j.Back && ours(j.Src, j.Dst) && dst.real() || j.Back && dst.real() && tmp == noThing) {
		return m.land(j)
	}
	// 退回去。先让原来的回到原位
	switch {
	case aside.real():
		if ours(j.Src, j.Dst) {
			if err := fs.Unlink(j.Src); err != nil {
				return err
			}
		} else if src == realDir {
			fs.Drop(j.Src, true) // 建入口只建了一半会剩个空文件夹；不是空的就删不掉
		}
		if fs.Kind(j.Src) != noThing {
			return m.over(j, func(l *moveLog) { // 软件趁机又建了一个新的：两份都留着，让用户知道
				m.leave(l, j, j.Aside, tr("上次搬到一半断了，这是原来的那份，一点没少。原来的位置现在有了同名的新东西"))
				if dst.real() {
					m.leave(l, j, j.Dst, tr("上次搬到一半断了，这是搬过去的那份"))
				}
			})
		}
		if err := fs.Rename(j.Aside, base(j.Src)); err != nil {
			return err
		}
	case !src.real(): // 原来的不见了，不是我们动的；剩下的一样都不删
		return m.over(j, func(l *moveLog) {
			for _, p := range []string{j.Dst, j.Tmp} {
				if fs.Kind(p).real() {
					m.leave(l, j, p, tr("上次搬到一半断了，原来的那份后来又不见了，这份先别删"))
				}
			}
		})
	}
	if err := fs.Flush(j.Src[:2]); err != nil { // 放回去这一步要先在盘上了，才能去删另一份
		return err
	}
	if dst == noDrive || tmp == noDrive {
		return errLater
	}
	if j.link() && j.Back {
		if dst == realDir {
			fs.Drop(j.Dst, true)
		}
		if fs.Kind(j.Dst) == noThing {
			if err := fs.Link(j.Dst, j.Src); err != nil {
				return err
			}
		}
	} else if tmp == noThing && dst.real() { // 正式名字已经用上了：确实和原来一模一样，才当作多余的删掉
		if !m.same(j.Dst, j.Src) {
			return m.over(j, func(l *moveLog) {
				m.leave(l, j, j.Dst, tr("上次搬到一半断了，这份和原来的不完全一样，先留着"))
			})
		}
		if err := fs.Rename(j.Dst, base(j.Tmp)); err != nil {
			return err
		}
	}
	return m.discard(j)
}

func (m *Mover) same(a, b string) bool {
	never := func() bool { return false }
	x, e1 := m.fs.Walk(a, true, never)
	y, e2 := m.fs.Walk(b, true, never)
	return e1 == nil && e2 == nil && alike(x, y)
}

// 删掉没搬完的那份。只删原来那边确实还有的，多出来的不是我们放的
func (m *Mover) discard(j *moveJob) error {
	switch k, src := m.fs.Kind(j.Tmp), m.fs.Kind(j.Src); {
	case k == noDrive || k == unsure || src == noDrive || src == unsure:
		return errLater
	case k.real() && !src.real():
		return m.over(j, func(l *moveLog) {
			m.leave(l, j, j.Tmp, tr("上次没搬完，原来的那份后来又不见了，这份先别删"))
		})
	}
	kept := false
	if err := m.wipe(j.Tmp, func(r string) bool {
		k := m.fs.Kind(j.Src + r)
		gone := k != realFile && !(posix() && k == linkDir) // Mac 和 Linux 上，里面的链接也照样搬
		kept = kept || gone
		return gone
	}); err != nil {
		return err
	}
	return m.over(j, func(l *moveLog) {
		if kept {
			m.leave(l, j, j.Tmp, tr("上次没搬完剩下的，原来的还在原处"))
		}
	})
}

// 断在“已经换好、还没来得及记下来”的那一瞬间：新的那份已经在用了，接着往下做
func (m *Mover) land(j *moveJob) error {
	old := j.Aside
	if !m.fs.Kind(j.Aside).real() {
		if !m.fs.Kind(j.Src).real() || !j.Back {
			return m.commit2(j, "")
		}
		old = j.Src
	}
	if !m.same(j.Dst, old) { // 断电以后软件已经接着用了，两边不一样很正常；但拿不准，旧的也留着
		return m.commit2(j, old)
	}
	if old == j.Src {
		if err := m.fs.Rename(j.Src, base(j.Aside)); err != nil {
			return err
		}
	}
	if err := m.settled(j); err != nil {
		return err
	}
	if err := m.commit(j, nil); err != nil {
		return err
	}
	return m.clean(j)
}

func (m *Mover) commit2(j *moveJob, keep string) error { // 新的算数，旧的不删
	if err := m.commit(j, func(l *moveLog) {
		if keep != "" {
			m.leave(l, j, keep, tr("上次搬的时候断过电，这是原来的那份。确认软件里的东西都在，就可以删掉它"))
		}
		for i := range l.Jobs {
			if l.Jobs[i].ID == j.ID {
				l.Jobs = append(l.Jobs[:i:i], l.Jobs[i+1:]...)
				break
			}
		}
	}); err != nil {
		return err
	}
	return nil
}

// 记录丢了（比如删过账本的数据），但入口还在：重新认回来，照样能搬回去
func (m *Mover) adopt() {
	for _, x := range linkables() {
		p := strings.TrimRight(m.home, `\`) + x.at[1:]
		if m.fs.Kind(p) != linkDir {
			continue
		}
		name, to := tr(x.who), m.fs.Target(p)
		known := false
		m.mu.Lock()
		for _, x := range m.log.Done {
			known = known || low(x.From) == low(p)
		}
		m.mu.Unlock()
		if known || !m.ourPlace(to) || !m.fs.Kind(to).real() {
			continue
		}
		var size int64
		if t, err := m.fs.Walk(to, false, func() bool { return false }); err == nil {
			_, size = t.count()
		}
		m.note(func(l *moveLog) {
			l.Done = append(l.Done, MovedItem{ID: strings.ToLower(secret()[:12]), Name: name, From: p, To: to, Size: size, At: m.now().Unix(), How: moveLink})
		})
	}
}

// ---------- 列表 ----------

func (m *Mover) find(id string) (MovedItem, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.log.Done {
		if x.ID == id {
			return x, true
		}
	}
	return MovedItem{}, false
}

// 搬走的东西现在还好好的吗
func (m *Mover) standing(x MovedItem) (bool, string) {
	switch m.fs.Kind(x.To) {
	case noDrive:
		return false, trf("%s 盘现在不在这台电脑上", m.driveName(x.To[:1]))
	case noThing:
		return false, tr("那边的东西已经不在了，可能被删掉或者改了名字")
	case unsure, linkDir:
		return false, tr("那边的东西现在打不开")
	}
	if x.How == moveLink {
		if f, ok := m.fs.(interface{ Mend(p, target string) }); ok { // 硬盘换了个地方接上来，入口跟着改过去
			f.Mend(x.From, x.To)
		}
		switch m.fs.Kind(x.From) {
		case linkDir:
			if low(m.fs.Target(x.From)) != low(x.To) {
				return false, tr("原来位置的入口指向了别的地方")
			}
		case noThing:
			return false, tr("原来位置的入口没有了，软件会找不到它。点“搬回来”就好")
		default:
			return false, tr("原来的位置又有了一个新的文件夹，软件现在用的是那个")
		}
	}
	return true, ""
}

// List 搬走过的，新的在前；出过意外多留下的也在里面
func (m *Mover) List() []MovedItem {
	out := []MovedItem{}
	if m == nil {
		return out
	}
	m.mu.Lock()
	done, left := append([]MovedItem(nil), m.log.Done...), append([]MovedItem(nil), m.log.Left...)
	jobs := append([]moveJob(nil), m.log.Jobs...)
	if m.st.Busy {
		jobs = nil // 正在做的那件，进度里已经有了
	}
	m.mu.Unlock()
	for _, j := range jobs {
		at, why := j.Src, tr("上次断在半路，还没收拾完。东西都在，下次打开账本时会接着收拾")
		if m.fs.Kind(j.Aside).real() {
			at = j.Aside
		}
		if j.Phase == doDrop {
			if at == j.Src {
				continue
			}
			if m.fs.Kind(j.Dst).real() { // 新的那份暂时看不到时，不能说这份没用了
				why = tr("已经搬好了，这是还没删干净的旧文件，下次打开账本时会接着删")
			}
		}
		out = append(out, MovedItem{ID: j.ID, Name: j.Name, From: j.Src, To: at, Size: j.Size, At: m.now().Unix(), How: j.How, Left: true, Why: why})
	}
	for i := len(left) - 1; i >= 0; i-- {
		if m.fs.Kind(left[i].To) != noThing { // 用户自己删掉了，就不用再提
			out = append(out, left[i])
		}
	}
	for i := len(done) - 1; i >= 0; i-- {
		x := done[i]
		x.OK, x.Why = m.standing(x)
		out = append(out, x)
	}
	for i := range out {
		out[i].To = m.show(out[i].To)
	}
	return out
}

// 给界面用的写法。Windows 上原样就行；Mac 和 Linux 上换成现在真正的位置，字母是我们自己编的
func (m *Mover) show(p string) string {
	if f, ok := m.fs.(interface{ Shown(p string) string }); ok && len(p) > 2 {
		return f.Shown(p)
	}
	return p
}

func (m *Mover) driveName(v string) string {
	if f, ok := m.fs.(interface{ Named(v string) string }); ok {
		return f.Named(v)
	}
	return v
}

// Forget 从列表里去掉一条，不动文件。东西已经不在、只剩个空入口的，顺手把入口去掉，软件才能重新建
func (m *Mover) Forget(id string) error {
	if !m.work.TryLock() {
		return errors.New(tr("上一件事还没做完"))
	}
	defer m.work.Unlock()
	if x, ok := m.find(id); ok && x.How == moveLink {
		switch m.fs.Kind(x.To) {
		case noThing:
			if m.mine(x.From) && m.fs.Kind(x.From) == linkDir && low(m.fs.Target(x.From)) == low(x.To) {
				if err := m.fs.Unlink(x.From); err != nil {
					return err
				}
			}
		case noDrive, unsure:
			return errors.New(tr("那个盘现在不在，等它在的时候再去掉"))
		default:
			return errors.New(tr("软件还在用它，不能去掉；想恢复原样请点“搬回来”"))
		}
	}
	return m.note(func(l *moveLog) {
		for _, p := range []*[]MovedItem{&l.Done, &l.Left} {
			for i, x := range *p {
				if x.ID == id {
					*p = append((*p)[:i:i], (*p)[i+1:]...)
					break
				}
			}
		}
	})
}
