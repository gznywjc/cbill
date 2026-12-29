package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"hash"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 搬到别的盘：Windows 上真正动文件的部分。规矩和清理一样：
// 先打开拿到句柄，核对它的真实位置就是说好的那个，再按句柄动手；不跟随任何链接。

type winDisk struct {
	dir   string // 记录放在哪
	mu    sync.Mutex
	whole map[string]bool // 这个盘能不能一次把所有写过的都落盘
	sd    map[string]uintptr
}

// 主线在 NewWeb 之后接上：a.web.mover = newMover(a.web.desk)
// 退出之前最好再 a.web.mover.Stop()，正搬着的会停下来收拾好；来不及也没关系，下次打开会接着收拾
func newMover(d *Desk) *Mover {
	m := NewMover(newWinDisk(dataDir()), d.sh.Home(), d.guard, func(p string) {
		if validLocal(p) {
			d.forget(p)
		}
	})
	go m.Recover()
	return m
}

func newWinDisk(dir string) *winDisk {
	return &winDisk{dir: dir, whole: map[string]bool{}, sd: map[string]uintptr{}}
}

var (
	ntdll       = syscall.NewLazyDLL("ntdll.dll")
	pNtSetInfo  = ntdll.NewProc("NtSetInformationFile")
	pNtErr      = ntdll.NewProc("RtlNtStatusToDosError")
	pVolInfo    = k32.NewProc("GetVolumeInformationW")
	pMoveEx     = k32.NewProc("MoveFileExW")
	pSetPrio    = k32.NewProc("SetThreadPriority")
	pKeepAwake  = k32.NewProc("SetThreadExecutionState")
	pStrToSD    = adv.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	pSDToStr    = adv.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW")
	pFileSec    = adv.NewProc("GetFileSecurityW")
	pProcessImg = k32.NewProc("QueryFullProcessImageNameW")
)

const (
	tagJunction = 0xA0000003
	attrLink    = 0x400
	attrSparse  = 0x200
	attrPacked  = 0x800
	attrCrypt   = 0x4000
	attrCloud   = 0x1000 | 0x40000 | 0x400000 // 内容不在本机，一读就要下载
	attrKeep    = 0x1 | 0x2 | 0x4 | 0x20 | 0x2000
	chunk       = 1 << 20
	noBuffer    = 0x20000000
)

func long(p string) string { return `\\?\` + p }

func errno(err error) syscall.Errno { e, _ := err.(syscall.Errno); return e }

// 系统的错误翻成人话
func plainErr(err error, p string) error {
	name := base(p)
	switch errno(err) {
	case 0:
		return err
	case 2, 3:
		return errors.New(trf("“%s”已经不在了", name))
	case 32, 33, 1224:
		return errors.New(trf("“%s”正被别的程序用着", name))
	case 112, 39:
		return errors.New(tr("那个盘放满了"))
	case 1117, 23, 483, 1393, 1392:
		return errors.New(trf("读写“%s”时硬盘出错了，这块盘可能有问题", name))
	case 21, 55, 1167, 433, 1006:
		return errors.New(tr("那个盘忽然断开了"))
	}
	return errors.New(trf("“%s”打不开（错误 %d）", name, int(errno(err))))
}

// ---------- 看 ----------

type basicInfo struct {
	made, seen, mod, chg int64
	attr                 uint32
	_                    uint32
}

type stdInfo struct {
	alloc, size int64
	links       uint32
	gone, dir   byte
	_           uint16
}

func getInfo(h syscall.Handle, class int, p unsafe.Pointer, n uintptr) error {
	if r, _, e := pGetByHandleEx.Call(uintptr(h), uintptr(class), uintptr(p), n); r == 0 {
		return e
	}
	return nil
}

func setInfo(h syscall.Handle, class int, p unsafe.Pointer, n uintptr) error {
	if r, _, e := pSetByHandle.Call(uintptr(h), uintptr(class), uintptr(p), n); r == 0 {
		return e
	}
	return nil
}

func openAt(p string, access, share uint32, flags uint32) (syscall.Handle, error) {
	return syscall.CreateFile(u16(long(p)), access, share, nil, syscall.OPEN_EXISTING, openFlags|flags, 0)
}

// 打开并核对：真的就是这个位置，中间没有被转接
func openTrue(p string, access, share, flags uint32) (syscall.Handle, error) {
	h, err := openAt(p, access, share, flags)
	if err == nil && !strings.EqualFold(finalPath(h), p) {
		syscall.CloseHandle(h)
		return 0, errors.New(trf("“%s”实际在别的地方，没有动", base(p)))
	}
	return h, err
}

func tagOf(h syscall.Handle) (attr, tag uint32, err error) {
	var t [2]uint32
	err = getInfo(h, 9, unsafe.Pointer(&t), 8)
	return t[0], t[1], err
}

func (d *winDisk) there(p string) bool { // 这个盘在不在、开没开锁
	h, err := syscall.CreateFile(u16(long(p[:2]+`\`)), accAttrs, 7, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err == nil {
		syscall.CloseHandle(h)
	}
	return err == nil
}

func (d *winDisk) Kind(p string) place {
	h, err := openAt(p, accAttrs, 7, 0)
	if err != nil {
		if !d.there(p) {
			return noDrive
		}
		if e := errno(err); e == 2 || e == 3 {
			return noThing
		}
		return unsure
	}
	defer syscall.CloseHandle(h)
	attr, tag, err := tagOf(h)
	switch {
	case err != nil:
		return unsure
	case attr&attrLink != 0 && tag&0x20000000 != 0:
		return linkDir
	case attr&attrDir != 0:
		return realDir
	}
	return realFile
}

func (d *winDisk) Real(p string) (string, error) {
	h, err := openAt(p, accAttrs, 7, 0)
	if err != nil {
		return "", plainErr(err, p)
	}
	defer syscall.CloseHandle(h)
	at := finalPath(h)
	if at == "" {
		return "", errors.New(tr("路径太长，或者打不开"))
	}
	if want := strings.TrimPrefix(longName(long(p)), `\\?\`); !strings.EqualFold(at, want) {
		return "", errors.New(tr("它实际在别的地方，没有动"))
	}
	for _, r := range cloudRoots() {
		if within(at, r) || within(r, at) {
			return "", errors.New(tr("这里和云端同步，搬走会影响同步"))
		}
	}
	return at, nil
}

// OneDrive、iCloud、Dropbox 这些会在系统里登记自己同步的是哪个文件夹
func cloudRoots() (out []string) {
	const at = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager`
	k := regOpen(syscall.HKEY_LOCAL_MACHINE, at)
	defer k.close()
	for _, id := range k.keys() {
		u := regOpen(syscall.HKEY_LOCAL_MACHINE, at+`\`+id+`\UserSyncRoots`)
		u.values(func(_ string, b []byte) {
			if p := strings.TrimRight(utf16At(b[:len(b)&^1]), "\x00\\"); validLocal(p + `\`) {
				out = append(out, p)
			}
		})
		u.close()
	}
	return out
}

func (d *winDisk) Free(v string) (int64, error) { return freeBytes(v + `\`) }

// 只认内置的 NTFS 硬盘。移动硬盘拔掉以后软件就打不开了；别的格式存不下权限和附加信息
func (d *winDisk) Drives() []MoveDrive {
	out := []MoveDrive{}
	mask, _, _ := pDrives.Call()
	for i := 0; i < 26; i++ {
		root := string(rune('A'+i)) + `:\`
		if mask>>i&1 == 0 || root == `C:\` {
			continue
		}
		if t, _, _ := pDriveType.Call(uintptr(unsafe.Pointer(u16(root)))); t != 3 {
			continue
		}
		var label, fs [261]uint16
		var serial, name, flags uint32
		if r, _, _ := pVolInfo.Call(uintptr(unsafe.Pointer(u16(root))), uintptr(unsafe.Pointer(&label[0])), 261, uintptr(unsafe.Pointer(&serial)),
			uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&fs[0])), 261); r == 0 || syscall.UTF16ToString(fs[:]) != "NTFS" || flags&0x80000 != 0 {
			continue
		}
		ok, slow := builtIn(root[:2])
		if !ok {
			continue
		}
		free, err := freeBytes(root)
		if err != nil {
			continue
		}
		out = append(out, MoveDrive{Name: root[:1], Label: syscall.UTF16ToString(label[:]), Free: free, Total: totalBytes(root), slow: slow})
	}
	return out
}

// 硬盘是怎么接上的；问不出来就当不行
func builtIn(v string) (ok, slow bool) {
	h, err := syscall.CreateFile(u16(`\\.\`+v), 0, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false, false
	}
	defer syscall.CloseHandle(h)
	ask := func(what uint32) []byte {
		q, b, n := [3]uint32{what}, make([]byte, 1024), uint32(0)
		if syscall.DeviceIoControl(h, 0x2D1400, (*byte)(unsafe.Pointer(&q)), 12, &b[0], 1024, &n, nil) != nil {
			return make([]byte, 1024)
		}
		return b
	}
	b := ask(0)
	switch le32(b, 28) {
	case 1, 2, 3, 5, 6, 8, 10, 11, 14, 16, 17, 18, 19: // SCSI ATA RAID SAS SATA 虚拟机 存储池 NVMe……；不含 USB(7)、SD(12)、挂载的镜像(15)
		ok = b[10] == 0 // 介质不能拆
	}
	return ok, ask(7)[8] != 0
}

func refuse(attr, tag uint32, name string) error {
	switch {
	case attr&attrLink != 0 && tag&0x20000000 != 0:
		return errors.New(trf("里面的“%s”是指向别处的入口，没有动", name))
	case attr&attrCloud != 0 || attr&attrLink != 0 && tag&0xFFFF0FFF == 0x9000001A&0xFFFF0FFF:
		return errors.New(trf("“%s”和云端同步，内容不全在这台电脑上，没有动", name))
	case attr&attrLink != 0:
		return errors.New(trf("“%s”是特殊的文件，没有动", name))
	case attr&attrCrypt != 0:
		return errors.New(trf("“%s”被 Windows 加密过，搬走会失去保护，没有动", name))
	}
	return nil
}

// 按句柄问一个文件现在的情况，比目录里登记的准
func (e *moveEnt) ask(h syscall.Handle) error {
	var b basicInfo
	var s stdInfo
	var bi syscall.ByHandleFileInformation
	if err := getInfo(h, 0, unsafe.Pointer(&b), unsafe.Sizeof(b)); err != nil {
		return err
	}
	if err := getInfo(h, 1, unsafe.Pointer(&s), unsafe.Sizeof(s)); err != nil {
		return err
	}
	if err := syscall.GetFileInformationByHandle(h, &bi); err != nil {
		return err
	}
	e.dir, e.attr, e.made, e.mod, e.chg = b.attr&attrDir != 0, b.attr, b.made, b.mod, b.chg
	e.id = uint64(bi.FileIndexHigh)<<32 | uint64(bi.FileIndexLow)
	if !e.dir {
		e.size = s.size
		if e.room = s.size; b.attr&attrSparse != 0 {
			e.room = s.alloc
		}
	}
	return nil
}

func (d *winDisk) Walk(p string, exact bool, stop func() bool) (moveTree, error) {
	h, err := openTrue(p, accAttrs, 7, 0)
	if err != nil {
		return nil, plainErr(err, p)
	}
	t := moveTree{{name: base(p)}}
	_, tag, err := tagOf(h)
	if err == nil {
		err = t[0].ask(h)
	}
	syscall.CloseHandle(h)
	if err != nil {
		return nil, plainErr(err, p)
	}
	if err := refuse(t[0].attr, tag, t[0].name); err != nil {
		return nil, err
	}
	if !t[0].dir {
		return t, nil
	}
	buf := make([]uint64, 8192)
	var down func(at string, up int32) error
	down = func(at string, up int32) error {
		if stop() {
			return errStop
		}
		list, err := listAll(at, buf)
		if err != nil {
			return plainErr(err, at)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
		for i := range list {
			e := &list[i]
			q := at + `\` + e.name
			if err := refuse(e.attr, e.tag, e.name); err != nil {
				return err
			}
			if strings.ContainsRune(e.name, 0xFFFD) {
				return errors.New(trf("“%s”的名字里有认不出的字，没有动", e.name))
			}
			if exact && !e.dir {
				h, err := openTrue(q, accAttrs, 7, 0)
				if err == nil {
					err = e.ask(h)
					syscall.CloseHandle(h)
				}
				if err != nil {
					return plainErr(err, q)
				}
				if e.dir { // 刚才还是文件
					return plainErr(syscall.Errno(2), q)
				}
			}
			e.up = up
			if len(t) > maxMove*2 {
				return errors.New(tr("里面的文件太多了，搬起来太久，没有动"))
			}
			t = append(t, e.moveEnt)
			if e.dir {
				if err := down(q, int32(len(t)-1)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return t, down(p, 0)
}

type listed struct {
	moveEnt
	tag uint32
}

// 一层里的东西。没读全就是错，绝不能当成“就这些”
func listAll(dir string, buf []uint64) ([]listed, error) {
	h, err := openTrue(dir, 1, 7, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var out []listed
	for {
		if err := getInfo(h, 10, unsafe.Pointer(&buf[0]), uintptr(len(buf)*8)); err != nil {
			if errno(err) == 18 { // 没有更多了
				return out, nil
			}
			return nil, err
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
		for {
			next, n := le32(b, 0), int(le32(b, 60))
			e := listed{moveEnt: moveEnt{name: utf16At(b[104 : 104+n]), attr: le32(b, 56), made: int64(le64(b, 8)), mod: int64(le64(b, 24)), chg: int64(le64(b, 32)), id: le64(b, 96)}}
			if e.dir = e.attr&attrDir != 0; !e.dir {
				e.size = int64(le64(b, 40))
				if e.room = e.size; e.attr&attrSparse != 0 {
					e.room = int64(le64(b, 48))
				}
			}
			if e.attr&attrLink != 0 {
				e.tag = le32(b, 64)
			}
			if e.name != "." && e.name != ".." {
				out = append(out, e)
			}
			if next == 0 {
				break
			}
			b = b[next:]
		}
	}
}

// ---------- 谁正开着 ----------

func heldNow(p string, dir bool) bool {
	access := uint32(accDelete)
	if !dir {
		access |= accWrite // 正在运行的程序，只有要求“写”时才看得出来
	}
	h, err := openAt(p, access, 0, 0)
	if errno(err) == 5 && !dir { // 只读文件不许写，换个问法
		h, err = openAt(p, accDelete, 0, 0)
	}
	if err != nil {
		e := errno(err)
		return e == 32 || e == 33 || e == 1224
	}
	syscall.CloseHandle(h)
	return false
}

func (d *winDisk) Busy(p string, t moveTree, limit time.Duration, stop func() bool) []string {
	order := make([]int, 0, len(t))
	for i := range t {
		if i > 0 || !t[i].dir { // 最外层文件夹被开着不碍事，多半就是正看着它的窗口
			order = append(order, i)
		}
	}
	if limit > 0 { // 时间有限，先看最近动过的
		sort.Slice(order, func(i, j int) bool { return t[order[i]].mod > t[order[j]].mod })
	}
	start := time.Now()
	var hit []int
	for n, i := range order {
		if n%64 == 0 && (stop() || limit > 0 && time.Since(start) > limit) || len(hit) >= 16 {
			break
		}
		if heldNow(p+t.rel(i), t[i].dir) {
			hit = append(hit, i)
		}
	}
	if len(hit) == 0 {
		return nil
	}
	time.Sleep(400 * time.Millisecond) // 杀毒软件常常只开一下，再看一次
	names, seen := []string{}, map[string]bool{}
	still := false
	for _, i := range hit {
		q := p + t.rel(i)
		if !heldNow(q, t[i].dir) {
			continue
		}
		still = true
		if t[i].dir { // 系统只告诉我们文件是谁开的
			continue
		}
		for _, pid := range holders(q) {
			if n := processName(pid); n != "" && !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	if still && len(names) == 0 {
		names = append(names, tr("有别的程序或文件夹窗口"))
	}
	return names
}

func processName(pid uint32) string {
	if pid <= 4 {
		return ""
	}
	if pid == uint32(os.Getpid()) { // 程序自己就放在这个文件夹里
		return tr("C 盘账本")
	}
	h, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	var b [1024]uint16
	n := uint32(len(b))
	if r, _, _ := pProcessImg.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	exe := base(syscall.UTF16ToString(b[:]))
	if strings.EqualFold(exe, "explorer.exe") {
		return tr("文件夹窗口")
	}
	return Program(exe)
}

// ---------- 权限 ----------

var mySID = sync.OnceValue(func() string {
	t, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return ""
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return ""
	}
	s, _ := u.User.Sid.String()
	return s
})

// 我们以管理员身份运行，新建的东西默认归“管理员”，普通身份的软件会改不动：写明归你。
// private 时权限和用户文件夹里一样：只有你、系统和管理员能看；不然就跟着那个盘的规矩走
func (d *winDisk) security(private bool) *syscall.SecurityAttributes {
	sid := mySID()
	if sid == "" {
		return nil
	}
	s := "O:" + sid
	if private {
		s += "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + sid + ")"
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.sd[s]
	if !ok {
		pStrToSD.Call(uintptr(unsafe.Pointer(u16(s))), 1, uintptr(unsafe.Pointer(&p)), 0)
		d.sd[s] = p
	}
	if p == 0 {
		return nil
	}
	return &syscall.SecurityAttributes{Length: 24, SecurityDescriptor: p}
}

var aceText = regexp.MustCompile(`\(([A-Z]+);([^;)]*);([^;)]*);[^;)]*;[^;)]*;([^;)]*)[^)]*\)`)

// 从权限的文字写法里看：普通身份的你，能不能随便读写
func userCan(sddl, sid string) bool {
	ok := false
	for _, a := range aceText.FindAllStringSubmatch(sddl, -1) {
		who := a[4] == sid || a[4] == "LA" && strings.HasSuffix(sid, "-500") || a[4] == "AU" || a[4] == "WD" || a[4] == "BU" || a[4] == "IU"
		if a[1] == "D" && who {
			return false
		}
		inner := false // 只管里面的东西，不管它自己
		for f := a[2]; len(f) >= 2; f = f[2:] {
			inner = inner || f[:2] == "IO"
		}
		if a[1] == "A" && who && !inner && (a[3] == "FA" || a[3] == "GA" || a[3] == "0x1301bf" || a[3] == "0x1201bf") {
			ok = true
		}
	}
	return ok
}

func openToUser(p string) bool {
	var b [4096]byte
	var n uint32
	if r, _, _ := pFileSec.Call(uintptr(unsafe.Pointer(u16(long(p)))), 4, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&n))); r == 0 {
		return false
	}
	var s *uint16
	if r, _, _ := pSDToStr.Call(uintptr(unsafe.Pointer(&b[0])), 1, 4, uintptr(unsafe.Pointer(&s)), 0); r == 0 || s == nil {
		return false
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(s)))
	return userCan(syscall.UTF16ToString(unsafe.Slice(s, wlen(s)+1)), mySID())
}

// ---------- 建、复制 ----------

func (d *winDisk) mkdir(p string, private bool) error {
	return syscall.CreateDirectory(u16(long(p)), d.security(private))
}

func (d *winDisk) Parents(dir string, note bool) error {
	var made func(p string) error
	made = func(p string) error {
		if len(p) <= 3 {
			return nil
		}
		if d.Kind(p) == realDir {
			return nil
		}
		if err := made(parent(p)); err != nil {
			return err
		}
		if err := d.mkdir(p, false); err != nil && errno(err) != 183 {
			return plainErr(err, p)
		}
		return nil
	}
	if err := made(dir); err != nil {
		return err
	}
	if len(dir) > 3 {
		h, err := openTrue(dir, accAttrs, 7, 0)
		if err != nil {
			return plainErr(err, dir)
		}
		attr, tag, err := tagOf(h)
		syscall.CloseHandle(h)
		if err != nil || attr&attrLink != 0 {
			return refuse(attrLink, tag|0x20000000, base(dir))
		}
	}
	if note {
		d.label(dir)
	}
	return nil
}

// 软件数据的文件夹用了英文名。给它配一个看得懂的显示名，再放一张纸条，免得被当成垃圾删掉
func (d *winDisk) label(dir string) {
	i := strings.Index(strings.ToLower(dir+`\`), `\`+strings.ToLower(rootSoft)+`\`)
	if i < 0 {
		return
	}
	root := dir[:i+1+len(rootSoft)]
	ini := root + `\desktop.ini`
	if _, err := os.Lstat(ini); err == nil {
		return
	}
	text := "[.ShellClassInfo]\r\nLocalizedResourceName=" + tr("从 C 盘搬来的软件数据（别删）") + "\r\n"
	u, _ := syscall.UTF16FromString(text)
	b := []byte{0xff, 0xfe}
	for _, c := range u[:len(u)-1] {
		b = append(b, byte(c), byte(c>>8))
	}
	if f, err := os.OpenFile(ini, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
		f.Write(b)
		f.Close()
		syscall.SetFileAttributes(u16(ini), 2|4)
		syscall.SetFileAttributes(u16(root), 1) // 文件夹带上这个记号，系统才会去看 desktop.ini；不影响往里写
	}
	if f, err := os.OpenFile(root+`\`+tr("请别删.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
		f.WriteString("\ufeff" + tr("这里是从 C 盘搬过来的软件数据，软件还在用，删了就没了。\r\n想搬回去，请打开“C 盘账本”。\r\n"))
		f.Close()
	}
}

func (d *winDisk) Sweep(dir string) {
	for ; len(dir) > 3 && !validPath(dir); dir = parent(dir) {
		if strings.EqualFold(base(dir), rootSoft) { // 只剩我们自己放的说明，就一起收掉
			l, err := os.ReadDir(dir)
			if err != nil || len(l) > 2 {
				return
			}
			for _, x := range l {
				if n := x.Name(); n != "desktop.ini" && n != both("请别删.txt")[0] && n != both("请别删.txt")[1] {
					return
				}
			}
			for _, x := range l {
				d.Drop(dir+`\`+x.Name(), false)
			}
		}
		if d.Drop(dir, true) != nil {
			return
		}
	}
}

func (d *winDisk) MakeDir(p string, top, private bool) error {
	err := d.mkdir(p, private && top)
	if err == nil && top && !private && !openToUser(p) { // 那个盘的规矩不让你进：换成和用户文件夹一样的权限
		if err = syscall.RemoveDirectory(u16(long(p))); err == nil {
			err = d.mkdir(p, true)
		}
	}
	if err != nil {
		return plainErr(err, p)
	}
	h, err := openTrue(p, accAttrs, 7, 0)
	if err != nil {
		return plainErr(err, p)
	}
	return syscall.CloseHandle(h)
}

func (d *winDisk) create(p string, top, private bool) (syscall.Handle, error) {
	try := func(private bool) (syscall.Handle, error) {
		h, err := syscall.CreateFile(u16(long(p)), 0xC0000000|accDelete, 7, d.security(private), syscall.CREATE_NEW, 0x80|0x08000000, 0)
		if err == nil && !strings.EqualFold(finalPath(h), p) {
			erase(h)
			syscall.CloseHandle(h)
			return 0, errors.New(trf("“%s”实际在别的地方，没有动", base(p)))
		}
		return h, err
	}
	h, err := try(private && top)
	if err == nil && top && !private && !openToUser(p) {
		err = erase(h)
		syscall.CloseHandle(h)
		if err == nil {
			h, err = try(true)
		}
	}
	return h, err
}

func erase(h syscall.Handle) error {
	flags := uint32(0x1 | 0x2 | 0x10) // 删除、立即生效、忽略只读
	if setInfo(h, 21, unsafe.Pointer(&flags), 4) == nil {
		return nil
	}
	yes := uint32(1)
	return setInfo(h, 4, unsafe.Pointer(&yes), 1)
}

// 复制用的缓冲区：起点按 4096 对齐，绕过缓存直接读盘时要这样
func aligned() []byte {
	b := make([]byte, chunk+4096)
	o := 4096 - int(uintptr(unsafe.Pointer(&b[0]))&4095)
	return b[o : o+chunk]
}

var bufs = sync.Pool{New: func() any { b := aligned(); return &b }}

func gentle(h syscall.Handle) { // 让别的程序先用硬盘
	hint := uint64(1)
	setInfo(h, 12, unsafe.Pointer(&hint), 4)
}

type stream struct {
	name string // ":名字:$DATA"
	size int64
}

// 文件里附带的数据，比如浏览器记的“从哪下载的”
func streams(h syscall.Handle) ([]stream, error) {
	buf := make([]uint64, 1024)
	for {
		err := getInfo(h, 7, unsafe.Pointer(&buf[0]), uintptr(len(buf)*8))
		if err == nil {
			break
		}
		switch errno(err) {
		case 38, 1, 50, 120: // 没有；或者文件系统不支持，那也就没有
			return nil, nil
		case 234, 122:
			if len(buf) < 1<<17 {
				buf = make([]uint64, len(buf)*4)
				continue
			}
		}
		return nil, err
	}
	var out []stream
	b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
	for {
		next, n := le32(b, 0), int(le32(b, 4))
		if s := (stream{utf16At(b[24 : 24+n]), int64(le64(b, 8))}); n > 0 && s.name != "::$DATA" {
			out = append(out, s)
		}
		if next == 0 {
			break
		}
		b = b[next:]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// 从头读到尾，算进指纹；to 不为 0 时同时写过去
func pour(from, to syscall.Handle, size int64, holes bool, sum hash.Hash, tick func(int64) error) error {
	bp := bufs.Get().(*[]byte)
	defer bufs.Put(bp)
	buf := *bp
	var done int64
	for done < size {
		var n uint32
		if err := syscall.ReadFile(from, buf, &n, nil); err != nil {
			return err
		}
		if n == 0 || done+int64(n) > size {
			return errors.New(tr("搬的时候里面有文件变了，请关掉正在用它的软件再试"))
		}
		sum.Write(buf[:n])
		if to != 0 {
			if holes && empty(buf[:n]) { // 大段空洞不用真的写
				if _, err := syscall.Seek(to, int64(n), 1); err != nil {
					return err
				}
			} else {
				for b := buf[:n]; len(b) > 0; {
					var w uint32
					if err := syscall.WriteFile(to, b, &w, nil); err != nil {
						return err
					}
					if w == 0 {
						return syscall.Errno(112)
					}
					b = b[w:]
				}
			}
		}
		done += int64(n)
		if err := tick(int64(n)); err != nil {
			return err
		}
	}
	if to != 0 && holes {
		return syscall.SetEndOfFile(to)
	}
	return nil
}

func empty(b []byte) bool {
	const z = 4096
	for len(b) >= z {
		if !bytes.Equal(b[:z], zeros[:]) {
			return false
		}
		b = b[z:]
	}
	return bytes.Equal(b, zeros[:len(b)])
}

var zeros [4096]byte

func quiet(int64) error { return nil }

// 附带的数据也照样搬、照样算进指纹
func pourStreams(h syscall.Handle, from, to string, sum hash.Hash) error {
	list, err := streams(h)
	if err != nil {
		return err
	}
	for _, s := range list {
		if err := func() error {
			a, err := syscall.CreateFile(u16(long(from)+s.name), syscall.GENERIC_READ, 1, nil, syscall.OPEN_EXISTING, openFlags, 0)
			if err != nil {
				return err
			}
			defer syscall.CloseHandle(a)
			var b syscall.Handle
			if to != "" {
				if b, err = syscall.CreateFile(u16(long(to)+s.name), syscall.GENERIC_WRITE, 7, nil, syscall.CREATE_NEW, 0x80, 0); err != nil {
					return err
				}
				defer syscall.CloseHandle(b)
			}
			sum.Write([]byte(strings.ToLower(s.name)))
			for i := 0; i < 64; i += 8 {
				sum.Write([]byte{byte(s.size >> i)})
			}
			return pour(a, b, s.size, false, sum, quiet)
		}(); err != nil {
			return err
		}
	}
	return nil
}

func ctl(h syscall.Handle, code uint32, in unsafe.Pointer, n uint32) error {
	var got uint32
	return syscall.DeviceIoControl(h, code, (*byte)(in), n, nil, 0, &got, nil)
}

func (d *winDisk) Copy(from, to string, e *moveEnt, top, private bool, tick func(int64) error) (err error) {
	var src syscall.Handle
	for try := 0; ; try++ { // 只许别人同时读，不许写：谁正在写它，这里就打不开
		if src, err = openTrue(from, syscall.GENERIC_READ, 1, 0x08000000); err == nil {
			break
		}
		if e := errno(err); try >= 8 || e != 32 && e != 33 {
			return plainErr(err, from)
		}
		time.Sleep(250 * time.Millisecond)
	}
	defer syscall.CloseHandle(src)
	_, tag, err := tagOf(src)
	if err == nil {
		err = e.ask(src)
	}
	if err != nil {
		return plainErr(err, from)
	}
	if err := refuse(e.attr, tag, base(from)); err != nil {
		return err
	}
	if e.dir {
		return plainErr(syscall.Errno(2), from)
	}
	dst, err := d.create(to, top, private)
	if err != nil {
		return plainErr(err, to)
	}
	defer func() {
		if err != nil {
			erase(dst)
		}
		if e := syscall.CloseHandle(dst); e != nil && err == nil {
			err = plainErr(e, to)
		}
	}()
	gentle(src)
	gentle(dst)
	holes := e.attr&attrSparse != 0
	if holes {
		holes = ctl(dst, 0x900C4, nil, 0) == nil
	}
	if e.attr&attrPacked != 0 {
		one := uint16(1)
		ctl(dst, 0x9C040, unsafe.Pointer(&one), 2)
	} else if !holes && e.size > 0 { // 先占好地方：放不下马上就知道，也不容易碎
		if n := e.size; errno(setInfo(dst, 5, unsafe.Pointer(&n), 8)) == 112 {
			return plainErr(syscall.Errno(112), to)
		}
	}
	sum := sha256.New()
	if err = pour(src, dst, e.size, holes, sum, tick); err != nil {
		return plainErr(err, to)
	}
	if err = pourStreams(src, from, to, sum); err != nil {
		return plainErr(err, from)
	}
	sum.Sum(e.sum[:0])
	if err = dress(dst, e); err != nil {
		return plainErr(err, to)
	}
	if !d.can(to[:2]) {
		if err = syscall.FlushFileBuffers(dst); err != nil {
			return plainErr(err, to)
		}
	}
	return nil
}

// 时间和属性要最后补，写内容会改掉它们
func dress(h syscall.Handle, e *moveEnt) error {
	b := basicInfo{made: e.made, mod: e.mod, attr: e.attr & attrKeep}
	if e.dir {
		b.attr |= attrDir
	} else if b.attr == 0 {
		b.attr = 0x80
	}
	return setInfo(h, 0, unsafe.Pointer(&b), unsafe.Sizeof(b))
}

func (d *winDisk) Dress(from, to string, e *moveEnt) error {
	a, err := openTrue(from, accAttrs, 7, 0)
	if err != nil {
		return plainErr(err, from)
	}
	defer syscall.CloseHandle(a)
	if err := pourStreams(a, from, to, sha256.New()); err != nil {
		return plainErr(err, from)
	}
	b, err := openTrue(to, 0x100|accAttrs, 7, 0)
	if err != nil {
		return plainErr(err, to)
	}
	defer syscall.CloseHandle(b)
	if err := dress(b, e); err != nil {
		return plainErr(err, to)
	}
	return nil
}

// 不经过缓存，直接从盘上读回来
func (d *winDisk) Sum(p string, tick func(int64) error) (out [32]byte, size int64, err error) {
	h, err := openAt(p, syscall.GENERIC_READ, 1|4, 0x08000000|noBuffer)
	if errno(err) == 87 {
		h, err = openAt(p, syscall.GENERIC_READ, 1|4, 0x08000000)
	}
	if err != nil {
		return out, 0, plainErr(err, p)
	}
	defer syscall.CloseHandle(h)
	gentle(h)
	var s stdInfo
	if err = getInfo(h, 1, unsafe.Pointer(&s), unsafe.Sizeof(s)); err != nil {
		return out, 0, plainErr(err, p)
	}
	sum := sha256.New()
	if err = pour(h, 0, s.size, false, sum, tick); err != nil {
		return out, 0, plainErr(err, p)
	}
	if err = pourStreams(h, p, "", sum); err != nil {
		return out, 0, plainErr(err, p)
	}
	sum.Sum(out[:0])
	return out, s.size, nil
}

// ---------- 改名、入口、删 ----------

// 只在同一个文件夹里改名，而且按上一级的句柄来：中途谁把上一级换成链接，也改不到别处去
func (d *winDisk) Rename(p, name string) error {
	var err error
	for try := 0; try < 12; try++ {
		if try > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		if err = rename(p, name); err == nil {
			return nil
		}
		if e := errno(err); e != 5 && e != 32 && e != 33 {
			break
		}
	}
	switch errno(err) {
	case 5, 32, 33:
		return errors.New(trf("“%s”里面有东西正开着，请先关掉用它的软件和文件夹窗口", base(p)))
	case 183, 80:
		return errors.New(tr("那里已经有同名的东西了"))
	}
	return plainErr(err, p)
}

func rename(p, name string) error {
	up, err := openTrue(parent(p), 0x20|accAttrs, 3, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(up)
	h, err := openTrue(p, accDelete|accAttrs|0x100000, 7, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	u, err := syscall.UTF16FromString(name)
	if err != nil || strings.ContainsAny(name, `\/:`) {
		return errors.New(tr("名字不对"))
	}
	u = u[:len(u)-1]
	b := make([]uint64, 3+(len(u)*2+4)/8+1) // FILE_RENAME_INFORMATION，不覆盖同名的
	b[1] = uint64(up)
	*(*uint32)(unsafe.Pointer(&b[2])) = uint32(len(u) * 2)
	copy(unsafe.Slice((*uint16)(unsafe.Add(unsafe.Pointer(&b[0]), 20)), len(u)), u)
	var io [2]uintptr
	st, _, _ := pNtSetInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&io)), uintptr(unsafe.Pointer(&b[0])), uintptr(20+len(u)*2), 10)
	if int32(st) < 0 {
		e, _, _ := pNtErr.Call(st)
		return syscall.Errno(e)
	}
	return nil
}

func (d *winDisk) Link(p, target string) error {
	if err := d.mkdir(p, false); err != nil {
		return plainErr(err, p)
	}
	err := setLink(p, target)
	if err != nil {
		syscall.RemoveDirectory(u16(long(p)))
		return errors.New(trf("建不了入口（错误 %d）", int(errno(err))))
	}
	return nil
}

func setLink(p, target string) error {
	h, err := openTrue(p, syscall.GENERIC_WRITE|accAttrs, 0, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	b, err := linkData(target)
	if err != nil {
		return err
	}
	return ctl(h, 0x900A4, unsafe.Pointer(&b[0]), uint32(len(b)*2)) // FSCTL_SET_REPARSE_POINT
}

// 目录联接的内容（REPARSE_DATA_BUFFER）：8 字节的头，真正的目标和显示用的目标各自从哪开始、多长，再是这两段文字
func linkData(target string) ([]uint16, error) {
	real, err := syscall.UTF16FromString(`\??\` + target)
	if err != nil {
		return nil, err
	}
	show, _ := syscall.UTF16FromString(target)
	n, k := uint16(len(real)*2), uint16(len(show)*2) // 含结尾的 0；登记的长度不含
	b := []uint16{tagJunction & 0xffff, tagJunction >> 16, 8 + n + k, 0, 0, n - 2, n, k - 2}
	return append(append(b, real...), show...), nil
}

func linkTo(b []byte) string {
	if len(b) < 16 || le32(b, 0) != tagJunction {
		return ""
	}
	o, l := 16+int(le16(b, 8)), int(le16(b, 10))
	if o+l > len(b) {
		return ""
	}
	s := utf16At(b[o : o+l])
	if !strings.HasPrefix(s, `\??\`) || len(s) < 7 || s[5] != ':' {
		return ""
	}
	return strings.TrimRight(s[4:], `\`)
}

func (d *winDisk) Target(p string) string {
	h, err := openAt(p, accAttrs, 7, 0)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	b := make([]byte, 16<<10)
	var n uint32
	if syscall.DeviceIoControl(h, 0x900A8, nil, 0, &b[0], uint32(len(b)), &n, nil) != nil { // FSCTL_GET_REPARSE_POINT
		return ""
	}
	return linkTo(b[:n])
}

func (d *winDisk) Unlink(p string) error {
	h, err := openTrue(p, accDelete|accAttrs, 7, 0)
	if err != nil {
		return plainErr(err, p)
	}
	attr, tag, err := tagOf(h)
	if err == nil && (attr&attrLink == 0 || tag != tagJunction) {
		err = errors.New(tr("原来的位置不是入口了，没有动"))
	}
	if err == nil {
		err = erase(h)
	}
	syscall.CloseHandle(h)
	if err != nil {
		return plainErr(err, p)
	}
	return nil
}

func (d *winDisk) Drop(p string, dir bool) error {
	h, err := openTrue(p, accDelete|accAttrs|0x100, 7, 0)
	if err != nil {
		if errno(err) == 2 {
			return nil
		}
		return plainErr(err, p)
	}
	defer syscall.CloseHandle(h)
	attr, _, err := tagOf(h)
	if err != nil {
		return plainErr(err, p)
	}
	if attr&attrLink != 0 || (attr&attrDir != 0) != dir {
		return errors.New(trf("“%s”变成了别的东西，没有动", base(p)))
	}
	if attr&1 != 0 { // 只读的先放开，旧系统才删得掉
		b := basicInfo{attr: 0x80}
		if dir {
			b.attr = attrDir
		}
		setInfo(h, 0, unsafe.Pointer(&b), unsafe.Sizeof(b))
	}
	if err := erase(h); err != nil {
		return plainErr(err, p)
	}
	return nil
}

// ---------- 落盘、记录 ----------

// 有管理员权限时，可以让系统把整个盘写过的一次都放到盘上，比一个文件一个文件来快得多
func (d *winDisk) sync(v string) error {
	h, err := syscall.CreateFile(u16(`\\.\`+v), syscall.GENERIC_WRITE, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	return syscall.FlushFileBuffers(h)
}

func (d *winDisk) can(v string) bool {
	v = strings.ToUpper(v)
	d.mu.Lock()
	defer d.mu.Unlock()
	ok, known := d.whole[v]
	if !known {
		ok = d.sync(v) == nil
		d.whole[v] = ok
	}
	return ok
}

func (d *winDisk) Flush(v string) error {
	if !d.can(v) { // 没有权限：内容在复制时已经一个个落了盘
		if !d.there(v) {
			return errors.New(tr("那个盘忽然断开了"))
		}
		return nil
	}
	if err := d.sync(v); err != nil {
		return plainErr(err, v)
	}
	return nil
}

func (d *winDisk) Load(name string) ([]byte, error) { return os.ReadFile(filepath.Join(d.dir, name)) }

func (d *winDisk) Save(name string, b []byte) error {
	os.MkdirAll(d.dir, 0o700)
	p := filepath.Join(d.dir, name)
	f, err := os.Create(p + ".new")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(p + ".new")
		return err
	}
	if r, _, e := pMoveEx.Call(uintptr(unsafe.Pointer(u16(p+".new"))), uintptr(unsafe.Pointer(u16(p))), 1|8); r == 0 { // 替换旧的，写到盘上才返回
		return e
	}
	return nil
}

func (d *winDisk) Enter() func() {
	runtime.LockOSThread()
	me := ^uintptr(1) // 当前线程
	low := -1
	pSetPrio.Call(me, uintptr(low))
	pKeepAwake.Call(0x80000001)
	return func() {
		pKeepAwake.Call(0x80000000)
		pSetPrio.Call(me, 0)
		runtime.UnlockOSThread()
		yield()
	}
}
