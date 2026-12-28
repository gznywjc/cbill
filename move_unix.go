//go:build !windows

package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// 搬到别的盘：Mac 和 Linux 上真正动文件的部分。规矩和 Windows 上一样，见 move.go。
//
// Mac 和 Linux 没有盘符。move.go 里处处要知道“这是哪个盘上的”，所以给每块别的硬盘编一个字母（D、E……），
// 记在 drives.json 里，按硬盘自己的编号认，拔了再插、换个地方接上来都还是它。字母只在这里面用，不给人看。
//
// 和 Windows 不一样、要自己多留神的：
//   - 有人开着的文件照样能改名、能删，所以换之前和换之后都要问一遍谁开着
//   - 文件夹里常有链接（Hugging Face 就靠它），指向里面的照样搬，指到外面去、搬了会断的不搬
//   - 权限、归谁、附加信息、标签都是文件的一部分，一样要搬，一样要核对

type extDisk struct {
	ID, Label string
	At        string // 接在哪
	Dev       uint64
	Out       bool // 外接的
	Loose     bool // 不是一开机就接上的
	Slow      bool // 机械硬盘
}

type knownVol struct{ Letter, ID, Label, At string }

type unixDisk struct {
	dir  string
	home string
	vols func() []extDisk // 现在接着的、能搬去的

	mu    sync.Mutex
	known []knownVol
	seen  []extDisk
	at    time.Time

	busy  string // 正在系统盘上动的是哪里，账上好记成“你点的”
	busyT time.Time
}

// 搬一次可能要很久，隔一会儿跟记账那边说一声：这里是我们在动
func (d *unixDisk) ours(p string) {
	if p != "" {
		if p[0] != 'C' {
			return
		}
		d.busy, d.busyT = outer(p), time.Time{}
	}
	if d.busy != "" && time.Since(d.busyT) > 20*time.Second {
		touch(d.busy)
		d.busyT = time.Now()
	}
}

const drivesName = "drives.json"

func newMover(d *Desk) *Mover {
	if _, fake := d.sh.(*fake); fake {
		return demoMover(d)
	}
	home := homeDirOnce()
	return NewMover(newUnixDisk(dataDir(), home, extDisks), inner(home), d.guard, func(p string) {
		if validPath(p) {
			touch(filepath.Dir(outer(p)))
			d.forget(p)
		}
	})
}

func newUnixDisk(dir, home string, vols func() []extDisk) *unixDisk {
	d := &unixDisk{dir: dir, home: home, vols: vols}
	if b, err := d.Load(drivesName); err == nil {
		json.Unmarshal(b, &d.known)
	}
	return d
}

func eno(err error) syscall.Errno {
	var e syscall.Errno
	errors.As(err, &e)
	return e
}

var errNoDrive = errors.New("no drive")

func plainErr(err error, p string) error {
	name := base(p)
	switch e := eno(err); {
	case err == errNoDrive:
		return errors.New(tr("那个盘忽然断开了"))
	case e == syscall.ENOENT || e == syscall.ENOTDIR:
		return errors.New(trf("“%s”已经不在了", name))
	case e == syscall.ELOOP:
		return errors.New(trf("“%s”实际在别的地方，没有动", name))
	case e == syscall.ENOSPC || e == syscall.EDQUOT:
		return errors.New(tr("那个盘放满了"))
	case e == syscall.EACCES || e == syscall.EPERM:
		return errors.New(trf("没有权限动“%s”", name))
	case e == syscall.EROFS:
		return errors.New(tr("那个盘现在只能看，不能往里写"))
	case e == syscall.EIO:
		return errors.New(trf("读写“%s”时硬盘出错了，这块盘可能有问题", name))
	case e == syscall.ENXIO || e == syscall.ENODEV:
		return errors.New(tr("那个盘忽然断开了"))
	case e == syscall.EEXIST || e == syscall.ENOTEMPTY:
		return errors.New(tr("那里已经有同名的东西了"))
	case e == syscall.ENAMETOOLONG:
		return errors.New(tr("里面的文件夹套得太深、名字太长，搬过去会打不开"))
	case e == 0:
		return err
	default:
		return errors.New(trf("“%s”打不开（错误 %d）", name, int(e)))
	}
}

// ---------- 哪块硬盘 ----------

func (d *unixDisk) now(fresh bool) []extDisk { // 问一遍要几毫秒，几秒里不重复问
	d.mu.Lock()
	defer d.mu.Unlock()
	if fresh || time.Since(d.at) > 3*time.Second {
		d.seen, d.at = d.vols(), time.Now()
	}
	return d.seen
}

func (d *unixDisk) id(letter string) (k knownVol) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range d.known {
		if x.Letter == letter {
			k = x
		}
	}
	return
}

// 字母 → 现在接在哪。真的去那里看一眼，免得硬盘已经拔了、只剩一个空文件夹，东西写到系统盘上去
func (d *unixDisk) vol(letter string) (extDisk, bool) {
	k := d.id(letter)
	for _, fresh := range []bool{false, true} {
		for _, v := range d.now(fresh) {
			if k.ID != "" && v.ID == k.ID && devOf(v.At) == v.Dev {
				return v, true
			}
		}
	}
	return extDisk{}, false
}

func devOf(p string) uint64 {
	var st syscall.Stat_t
	if syscall.Lstat(p, &st) != nil {
		return 0
	}
	return uint64(st.Dev)
}

// 系统自己的写法
func (d *unixDisk) real(p string) (string, error) {
	if len(p) < 2 || p[1] != ':' {
		return "", errors.New(tr("位置不对"))
	}
	if p[:2] == "C:" || p[:2] == "c:" {
		return outer(p), nil
	}
	v, ok := d.vol(p[:1])
	if !ok {
		return "", errNoDrive
	}
	if r := outer(p); r != "/" {
		return v.At + r, nil
	}
	return v.At, nil
}

// 打开外面那一层再动手：一层链接都不许经过，而且真的在该在的那块硬盘上。fn 拿到的是能直接用的路径
func (d *unixDisk) at1(p string, fn func(q string, st *syscall.Stat_t) error) error {
	q, err := d.real(p)
	if err != nil {
		return err
	}
	up := filepath.Dir(q)
	if q == "/" || len(outer(p)) <= 1 {
		up = q
	}
	h, err := hold(up)
	if err != nil {
		if e := eno(err); p[0] != 'C' && (e == syscall.ENOENT || e == syscall.EIO) {
			if _, ok := d.vol(p[:1]); !ok {
				return errNoDrive
			}
		}
		return err
	}
	defer h.Close()
	var st syscall.Stat_t
	if err := syscall.Fstat(int(h.Fd()), &st); err != nil {
		return err
	}
	if p[0] == 'C' && !ourDisk(uint64(st.Dev)) {
		return errors.New(trf("“%s”实际在别的地方，没有动", base(p)))
	} else if v, ok := d.vol(p[:1]); p[0] != 'C' && (!ok || uint64(st.Dev) != v.Dev) {
		return errNoDrive
	}
	var mine syscall.Stat_t
	if err := syscall.Lstat(q, &mine); err != nil {
		if eno(err) == syscall.ENOENT {
			return fn(q, nil)
		}
		return err
	}
	return fn(q, &mine)
}

func isDirMode(st *syscall.Stat_t) bool  { return st.Mode&syscall.S_IFMT == syscall.S_IFDIR }
func isLinkMode(st *syscall.Stat_t) bool { return st.Mode&syscall.S_IFMT == syscall.S_IFLNK }

func (d *unixDisk) Drives() []MoveDrive {
	out := []MoveDrive{}
	vs := d.now(true)
	d.mu.Lock()
	defer d.mu.Unlock()
	was, _ := json.Marshal(d.known)
	for _, v := range vs {
		n := -1
		for i := range d.known {
			if d.known[i].ID == v.ID {
				n = i
			}
		}
		if n < 0 {
			l := "D"
			for _, k := range d.known {
				l = max(l, string(k.Letter[0]+1))
			}
			if l > "Z" {
				continue
			}
			d.known, n = append(d.known, knownVol{Letter: l, ID: v.ID}), len(d.known)
		}
		d.known[n].Label, d.known[n].At = v.Label, v.At
		var s syscall.Statfs_t
		if syscall.Statfs(v.At, &s) != nil {
			continue
		}
		out = append(out, MoveDrive{Name: d.known[n].Letter, Label: v.Label, Free: int64(s.Bavail) * int64(s.Bsize), Total: int64(s.Blocks) * int64(s.Bsize), slow: v.Slow, out: v.Out, loose: v.Loose})
	}
	if b, _ := json.Marshal(d.known); string(b) != string(was) && d.Save(drivesName, b) != nil {
		return []MoveDrive{} // 记不下来哪个字母是哪块硬盘，就先别搬
	}
	return out
}

func (d *unixDisk) Free(v string) (int64, error) {
	at := d.home
	if v != "C:" {
		x, ok := d.vol(v[:1])
		if !ok {
			return 0, errNoDrive
		}
		at = x.At
	}
	var s syscall.Statfs_t
	err := syscall.Statfs(at, &s)
	return int64(s.Bavail) * int64(s.Bsize), err
}

func (d *unixDisk) Named(letter string) string { return d.id(letter).Label }

func (d *unixDisk) Shown(p string) string { // 给界面的：真正的位置，照 C:\ 的写法
	if p[1] != ':' || p[0] == 'C' {
		return p
	}
	if v, ok := d.vol(p[:1]); ok {
		return inner(v.At) + p[2:]
	}
	if k := d.id(p[:1]); k.At != "" {
		return inner(k.At) + p[2:]
	}
	return p
}

// ---------- 看 ----------

func (d *unixDisk) Kind(p string) (k place) {
	k = unsure
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		switch {
		case st == nil:
			k = noThing
		case isLinkMode(st):
			k = linkDir
		case isDirMode(st):
			k = realDir
		case st.Mode&syscall.S_IFMT == syscall.S_IFREG:
			k = realFile
		}
		return nil
	})
	if err == errNoDrive {
		return noDrive
	}
	if e := eno(err); err != nil && (e == syscall.ENOENT || e == syscall.ENOTDIR) {
		return noThing // 外面那一层就没有
	}
	return
}

func (d *unixDisk) Real(p string) (string, error) {
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		switch {
		case st == nil:
			return errors.New(tr("已经不在了"))
		case isDirMode(st) && holdsMount(q):
			return errors.New(tr("里面接着别的磁盘或网盘，没有动"))
		case p[0] == 'C' && !isLinkMode(st) && !ourDisk(uint64(st.Dev)):
			return errors.New(tr("它实际在别的地方，没有动"))
		case p[0] == 'C' && synced(q):
			return errors.New(tr("这里和云端同步，搬走会影响同步"))
		}
		return nil
	})
	if err != nil {
		return "", plainErr(err, p)
	}
	return p, nil
}

func (d *unixDisk) Target(p string) (to string) {
	d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st != nil && isLinkMode(st) {
			to, _ = os.Readlink(q)
		}
		return nil
	})
	if !strings.HasPrefix(to, "/") {
		return ""
	}
	return d.back(to)
}

// 系统的写法 → 带字母的。不在认得的硬盘上，就当是系统盘的
func (d *unixDisk) back(q string) string {
	vs := d.now(false)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, k := range d.known {
		at := k.At
		for _, v := range vs {
			if v.ID == k.ID {
				at = v.At
			}
		}
		if at != "" && at != "/" && strings.HasPrefix(q, at+"/") {
			return k.Letter + inner(q[len(at):])[1:]
		}
	}
	return inner(q)
}

// Mend 硬盘换了个地方接上来（改过名字，或者重名时系统在后面加了数字）：入口还指着老地方，改过来
func (d *unixDisk) Mend(p, target string) {
	k := d.id(target[:1])
	v, ok := d.vol(target[:1])
	if !ok || k.At == "" || v.At == k.At {
		return
	}
	mended := false
	d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st == nil || !isLinkMode(st) {
			return nil
		}
		if was, _ := os.Readlink(q); was == v.At+outer(target) {
			mended = true
		} else if was == k.At+outer(target) && there(v.At+outer(target)) && syscall.Unlink(q) == nil {
			mended = os.Symlink(v.At+outer(target), q) == nil
		}
		return nil
	})
	if mended {
		d.mu.Lock()
		for i := range d.known {
			if d.known[i].Letter == k.Letter {
				d.known[i].At = v.At
			}
		}
		b, _ := json.Marshal(d.known)
		d.mu.Unlock()
		d.Save(drivesName, b)
	}
}

// 一样东西能不能搬。拿不准的都不搬，说清楚是哪个、为什么
func (d *unixDisk) ent(name string, st *syscall.Stat_t) (e moveEnt, err error) {
	e = moveEnt{name: name, dir: isDirMode(st), id: uint64(st.Ino), attr: statFlags(st)}
	e.made, e.mod, e.chg = statTimes(st)
	kind := st.Mode & syscall.S_IFMT
	switch {
	case kind != syscall.S_IFDIR && kind != syscall.S_IFREG && kind != syscall.S_IFLNK:
		return e, errors.New(trf("“%s”是特殊的文件，没有动", name))
	case int(st.Uid) != os.Getuid():
		return e, errors.New(trf("“%s”不归你这个账号管，没有动", name))
	case kind == syscall.S_IFREG && st.Nlink > 1:
		return e, errors.New(trf("“%s”和别的位置共用同一份内容，搬走也腾不出地方，没有动", name))
	}
	if err := refuseFlags(e.attr, name); err != nil {
		return e, err
	}
	if kind == syscall.S_IFREG {
		e.size, e.room = st.Size, int64(st.Blocks)*512
		if shrunk(e.attr) { // 系统悄悄压缩过的，搬过去就摊开了
			e.room = e.size
		}
	} else if kind == syscall.S_IFLNK {
		e.size, e.mod = st.Size, 0
	}
	return e, nil
}

func (d *unixDisk) Walk(p string, exact bool, stop func() bool) (t moveTree, err error) {
	var top string
	err = d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st == nil {
			return syscall.ENOENT
		}
		top = q
		e, err := d.ent(base(p), st)
		t = moveTree{e}
		return err
	})
	if err != nil {
		return nil, plainErr(err, p)
	}
	if !t[0].dir {
		return t, nil
	}
	dev := devOf(top)
	var down func(at, rel string, up int32) error
	down = func(at, rel string, up int32) error {
		if stop() {
			return errStop
		}
		h, err := hold(at)
		if err != nil {
			return plainErr(err, inner(at))
		}
		defer h.Close()
		names, err := h.Readdirnames(-1) // 没读全就是错，绝不能当成“就这些”
		if err != nil {
			return plainErr(err, inner(at))
		}
		sort.Slice(names, func(i, j int) bool { return sameName(names[i]) < sameName(names[j]) })
		for _, n := range names {
			if litter(n) { // .DS_Store：访达随手放的，它会自己再放一个
				continue
			}
			q := at + "/" + n
			var st syscall.Stat_t
			if err := syscall.Lstat(q, &st); err != nil {
				return plainErr(err, innerName(n))
			}
			if uint64(st.Dev) != dev {
				return errors.New(tr("里面接着别的磁盘或网盘，没有动"))
			}
			e, err := d.ent(innerName(n), &st)
			if err != nil {
				return err
			}
			if isLinkMode(&st) {
				to, err := os.Readlink(q)
				if err != nil {
					return plainErr(err, innerName(n))
				}
				if !d.keepsWorking(to, rel, top) {
					return errors.New(trf("里面的“%s”是指向别处的入口，没有动", e.name))
				}
			}
			e.up = up
			if len(t) > maxMove*2 {
				return errors.New(tr("里面的文件太多了，搬起来太久，没有动"))
			}
			t = append(t, e)
			if e.dir {
				if err := down(q, rel+"/"+n, int32(len(t)-1)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return t, down(top, "", 0)
}

// 里面的链接搬走以后还通不通。rel 是它所在的文件夹（相对最外层），top 是最外层
func (d *unixDisk) keepsWorking(to, rel, top string) bool {
	if strings.HasPrefix(to, "/") { // 写死了完整位置的：指着别处的照旧通；指着自己里面的，只有留了入口才通
		in := beneath(filepath.Clean(to), top)
		return !in || linkOwner(homeShort(inner(top), inner(d.home))) != ""
	}
	c := filepath.Join("/x"+rel, to) // 相对的：绕不出最外层就行
	return beneath(c, "/x") && !strings.HasPrefix(filepath.Clean("./"+rel[min(1, len(rel)):]+"/"+to), "..")
}

func (d *unixDisk) Busy(p string, t moveTree, limit time.Duration, stop func() bool) []string {
	q, err := d.real(p)
	if err != nil {
		return nil
	}
	l := insiders(q, limit, stop)
	if len(l) == 0 {
		return nil
	}
	if limit > 0 || p == base(p) {
		time.Sleep(400 * time.Millisecond) // 有的只开一下，再看一次
		l = insiders(q, limit, stop)
	}
	var out []string
	seen := map[string]bool{}
	for _, pid := range l {
		n := tr("有别的程序或文件夹窗口")
		if w := pidName(pid); w != "" {
			n = Program(w)
		}
		if pid == os.Getpid() {
			n = tr("C 盘账本")
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// ---------- 建、复制 ----------

func (d *unixDisk) Parents(dir string, note bool) error {
	if len(outer(dir)) <= 1 {
		return nil
	}
	if err := d.Parents(parent(dir), false); err != nil {
		return err
	}
	perm := uint32(0o755)
	zh, en, soft := rootNames()
	if n := base(dir); dir[0] != 'C' && len(strings.Split(dir, `\`)) == 2 && (n == zh || n == en || n == soft) {
		perm = 0o700 // 外接硬盘上，别的账号也看得到最外层
	}
	err := d.at1(dir, func(q string, st *syscall.Stat_t) error {
		if st == nil {
			return syscall.Mkdir(q, perm)
		}
		if !isDirMode(st) {
			return errors.New(trf("“%s”实际在别的地方，没有动", base(dir)))
		}
		return nil
	})
	if err != nil {
		return plainErr(err, dir)
	}
	if note {
		d.label(dir)
	}
	return nil
}

// 软件的数据那个文件夹里放张纸条，免得被当成垃圾删掉
func (d *unixDisk) label(dir string) {
	_, _, soft := rootNames()
	s := strings.Split(dir, `\`)
	if len(s) < 2 || s[1] != soft {
		return
	}
	d.at1(s[0]+`\`+soft+`\`+tr("请别删.txt"), func(q string, st *syscall.Stat_t) error {
		if st == nil {
			os.WriteFile(q, []byte(strings.ReplaceAll(tr("这里是从 C 盘搬过来的软件数据，软件还在用，删了就没了。\r\n想搬回去，请打开“C 盘账本”。\r\n"), "\r\n", "\n")), 0o644)
		}
		return nil
	})
}

func (d *unixDisk) Sweep(dir string) {
	_, _, soft := rootNames()
	for ; len(outer(dir)) > 1 && dir[0] != 'C'; dir = parent(dir) {
		q, err := d.real(dir)
		if err != nil {
			return
		}
		if l, err := os.ReadDir(q); err == nil && len(l) <= 3 { // 只剩纸条和访达放的，就一起收掉
			for _, x := range l {
				if n := x.Name(); !litter(n) && !(base(dir) == soft && (n == both("请别删.txt")[0] || n == both("请别删.txt")[1])) {
					return
				}
			}
			for _, x := range l {
				d.Drop(dir+`\`+innerName(x.Name()), false)
			}
		}
		if d.Drop(dir, true) != nil {
			return
		}
	}
}

func (d *unixDisk) MakeDir(p string, top, private bool) error {
	if top {
		d.ours(p)
	}
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st != nil {
			return syscall.EEXIST
		}
		return syscall.Mkdir(q, 0o700) // 里面放好以后再照原来的改
	})
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

const pourSize = 1 << 20

var pourBufs = sync.Pool{New: func() any { b := make([]byte, pourSize); return &b }}

func (d *unixDisk) Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) error {
	if d.ours(""); top {
		d.ours(to)
	}
	changed := errors.New(tr("搬的时候里面有文件变了，请关掉正在用它的软件再试"))
	var src *os.File
	link := ""
	err := d.at1(from, func(q string, st *syscall.Stat_t) (err error) {
		if st == nil || isDirMode(st) {
			return syscall.ENOENT
		}
		x, err := d.ent(e.name, st)
		if err != nil {
			return err
		}
		x.up = e.up
		*e = x
		if isLinkMode(st) {
			link, err = os.Readlink(q)
			return err
		}
		src, err = openPlain(q, os.O_RDONLY)
		return err
	})
	if err != nil {
		return plainErr(err, from)
	}
	if link != "" {
		if err := d.at1(to, func(q string, st *syscall.Stat_t) error {
			if st != nil {
				return syscall.EEXIST
			}
			return os.Symlink(link, q)
		}); err != nil {
			return plainErr(err, to)
		}
		e.sum = linkSum(link)
		return tick(e.size)
	}
	defer src.Close()
	if beingWritten(src) {
		return errors.New(trf("“%s”正被别的程序用着", base(from)))
	}
	var dst *os.File
	if err := d.at1(to, func(q string, st *syscall.Stat_t) (err error) {
		if st != nil {
			return syscall.EEXIST
		}
		dst, err = os.OpenFile(q, os.O_RDWR|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
		return err
	}); err != nil {
		return plainErr(err, to)
	}
	done := false
	defer func() {
		if !done { // 写到一半的不留着
			dst.Close()
			d.Drop(to, false)
		}
	}()
	holes := e.room < e.size && !shrunk(e.attr)
	// APFS 的未缓存写入可能连空洞也分配。稀疏文件用普通的定位写入。
	if runtime.GOOS != "darwin" || !holes {
		uncached(src)
		uncached(dst)
	}
	h := sha256.New()
	if err := pour(src, dst, e.size, holes, h, tick); err != nil {
		if err == errStop {
			return err
		}
		return plainErr(err, to)
	}
	if err := sameStuff(src, dst); err != nil {
		return plainErr(err, to)
	}
	if err := addExtras(h, src); err != nil {
		return plainErr(err, from)
	}
	h.Sum(e.sum[:0])
	if e.size >= 8<<20 { // 大的当场写到盘上，小的攒着一起写
		if err := dst.Sync(); err != nil {
			return plainErr(err, to)
		}
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(int(src.Fd()), &st); err != nil {
		return plainErr(err, from)
	}
	if x, err := d.ent(e.name, &st); err != nil || x.size != e.size || x.mod != e.mod || x.chg != e.chg {
		return changed
	}
	done = true
	if err := dst.Close(); err != nil {
		return plainErr(err, to)
	}
	return nil
}

// 从头读到尾，算进指纹；to 不空时同时写过去。holes：原来中间就有大段空着的，照样空着
func pour(from, to *os.File, size int64, holes bool, h hash.Hash, tick func(int64) error) error {
	bp := pourBufs.Get().(*[]byte)
	defer pourBufs.Put(bp)
	// APFS 上先建好空洞再写数据，避免在末尾写入时把前面的空白也分配出来。
	if to != nil && holes {
		if err := to.Truncate(size); err != nil {
			return err
		}
	}
	var done int64
	for done < size {
		b := (*bp)[:min(pourSize, size-done)]
		n, err := io.ReadFull(from, b)
		if err == io.ErrUnexpectedEOF || err == io.EOF {
			return errors.New(tr("搬的时候里面有文件变了，请关掉正在用它的软件再试"))
		} else if err != nil {
			return err
		}
		h.Write(b[:n])
		if to != nil {
			if holes {
				if !blank(b[:n]) {
					_, err = to.WriteAt(b[:n], done)
				}
			} else {
				_, err = to.Write(b[:n])
			}
			if err != nil {
				return err
			}
		}
		done += int64(n)
		if err := tick(int64(n)); err != nil {
			return err
		}
	}
	return nil
}

func blank(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

func linkSum(to string) [32]byte { return sha256.Sum256([]byte("link\x00" + to)) }

// 权限和附加信息也算进指纹
func addExtras(h hash.Hash, f *os.File) error {
	var st syscall.Stat_t
	if err := syscall.Fstat(int(f.Fd()), &st); err != nil {
		return err
	}
	x, err := extras(f)
	if err != nil {
		return err
	}
	h.Write([]byte{0, byte(st.Mode), byte(st.Mode >> 8 & 0xf)})
	h.Write(x)
	return nil
}

// Dress 文件夹：权限、时间、附加信息照原来的补上，补完再对一遍
func (d *unixDisk) Dress(from, to string, e *moveEnt) error {
	open := func(p string) (f *os.File, err error) {
		err = d.at1(p, func(q string, st *syscall.Stat_t) error {
			if st == nil || !isDirMode(st) {
				return syscall.ENOENT
			}
			f, err = openPlain(q, os.O_RDONLY|syscall.O_DIRECTORY)
			return err
		})
		return
	}
	a, err := open(from)
	if err != nil {
		return plainErr(err, from)
	}
	defer a.Close()
	b, err := open(to)
	if err != nil {
		return plainErr(err, to)
	}
	defer b.Close()
	if err := sameStuff(a, b); err != nil {
		return plainErr(err, to)
	}
	x, y := sha256.New(), sha256.New()
	if err := errors.Join(addExtras(x, a), addExtras(y, b)); err != nil {
		return plainErr(err, to)
	}
	if string(x.Sum(nil)) != string(y.Sum(nil)) {
		return errors.New(tr("复制过去的和原来的对不上"))
	}
	return nil
}

func (d *unixDisk) Sum(p string, tick func(int64) error) (out [32]byte, size int64, err error) {
	var f *os.File
	link := ""
	err = d.at1(p, func(q string, st *syscall.Stat_t) (err error) {
		if st == nil || isDirMode(st) {
			return syscall.ENOENT
		}
		if isLinkMode(st) {
			link, err = os.Readlink(q)
			return err
		}
		size = st.Size
		f, err = openPlain(q, os.O_RDONLY)
		return err
	})
	if err != nil && strings.HasPrefix(p, "C:") { // 从留下的入口读：路上会经过它，这里就是要看经过它能不能读到
		if q := outer(p); d.viaEntrance(p) {
			if f, err = openPlain(q, os.O_RDONLY); err == nil {
				if fi, e := f.Stat(); e == nil {
					size = fi.Size()
				}
			} else if to, e := os.Readlink(q); e == nil {
				link, err = to, nil
			}
		}
	}
	if err != nil {
		return out, 0, plainErr(err, p)
	}
	if link != "" {
		return linkSum(link), int64(len(link)), tick(int64(len(link)))
	}
	defer f.Close()
	uncached(f)
	h := sha256.New()
	if err = pour(f, nil, size, false, h, tick); err == nil {
		err = addExtras(h, f)
	}
	if err == errStop {
		return out, 0, err
	} else if err != nil {
		return out, 0, plainErr(err, p)
	}
	h.Sum(out[:0])
	return out, size, nil
}

// 这条路上有没有我们留的入口
func (d *unixDisk) viaEntrance(p string) bool {
	for q := parent(p); len(q) > 3; q = parent(q) {
		if t := d.Target(q); t != "" {
			return t[0] != 'C'
		}
	}
	return false
}

// ---------- 改名、入口、删 ----------

func (d *unixDisk) Rename(p, name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(outer("C:"+name), "/\x00") {
		return errors.New(tr("名字不对"))
	}
	d.ours(p)
	d.ours(join(parent(p), name))
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st == nil {
			return syscall.ENOENT
		}
		return renameNew(q, filepath.Join(filepath.Dir(q), outer("C:"+name)))
	})
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

func (d *unixDisk) Link(p, target string) error {
	to, err := d.real(target)
	if err != nil {
		return plainErr(err, target)
	}
	err = d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st != nil {
			return syscall.EEXIST
		}
		return os.Symlink(to, q)
	})
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

func (d *unixDisk) Unlink(p string) error {
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st == nil || !isLinkMode(st) {
			return errors.New(tr("原来的位置不是入口了，没有动"))
		}
		return syscall.Unlink(q)
	})
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

func (d *unixDisk) Drop(p string, dir bool) error {
	d.ours("")
	err := d.at1(p, func(q string, st *syscall.Stat_t) error {
		if st == nil {
			return nil
		}
		if isDirMode(st) != dir {
			return errors.New(trf("“%s”变成了别的东西，没有动", base(p)))
		}
		rm := syscall.Unlink
		if dir {
			rm = syscall.Rmdir
			if litter(".DS_Store") {
				os.Remove(q + "/.DS_Store")
			}
		}
		err := rm(q)
		if eno(err) == syscall.EACCES { // 外面那一层是只读的（Go 的依赖就这样），先放开
			up := filepath.Dir(q)
			if fi, e := os.Lstat(up); e == nil && fi.Mode().Perm()&0o300 != 0o300 && os.Chmod(up, fi.Mode().Perm()|0o700) == nil {
				err = rm(q)
			}
		}
		return err
	})
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

// ---------- 落盘、记录 ----------

func (d *unixDisk) Flush(v string) error {
	if v == "C:" {
		var err error
		for _, p := range []string{d.home, d.dir} { // 用户文件夹和我们的记录可能在两个分区上
			if there(p) {
				err = errors.Join(err, syncDisk(p))
			}
		}
		return err
	}
	x, ok := d.vol(v[:1])
	if !ok {
		return errors.New(tr("那个盘忽然断开了"))
	}
	if err := syncDisk(x.At); err != nil {
		return plainErr(err, v)
	}
	return nil
}

func (d *unixDisk) Load(name string) ([]byte, error) { return os.ReadFile(filepath.Join(d.dir, name)) }

func (d *unixDisk) Save(name string, b []byte) error {
	os.MkdirAll(d.dir, 0o700)
	p := filepath.Join(d.dir, name)
	f, err := os.OpenFile(p+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil { // Mac 上 Go 的 Sync 就是写到盘上才算数的那一种
		os.Remove(p + ".new")
		return err
	}
	if err = os.Rename(p+".new", p); err != nil {
		return err
	}
	h, err := os.Open(d.dir) // 改名也要落盘
	if err != nil {
		return err
	}
	defer h.Close()
	return h.Sync()
}

func (d *unixDisk) Enter() func() {
	runtime.LockOSThread()
	calmDown(true)
	awake := stayAwake()
	return func() {
		awake()
		calmDown(false)
		runtime.UnlockOSThread()
	}
}
