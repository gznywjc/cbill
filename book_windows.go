package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// 一个盘一本账：变更日志、总账、流水、存盘文件，各记各的。事件跟踪只有一份，大家合用。
//
// C 盘的那本一直开着。别的盘，用户点了“开始记”才有，而且尽量不打扰它：
//   - 跟踪里看到有人往这个盘写了，才去翻它的变更日志；安静半分钟以后就松手，一分钟才看一眼。
//     机械硬盘可以照常休眠，“安全弹出”、格式化、磁盘检查也不会被我们拖住
//   - 认盘靠文件系统自己的编号，不靠盘符。盘不在了就存好账等着，回来了接着记，盘符变了也认得

type book struct {
	v      string // "C:"
	j      *Journal
	eng    *Engine
	st     scanStat
	ready  atomic.Bool
	fail   atomic.Value // 出错信息
	file   string       // 存盘位置
	places []Place
	placeT time.Time
	week   Week
	memo   Memo   // 提醒说到哪了；只在账本那个循环里动
	how    string // 第一次是怎么清点的

	// 下面这些别的盘才用
	id     string // 文件系统的编号，格式化以后会变
	label  string
	total  int64
	busy   bool      // 正在打开或清点
	quit   bool      // 用户不要了
	again  time.Time // 没打开成的，过一会儿再试
	idle   int       // 连着几次没动静
	looked int       // 用来隔一阵核对一次盘符
	fed    bool      // 上次对账以后变过
	dirty  bool      // 上次存盘以后变过
	quiet  quietVolume
	turn   int // 安静时一分钟看一眼，几个盘错开
}

// 存在 disks.json 里的：要记哪几个盘
type diskNote struct {
	ID, V, Label string
	Memo         Memo
}

const calmAfter = 15 // 这么多次（两秒一次）没动静，就松手

// 从存档接着记，或者清点一遍；关着的时候发生的也补上
func (b *book) begin(a *App) error {
	still := b.j.StillOpen()
	led, bill, m, err := Load(b.file)
	resume := err == nil && (led.drive == b.v || b.id != "") && m.ID == b.j.id && m.Usn >= b.j.first && m.Usn <= b.j.next
	if bill == nil {
		bill = NewBill()
	}
	var wait []waiting
	if resume {
		b.j.next = m.Usn // 接着上次记
		relabel(led, bill, b.v)
		wait, led.wait = led.wait, nil
	} else {
		if err == nil {
			relabel(led, bill, b.v)
		}
		if led, err = b.count(); err != nil {
			return errors.New(trf("扫描失败：%v", err))
		}
	}
	b.eng = NewEngine(led, a.tr.attr, bill, b.j.Stat)
	b.eng.Holder = newHolder(a.tr)
	b.eng.Walk = walkSizes
	b.eng.Own = longName(dataDir()) + `\`
	b.eng.counted, b.eng.offline = resume, resume
	b.eng.Recall(wait, time.Now())
	b.feed()
	b.eng.Settle(time.Now(), true)
	b.eng.System(b.j.SystemFiles(b.v), time.Now())
	b.eng.counted, b.eng.offline = true, false
	clear(b.eng.fresh)
	for _, r := range still {
		b.eng.WatchOpen(r, time.Now())
	}
	b.check(time.Now())
	if !resume {
		b.store()
	}
	return nil
}

func (b *book) feed() (int, error) {
	recs, err := b.j.Read()
	if err != nil {
		b.eng.noRead++
	}
	now := time.Now()
	for _, r := range recs {
		b.eng.Feed(r, now)
	}
	return len(recs), err
}

func (b *book) check(now time.Time) int64 {
	b.eng.System(b.j.SystemFiles(b.v), now)
	free, err := freeBytes(b.v + `\`)
	if err == nil {
		b.eng.B.Free(free, now)
		b.total = totalBytes(b.v + `\`)
	}
	return free
}

func (b *book) store() error {
	b.eng.Settle(time.Now(), true)
	b.dirty = false
	return Save(b.file, b.eng.L, b.eng.B, Mark{b.j.next, b.j.id})
}

// ---------- 别的盘 ----------

func (a *App) notesFile() string { return filepath.Join(dataDir(), "disks.json") }

// 调用时要拿着 farMu
func (a *App) keepNotes() {
	l := []diskNote{}
	for _, b := range a.far {
		l = append(l, diskNote{b.id, b.v, b.label, b.memo})
	}
	if len(l) == 0 {
		os.Remove(a.notesFile())
		return
	}
	if s, err := json.Marshal(l); err == nil {
		tmp := a.notesFile() + ".new"
		if os.WriteFile(tmp, s, 0o600) == nil {
			os.Rename(tmp, a.notesFile())
		}
	}
}

func (a *App) newBook(n diskNote) *book {
	b := &book{v: n.V, id: n.ID, label: n.Label, memo: n.Memo, turn: 7 * (1 + len(a.far)), idle: calmAfter}
	b.memo.far = true
	b.file = filepath.Join(dataDir(), "disk-"+n.ID+".bin")
	return b
}

func (a *App) loadNotes() {
	var l []diskNote
	s, err := os.ReadFile(a.notesFile())
	if err != nil || json.Unmarshal(s, &l) != nil {
		return
	}
	a.farMu.Lock()
	defer a.farMu.Unlock()
	for _, n := range l {
		if len(n.ID) == 16 && strings.Trim(n.ID, "0123456789abcdef") == "" { // 这个文件别的程序也能改，编号要拼进文件名
			a.far = append(a.far, a.newBook(n))
		}
	}
}

func (a *App) books() []*book {
	a.farMu.Lock()
	defer a.farMu.Unlock()
	return slices.Clone(a.far)
}

func (a *App) bookOf(v string) *book {
	if v == drive {
		return a.book
	}
	a.farMu.Lock()
	defer a.farMu.Unlock()
	for _, b := range a.far {
		if b.v == v && (b.ready.Load() || b.busy) {
			return b
		}
	}
	return nil
}

// 有没有要等的盘回来了；一分钟看一次，或者盘符有变化的时候
func (a *App) seek(now time.Time, force bool) {
	var want []*book
	a.farMu.Lock()
	for _, b := range a.far {
		if !b.ready.Load() && !b.busy && now.After(b.again) {
			want = append(want, b)
		}
	}
	a.farMu.Unlock()
	if len(want) == 0 {
		return
	}
	mask, _, _ := pDrives.Call()
	if uint32(mask) == a.letters && !force {
		return
	}
	a.letters = uint32(mask)
	l := listVols()
	for _, b := range want {
		at := -1
		for i, x := range l { // 整盘克隆出来的两个盘编号一样，先认原来的盘符
			if x.id == b.id && x.why == "" && (at < 0 || x.v == b.v) {
				at = i
			}
		}
		if at >= 0 {
			b.label = l[at].label
			a.attach(b, l[at].v)
		}
	}
}

// 打开一个盘的账，要清点的话可能得几十秒，不能耽误 C 盘
func (a *App) attach(b *book, v string) {
	a.farMu.Lock()
	if b.busy || b.ready.Load() {
		a.farMu.Unlock()
		return
	}
	b.busy, b.v, b.st.bytes, b.st.denied = true, v, 0, 0
	b.fail.Store("")
	b.st.files.Store(0)
	a.farMu.Unlock()
	go func() {
		a.oneByOne.Lock() // 一个一个来，内存和硬盘都省着用
		defer a.oneByOne.Unlock()
		err := a.enter(b)
		if err == nil {
			yield()
		}
		done := make(chan struct{})
		defer func() { <-done }() // 收拾完了才轮到下一个：可能是同一个盘停掉又马上开始
		a.jobs <- func() {        // 到这里才交给账本那个循环
			defer close(done)
			a.farMu.Lock()
			defer a.farMu.Unlock()
			b.busy = false
			switch {
			case b.quit || err != nil:
				b.shut(a)
				if b.quit {
					os.Remove(b.file)
				}
				if err != nil {
					b.fail.Store(err.Error())
					b.again = time.Now().Add(10 * time.Minute)
				}
			default:
				b.idle, b.places, b.placeT = 0, nil, time.Time{}
				b.quiet = quietVolume{}
				b.ready.Store(true)
				a.keepNotes()
			}
		}
	}()
}

func (a *App) enter(b *book) (err error) {
	if b.j, err = openFarJournal(b.v); err != nil {
		return errors.New(trf("读不了 %s 盘的变更日志：%v", b.v[:1], err))
	}
	if id, _ := volumeID(b.j.vol); id != b.id {
		return errors.New(tr("这个盘刚刚换过，请再试一次"))
	}
	if err = a.tr.join(b.v); err != nil {
		return err
	}
	setFarSofts(softsHere()) // 认得出哪个文件夹是哪个软件
	return b.begin(a)
}

func (b *book) shut(a *App) {
	if b.j != nil {
		b.j.close()
	}
	a.tr.leave(b.v)
	b.ready.Store(false)
	b.j, b.eng, b.places = nil, nil, nil
}

// 盘不在了：弹出了、拔掉了、格式化了、盘符换了。记到哪就存到哪，等它回来接着记，不算“删光了”
func (a *App) lose(b *book) {
	e := b.eng
	e.L.wait = e.Unsettled()
	e.Stat = func(uint64) (int64, bool, bool) { return 0, false, false }
	e.Settle(time.Now(), true)
	Save(b.file, e.L, e.B, Mark{b.j.next, b.j.id})
	a.farMu.Lock()
	b.shut(a)
	a.farMu.Unlock()
	a.letters = 0 // 说不定只是换了个盘符，马上找一遍
}

// 缓存被清空后，光是问日志到哪了也可能把盘叫醒。先看 NTFS 在内存里记的
// 用户文件写入次数。它不包括改名等操作，事件跟踪万一漏报，最多十分钟也要查一次日志。
type quietVolume struct {
	writes uint64
	until  time.Time
}

func (q quietVolume) unchanged(now time.Time, writes uint64, ok bool) bool {
	return ok && now.Before(q.until) && writes == q.writes
}

func fileWrites(v, wantID string) (uint64, bool) {
	h, err := syscall.CreateFile(u16(`\\.\`+v), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h)
	if id, err := volumeID(h); err != nil || id != wantID { // 盘符可能已经给了别的盘
		return 0, false
	}
	buf := make([]byte, 1024*numCPU)
	var n uint32
	const getStatistics = 0x90060 // FSCTL_FILESYSTEM_GET_STATISTICS
	if syscall.DeviceIoControl(h, getStatistics, nil, 0, &buf[0], uint32(len(buf)), &n, nil) != nil || n > uint32(len(buf)) {
		return 0, false
	}
	return countWrites(buf[:n])
}

// FILESYSTEM_STATISTICS 后面是各文件系统自己的数据，每个处理器一份。
func countWrites(buf []byte) (uint64, bool) {
	var sum uint64
	if len(buf) == 0 {
		return 0, false
	}
	for len(buf) > 0 {
		if len(buf) < 64 || le16(buf, 0) != 1 { // NTFS
			return 0, false
		}
		size := le32(buf, 4)
		if size < 64 || size%64 != 0 || size > uint32(len(buf)) {
			return 0, false
		}
		sum += uint64(le32(buf, 20)) // UserFileWrites
		buf = buf[size:]
	}
	return sum, true
}

// 每两秒轮到一次。没动静的时候什么都不做
func (a *App) visit(b *book, now time.Time, n int) {
	if a.tr.touched(b.v) {
		if b.idle >= calmAfter {
			b.eng.Hurry(now)
		}
		b.idle = 0
	} else if b.idle < calmAfter {
		b.idle++
	} else if (n+b.turn)%30 != 0 {
		return
	}
	// 在读日志之前取样，避免把刚好在读完之后发生的写入当作已经记过。
	var next quietVolume
	closed := b.j.vol == 0
	idle := b.idle >= calmAfter && len(b.eng.pend)+len(b.eng.moves) == 0
	if idle {
		writes, ok := fileWrites(b.v, b.id)
		if closed && !b.fed && b.quiet.unchanged(now, writes, ok) {
			b.eng.bury(now)
			return
		}
		if ok {
			next = quietVolume{writes, now.Add(10 * time.Minute)}
		}
	}
	b.quiet = quietVolume{}
	if err := b.j.hold(b); err != nil {
		a.lose(b)
		return
	}
	if closed && idle && !b.fed && b.j.end == b.j.next { // 一条新记录都没有
		b.quiet = next
		b.eng.bury(now)
		b.j.close()
		return
	}
	k, err := b.feed()
	if err != nil && b.j.hold(b) != nil {
		a.lose(b)
		return
	}
	if k > 0 {
		b.idle, b.fed, b.dirty = 0, true, true
	}
	b.eng.Settle(now, false)
	b.eng.Live(now, minLive)
	b.eng.bury(now)
	if b.fed && (n%10 == 0 || b.idle >= calmAfter) {
		b.fed = false
		b.check(now)
	}
	if b.idle >= calmAfter {
		if err == nil {
			b.quiet = next
		}
		b.j.close()
	}
}

func (a *App) saveFar(b *book) {
	if b.dirty && b.j.hold(b) == nil {
		b.eng.L.Tidy()
		b.feed()
		b.check(time.Now())
		b.store()
	}
}

// ---------- 给界面的 ----------

func (a *App) vols() []vol {
	a.volMu.Lock()
	defer a.volMu.Unlock()
	mask, _, _ := pDrives.Call()
	if uint32(mask) != a.volMask || time.Since(a.volT) > time.Minute {
		a.volMask, a.volT, a.volL = uint32(mask), time.Now(), listVols()
	}
	return a.volL
}

func (a *App) mine(v string) bool {
	return slices.ContainsFunc(a.vols(), func(x vol) bool { return x.v == v && x.why == "" })
}

func (a *App) Disks() []DiskInfo {
	free, _ := freeBytes(drive + `\`)
	out := []DiskInfo{{V: drive[:1], Free: free, Total: totalBytes(drive + `\`), On: true}}
	far, here := a.books(), map[string]bool{}
	vols := a.vols()
	for _, x := range vols {
		d := DiskInfo{V: x.v[:1], ID: x.id, Label: x.label, Total: x.total, Why: x.why}
		if x.why == "" {
			d.Free, _ = freeBytes(x.v + `\`)
		}
		for _, b := range far {
			if b.id == x.id && x.why == "" && (b.v == x.v || !slices.ContainsFunc(vols, func(y vol) bool { return y.id == b.id && y.v == b.v })) {
				d.On, here[b.id] = true, true
			}
		}
		out = append(out, d)
	}
	for _, b := range far {
		if !here[b.id] {
			out = append(out, DiskInfo{V: b.v[:1], ID: b.id, Label: b.label, On: true, Gone: true})
		}
	}
	return out
}

func (a *App) StateOf(v string, days int) State {
	if b := a.bookOf(v); b != nil {
		return a.state(b, days)
	}
	s := a.face(v)
	s.Phase = "off"
	l := a.vols()
	i := slices.IndexFunc(l, func(x vol) bool { return x.v == v && x.why == "" })
	for _, b := range a.books() {
		if i < 0 || b.id != l[i].id || !a.ready.Load() {
			continue
		}
		if e, _ := b.fail.Load().(string); e != "" { // 要记的，但没打开成
			s.Error = e
		} else { // 盘刚回来，不等那一分钟了
			s.Phase = "scan"
			a.attach(b, v)
		}
	}
	return s
}

func (a *App) Track(v string) error {
	if !a.ready.Load() {
		return errors.New(tr("C 盘还没清点完，等一下再来"))
	}
	l := a.vols()
	i := slices.IndexFunc(l, func(x vol) bool { return x.v == v })
	if i < 0 {
		return errors.New(tr("这个盘已经不在了"))
	}
	if l[i].why != "" {
		return errors.New(l[i].why)
	}
	a.farMu.Lock()
	k := slices.IndexFunc(a.far, func(b *book) bool { return b.id == l[i].id })
	if k < 0 {
		k = len(a.far)
		a.far = append(a.far, a.newBook(diskNote{ID: l[i].id, V: v, Label: l[i].label}))
	}
	b := a.far[k]
	b.quit = false
	a.keepNotes()
	a.farMu.Unlock()
	a.attach(b, v)
	return nil
}

func (a *App) Untrack(id string) error {
	a.farMu.Lock()
	k := slices.IndexFunc(a.far, func(b *book) bool { return b.id == id })
	if k < 0 {
		a.farMu.Unlock()
		return nil
	}
	b := a.far[k]
	b.quit = true
	a.far = slices.Delete(slices.Clone(a.far), k, k+1)
	a.keepNotes()
	busy := b.busy
	a.farMu.Unlock()
	if busy { // 正在清点，等它自己收拾
		return nil
	}
	a.do(func() {
		if b.eng != nil {
			b.shut(a)
		}
	})
	os.Remove(b.file)
	os.Remove(b.file + ".new")
	yield()
	return nil
}

// ---------- 电脑里装着哪些盘 ----------

type vol struct {
	v, label, id string
	total        int64
	why          string // 不能记的原因
}

const minVol = 1 << 30 // 再小的是厂家留的恢复分区一类，不列

var pVolName = k32.NewProc("GetVolumeNameForVolumeMountPointW")

// C 盘以外的。U 盘、移动硬盘、光驱、网络盘不列；记不了的写明原因。只问系统，不读盘
func listVols() []vol {
	var out []vol
	mask, _, _ := pDrives.Call()
	for i := 0; i < 26; i++ {
		v := string(rune('A'+i)) + ":"
		if mask>>i&1 == 0 || v == drive {
			continue
		}
		root := uintptr(unsafe.Pointer(u16(v + `\`)))
		if t, _, _ := pDriveType.Call(root); t != 3 {
			continue
		}
		var guid [64]uint16
		if r, _, _ := pVolName.Call(root, uintptr(unsafe.Pointer(&guid[0])), 64); r == 0 { // subst 出来的假盘
			continue
		}
		if !inBox(v) {
			continue
		}
		var label, fs [261]uint16
		r, _, e := pVolInfo.Call(root, uintptr(unsafe.Pointer(&label[0])), 261, 0, 0, 0, uintptr(unsafe.Pointer(&fs[0])), 261)
		x := vol{v: v, label: syscall.UTF16ToString(label[:])}
		if no, _ := e.(syscall.Errno); r == 0 {
			if uint32(no) != 0x80310000 { // 没格式化的、读不出来的
				continue
			}
			x.why = tr("这个盘用 BitLocker 锁着，先在文件资源管理器里双击它解锁")
			out = append(out, x)
			continue
		}
		if x.total = totalBytes(v + `\`); x.total < minVol {
			continue
		}
		if kind := syscall.UTF16ToString(fs[:]); kind != "NTFS" {
			x.why = trf("这个盘的格式是 %s，Windows 不会记下它上面的变化，所以记不了", kind)
			out = append(out, x)
			continue
		}
		h, err := syscall.CreateFile(u16(`\\.\`+v), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		x.id, err = volumeID(h)
		syscall.CloseHandle(h)
		if err == nil {
			out = append(out, x)
		}
	}
	return out
}

// 装在电脑里面的，不是 USB 接的移动硬盘
func inBox(v string) bool {
	h, err := syscall.CreateFile(u16(`\\.\`+v), 0, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	q, b, n := [3]uint32{}, make([]byte, 1024), uint32(0)
	if syscall.DeviceIoControl(h, 0x2D1400, (*byte)(unsafe.Pointer(&q)), 12, &b[0], 1024, &n, nil) != nil {
		return true // 跨几块硬盘的卷问不出来，但它们不会是移动硬盘
	}
	bus := le32(b, 28)
	return bus != 7 && bus != 12 && bus != 13 && bus != 4 // USB、SD、MMC、1394
}

// NTFS 自己的编号，跟着文件系统走：换盘符、换接口都不变，格式化才变
func volumeID(h syscall.Handle) (string, error) {
	var b [128]byte
	var n uint32
	if err := syscall.DeviceIoControl(h, 0x90064, nil, 0, &b[0], 128, &n, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("%016x", le64(b[:], 0)), nil
}

// ---------- 变更日志：没有就开一个，不用的时候松手 ----------

func openFarJournal(v string) (*Journal, error) {
	j, err := openJournal(v)
	if !errors.Is(err, errNoJournal) {
		return j, err
	}
	// C 盘以外的盘，这份日志常常没有开。大小照 Windows 自己的默认值
	h, err := syscall.CreateFile(u16(`\\.\`+v), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	in, n := [2]uint64{32 << 20, 8 << 20}, uint32(0)
	err = syscall.DeviceIoControl(h, 0x900e7, (*byte)(unsafe.Pointer(&in)), 16, nil, 0, &n, nil)
	syscall.CloseHandle(h)
	if err != nil {
		return nil, err
	}
	return openJournal(v)
}

func (j *Journal) close() {
	if j.vol != 0 {
		syscall.CloseHandle(j.vol)
		j.vol = 0
	}
	if j.root != 0 {
		syscall.CloseHandle(j.root)
		j.root = 0
	}
	j.buf = nil
}

var errChanged = errors.New("volume changed")

// 要用的时候再拿起来：还得是同一个盘、同一份日志，盘符也没变
func (j *Journal) hold(b *book) error {
	if j.vol == 0 {
		n, err := openVolume(b.v)
		if err != nil {
			return err
		}
		j.vol, j.end = n.vol, n.next
		if n.id != j.id || n.first > j.next || n.next < j.next { // 日志重建过，或者中间的一段已经没了：要重新清点
			return errChanged
		}
	} else if b.looked++; b.looked%10 == 0 { // 手里拿着的还是它，盘符可能已经给了别的盘
		h, err := syscall.CreateFile(u16(`\\.\`+b.v), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			return err
		}
		defer syscall.CloseHandle(h)
		if id, err := volumeID(h); err != nil || id != b.id {
			return errors.Join(errChanged, err)
		}
	}
	if id, err := volumeID(j.vol); err != nil || id != b.id {
		return errors.Join(errChanged, err)
	}
	return nil
}
