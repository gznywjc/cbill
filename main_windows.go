package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	version = "0.12.0"
	minLive = 5 << 20
	drive   = "C:"
)

type App struct {
	*book  // C 盘的账，一直开着
	tray   *Tray
	web    *Web
	tr     *Trace
	auto   atomic.Bool
	style  atomic.Value // 外观
	jobs   chan func()
	start  time.Time
	cpuT   [2]time.Time // 最近一两分钟的处理器占用，从这里算起
	cpuV   [2]time.Duration
	hint   string // 最近一次提醒说的是哪一页
	next   string // 点了提醒，窗口打开后要去的那一页
	shown  bool   // 窗口刚才开着
	rest   func() // 窗口关了，帮手也可以走了
	faults uint32
	test   string // 自动测试时，结果写到哪个文件夹
	own    *winSetup
	opened time.Time // 窗口进程是什么时候启动的；空着表示没开
	winPid uint32    // 窗口进程的编号
	openMu sync.Mutex

	far      []*book    // 用户让记的别的盘，见 book_windows.go
	farMu    sync.Mutex // 管 far 这个名单，和里面 busy、quit、v 这几项
	oneByOne sync.Mutex
	letters  uint32 // 上次找盘的时候有哪些盘符
	volMu    sync.Mutex
	volL     []vol
	volT     time.Time
	volMask  uint32
}

func main() {
	exe, _ := os.Executable()
	quiet := hasArg("-background")
	if len(os.Args) == 3 && os.Args[1] == "-scan" { // 只测扫描，不需要管理员
		var st scanStat
		l, err := scan(os.Args[2], os.Args[2][:2], &st)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("文件", l.files, "文件夹", l.DirCount(), "合计", Plain(st.bytes), "读不到", st.denied)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "-compare" {
		if err := compareScans(os.Args[2][:2]); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-clean-all" {
		cleanAll()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "-window" {
		runWindow()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "-shell" {
		runShell()
		return
	}
	setLang(langNow())
	if setupFirst() || alreadyRunning(hasArg(argTaking)) {
		return
	}
	if !isAdmin() {
		msgBox(tr("需要管理员权限，才能知道是哪个程序在写 C 盘。\n\n请右键点这个程序，选“以管理员身份运行”。"))
		return
	}
	debug.SetGCPercent(30)                       // 多花一点点处理器，换更小的内存
	runtime.GOMAXPROCS(min(4, runtime.NumCPU())) // 核多的电脑上，Go 会给每个核都备一份零钱；记账用不着那么多
	a := &App{book: &book{v: drive}, jobs: make(chan func()), start: time.Now()}
	if strings.Contains(strings.ToLower(filepath.Base(exe)), "test") {
		a.test = filepath.Dir(exe)
	}
	a.blackBox()
	a.style.Store(a.look())
	sh := newWinShell()
	sh.far = newFar()
	a.web = NewWeb(a, winCleaner{}, sh, NewAI(dataDir(), seal, unseal, systemProxy))
	a.rest = sh.far.quit
	a.web.mover = newMover(a.web.desk)
	a.web.desk.canMove, a.web.desk.far = true, a.mine
	a.tray = &Tray{tip: trf("%s：正在启动", tr("C 盘账本")), onOpen: a.open, onNote: a.follow, onEnd: a.save, isAuto: a.auto.Load,
		onAuto: a.flipAuto}
	a.own = newWinSetup()
	a.web.setup = a.own
	err := a.tray.Run(func() {
		go a.run()
		go func() { a.auto.Store(autoOn()) }()
		go a.tidySetup()
		if !quiet {
			go a.open()
		}
	})
	if err != nil {
		msgBox(trf("启动失败：%v", err))
		return
	}
	a.web.mover.Stop()
	a.save()
	if a.tr != nil {
		a.tr.Stop()
	}
}

// 万一自己崩了，把当时的情况留在本机，方便查。不发给任何人
func (a *App) blackBox() {
	p := filepath.Join(dataDir(), "crash.txt")
	if a.test != "" {
		p = filepath.Join(a.test, "crash.txt")
	}
	os.MkdirAll(filepath.Dir(p), 0o700)
	if st, err := os.Stat(p); err == nil && st.Size() > 0 { // 上次的先留一份
		os.Remove(p + ".old")
		os.Rename(p, p+".old")
	}
	if f, err := os.Create(p); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
}

func (a *App) open() {
	if err := a.window(); err != nil {
		a.browser()
	}
}

// 没有 WebView2 时的退路：借系统自带的 Edge 开一个不带地址栏的窗口
func (a *App) browser() {
	url, err := a.web.Open("127.0.0.1:0")
	if err != nil {
		msgBox(trf("窗口打不开：%v", err))
		return
	}
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		p := filepath.Join(os.Getenv(v), `Microsoft\Edge\Application\msedge.exe`)
		if _, err := os.Stat(p); err == nil && exec.Command(p, "--app="+url, "--window-size=1200,800").Start() == nil {
			return
		}
	}
	pShellExec.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(url))), 0, 0, 1)
}

func dataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "CBill") }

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
	if a.ready.Load() {
		a.do(func() { a.placeT = time.Time{}; a.tip() })
	}
}

func systemChinese() bool {
	n, _, _ := k32.NewProc("GetUserDefaultUILanguage").Call()
	return n&0x3ff == 0x04
}

func (a *App) Quit() { a.tray.Quit() }

func (a *App) Who(path string) []string {
	at, sum := strings.ToLower(Bucket(path+`\x`)), map[string]int64{}
	if b := a.bookOf(driveOf(path)); b != nil && a.ready.Load() {
		a.do(func() {
			if b.ready.Load() {
				sum = b.eng.B.Writers(at)
			}
		})
	}
	return topNames(sum, 3)
}

func (a *App) die(s string) {
	a.fail.Store(s)
	a.tray.Tip(tr("C 盘账本") + tr("：") + s)
}

// 所有对账本的读写都在同一个循环里做，不需要到处加锁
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

func (a *App) run() {
	dir := dataDir()
	os.MkdirAll(dir, 0o700)
	a.file = filepath.Join(dir, "ledger.bin")
	a.memo = loadMemo(a.memoFile())
	enablePrivileges("SeBackupPrivilege", "SeSystemProfilePrivilege", "SeDebugPrivilege")
	var err error
	if a.j, err = openJournal(drive); err != nil {
		a.die(trf("读不了 C 盘的变更日志：%v", err))
		return
	}
	if a.tr, err = startTrace(drive, NewAttr()); err != nil {
		a.die(trf("系统跟踪启动失败：%v", err))
		return
	}
	if err := a.begin(a); err != nil {
		a.die(err.Error())
		return
	}
	a.ready.Store(true)
	yield()
	a.loadNotes()
	a.cpuT = [2]time.Time{time.Now(), time.Now()}
	a.cpuV = [2]time.Duration{cpuTime(), cpuTime()}
	a.tip()
	if a.test != "" {
		go runTests(a)
	}
	a.loop()
}

func (a *App) loop() {
	tick := time.NewTicker(2 * time.Second)
	for n := 1; ; n++ {
		select {
		case f := <-a.jobs:
			f()
			n--
			continue
		case <-tick.C:
		}
		now := time.Now()
		a.feed()
		a.eng.Settle(now, false)
		a.eng.Live(now, minLive)
		for _, b := range a.books() {
			if b.ready.Load() {
				a.visit(b, now, n)
			}
		}
		if n%5 == 1 {
			a.seek(now, n%30 == 1)
		}
		if n%10 == 0 {
			a.check(now)
			a.tip()
		}
		if n%30 == 0 {
			a.eng.A.Prune(now)
			a.eng.bury(now)
			a.remind(now)
			a.dump()
		}
		if on := a.serving(); on != a.shown { // 窗口关了：刚才为它准备的东西全放手
			if a.shown = on; !on {
				a.rest()
				a.places, a.placeT = nil, time.Time{}
				for _, b := range a.books() {
					b.places, b.placeT = nil, time.Time{}
				}
				a.eng.L.Tidy()
				yield()
			}
		}
		if n%5400 == 0 { // 每 3 小时存一次；正常退出和关机时也会存
			a.eng.L.Tidy()
			a.store()
			for _, b := range a.books() {
				if b.ready.Load() {
					a.saveFar(b)
				}
			}
			yield()
		} else if n%60 == 0 {
			if !a.shown {
				a.eng.L.Tidy()
				tidyUp()
			}
			a.cpuT = [2]time.Time{a.cpuT[1], now}
			a.cpuV = [2]time.Duration{a.cpuV[1], cpuTime()}
		}
	}
}

func (a *App) serving() bool {
	a.web.mu.Lock()
	defer a.web.mu.Unlock()
	return a.web.ln != nil
}

func (a *App) save() {
	if a.ready.Load() {
		a.do(func() { a.feed(); a.check(time.Now()); a.store() })
		for _, b := range a.books() {
			a.do(func() {
				if b.ready.Load() {
					a.saveFar(b)
				}
			})
		}
	}
}

func (a *App) tip() {
	used := a.eng.B.Used(1, time.Now())
	d := a.eng.B.Days[dayOf(time.Now())]
	t := trf("C 盘还剩 %s", Plain(d.Free1)) + "\n"
	switch {
	case used > 50<<20:
		t += trf("今天少了 %s", Plain(used))
	case used < -50<<20:
		t += trf("今天多出 %s", Plain(-used))
	default:
		t += tr("今天没什么变化")
	}
	var more []string
	for _, b := range a.books() {
		if b.ready.Load() {
			more = append(more, sayDrive(trf("C 盘还剩 %s", Plain(b.eng.B.Left())), b.v))
		}
	}
	if len(more) > 0 {
		t += "\n" + strings.Join(more, tr("，"))
	}
	a.tray.Tip(t)
}

func (a *App) remind(now time.Time) {
	if a.test != "" {
		return
	}
	free, _ := freeBytes(drive + `\`)
	was := a.memo
	n := a.memo.Next(a.eng.B, free, totalBytes(drive+`\`), now, present())
	if a.memo != was {
		a.memo.save(a.memoFile())
	}
	if n != nil {
		a.hint = n.Go
		a.tray.Balloon(n.Title, n.Text)
		return
	}
	for _, b := range a.books() { // 别的盘也管，一次只说一件
		if !b.ready.Load() {
			continue
		}
		was := b.memo
		b.memo.Off = a.memo.Off
		n := b.memo.Next(b.eng.B, b.eng.B.Left(), b.total, now, present()) // 用上次对账时的数，不为了提醒去碰安静的盘
		if b.memo.Off = false; b.memo != was {
			a.farMu.Lock()
			a.keepNotes()
			a.farMu.Unlock()
		}
		if n != nil {
			a.hint = b.v[:1] + "/" + n.Go
			a.tray.Balloon(sayDrive(n.Title, b.v), n.Text)
			return
		}
	}
}

// 点了提醒进来的
func (a *App) follow() {
	a.do(func() { a.next = a.hint })
	a.open()
}

var (
	pLastInput = user32.NewProc("GetLastInputInfo")
	pTicks     = k32.NewProc("GetTickCount")
	pQuiet     = shell32.NewProc("SHQueryUserNotificationState")
)

// 人在电脑前，而且没有全屏玩游戏、放映、锁屏
func present() bool {
	in := struct{ size, at uint32 }{size: 8}
	if r, _, _ := pLastInput.Call(uintptr(unsafe.Pointer(&in))); r == 0 {
		return true
	}
	t, _, _ := pTicks.Call()
	var q uint32
	r, _, _ := pQuiet.Call(uintptr(unsafe.Pointer(&q)))
	return uint32(t)-in.at < 120e3 && (r != 0 || q == 5 || q == 7)
}

func (a *App) self() Self {
	mem, _ := memUse()
	wall := max(1, time.Since(a.cpuT[0]).Seconds())
	s := Self{Mem: mem, Up: int64(time.Since(a.start).Seconds()), CPU: 100 * (cpuTime() - a.cpuV[0]).Seconds() / wall / float64(numCPU)}
	if a.tr != nil {
		s.Lost = a.tr.Lost()
	}
	return s
}

func (a *App) State(days int) State { return a.state(a.book, days) }

// 不管看哪个盘都一样的
func (a *App) face(v string) State {
	s := State{Now: time.Now().Unix(), Auto: a.auto.Load(), Total: totalBytes(v + `\`), Ver: version, Look: a.style.Load().(string), Lang: langNow()}
	s.Free, _ = freeBytes(v + `\`)
	if a.ready.Load() {
		a.do(func() { s.Self, s.Notify = a.self(), !a.memo.Off })
	}
	return s
}

func (a *App) state(k *book, days int) State {
	now := time.Now()
	s := a.face(k.v)
	s.Phase, s.Files = "scan", int(k.st.files.Load())
	if e, ok := k.fail.Load().(string); ok {
		s.Error = e
	}
	if !k.ready.Load() {
		return s
	}
	a.do(func() {
		if k.eng == nil { // 刚好这时候盘不在了
			return
		}
		if now.Sub(k.placeT) > 15*time.Second {
			k.places, k.placeT, k.week = Places(k.eng.L.totals), now, k.eng.B.Week(s.Free, now)
		}
		b := k.eng.B
		if s.Total > 0 { // 盘刚好在这一下没了，就问不到
			b.Free(s.Free, now)
		}
		s.Phase, s.Files, s.Since = "run", k.eng.L.files, b.Since
		s.Sheet, s.Events, s.Places = b.Sum(days, now), LiveEvents(b.Events), k.places
		s.Week, s.New = k.week, k == a.book && a.memo.Met == 0
		s.Go, a.next = a.next, ""
		if n := len(b.Series); n > 300 && days > 1 { // 画图用不着那么密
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

func (a *App) memoFile() string { return filepath.Join(dataDir(), "notice.json") }

func (a *App) SetNotify(on bool) { a.do(func() { a.memo.Off = !on; a.memo.save(a.memoFile()) }) }

func (a *App) Met() { a.do(func() { a.memo.Met = time.Now().Unix(); a.memo.save(a.memoFile()) }) }

func (a *App) SetAuto(on bool) error {
	st := a.own.State()
	if on && !st.Can {
		return errors.New(tr("这里装不了"))
	}
	if on && !st.Installed {
		return errInstallFirst
	}
	err := setAuto(on, st.Path)
	a.auto.Store(autoOn())
	return err
}

// 右键菜单里点了“开机自动开始记”
func (a *App) flipAuto() bool {
	err := a.SetAuto(!a.auto.Load())
	if errors.Is(err, errInstallFirst) {
		if msgAsk(tr("开机自动开始记，要先装到电脑上。\n\n会放到 C 盘的 Program Files 里，开始菜单和桌面上各放一个图标。现在装吗？"), 4) != 6 {
			return false
		}
		err = a.own.InstallAuto(true)
	}
	if err != nil {
		msgBox(err.Error())
	}
	return a.auto.Load()
}

// 刚接手的时候，旧版可能还没退干净，过一会儿再收拾它留下的文件
func (a *App) tidySetup() {
	time.Sleep(15 * time.Second)
	if a.own.State().Here {
		a.own.sweep()
	}
}

// 自动测试时，把状态写到程序旁边，方便远程查看
func (a *App) dump() {
	if a.test == "" {
		return
	}
	s := a.eng.B.Sum(1, time.Now())
	me := a.self()
	m := memNow()
	t := fmt.Sprintf("C 盘账本 %s，已运行 %s\n\n%s自检：CPU 最近 %.3f%%，内存 %s，跟踪事件 %d 个，丢失 %d 个，读不到大小 %d 次，正在盯着 %d 个文件\n　　　%s\n",
		version, time.Since(a.start).Round(time.Second), s.Text(), me.CPU, Plain(m.Now), a.tr.Events(), me.Lost, a.eng.noRead, len(a.eng.pend), a.tr.Sources())
	l := a.eng.L
	t += fmt.Sprintf("内存明细：%s　　账本：%d 个格子，%d 个文件夹（其中新来的 %d 个），名字原文 %s、压缩后 %s，%d 个位置；最近一分钟现取 %d 次；窗口%s\n",
		memDetail(), len(l.slot), l.DirCount(), len(l.late), Plain(int64(l.names.Len())), Plain(int64(len(l.names.data)+len(l.names.tail))), len(l.totals), m.Faults-a.faults, map[bool]string{true: "开着", false: "关着"}[a.serving()])
	a.faults = memNow().Faults
	t += "\n现在占地方最多的：\n"
	for i, p := range Places(a.eng.L.totals) {
		if i == 40 {
			break
		}
		t += fmt.Sprintf("%10s  [%s] %s  %s\n", Plain(p.Size), p.Kind, p.What, p.Bucket)
	}
	write(filepath.Join(a.test, "账单-最新.txt"), t)
	if f, err := os.OpenFile(filepath.Join(a.test, "对账.csv"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		d := a.eng.B.Days[dayOf(time.Now())]
		fmt.Fprintf(f, "%s,剩余 %d MB,已说清 %d MB,没说清 %d MB,CPU %.3f%%,内存 %d MB\r\n", time.Now().Format("15:04:05"), d.Free1>>20, s.Net>>20, (s.Used-s.Net)>>20, me.CPU, m.Now>>20)
		f.Close()
	}
}

func write(path, s string) {
	os.WriteFile(path, []byte("\ufeff"+strings.ReplaceAll(s, "\n", "\r\n")), 0o644)
}

var numCPU = func() int {
	var si [12]uint32
	k32.NewProc("GetNativeSystemInfo").Call(uintptr(unsafe.Pointer(&si[0])))
	return max(1, int(si[8]))
}()

var _ = syscall.EINVAL
