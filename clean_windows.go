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
	for _, v := range []string{"LOCALAPPDATA", "SystemRoot"} {
		if x := os.Getenv(v); x != "" {
			p = strings.ReplaceAll(p, "%"+v+"%", x)
		}
	}
	return p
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
	if strings.Contains(p, "%") || len(p) < 8 {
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

// 一个文件夹里（含下级）的占用；stop 返回 true 就提前结束
func eachFile(dir string, buf []uint64, f func(path string, size int64) bool) bool {
	fs, ds, _ := readDir(`\\?\`+dir+`\`, buf, true)
	for _, x := range fs {
		if !x.link && !f(dir+`\`+x.name, x.size) {
			return false
		}
	}
	for _, d := range ds {
		if d.walk && !eachFile(dir+`\`+d.name, buf, f) {
			return false
		}
	}
	return true
}

func recent(path string, older time.Duration) bool {
	var a syscall.Win32FileAttributeData
	if syscall.GetFileAttributesEx(u16(`\\?\`+path), syscall.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&a))) != nil {
		return true
	}
	limit := time.Now().Add(-older)
	return ft(a.CreationTime).After(limit) || ft(a.LastWriteTime).After(limit)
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

// 临时文件夹按最外层一项一项看：太新，或里面有正在用的，整项跳过
func unitOK(path string, isDir bool, older time.Duration, buf []uint64) bool {
	check := func(p string) bool { return !recent(p, older) && !inUse(p) }
	if !isDir {
		return check(path)
	}
	if recent(path, older) {
		return false
	}
	return eachFile(path, buf, func(p string, _ int64) bool { return check(p) })
}

func (winCleaner) Measure(r CleanRule) int64 {
	if r.ID == "recycle" {
		return recycleSize()
	}
	var sum int64
	buf := make([]uint64, 8192)
	for _, d := range r.Dirs {
		root, _ := realRoot(d)
		if root == "" {
			continue
		}
		if !r.Unit {
			eachFile(root, buf, func(_ string, n int64) bool { sum += n; return true })
			continue
		}
		fs, ds, _ := readDir(`\\?\`+root+`\`, buf, true)
		for _, f := range fs {
			if !f.link && !recent(root+`\`+f.name, r.Older) {
				sum += f.size
			}
		}
		for _, d := range ds {
			if p := root + `\` + d.name; d.walk && !recent(p, r.Older) {
				var n int64
				if eachFile(p, buf, func(q string, s int64) bool { n += s; return !recent(q, r.Older) }) {
					sum += n
				}
			}
		}
	}
	return sum
}

func (c winCleaner) Clean(r CleanRule) CleanResult {
	var res CleanResult
	if r.ID == "recycle" {
		n := recycleSize()
		if e, _, _ := pRecycleDel.Call(0, uintptr(unsafe.Pointer(u16(`C:\`))), 7); e != 0 { // 不弹窗、无进度、无声音
			res.Note = tr("没能清空")
			return res
		}
		res.Freed = n - recycleSize()
		return res
	}
	for _, d := range r.Dirs {
		root, note := realRoot(d)
		if note != "" {
			res.Note = note
		}
		if root != "" {
			cleanDir(root, r.Older, r.Unit, &res)
		}
	}
	return res
}

func cleanDir(root string, older time.Duration, unit bool, res *CleanResult) {
	buf := make([]uint64, 8192)
	guard := strings.ToLower(root) + `\`
	fs, ds, _ := readDir(`\\?\`+root+`\`, buf, true)
	for _, f := range fs {
		p := root + `\` + f.name
		if f.link || unit && !unitOK(p, false, older, buf) {
			res.Skipped++
			continue
		}
		remove(p, guard, false, res)
	}
	for _, d := range ds {
		p := root + `\` + d.name
		if !d.walk || unit && !unitOK(p, true, older, buf) {
			res.Skipped++
			continue
		}
		removeTree(p, guard, buf, res)
	}
}

func removeTree(dir, guard string, buf []uint64, res *CleanResult) {
	fs, ds, _ := readDir(`\\?\`+dir+`\`, buf, true)
	for _, f := range fs {
		if f.link {
			res.Skipped++
			continue
		}
		remove(dir+`\`+f.name, guard, false, res)
	}
	for _, d := range ds {
		if !d.walk { // 链接：不进去，也不删
			res.Skipped++
			continue
		}
		removeTree(dir+`\`+d.name, guard, buf, res)
	}
	remove(dir, guard, true, res) // 空了才删得掉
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

func recycleSize() int64 {
	q := struct {
		size  uint32
		_     uint32
		bytes int64
		items int64
	}{size: 24}
	if e, _, _ := pRecycleInfo.Call(uintptr(unsafe.Pointer(u16(`C:\`))), uintptr(unsafe.Pointer(&q))); e != 0 {
		return 0
	}
	return q.bytes
}
