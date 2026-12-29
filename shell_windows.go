package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 桌面操作在 Windows 上的实现：看文件夹、说明来历、进回收站、放回来、取图标

type winShell struct {
	home string
	mu   sync.Mutex
	soft map[string]Soft // 上次列出的软件，取图标时用
	far  *farShell       // 要动用系统外壳的活交给它；空着就自己做
}

func newWinShell() *winShell {
	h, _ := os.UserHomeDir()
	return &winShell{home: longName(h), soft: map[string]Soft{}}
}

func (s *winShell) Home() string { return s.home }

var pKnown = shell32.NewProc("SHGetKnownFolderPath")

func knownFolder(g syscall.GUID) string {
	var p *uint16
	pKnown.Call(uintptr(unsafe.Pointer(&g)), 0, 0, uintptr(unsafe.Pointer(&p)))
	return takeStr(p)
}

func (s *winShell) Folders() []Folder {
	var out []Folder
	for _, f := range []struct {
		name string
		id   syscall.GUID
	}{
		{"下载", guid(0x374DE290, 0x123F, 0x4565, 0x916439C4925E467B)}, {"桌面", guid(0xB4BFCC3A, 0xDB2C, 0x424C, 0xB0297FE99A87C641)},
		{"文档", guid(0xFDD39AD0, 0x238F, 0x46AF, 0xADB46C85480369C7)}, {"视频", guid(0x18989B1D, 0x99B5, 0x455B, 0x841CAB7C74E4DDFC)},
		{"图片", guid(0x33E28130, 0x4E1E, 0x4676, 0x835A98395C3BC3BB)}, {"音乐", guid(0x4BD8D571, 0x6D19, 0x48D3, 0xBE97422220080E43)},
	} {
		p := strings.TrimRight(knownFolder(f.id), `\`)
		if st, err := os.Stat(p); err == nil && st.IsDir() && validLocal(p) {
			out = append(out, Folder{f.name, p})
		}
	}
	return out
}

func (s *winShell) DataRoots() []string {
	var out []string
	for _, p := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"), filepath.Join(s.home, `AppData\LocalLow`), os.Getenv("ProgramData"), s.home} {
		if validPath(p) {
			out = append(out, p)
		}
	}
	return out
}

var pDrives, pDriveType = k32.NewProc("GetLogicalDrives"), k32.NewProc("GetDriveTypeW")

// 聊天软件的记录常被搬到别的盘：看文档文件夹，以及每个本机硬盘的最外面两层
func (s *winShell) ChatDirs() []string {
	var out []string
	look := func(dir string) []Node {
		l, _ := s.Read(dir)
		for _, n := range l {
			switch strings.ToLower(n.Name) {
			case "xwechat_files", "wechat files", "wxwork", "tencent files":
				if n.Dir && !n.Link {
					out = append(out, join(dir, n.Name))
				}
			}
		}
		return l
	}
	if p := knownFolder(guid(0xFDD39AD0, 0x238F, 0x46AF, 0xADB46C85480369C7)); validLocal(p) {
		look(p)
	}
	mask, _, _ := pDrives.Call()
	for i := 0; i < 26; i++ {
		root := string(rune('A'+i)) + `:\`
		if mask>>i&1 == 0 {
			continue
		}
		if t, _, _ := pDriveType.Call(uintptr(unsafe.Pointer(u16(root)))); t != 3 { // 只看固定硬盘
			continue
		}
		for _, n := range look(root) {
			if l := strings.ToLower(n.Name); n.Dir && !n.Link && l != "windows" && l != "users" && l != "programdata" && !strings.HasPrefix(l, "$") && !strings.HasPrefix(l, "program files") {
				look(join(root, n.Name))
			}
		}
	}
	return out
}

func nt(b []byte, o int) time.Time {
	v := int64(le64(b, o))
	if v <= 0 {
		return time.Time{}
	}
	return time.Unix(0, (v-116444736000000000)*100)
}

func (s *winShell) Read(dir string) ([]Node, error) {
	h, err := openDir(`\\?\` + strings.TrimRight(dir, `\`) + `\`)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint64, 4096)
	var out []Node
	for {
		if r, _, _ := pGetByHandleEx.Call(uintptr(h), 10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8)); r == 0 {
			return out, nil
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*8)
		for {
			next, attrs, n := le32(b, 0), le32(b, 56), int(le32(b, 60))
			x := Node{ID: le64(b, 96), Name: utf16At(b[104 : 104+n]), Dir: attrs&attrDir != 0, Mod: nt(b, 24)}
			x.Link = attrs&0x400 != 0 && le32(b, 64)&0x20000000 != 0
			if !x.Dir {
				x.Exact, x.Size = int64(le64(b, 40)), int64(le64(b, 48)) // 实际占的空间，和账本一致
				if x.Size == 0 && x.Exact < 4096 {
					x.Size = x.Exact
				}
			}
			if x.Name != "." && x.Name != ".." {
				out = append(out, x)
			}
			if next == 0 {
				break
			}
			b = b[next:]
		}
	}
}

func (s *winShell) Real(p string) (Node, error) {
	h, err := syscall.CreateFile(u16(`\\?\`+strings.TrimRight(p, `\`)), accAttrs, 7, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		if e, _ := err.(syscall.Errno); e == 2 || e == 3 {
			return Node{}, errors.New(tr("已经不在了"))
		}
		return Node{}, errors.New(tr("打不开"))
	}
	defer syscall.CloseHandle(h)
	var bi syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(h, &bi) != nil {
		return Node{}, errors.New(tr("打不开"))
	}
	if bi.FileAttributes&0x400 != 0 && isLink(p) {
		return Node{}, errors.New(tr("这是指向别处的入口，没有动"))
	}
	want := strings.TrimPrefix(longName(`\\?\`+p), `\\?\`)
	if !strings.EqualFold(finalPath(h), want) {
		return Node{}, errors.New(tr("它实际在别的地方，没有动"))
	}
	n := Node{Name: base(p), Dir: bi.FileAttributes&attrDir != 0, Mod: ft(bi.LastWriteTime)}
	var std [3]uint64
	pGetByHandleEx.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&std[0])), 24)
	if !n.Dir {
		n.Size = int64(std[0])
	}
	return n, nil
}

var pFindFirst = k32.NewProc("FindFirstFileW")

func isLink(p string) bool {
	var d [150]uint32 // WIN32_FIND_DATAW
	h, _, _ := pFindFirst.Call(uintptr(unsafe.Pointer(u16(`\\?\`+p))), uintptr(unsafe.Pointer(&d[0])))
	if syscall.Handle(h) == syscall.InvalidHandle {
		return true
	}
	syscall.FindClose(syscall.Handle(h))
	return d[0]&0x400 != 0 && d[9]&0x20000000 != 0
}

// 浏览器下载时会在文件旁边记一笔“从哪来的”
func (s *winShell) Origin(p string) string {
	f, err := os.Open(`\\?\` + p + `:Zone.Identifier`)
	if err != nil {
		return ""
	}
	defer f.Close()
	b := make([]byte, 4096)
	n, _ := f.Read(b)
	return originOf(string(b[:n]))
}

func originOf(text string) string {
	best := ""
	for _, line := range strings.Split(text, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		if k != "HostUrl" && k != "ReferrerUrl" {
			continue
		}
		if u, err := url.Parse(v); err == nil && u.Hostname() != "" && strings.HasPrefix(u.Scheme, "http") {
			if best = strings.TrimPrefix(u.Hostname(), "www."); k == "ReferrerUrl" { // 你点下载的那个网站，比存文件的服务器更好认
				return best
			}
		}
	}
	return best
}

var (
	verDLL    = syscall.NewLazyDLL("version.dll")
	pVerSize  = verDLL.NewProc("GetFileVersionInfoSizeW")
	pVerInfo  = verDLL.NewProc("GetFileVersionInfoW")
	pVerQuery = verDLL.NewProc("VerQueryValueW")
	msiDLL    = syscall.NewLazyDLL("msi.dll")
	pMsiOpen  = msiDLL.NewProc("MsiOpenDatabaseW")
	pMsiView  = msiDLL.NewProc("MsiDatabaseOpenViewW")
	pMsiExec  = msiDLL.NewProc("MsiViewExecute")
	pMsiFetch = msiDLL.NewProc("MsiViewFetch")
	pMsiStr   = msiDLL.NewProc("MsiRecordGetStringW")
	pMsiClose = msiDLL.NewProc("MsiCloseHandle")
)

func (s *winShell) Product(p string) (string, bool) {
	if ext(p) == ".msi" {
		if r, ok := s.far.call(farAsk{Do: "product", Path: p}); ok {
			return r.Name, r.Setup
		}
	}
	name, setup := "", false
	switch ext(p) {
	case ".exe":
		var about string
		name, about = exeProduct(p)
		setup = setupWord.MatchString(name+" "+about) || strings.Contains(about+name, "Package Launcher") || setupHead(p)
	case ".msi":
		name, setup = msiProduct(p), true
	}
	name = strings.TrimSpace(name)
	for _, tail := range []string{" Setup", " Installer", "安装程序"} {
		name = strings.TrimSpace(strings.TrimSuffix(name, tail))
	}
	if l := strings.ToLower(name); len([]rune(name)) < 2 || len([]rune(name)) > 60 || l == "installer" || l == "setup" || l == "7-zip" && !strings.Contains(strings.ToLower(base(p)), "7z") {
		return "", setup
	}
	return name, setup
}

// 常见的几种安装程序，文件头里有固定的记号
func setupHead(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4096)
	n, _ := f.Read(b)
	return bytes.Contains(b[:n], []byte(".ndata\x00")) || bytes.Contains(b[:n], []byte(".wixburn"))
}

// 产品名和一句话介绍
func exeProduct(p string) (name, about string) {
	w := uintptr(unsafe.Pointer(u16(p)))
	var z uint32
	n, _, _ := pVerSize.Call(w, uintptr(unsafe.Pointer(&z)))
	if n == 0 || n > 1<<20 {
		return "", ""
	}
	b := make([]byte, n)
	if r, _, _ := pVerInfo.Call(w, 0, n, uintptr(unsafe.Pointer(&b[0]))); r == 0 {
		return "", ""
	}
	ask := func(k string) []byte {
		var q *byte
		var l uint32
		if r, _, _ := pVerQuery.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(u16(k))), uintptr(unsafe.Pointer(&q)), uintptr(unsafe.Pointer(&l))); r == 0 || q == nil || l == 0 {
			return nil
		}
		return unsafe.Slice(q, l)
	}
	langs := []string{"080404b0", "040904b0", "040904e4", "000004b0"}
	if t := ask(`\VarFileInfo\Translation`); len(t) >= 4 {
		langs = append([]string{fmt.Sprintf("%04x%04x", le16(t, 0), le16(t, 2))}, langs...)
	}
	get := func(k string) string {
		for _, l := range langs {
			if v := ask(`\StringFileInfo\` + l + `\` + k); v != nil {
				if s := strings.TrimSpace(syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&v[0])), len(v)))); s != "" {
					return s
				}
			}
		}
		return ""
	}
	if name, about = get("ProductName"), get("FileDescription"); name == "" {
		name = about
	}
	return name, about
}

func msiProduct(p string) string {
	var db, view, rec uint32
	if r, _, _ := pMsiOpen.Call(uintptr(unsafe.Pointer(u16(p))), 0, uintptr(unsafe.Pointer(&db))); r != 0 {
		return ""
	}
	defer pMsiClose.Call(uintptr(db))
	if r, _, _ := pMsiView.Call(uintptr(db), uintptr(unsafe.Pointer(u16("SELECT `Value` FROM `Property` WHERE `Property`='ProductName'"))), uintptr(unsafe.Pointer(&view))); r != 0 {
		return ""
	}
	defer pMsiClose.Call(uintptr(view))
	pMsiExec.Call(uintptr(view), 0)
	if r, _, _ := pMsiFetch.Call(uintptr(view), uintptr(unsafe.Pointer(&rec))); r != 0 {
		return ""
	}
	defer pMsiClose.Call(uintptr(rec))
	var b [512]uint16
	n := uint32(len(b))
	pMsiStr.Call(uintptr(rec), 1, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return syscall.UTF16ToString(b[:])
}

// 在文件资源管理器里打开所在的文件夹，并选中它
func (s *winShell) Reveal(p string) error {
	if _, err := os.Lstat(p); err != nil {
		return errors.New(tr("已经不在了"))
	}
	arg := `/select,"` + p + `"`
	if len(p) <= 3 {
		arg = `"` + p + `"`
	}
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	c := exec.Command(exe)
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + exe + `" ` + arg}
	if err := c.Start(); err != nil {
		return errors.New(tr("文件资源管理器没有打开"))
	}
	go c.Wait()
	return nil
}

// 以普通权限打开，免得浏览器跟着变成管理员身份
func (s *winShell) Browse(url string) error {
	h, err := start(`"`+filepath.Join(os.Getenv("SystemRoot"), `System32\rundll32.exe`)+`" url.dll,FileProtocolHandler `+url, true)
	if err != nil {
		return errors.New(tr("浏览器没有打开，请自己打开这个网页：") + url)
	}
	pResume.Call(uintptr(h))
	syscall.CloseHandle(h)
	return nil
}

// ---------- 回收站 ----------

var pChange = shell32.NewProc("SHChangeNotify")

// 只进回收站：如果系统说这一项放不进去（比如太大），就整个取消，绝不悄悄直接删掉
func (s *winShell) Recycle(p string) (Moved, error) {
	if r, ok := s.far.call(farAsk{Do: "recycle", Path: p}); ok {
		return r.Moved, r.err()
	}
	m := Moved{From: p}
	err := errors.New(tr("没能移到回收站，可能有文件正在用"))
	onSTA(func() {
		var w *sink
		defer func() { runtime.KeepAlive(w) }() // 系统用完之前不能被回收
		var op, item *com
		if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidFileOp)), 0, 1|4, uintptr(unsafe.Pointer(&iidFileOp)), uintptr(unsafe.Pointer(&op))); bad(r) || op == nil {
			return
		}
		defer op.release()
		if r, _, _ := pItemFrom.Call(uintptr(unsafe.Pointer(u16(p))), 0, uintptr(unsafe.Pointer(&iidShItem)), uintptr(unsafe.Pointer(&item))); bad(r) || item == nil {
			err = errors.New(tr("路径太长，或者打不开"))
			return
		}
		defer item.release()
		refused, done := false, false
		w = &sink{vt: opVT, iid: iidOpSink,
			pre: func(flags uint32) uintptr {
				if flags&0x80 == 0 { // 进不了回收站
					refused = true
					return eAbort
				}
				return 0
			},
			del: func(hr uintptr, made *com) {
				if bad(hr) || made == nil {
					return
				}
				done = true
				var n *uint16
				if !bad(made.call(5, 0x80058000, uintptr(unsafe.Pointer(&n)))) {
					m.Bin = takeStr(n)
				}
			}}
		op.call(5, 0x4|0x10|0x400|0x200|0x20000000|0x80000) // 不弹窗，记入撤销，只进回收站
		op.call(18, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(w)))
		hr := op.call(21)
		var stopped int32
		op.call(22, uintptr(unsafe.Pointer(&stopped)))
		switch {
		case refused:
			err = errors.New(tr("进不了回收站（太大，或者回收站被关掉了），没有动"))
		case done && !bad(hr) && stopped == 0:
			err = nil
		}
	})
	if err == nil {
		if _, e := os.Lstat(p); e == nil {
			err = errors.New(tr("有文件正在用，没有全部移走"))
		}
	}
	return m, err
}

func (s *winShell) Restore(m Moved) error {
	if r, ok := s.far.call(farAsk{Do: "restore", Path: m.From, Bin: m.Bin}); ok {
		return r.err()
	}
	name := base(m.Bin)
	if len(m.From) < 3 || !strings.HasPrefix(strings.ToLower(m.Bin), strings.ToLower(m.From[:2])+`\$recycle.bin\`) || !strings.HasPrefix(strings.ToUpper(name), "$R") {
		return errors.New(tr("找不到它在回收站里的位置，请打开回收站还原"))
	}
	if _, err := os.Lstat(m.From); err == nil {
		return errors.New(tr("原来的位置已经有同名的东西了"))
	}
	if _, err := os.Lstat(m.Bin); err != nil {
		return errors.New(tr("回收站里已经没有它了"))
	}
	os.MkdirAll(parent(m.From), 0o755)
	if err := os.Rename(m.Bin, m.From); err != nil {
		return errors.New(tr("没能放回原处，请打开回收站还原"))
	}
	os.Remove(join(parent(m.Bin), "$I"+name[2:])) // 回收站的登记，一起去掉
	pChange.Call(0x1000, 5, uintptr(unsafe.Pointer(u16(parent(m.From)))), 0)
	return nil
}

// ---------- 彻底删除 ----------

func (s *winShell) Erase(p string) CleanResult {
	var res CleanResult
	guard := strings.TrimRight(strings.ToLower(longName(parent(p))), `\`) + `\`
	n, err := s.Real(p)
	switch {
	case err != nil:
		res.Note = err.Error()
	case n.Dir:
		eraseTree(p, guard, make([]uint64, 8192), &res)
	default:
		remove(p, guard, false, &res)
	}
	if _, err := os.Lstat(`\\?\` + p); err == nil && res.Note == "" {
		res.Skipped = max(1, res.Skipped)
	}
	return res
}

// 和清理规则一样按句柄核对着删，区别是遇到链接时删掉链接本身（不碰它指向的东西）
func eraseTree(dir, guard string, buf []uint64, res *CleanResult) {
	fs, ds, _ := readDir(`\\?\`+dir+`\`, buf, true)
	for _, f := range fs {
		if p := dir + `\` + f.name; f.link {
			unlink(p, guard, res)
		} else {
			remove(p, guard, false, res)
		}
	}
	for _, d := range ds {
		if p := dir + `\` + d.name; d.walk {
			eraseTree(p, guard, buf, res)
		} else {
			unlink(p, guard, res)
		}
	}
	remove(dir, guard, true, res)
}

func unlink(p, guard string, res *CleanResult) {
	h, err := syscall.CreateFile(u16(`\\?\`+p), accDelete|accAttrs, 7, nil, syscall.OPEN_EXISTING, openFlags, 0)
	if err != nil {
		res.Skipped++
		return
	}
	defer syscall.CloseHandle(h)
	var bi syscall.ByHandleFileInformation
	yes := uint32(1)
	if syscall.GetFileInformationByHandle(h, &bi) != nil || bi.FileAttributes&0x400 == 0 || !strings.HasPrefix(strings.ToLower(finalPath(h)), guard) {
		res.Skipped++
	} else if r, _, _ := pSetByHandle.Call(uintptr(h), 4, uintptr(unsafe.Pointer(&yes)), 1); r == 0 {
		res.Skipped++
	}
}

// ---------- 图标 ----------

var (
	pFileInfo   = shell32.NewProc("SHGetFileInfoW")
	pImageList  = shell32.NewProc("SHGetImageList")
	pPrivIcons  = user32.NewProc("PrivateExtractIconsW")
	pIconInfo   = user32.NewProc("GetIconInfo")
	pDelIcon    = user32.NewProc("DestroyIcon")
	pGetDC      = user32.NewProc("GetDC")
	pRelDC      = user32.NewProc("ReleaseDC")
	pDIBits     = gdi32.NewProc("GetDIBits")
	pGetObj     = gdi32.NewProc("GetObjectW")
	iidImageLst = guid(0x46eb5926, 0x582e, 0x4017, 0x9fdfe8998daa0950)
)

func (s *winShell) Icon(key string) (out []byte) {
	if r, ok := s.far.call(farAsk{Do: "icon", Path: key}); ok {
		return r.PNG
	}
	var icon uintptr
	onSTA(func() {
		switch {
		case key == "dir":
			icon = shellIcon("folder", 0x10)
		case key == ".":
			icon = shellIcon("file", 0x80)
		case strings.HasPrefix(key, ".") && len(key) < 24 && !strings.ContainsAny(key, `\/:*?"<>|`):
			icon = shellIcon("x"+key, 0x80)
		case strings.HasPrefix(key, "p:") && validLocal(key[2:]):
			icon = shellIcon(key[2:], 0)
		case strings.HasPrefix(key, "a:"):
			s.mu.Lock()
			p := s.soft[key[2:]].icon
			s.mu.Unlock()
			if strings.EqualFold(filepath.Ext(p), ".png") {
				if st, err := os.Stat(p); err == nil && st.Size() < 1<<20 {
					out, _ = os.ReadFile(p)
				}
				return
			}
			file, idx := iconSpec(p)
			if file == "" {
				return
			}
			var id uint32
			pPrivIcons.Call(uintptr(unsafe.Pointer(u16(file))), uintptr(idx), 48, 48, uintptr(unsafe.Pointer(&icon)), uintptr(unsafe.Pointer(&id)), 1, 0)
		}
		if icon != 0 {
			out = iconPNG(icon)
			pDelIcon.Call(icon)
		}
	})
	return out
}

func iconSpec(p string) (string, int) { // "C:\a.exe,0"
	idx := 0
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if i := strings.LastIndexByte(p, ','); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(p[i+1:])); err == nil {
			idx, p = n, strings.Trim(p[:i], `" `)
		}
	}
	if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) {
		return "", 0
	}
	return p, idx
}

func shellIcon(name string, attrs uintptr) uintptr {
	var fi [90]uint64 // SHFILEINFOW
	flags := uintptr(0x4000)
	if attrs != 0 {
		flags |= 0x10
	}
	if r, _, _ := pFileInfo.Call(uintptr(unsafe.Pointer(u16(name))), attrs, uintptr(unsafe.Pointer(&fi[0])), 696, flags); r == 0 {
		return 0
	}
	var l *com
	if r, _, _ := pImageList.Call(2, uintptr(unsafe.Pointer(&iidImageLst)), uintptr(unsafe.Pointer(&l))); bad(r) || l == nil {
		return 0
	}
	defer l.release()
	var icon uintptr
	l.call(10, uintptr(uint32(fi[1])), 1, uintptr(unsafe.Pointer(&icon)))
	return icon
}

func iconPNG(icon uintptr) []byte {
	var ii struct {
		icon, x, y uint32
		mask, col  uintptr
	}
	if r, _, _ := pIconInfo.Call(icon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil
	}
	defer pDelObj.Call(ii.mask)
	if ii.col == 0 {
		return nil
	}
	defer pDelObj.Call(ii.col)
	var bm [4]uint64 // BITMAP：类型、宽、高……
	pGetObj.Call(ii.col, 32, uintptr(unsafe.Pointer(&bm[0])))
	w, h := int(int32(bm[0]>>32)), int(int32(bm[1]))
	if w <= 0 || h <= 0 || w > 256 || h > 256 {
		return nil
	}
	dc, _, _ := pGetDC.Call(0)
	defer pRelDC.Call(0, dc)
	bits := func(bmp uintptr) []byte {
		hd := struct {
			size         uint32
			w, h         int32
			planes, bits uint16
			rest         [6]uint32
			pal          [4]uint32
		}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
		b := make([]byte, w*h*4)
		if r, _, _ := pDIBits.Call(dc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&hd)), 0); r == 0 {
			return nil
		}
		return b
	}
	c := bits(ii.col)
	if c == nil {
		return nil
	}
	alpha := false
	for i := 3; i < len(c); i += 4 {
		alpha = alpha || c[i] != 0
	}
	var mask []byte
	if !alpha {
		mask = bits(ii.mask)
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(c); i += 4 {
		a := c[i+3]
		if !alpha && (mask == nil || mask[i] == 0) {
			a = 255
		}
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = c[i+2], c[i+1], c[i], a
	}
	var b bytes.Buffer
	if png.Encode(&b, im) != nil {
		return nil
	}
	return b.Bytes()
}
