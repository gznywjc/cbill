package main

import (
	"encoding/binary"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

func w16(s string) (b []byte) {
	for _, c := range append(utf16.Encode([]rune(s)), 0) {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return
}
func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
func u64(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }
func cat(p ...[]byte) (b []byte) {
	for _, x := range p {
		b = append(b, x...)
	}
	return
}

// 按系统事件的真实内存布局伪造一条，走完整的回调
func fire(t *Trace, data1 uint32, id uint16, pid uint32, data []byte) {
	h := make([]uint64, 14)
	b := unsafe.Slice((*byte)(unsafe.Pointer(&h[0])), 112)
	binary.LittleEndian.PutUint32(b[12:], pid)
	binary.LittleEndian.PutUint32(b[24:], data1)
	binary.LittleEndian.PutUint16(b[40:], id)
	binary.LittleEndian.PutUint16(b[86:], uint16(len(data)))
	*(**byte)(unsafe.Pointer(&b[96])) = &data[0]
	t.onEvent(unsafe.Pointer(&h[0]))
}

func TestTraceToOwner(t *testing.T) {
	a := NewAttr()
	open := []field{{"Irp", 16}, {"FileObject", 16}, {"IssuingThreadId", 8}, {"CreateOptions", 8}, {"CreateAttributes", 8}, {"ShareAccess", 8}, {"FileName", 1}}
	tr := &Trace{attr: a, self: 99, procs: map[uint32]proc{}, ended: map[uint32]time.Time{}, objs: [2]map[uint64]fobj{{}, {}},
		longs: map[string]string{`C:\Users\ADMINI~1\AppData\Local\Temp`: `C:\Users\Administrator\AppData\Local\Temp`},
		schemas: map[schemaKey][]field{
			{true, 1, 0}:   {{"ProcessID", 8}, {"CreateTime", 17}, {"ParentProcessID", 8}, {"MandatoryLabel", 19}, {"ImageName", 1}, {"Extra", 1}},
			{false, 12, 0}: open, {false, 30, 0}: open,
			{false, 16, 0}: {{"ByteOffset", 10}, {"Irp", 16}, {"FileObject", 16}, {"FileKey", 16}, {"IssuingThreadId", 8}, {"IOSize", 8}},
			{false, 26, 0}: {{"Irp", 16}, {"FileObject", 16}, {"FileKey", 16}, {"ExtraInformation", 16}, {"IssuingThreadId", 8}, {"InfoClass", 8}, {"FilePath", 1}},
		}}
	tr.vols.Store(&[]ntVol{{`\Device\HarddiskVolume3`, "C:"}, {`\Device\HarddiskVolume4`, "D:"}})
	a.Name = tr.name
	sid := []byte{1, 1, 0, 0, 0, 0, 0, 16, 0, 32, 0, 0}
	fire(tr, guidProc.Data1, 1, 4, cat(u32(77), u64(0), u32(5), sid, w16(`\Device\HarddiskVolume3\py\python.exe`), w16("x")))
	mk := func(obj uint64, p string) []byte {
		return cat(u64(1), u64(obj), u32(1), u32(0), u32(0), u32(0), w16(p))
	}
	fire(tr, guidFile.Data1, 12, 77, mk(500, `\Device\HarddiskVolume3\Users\ADMINI~1\AppData\Local\Temp\包.whl`))
	fire(tr, guidFile.Data1, 16, 77, cat(u64(0), u64(1), u64(500), u64(3), u32(1), u32(4096)))
	if w := a.Find([]string{`C:\Users\Administrator\AppData\Local\Temp\包.whl`}, false); w != "python.exe" {
		t.Fatal("写入归因", w, a.writers)
	}
	fire(tr, guidFile.Data1, 26, 77, cat(u64(1), u64(500), u64(3), u64(1), u32(1), u32(1), w16(`\Device\HarddiskVolume3\old.bin`)))
	if w := a.Find([]string{`C:\OLD.bin`}, true); w != "python.exe" {
		t.Fatal("删除归因", w)
	}
	// 只给文件对象的删除、关闭即删除
	tr.schemas[schemaKey{false, 18, 0}] = []field{{"Irp", 16}, {"FileObject", 16}, {"FileKey", 16}}
	fire(tr, guidFile.Data1, 12, 77, mk(600, `\Device\HarddiskVolume3\d\one`))
	fire(tr, guidFile.Data1, 18, 77, cat(u64(1), u64(600), u64(2)))
	fire(tr, guidFile.Data1, 12, 77, cat(u64(1), u64(601), u32(1), u32(0x1000), u32(0), u32(0), w16(`\Device\HarddiskVolume3\d\two`)))
	fire(tr, guidFile.Data1, 12, 77, cat(u64(1), u64(602), u32(1), u32(0x1000), u32(0), u32(0), w16(`three`)))
	for _, p := range []string{`C:\d\one`, `C:\d\two`, `C:\d\three`} {
		if w := a.Find([]string{p}, true); w != "python.exe" {
			t.Fatal("删除归因", p, w)
		}
	}
	// 别的盘不能算进来：HarddiskVolume3 不等于 HarddiskVolume30
	fire(tr, guidFile.Data1, 30, 77, mk(501, `\Device\HarddiskVolume30\x.bin`))
	fire(tr, guidFile.Data1, 30, 99, mk(502, `\Device\HarddiskVolume3\self.txt`))
	if len(a.writers) != 1 || tr.badSch.Load() != 0 {
		t.Fatal(a.writers, tr.badSch.Load())
	}
	// 在记的别的盘：算到它的盘符上，并且知道它有动静；只是打开来读不算
	tr.touched("C:")
	if tr.touched("D:") {
		t.Fatal("D 盘没人动过")
	}
	fire(tr, guidFile.Data1, 12, 77, cat(u64(1), u64(700), u32(1), u32(1<<24), u32(0), u32(0), w16(`\Device\HarddiskVolume4\照片\a.jpg`)))
	if tr.touched("D:") {
		t.Fatal("读一下也算动静了")
	}
	fire(tr, guidFile.Data1, 16, 77, cat(u64(0), u64(1), u64(700), u64(3), u32(1), u32(4096)))
	if w := a.Find([]string{`D:\照片\a.jpg`}, false); w != "python.exe" || !tr.touched("D:") || tr.touched("D:") || tr.touched("C:") {
		t.Fatal("别的盘的写入", w)
	}
	fire(tr, guidFile.Data1, 16, 77, cat(u64(0), u64(1), u64(799), u64(3), u32(1), u32(4096))) // 不知道是哪个文件
	if tr.touched("D:") || tr.touched("C:") {
		t.Fatal("认不出的写入不该惊动别的盘")
	}
	tr.leave("D:")
	fire(tr, guidFile.Data1, 30, 77, mk(701, `\Device\HarddiskVolume4\照片\b.jpg`))
	if w := a.Find([]string{`D:\照片\b.jpg`}, false); w != "" || tr.touched("D:") {
		t.Fatal("停了还在记", w)
	}
}

func TestClassicProcess(t *testing.T) {
	sid := []byte{1, 5, 0, 0, 0, 0, 0, 5, 21, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 244, 1, 0, 0}
	head := cat(u64(0xffff), u32(4312), u32(16008), u32(1), u32(0), u64(7))
	v4 := cat(head, u32(0), u64(0xffffa), u64(0), sid, []byte("fsutil.exe\x00"), w16("fsutil file createnew"))
	if p, up, n, line := classicProc(v4, 4); p != 4312 || up != 16008 || n != "fsutil.exe" || line != "" { // 普通程序不看命令行
		t.Fatal(p, up, n, line)
	}
	if p, _, n, _ := classicProc(cat(head, u32(0), []byte("smss.exe\x00")), 3); p != 4312 || n != "smss.exe" {
		t.Fatal(p, n)
	}
	const web = `"C:\Program Files (x86)\Microsoft\EdgeWebView\Application\1\msedgewebview2.exe" --type=renderer --webview-exe-name=WXWork.exe`
	long := cat(head, u32(0), u64(0xffffa), u64(0), sid, []byte("msedgewebview2\x00"), w16(web), w16(""))
	if _, _, n, line := classicProc(long, 4); n != "msedgewebview2.exe" || line != web { // 名字被截短了，从命令行里补全
		t.Fatal(n, line)
	}
	for i := range long {
		classicProc(long[:i], 4)
	}
	for i := range v4 { // 任意截断都不能崩
		classicProc(v4[:i], 4)
	}
}

func TestNameArrivesLate(t *testing.T) {
	a := NewAttr()
	tr := &Trace{attr: a, procs: map[uint32]proc{}, ended: map[uint32]time.Time{}}
	a.Name = tr.name
	a.Wrote(`C:\\x`, "进程 4312", prNew, time.Now())
	tr.learn(4312, 0, "fsutil.exe", "", 1)
	if w := a.Find([]string{`C:\\x`}, false); w != "fsutil.exe" {
		t.Fatal(w)
	}
	tr.learn(5, 0, "TrustedInstaller.exe", "", 0)
	tr.learn(5, 0, "TrustedInstall", "", 1)
	if tr.who(5) != "TrustedInstaller.exe" {
		t.Fatal(tr.who(5))
	}
}

func TestPidReuse(t *testing.T) {
	tr := &Trace{attr: NewAttr(), procs: map[uint32]proc{}, ended: map[uint32]time.Time{}}
	const pid = 4000001 // 不可能真实存在的编号
	tr.learn(pid, 0, "ITERHPGen.exe", "", 1)
	tr.exited(pid, time.Now())
	if tr.who(pid) != "ITERHPGen.exe" {
		t.Fatal("刚退出的还要认得")
	}
	tr.exited(pid, time.Now().Add(-10*time.Second))
	late := tr.who(pid) // 新程序的启动事件还没到
	if late == "ITERHPGen.exe" {
		t.Fatal("记错了人")
	}
	tr.learn(pid, 0, "wps.exe", "", 1)
	if tr.who(pid) != "wps.exe" || tr.name(late) != "wps.exe" {
		t.Fatal(tr.who(pid), tr.name(late))
	}
}

func TestOpenFilesStaySmall(t *testing.T) {
	tr := &Trace{objs: [2]map[uint64]fobj{{}, {}}}
	tr.opened(1, fobj{path: "一直在写的"})
	for i := uint64(10); i < 50000; i++ {
		tr.opened(i, fobj{path: "x"})
		if i%3000 == 0 {
			if f, ok := tr.obj(1); !ok || f.path != "一直在写的" {
				t.Fatal("在用的被丢了", i)
			}
		}
	}
	if n := len(tr.objs[0]) + len(tr.objs[1]); n > 2*objCap {
		t.Fatal(n)
	}
	if !readOnlyKind(w16(`C:\a\B.DLL`)[:20]) || readOnlyKind(w16(`C:\a\b.dat`)[:20]) {
		t.Fatal("扩展名")
	}
}
