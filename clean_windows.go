package main

import (
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 安全删除：
//   1. 只在规则写明的文件夹里动手，先确认它没有被转接到别处
//   2. 不跟随任何链接，链接指向的东西一律不碰
//   3. 先打开文件拿到句柄，核对它的真实位置，再按句柄删，中途被人调包也删不到别的文件

var (
	pSetByHandle = k32.NewProc("SetFileInformationByHandle")
	pFinalPath   = k32.NewProc("GetFinalPathNameByHandleW")
	pRecycleInfo = shell32.NewProc("SHQueryRecycleBinW")
	pRecycleDel  = shell32.NewProc("SHEmptyRecycleBinW")
)

const (
	accDelete = 0x10000
	accAttrs  = 0x80
	accWrite  = 0x40000000
	openFlags = syscall.FILE_FLAG_OPEN_REPARSE_POINT | syscall.FILE_FLAG_BACKUP_SEMANTICS
)

type winCleaner struct{}

func expand(p string) string {
	for _, v := range []string{"LOCALAPPDATA", "APPDATA", "PROGRAMDATA", "USERPROFILE", "SystemRoot", "SystemDrive"} {
		if x := os.Getenv(v); x != "" {
			p = strings.ReplaceAll(p, "%"+v+"%", x)
		}
	}
	return p
}

// 带 * 的那一层，逐个看实际有哪些文件夹。只列名字，不跟随链接；最外层和最后一层不许带 *，免得范围失控。
// 展开出来的每一个，仍然要各自过 realRoot 这一关
func spread(p string) []string {
	i := strings.IndexByte(p, '*')
	if i < 0 {
		return []string{p}
	}
	from, to := strings.LastIndexByte(p[:i], '\\'), strings.IndexByte(p[i:], '\\')
	if from < 3 || to < 0 {
		return nil
	}
	base, pat, tail := p[:from], p[from+1:i+to], p[i+to:]
	_, ds, _ := readDir(`\\?\`+base+`\`, make([]uint64, 8192), true)
	var out []string
	for _, d := range ds {
		if d.walk && wild(pat, d.name) {
			out = append(out, spread(base+`\`+d.name+tail)...)
		}
	}
	return out
}

func finalPath(h syscall.Handle) string {
	var b [2048]uint16
	n, _, _ := pFinalPath.Call(uintptr(h), uintptr(unsafe.Pointer(&b[0])), 2048, 0)
	if n == 0 || n >= 2048 {
		return ""
	}
	return strings.TrimPrefix(syscall.UTF16ToString(b[:n]), `\\?\`)
}

// 规则里的文件夹实际在哪。不存在、本身是链接、或被转接到别处，都返回空。
func realRoot(dir string) (root, note string) {
	p := expand(dir)
	if strings.ContainsAny(p, "%*") || len(p) < 8 || !validPath(p) { // 只管 C 盘
		return "", ""
	}
	h, err := syscall.CreateFile(u16(p), accAttrs, 7, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		return "", ""
	}
	defer syscall.CloseHandle(h)
	var bi syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(h, &bi) != nil || bi.FileAttributes&attrDir == 0 {
		return "", ""
	}
	fp := finalPath(h)
	if bi.FileAttributes&0x400 != 0 || !strings.EqualFold(fp, longName(p)) {
		return "", tr("这个文件夹被转到了别的地方，没有动")
	}
	return fp, ""
}

func longName(p string) string {
	var b [2048]uint16
	n, _, _ := pLongPath.Call(uintptr(unsafe.Pointer(u16(p))), uintptr(unsafe.Pointer(&b[0])), 2048)
	if n == 0 || n >= 2048 {
		return p
	}
	return syscall.UTF16ToString(b[:n])
}

func ft(t syscall.Filetime) time.Time { return time.Unix(0, t.Nanoseconds()) }

func rootsOf(r CleanRule) (out []string, note string) {
	seen := map[string]bool{}
	for _, d := range r.Dirs {
		for _, p := range spread(expand(d)) {
			root, n := realRoot(p)
			if n != "" {
				note = n
			}
			if k := strings.ToLower(root); root != "" && !seen[k] {
				seen[k] = true
				out = append(out, root)
			}
		}
	}
	return out, note
}

type ent struct {
	name      string
	size      int64
	at        time.Time // 建立和改动，取晚的那个
	dir, link bool
}

func list(dir string, buf []uint64, f func(ent) bool) bool {
	h, err := openDir(`\\?\` + dir + `\`)
	if err != nil {
		return true
	}
	defer syscall.CloseHandle(h)
	for {
		if r, _, _ := pGetByHandleEx.Call(uintptr(h), 10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8)); r == 0 {
			return true
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
		for {
			next, attrs, n := le32(b, 0), le32(b, 56), int(le32(b, 60))
			e := ent{name: utf16At(b[104 : 104+n]), size: int64(le64(b, 48)), at: nt(b, 8), dir: attrs&attrDir != 0}
			e.link = attrs&0x400 != 0 && le32(b, 64)&0x20000000 != 0
			if w := nt(b, 24); w.After(e.at) {
				e.at = w
			}
			if e.name != "." && e.name != ".." && !f(e) {
				return false
			}
			if next == 0 {
				break
			}
			b = b[next:]
		}
	}
}

func young(at time.Time, older time.Duration) bool {
	return older > 0 && at.After(time.Now().Add(-older))
}

// 文件夹里（含下级）的每一样东西。对文件，f 返回 false 就提前结束；对文件夹，返回 false 只是不进去。
// 先把一层看完再往下走，缓冲区可以共用
func eachFile(dir string, buf []uint64, f func(dir string, e ent) bool) bool {
	var sub []string
	ok := list(dir, buf, func(e ent) bool {
		switch {
		case e.link:
		case e.dir:
			if f(dir, e) {
				sub = append(sub, e.name)
			}
		default:
			return f(dir, e)
		}
		return true
	})
	for _, n := range sub {
		if !ok {
			return false
		}
		ok = eachFile(dir+`\`+n, buf, f)
	}
	return ok
}

// 真要删的时候再问一遍准确时间：文件夹里记的可能滞后
func recent(path string, older time.Duration) bool {
	if older <= 0 {
		return false
	}
	var a syscall.Win32FileAttributeData
	if syscall.GetFileAttributesEx(u16(`\\?\`+path), syscall.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&a))) != nil {
		return true
	}
	return young(ft(a.CreationTime), older) || young(ft(a.LastWriteTime), older)
}

// 是不是有程序正开着、或正从它运行
func inUse(path string) bool {
	h, err := syscall.CreateFile(u16(`\\?\`+path), accWrite|accDelete, 0, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		e, _ := err.(syscall.Errno)
		return e == 32 || e == 33 || e == 1224
	}
	syscall.CloseHandle(h)
	return false
}

// 能不能动 r 管着的这些位置，都看下面这几条，量大小和真正清理用的是同一套：
// 链接不碰；规则里要留的名字不碰；太新的不碰。Unit 的规则按最外层一项一项看，里面有一个不能动，整项都不动。

func (winCleaner) Measure(r CleanRule, until time.Time) (int64, string) {
	switch {
	case r.Tool == "recycle":
		return recycleSize(r.root()), ""
	case r.Tool == "winsxs": // 问系统能清多少本身就要几分钟，不问
		if updating() != "" || !sxsReady() {
			return 0, ""
		}
		return 0, "none"
	case r.Tool == "update" && updating() != "":
		return 0, ""
	}
	var sum int64
	n, late := 0, false
	alive := func() bool {
		if n++; n&255 == 0 && !late {
			late = time.Now().After(until)
		}
		return !late
	}
	buf := make([]uint64, 8192)
	count := func(dir string, unit bool) (int64, bool) {
		s, whole := int64(0), true
		eachFile(dir, buf, func(_ string, e ent) bool {
			kept := r.keeps(e.name)
			switch {
			case !alive() || unit && !whole:
				return false
			case kept, !e.dir && young(e.at, r.Older):
				whole = false
				return !unit && !e.dir
			}
			if !e.dir {
				s += e.size
			}
			return true
		})
		return s, whole
	}
	roots, _ := rootsOf(r)
	for _, root := range roots {
		if !r.Unit {
			s, _ := count(root, false)
			sum += s
			continue
		}
		var tops []ent
		list(root, buf, func(e ent) bool {
			if !e.link && !r.keeps(e.name) && !young(e.at, r.Older) {
				tops = append(tops, e)
			}
			return alive()
		})
		for _, e := range tops {
			if !e.dir {
				sum += e.size
			} else if s, ok := count(root+`\`+e.name, true); ok {
				sum += s
			}
		}
	}
	eachSingle(r, func(_, _ string, e ent) { sum += e.size })
	if late {
		return sum, "more"
	}
	return sum, ""
}

// 规则里单独写明的文件，比如 MEMORY.DMP
func eachSingle(r CleanRule, f func(dir, path string, e ent)) {
	for _, p := range r.Files {
		p = expand(p)
		i := strings.LastIndexByte(p, '\\')
		if i < 3 {
			continue
		}
		dir, _ := realRoot(p[:i])
		if dir == "" {
			continue
		}
		var hit []ent
		list(dir, make([]uint64, 8192), func(e ent) bool {
			if !e.dir && !e.link && wild(p[i+1:], e.name) && !young(e.at, r.Older) {
				hit = append(hit, e)
			}
			return true
		})
		for _, e := range hit {
			f(dir, dir+`\`+e.name, e)
		}
	}
}

func (c winCleaner) Clean(r CleanRule) CleanResult {
	var res CleanResult
	if b := c.Busy(r); b != "" {
		res.Note = trf("先关掉 %s 再清", b)
		return res
	}
	if r.Tool != "" {
		c.useTool(r, &res)
		return res
	}
	roots, note := rootsOf(r)
	res.Note = note
	if len(r.Procs) > 0 { // 名字没对上、但其实开着的，再从文件上看一眼
		for _, root := range roots {
			if held(root) {
				res.Note = trf("先关掉 %s 再清", tr(r.App))
				return res
			}
		}
	}
	for _, root := range roots {
		newSweep(root, r, &res).top(root)
	}
	eachSingle(r, func(dir, p string, _ ent) {
		if !recent(p, r.Older) {
			remove(p, strings.ToLower(dir)+`\`, false, &res)
		}
	})
	return res
}

// 浏览器这类软件开着的时候，一定占着缓存的目录文件。只看最外面两层的前几十个文件，很快
func held(root string) bool {
	buf, n, busy := make([]uint64, 8192), 0, false
	var look func(dir string, deep bool)
	look = func(dir string, deep bool) {
		var files, sub []string
		list(dir, buf, func(e ent) bool {
			if e.dir && !e.link {
				sub = append(sub, e.name)
			} else if !e.link {
				files = append(files, e.name)
			}
			return len(files) < 400
		})
		for _, f := range files {
			if low := strings.ToLower(f); strings.HasPrefix(low, "index") || strings.HasPrefix(low, "data_") || n < 40 {
				n++
				if busy = busy || inUse(dir+`\`+f); busy {
					return
				}
			}
		}
		for _, d := range sub {
			if deep && !busy {
				look(dir+`\`+d, false)
			}
		}
	}
	look(root, true)
	return busy
}

func cleanDir(root string, older time.Duration, unit bool, res *CleanResult) {
	newSweep(root, CleanRule{Older: older, Unit: unit}, res).top(root)
}

type sweep struct {
	r     CleanRule
	guard string // 只许删这下面的
	buf   []uint64
	res   *CleanResult
}

func newSweep(root string, r CleanRule, res *CleanResult) *sweep {
	return &sweep{r, strings.ToLower(root) + `\`, make([]uint64, 8192), res}
}

// 整项能不能动：太新，或里面有正在用的、要留的，整项跳过
func (s *sweep) unitOK(path string, isDir bool) bool {
	check := func(p string) bool { return !recent(p, s.r.Older) && !inUse(p) }
	if !isDir {
		return check(path)
	}
	if recent(path, s.r.Older) {
		return false
	}
	ok := true
	eachFile(path, make([]uint64, 8192), func(dir string, e ent) bool {
		ok = ok && !s.r.keeps(e.name) && (e.dir || check(dir+`\`+e.name))
		return ok
	})
	return ok
}

func (s *sweep) top(root string) {
	fs, ds, _ := readDir(`\\?\`+root+`\`, s.buf, true)
	for _, f := range fs {
		p := root + `\` + f.name
		if s.r.keeps(f.name) || !s.r.Unit && recent(p, s.r.Older) { // 本来就不清的，不算“正在用、没动”
			continue
		}
		if f.link || s.r.Unit && !s.unitOK(p, false) {
			s.res.Skipped++
			continue
		}
		remove(p, s.guard, false, s.res)
	}
	for _, d := range ds {
		p := root + `\` + d.name
		if !d.walk || s.r.keeps(d.name) || s.r.Unit && !s.unitOK(p, true) {
			s.res.Skipped++
			continue
		}
		s.tree(p)
	}
}

func (s *sweep) tree(dir string) {
	fs, ds, _ := readDir(`\\?\`+dir+`\`, s.buf, true)
	for _, f := range fs {
		p := dir + `\` + f.name
		if s.r.keeps(f.name) || !s.r.Unit && recent(p, s.r.Older) {
			continue
		}
		if f.link {
			s.res.Skipped++
			continue
		}
		remove(p, s.guard, false, s.res)
	}
	for _, d := range ds {
		if !d.walk || s.r.keeps(d.name) { // 链接：不进去，也不删
			s.res.Skipped++
			continue
		}
		s.tree(dir + `\` + d.name)
	}
	if s.r.Older == 0 || s.r.Unit { // 按时间清的，空文件夹留着：Windows 放蓝屏记录的那几个还要用
		remove(dir, s.guard, true, s.res) // 空了才删得掉
	}
}

func remove(path, guard string, dir bool, res *CleanResult) {
	h, err := syscall.CreateFile(u16(`\\?\`+path), accDelete|accAttrs, 7, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		if !dir {
			res.Skipped++
		}
		return
	}
	defer syscall.CloseHandle(h)
	var bi syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(h, &bi) != nil || bi.FileAttributes&0x400 != 0 || (bi.FileAttributes&attrDir != 0) != dir ||
		!strings.HasPrefix(strings.ToLower(finalPath(h)), guard) {
		res.Skipped++
		return
	}
	var std [3]uint64
	pGetByHandleEx.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&std[0])), 24)
	flags := uint32(0x1 | 0x2 | 0x10) // 删除、立即生效、忽略只读
	ok, _, _ := pSetByHandle.Call(uintptr(h), 21, uintptr(unsafe.Pointer(&flags)), 4)
	if ok == 0 {
		yes := uint32(1)
		ok, _, _ = pSetByHandle.Call(uintptr(h), 4, uintptr(unsafe.Pointer(&yes)), 1)
	}
	switch {
	case ok == 0 && !dir:
		res.Skipped++
	case ok != 0 && !dir:
		res.Files++
		if bi.NumberOfLinks <= 1 { // 还有别的名字的文件，删一个不腾空间
			res.Freed += int64(std[0])
		}
	}
}

func recycleSize(root string) int64 {
	q := struct {
		size  uint32
		_     uint32
		bytes int64
		items int64
	}{size: 24}
	if e, _, _ := pRecycleInfo.Call(uintptr(unsafe.Pointer(u16(root))), uintptr(unsafe.Pointer(&q))); e != 0 {
		return 0
	}
	return q.bytes
}
