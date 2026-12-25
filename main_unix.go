//go:build !windows

package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Mac 和 Linux 上的主程序。Windows 的在 main_windows.go，两边的规矩一样：
// 所有对账本的读写都在同一个循环里做；关了窗口，后台只剩记账。

const (
	version = "0.12.0"
	minLive = 5 << 20
	partOld = "这个 Linux 版本太旧，只看得到你自己文件夹里的变化，说不出是哪个程序写的。" // 再允许也没用
)

// 系统说哪个文件夹有变化
type change struct {
	dir  string // 系统自己的写法
	who  string // 是哪个程序，不知道就空着
	deep bool   // 变化太多，系统没一个个说：这个文件夹连同里面都要重新看

	size  int64 // 打不开的文件夹，帮手量出来的大小
	sized bool
}

type App struct {
	web     *Web
	eng     *Engine
	tree    *Tree
	box     inbox
	jobs    chan func()
	changes chan change
	seen    atomic.Int64 // 清点到多少个文件了
	ready   atomic.Bool
	steady  bool // 数完了，正常记着
	fail    atomic.Value
	style   atomic.Value
	start   time.Time
	file    string
	memo    Memo
	hint    string
	next    string
	shown   bool
	places  []Place
	placeT  time.Time
	week    Week
	cpuT    [2]time.Time
	cpuV    [2]time.Duration
	who     string // 正在看的这个文件夹，是谁动的
	last    map[string]string
	since   time.Time // 它从什么时候开始变的
	loose   map[string]*loose
	runs    map[string]*steadily
	trashed int64
	glance  Glance
	spent   map[string]time.Duration
	part    atomic.Value // 为什么只看得到一部分
	shut    atomic.Bool
	booked  atomic.Int64
	checks  int
	quit    sync.Once
	own     *unixSetup
}

func init() { runtime.LockOSThread() } // 窗口只能在最早的那个线程上开

func main() {
	if os.Getenv("PKEXEC_UID") != "" && (len(os.Args) != 2 || !hasArg("-watch") && !hasArg("-allow")) {
		os.Exit(2) // 管理员身份只给帮手用。老的 polkit 只认程序、不看后面写的是什么，得自己拦
	}
	useSystem(thisSystem)
	ownHome = strings.Split(inner(homeDir()), `\`)
	switch {
	case hasArg("-demo"): // 用编造的 Windows 数据看界面
		sysKind, say, ownHome = onWindows, nil, nil
		runDemo()
		return
	case hasArg("-watch"):
		watchHelper()
		return
	case hasArg("-print"): // 打包时用
		printFile(os.Args[len(os.Args)-1])
		return
	case hasArg("-allow"):
		if err := allowHelper(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case hasArg("-window"):
		windowProcess()
		return
	case hasArg("-version"):
		fmt.Println(version)
		return
	}
	setLang(langNow())
	if hasArg("-selftest") {
		os.Exit(selfTest())
	}
	os.MkdirAll(dataDir(), 0o700)
	if !firstOne() {
		return
	}
	blackBox()
	debug.SetGCPercent(30)
	runtime.GOMAXPROCS(min(4, runtime.NumCPU()))
	a := newApp()
	bell, err := net.Listen("unix", sockPath())
	if err == nil {
		os.Chmod(sockPath(), 0o600)
		go a.answer(bell)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() { <-stop; a.Quit() }()
	uiRun(a, func() {
		go a.run()
		go a.web.mover.Recover() // 上次搬到一半断电、被关掉的，先收拾好
		if !hasArg("-background") {
			go a.open()
		}
	})
}

// 万一自己崩了，把当时的情况留在本机，方便查。不发给任何人
func blackBox() {
	p := filepath.Join(dataDir(), "crash.txt")
	if st, err := os.Stat(p); err == nil && st.Size() > 0 { // 上次的先留一份
		os.Rename(p, p+".old")
	}
	if f, err := os.Create(p); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
}

func hasArg(s string) bool {
	for _, a := range os.Args[1:] {
		if a == s {
			return true
		}
	}
	return false
}

func newApp() *App {
	a := &App{jobs: make(chan func()), changes: make(chan change, 4096), start: time.Now()}
	a.style.Store(a.look())
	a.part.Store("")
	a.file = filepath.Join(dataDir(), "ledger.bin")
	a.own = &unixSetup{a: a}
	sh := newShell()
	a.web = NewWeb(a, unixCleaner{}, sh, NewAI(dataDir(), seal, unseal, systemProxy))
	a.web.setup = a.own
	a.web.mover = newMover(a.web.desk)
	a.web.desk.canMove = true
	a.web.desk.quick = func(p string) (n int64, dirs int, ok bool) {
		if p = outer(p); a.ready.Load() && !hidden(p) {
			a.do(func() { n, dirs, ok = a.tree.Total(p) })
		}
		return
	}
	return a
}

// ---------- 只开一份 ----------

func sockPath() string { return filepath.Join(dataDir(), "sock") }

var held *os.File // 一直开着，锁才一直在

// 锁跟着进程走：断电、被强行关掉，都不会留下来挡路
func lock() bool {
	f, err := os.OpenFile(filepath.Join(dataDir(), "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	if errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK) {
		f.Close()
		return false
	}
	held = f
	return true
}

// 已经有一份在运行，就让它把窗口打开。它可能刚起来还没开始听，也可能正在存盘退出，所以多等一会儿；
// 等不到也不能自己再开一份：两份一起记，账会互相盖掉
func firstOne() bool {
	for range 60 {
		if lock() {
			os.Remove(sockPath()) // 上次没来得及收拾的
			return true
		}
		if knock("open") {
			return false
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func knock(word string) bool {
	c, err := net.DialTimeout("unix", sockPath(), time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, word+"\n")
	b := make([]byte, 2)
	n, _ := c.Read(b)
	return n > 0
}

func (a *App) answer(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		b := make([]byte, 16)
		c.SetDeadline(time.Now().Add(3 * time.Second))
		n, _ := c.Read(b)
		io.WriteString(c, "ok")
		c.Close()
		switch strings.TrimSpace(string(b[:n])) {
		case "open":
			go a.open()
		case "quit":
			go a.Quit()
		}
	}
}

// ---------- 设置 ----------

func (a *App) look() string {
	b, _ := os.ReadFile(filepath.Join(dataDir(), "look.txt"))
	if s := string(b); s == "light" || s == "dark" {
		return s
	}
	return "auto"
}

func (a *App) SetLook(s string) {
	os.MkdirAll(dataDir(), 0o700)
	os.WriteFile(filepath.Join(dataDir(), "look.txt"), []byte(s), 0o600)
	a.style.Store(s)
}

func langNow() string {
	b, _ := os.ReadFile(filepath.Join(dataDir(), "lang.txt"))
	if s := string(b); s == "zh" || s == "en" {
		return s
	}
	return "auto"
}

func (a *App) SetLang(s string) {
	os.MkdirAll(dataDir(), 0o700)
	os.WriteFile(filepath.Join(dataDir(), "lang.txt"), []byte(s), 0o600)
	setLang(s)
	uiWords()
	if a.ready.Load() {
		a.do(func() { a.placeT = time.Time{}; a.tip() })
	}
}

func (a *App) memoFile() string { return filepath.Join(dataDir(), "notice.json") }

func (a *App) SetNotify(on bool) { a.do(func() { a.memo.Off = !on; a.memo.save(a.memoFile()) }) }

func (a *App) Met() { a.do(func() { a.memo.Met = time.Now().Unix(); a.memo.save(a.memoFile()) }) }

func (a *App) SetAuto(on bool) error {
	st := a.own.State()
	if on && st.Can && !st.Installed {
		return errInstallFirst
	}
	p, _ := os.Executable()
	if st.Path != "" {
		p = outer(st.Path)
	}
	return setAuto(on, p)
}

func (a *App) Quit() {
	a.quit.Do(func() {
		os.Remove(sockPath()) // 先不接话：这时再打开的那一份会等我们存完，不会以为还在运行就走了
		a.web.mover.Stop()
		a.save()
		uiQuit()
	})
}

func (a *App) save() {
	if a.ready.Load() {
		a.do(func() {
			if a.steady {
				a.settle(time.Now(), true)
			}
			a.tree.halt = true
			a.store()
		})
	}
}

func (a *App) Who(path string) []string {
	at, sum := strings.ToLower(Bucket(path+`\x`)), map[string]int64{}
	if a.ready.Load() {
		a.do(func() { sum = a.eng.B.Writers(at) })
	}
	return topNames(sum, 3)
}

// ---------- 记账 ----------

func (a *App) do(f func()) bool {
	done := make(chan struct{})
	select {
	case a.jobs <- func() { f(); close(done) }:
		<-done
		return true
	case <-time.After(4 * time.Second):
		return false
	}
}

// 我们自己刚删过的地方，账上记成“你点的清理”
var touched sync.Map

func touch(dir string) { touched.Store(dir, time.Now()) }

func byUs(dir string) bool {
	hit := false
	touched.Range(func(k, v any) bool {
		if time.Since(v.(time.Time)) > time.Minute {
			touched.Delete(k)
		} else if p := k.(string); dir == p || strings.HasPrefix(dir, p+"/") {
			hit = true
		}
		return !hit
	})
	return hit
}

func (a *App) book(bucket string, delta int64, dir string) {
	who := a.who
	if w := a.box.whoAt(dir); w != "" { // 新文件夹是 mkdir 建的，里面的东西是别的程序写的
		who = w
	}
	switch {
	case byUs(dir):
		who = whoSelf
	case dir == dataDir():
		who = "C 盘账本"
	}
	if who == "" && a.eng.counted && !a.eng.offline { // 看不到是谁，就看这是谁的地方；还看不出来，等这一批看完了一起认
		if who = placeOwner(dir); who == "" {
			a.later(bucket, dir, delta)
			return
		}
		if who[0] == '+' && !there(appRoot(dir)) {
			who = "-" + who[1:]
		} else if who == "?finder" {
			a.trashed += max(0, delta)
		}
	}
	a.post(cmp.Or(who, whoUnknown), bucket, delta, time.Now())
}

func (a *App) post(who, bucket string, delta int64, now time.Time) {
	a.booked.Add(1)
	a.eng.add(gkey{who, bucket}, delta, now)
	if who == "C 盘账本" { // 自己存盘，记账但不播报
		delete(a.eng.fresh, gkey{who, bucket})
	}
}

func (a *App) run() {
	a.memo = loadMemo(a.memoFile())
	a.shut.Store(!allowed())
	go a.box.pump(a.changes, &a.glance)
	a.part.Store(startWatch(a.changes))
	if a.part.Load() != "" || sysKind == onMac { // 系统不肯说是谁写的，才要自己看
		a.glance.saw = func(d string) { // 还没写完的也及时入账
			a.box.mu.Lock()
			a.box.dirty.Add(d, "", time.Now())
			a.box.mu.Unlock()
		}
		a.glance.on()
	}
	t, totals, bill, _, err := LoadTree(a.file, a.box.read)
	resume := err == nil
	if bill == nil {
		bill = NewBill()
	}
	if !resume {
		t, totals = NewTree(a.box.read), map[string]int64{}
	}
	l := NewLedger("C:", 0)
	l.totals = totals
	a.tree, a.eng = t, NewEngine(l, nil, bill, nil)
	t.book, t.jobs, t.fresh = a.book, a.jobs, func(p string) { watchNew(t, p) }
	a.eng.counted, a.eng.offline = resume, resume
	a.cpuT, a.cpuV = [2]time.Time{time.Now(), time.Now()}, [2]time.Duration{cpuTime(), cpuTime()}
	workers, rest := min(6, runtime.NumCPU()), func() {}
	if resume { // 上次的账先拿出来看，这段时间的变化在后面慢慢补
		a.check(time.Now())
		a.ready.Store(true)
		go a.warm()
		workers, rest = 2, func() { time.Sleep(100 * time.Microsecond) }
	}
	if resume {
		t.calm = calm
	}
	t.Count("/", workers, &a.seen, rest)
	t.calm = nil
	if t.Dirs() < 10 {
		a.fail.Store(tr("读不了硬盘上的文件。"))
		return
	}
	if t.halt {
		return
	}
	a.eng.counted, a.eng.offline, a.steady = true, false, true
	clear(a.eng.fresh)
	a.eng.L.files = int(a.seen.Load())
	a.check(time.Now())
	a.ready.Store(true)
	go a.warm()
	a.cpuT, a.cpuV = [2]time.Time{time.Now(), time.Now()}, [2]time.Duration{cpuTime(), cpuTime()}
	watchMore(t)
	a.store()
	slim()
	a.tip()
	a.loop()
}

// 系统说有变化的文件夹先攒在这里。单独一个协程收，数整个硬盘的那一两分钟里也不会漏
type inbox struct {
	mu    sync.Mutex
	dirty Dirty
	deep  map[string]bool
	sized map[string]int64
	now   map[string]string    // 正在看的这一批，各是谁动的
	shut  map[string]time.Time // 打不开的文件夹，下次什么时候再问它多大
}

func (b *inbox) pump(in <-chan change, g *Glance) {
	for c := range in {
		if c.who == "" && !c.sized && !c.deep {
			g.Wake(time.Now(), func() bool { return placeOwner(c.dir) == "" })
		}
		b.mu.Lock()
		if c.sized {
			if b.sized == nil {
				b.sized = map[string]int64{}
			}
			b.sized[c.dir] = c.size
		} else if c.deep {
			if b.deep == nil {
				b.deep = map[string]bool{}
			}
			b.deep[c.dir] = true
		} else {
			b.dirty.Add(c.dir, c.who, time.Now())
		}
		b.mu.Unlock()
	}
}

// 打不开的，记下来，等会儿请帮手量。最多十分钟问一次
func (b *inbox) read(dir string) (Look, error) {
	l, err := readDir(dir)
	if errors.Is(err, os.ErrPermission) {
		b.mu.Lock()
		if b.shut == nil {
			b.shut = map[string]time.Time{}
		}
		if _, ok := b.shut[dir]; !ok && len(b.shut) < 500 {
			b.shut[dir] = time.Time{}
		}
		b.mu.Unlock()
	}
	return l, err
}

func (b *inbox) ask(now time.Time) {
	b.mu.Lock()
	var l []string
	for p, at := range b.shut {
		if now.After(at) {
			b.shut[p] = now.Add(6 * time.Hour)
			l = append(l, p)
		}
	}
	b.mu.Unlock()
	for _, p := range l {
		if !askSize(p) {
			b.mu.Lock()
			b.shut[p] = now.Add(time.Minute)
			b.mu.Unlock()
		}
	}
}

// 这个文件夹最近是谁在动：这一批里有就看这一批，还在排队的也算
func (b *inbox) whoAt(dir string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if w := b.dirty.at[dir]; w != nil && w.who != "" {
		return w.who
	}
	return b.now[dir]
}

func (b *inbox) take(now time.Time, all bool) (deep map[string]bool, dirs []string, who map[string]string, sized map[string]int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	deep, b.deep = b.deep, nil
	sized, b.sized = b.sized, nil
	dirs, who = b.dirty.Due(now, all)
	b.now = who
	for _, p := range dirs {
		if at, ok := b.shut[p]; ok && at.After(now.Add(10*time.Minute)) { // 里面有动静，早点再量一次
			b.shut[p] = now.Add(10 * time.Minute)
		}
	}
	return
}

// 把该看的文件夹都看一遍
func (a *App) settle(now time.Time, all bool) {
	deep, dirs, who, sized := a.box.take(now, all)
	if all { // 要退出了，等不起；下次打开反正会整个数一遍
		deep = nil
	}
	for p, n := range sized {
		if at, _ := a.tree.find(p); at >= 0 {
			a.who, a.since = a.last[p], now.Add(-longest)
			fresh := a.tree.size(at) == 0 || a.tree.n[at].kid >= 0 // 头一回量到，不是刚多出来的
			a.eng.counted = a.eng.counted && !fresh
			a.tree.bare(at, p) // 以前打得开、现在打不开了：量出来的已经包括里面，不能再算一遍
			a.tree.put(at, p, n)
			a.eng.counted = true
		}
	}
	for p := range deep {
		a.who, a.since = "", now.Add(-longest)
		t := time.Now()
		a.tree.Count(p, 2, nil, nil)
		a.took("整个重数 "+p, time.Since(t))
	}
	for _, p := range dirs {
		a.who, a.since = who[p], a.box.dirty.from[p]
		a.checks++
		t := time.Now()
		a.tree.Check(p)
		if a.who != "" {
			if a.last == nil || len(a.last) > 500 {
				a.last = map[string]string{}
			}
			a.box.mu.Lock()
			if _, ok := a.box.shut[p]; ok {
				a.last[p] = a.who
			}
			a.box.mu.Unlock()
		}
		cost := time.Since(t)
		a.took(p, cost)
		if cost > time.Millisecond {
			a.box.mu.Lock()
			a.box.dirty.Took(p, cost, now)
			a.box.mu.Unlock()
		}
	}
	a.who = ""
	a.sortOut(time.Now())
}

// 自测时看看时间都花在哪了
func (a *App) took(what string, d time.Duration) {
	if dataAt != "" {
		if a.spent == nil {
			a.spent = map[string]time.Duration{}
		}
		a.spent[what] += d
	}
}

func (a *App) loop() {
	tick := time.NewTicker(time.Second)
	for n := 1; ; n++ {
		select {
		case f := <-a.jobs:
			f()
			n--
			continue
		case <-tick.C:
		}
		now := time.Now()
		a.settle(now, false)
		a.eng.Live(now, minLive)
		a.glance.Tick(now)
		if n%5 == 1 {
			a.box.ask(now)
		}
		if n%20 == 0 {
			a.check(now)
			a.tip()
		}
		if n%60 == 0 {
			a.remind(now)
			a.tree.Tidy(false)
			watchMore(a.tree)
			a.cpuT, a.cpuV = [2]time.Time{a.cpuT[1], now}, [2]time.Duration{a.cpuV[1], cpuTime()}
			if a.shut.Load() && allowed() { // 刚给了权限：原来看不到的地方补数一遍，这些不算“变化”
				a.shut.Store(false)
				a.eng.counted = false
				a.tree.Count("/", 4, nil, nil)
				a.eng.counted = true
			}
		}
		if on := a.serving(); on != a.shown {
			if a.shown = on; !on {
				a.places, a.placeT = nil, time.Time{}
				slim()
			}
		}
		if n%10800 == 0 {
			a.store()
			slim()
		}
	}
}

func (a *App) serving() bool {
	a.web.mu.Lock()
	defer a.web.mu.Unlock()
	return a.web.ln != nil
}

func (a *App) store() error {
	a.sortOut(time.Now()) // 树上已经改了的，账上也要有，不然存下来就对不上
	return SaveTree(a.file, a.tree, a.eng.L.totals, a.eng.B, "")
}

func (a *App) check(now time.Time) {
	if free, _, err := diskSpace(); err == nil {
		a.eng.B.Free(free, now)
	}
}

func (a *App) tip() {
	used := a.eng.B.Used(1, time.Now())
	free, _, _ := diskSpace()
	t := trf("C 盘还剩 %s", Plain(free)) + "\n"
	switch {
	case used > 50<<20:
		t += trf("今天少了 %s", Plain(used))
	case used < -50<<20:
		t += trf("今天多出 %s", Plain(-used))
	default:
		t += tr("今天没什么变化")
	}
	uiTip(t)
}

func (a *App) remind(now time.Time) {
	free, total, _ := diskSpace()
	was := a.memo
	n := a.memo.Next(a.eng.B, free, total, now, true)
	if a.memo != was {
		a.memo.save(a.memoFile())
	}
	if n != nil {
		a.hint = n.Go
		uiNotify(n.Title, n.Text)
	}
}

// 点了提醒进来的
func (a *App) follow() {
	a.do(func() { a.next = a.hint })
	a.open()
}

func (a *App) open() {
	u, err := a.web.Open("127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	uiOpen(u, a.web.Closed)
	a.warm()
}

// 软件名单先备好，点到“文件”“应用”时不用等。没数完之前不做，那时大小还要一个个去量
func (a *App) warm() {
	if a.ready.Load() && a.serving() {
		a.web.desk.Softs()
	}
}

func (a *App) self() Self {
	wall := max(1, time.Since(a.cpuT[0]).Seconds())
	return Self{Mem: memUse(), Up: int64(time.Since(a.start).Seconds()), CPU: 100 * (cpuTime() - a.cpuV[0]).Seconds() / wall / float64(runtime.NumCPU())}
}

func (a *App) State(days int) State {
	now := time.Now()
	s := State{Phase: "scan", Files: int(a.seen.Load()), Now: now.Unix(), Auto: autoOn(), Ver: version, Look: a.style.Load().(string), Lang: langNow(), Shut: a.shut.Load(), Part: tr(a.part.Load().(string)), Stuck: a.part.Load() == partOld}
	s.Free, s.Total, _ = diskSpace()
	if e, ok := a.fail.Load().(string); ok {
		s.Error = e
	}
	if !a.ready.Load() {
		return s
	}
	a.do(func() {
		if now.Sub(a.placeT) > 15*time.Second {
			a.places, a.placeT, a.week = a.unseen(Places(a.eng.L.totals), s.Total-s.Free), now, a.eng.B.Week(s.Free, now)
		}
		b := a.eng.B
		b.Free(s.Free, now)
		s.Phase, s.Files, s.Since = "run", a.eng.L.files, b.Since
		s.Sheet, s.Events, s.Places, s.Self = b.Sum(days, now), LiveEvents(b.Events), a.places, a.self()
		s.Week, s.Notify, s.New = a.week, !a.memo.Off, a.memo.Met == 0
		s.Go, a.next = a.next, ""
		if n := len(b.Series); n > 300 && days > 1 {
			step := n/300 + 1
			for i := (n - 1) % step; i < n; i += step {
				s.Series = append(s.Series, b.Series[i])
			}
		} else {
			s.Series = append(s.Series, b.Series...)
		}
	})
	return s
}

// 加起来和系统说的已用空间对不上的那部分，也要写出来，不能装作没有
func (a *App) unseen(l []Place, used int64) []Place {
	for _, n := range a.eng.L.totals {
		used -= n
	}
	if used < 1<<30 {
		return l
	}
	p := Place{What: tr("没权限看的地方"), Kind: "sys", Verdict: "ok", Advice: tr("只有管理员能看，里面多半是系统和后台服务的数据"), Size: used}
	if sysKind == onMac {
		p.What, p.Advice = tr("系统快照和没权限看的地方"), tr("macOS 会留一些快照，空间紧张时自己会删")
	} else if a.part.Load() == "" { // 有帮手，没权限看的也量过了
		p.What, p.Advice = tr("硬盘自己留着用的"), tr("用来记住每个文件放在哪，也可能是删掉了、但还有程序开着的文件")
	}
	i := 0
	for i < len(l) && l[i].Size > p.Size {
		i++
	}
	return append(l[:i:i], append([]Place{p}, l[i:]...)...)
}

func (a *App) Allow() error {
	if err := askAccess(); err != nil {
		return err
	}
	if a.ready.Load() {
		a.do(func() {
			if !watchPartly() {
				a.part.Store("")
			}
		})
	}
	return nil
}

var homeDirOnce = sync.OnceValue(homeDir)

// ---------- 大小和占用 ----------

// 实际占了多少地方。同一个文件挂了几个名字的，平摊到每个名字上，加起来正好是一份
func sizeOnDisk(fi os.FileInfo) int64 {
	s, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fi.Size()
	}
	n := int64(s.Blocks) * 512
	if b := int64(s.Blksize); sysKind == onLinux && b > 0 { // XFS 会给正在变大的文件多占一些备着，过几分钟自己还回去，不算
		n = min(n, (fi.Size()+b-1)/b*b)
	}
	return n / max(1, int64(s.Nlink))
}

// 用过的内存都还给系统
func slim() {
	debug.FreeOSMemory()
	giveBack()
}

func cpuTime() time.Duration {
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
