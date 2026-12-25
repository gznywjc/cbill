package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// 别的盘：建一个虚拟硬盘当 V 盘，真的记一遍、拔一遍、换个盘符插回来。
// 会动磁盘管理，所以只在 GitHub 的一次性机器上做；你自己的电脑上跳过。

func diskpart(lines ...string) string {
	f := filepath.Join(os.TempDir(), "cbill_test_diskpart.txt")
	os.WriteFile(f, []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o600)
	defer os.Remove(f)
	out, err := hidden("diskpart.exe", "/s", f)
	if err != nil {
		return fmt.Sprint(err, " ", string(out))
	}
	return ""
}

// 这个卷一共读过多少次盘
func diskReads(v string) (n uint32, ok bool) {
	h, err := syscall.CreateFile(u16(`\\.\`+v), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h)
	var b [128]byte
	var got uint32
	if syscall.DeviceIoControl(h, 0x70020, nil, 0, &b[0], 128, &got, nil) != nil {
		return 0, false
	}
	return le32(b[:], 40), true // DISK_PERFORMANCE.ReadCount
}

func diskTests(a *App, dir string, mark func(bool, string), say func(string, ...any)) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		say("     别的盘：不是在一次性机器上，跳过\n")
		return
	}
	img := filepath.Join(a.test, "cbill_test.vhdx")
	os.Remove(img)
	if e := diskpart(`create vdisk file="`+img+`" maximum=8192 type=expandable`, "attach vdisk", "create partition primary", `format fs=ntfs label="cbill" quick`, "assign letter=V"); e != "" {
		mark(false, "别的盘：虚拟硬盘没建成 "+e)
		return
	}
	defer func() {
		diskpart(`select vdisk file="`+img+`"`, "detach vdisk")
		os.Remove(img)
	}()
	put := func(p string, mb int) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		hidden("fsutil.exe", "file", "createnew", p, fmt.Sprint(mb<<20))
	}
	until := func(most time.Duration, f func() bool) time.Duration {
		t := time.Now()
		for time.Since(t) < most && !f() {
			time.Sleep(200 * time.Millisecond)
		}
		return time.Since(t).Round(100 * time.Millisecond)
	}
	there := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	put(`V:\照片\2023\a.bin`, 50)
	put(`V:\SteamLibrary\steamapps\common\Test Game\data.pak`, 80)
	put(`V:\电影.mkv`, 10)
	put(`V:\资料\很久以前.mp4`, 300)
	old := time.Now().AddDate(-2, 0, 0)
	os.Chtimes(`V:\资料\很久以前.mp4`, old, old)
	put(`V:\资料\手册.pdf`, 8)
	put(`V:\资料\手册(1).pdf`, 8)
	put(`V:\BaiduNetdiskDownload\软件\setup.exe`, 20)
	for i := 0; i < 150000; i++ {
		if i%200 == 0 {
			os.MkdirAll(fmt.Sprintf(`V:\素材\小图\%03d`, i/200), 0o755)
		}
		os.WriteFile(fmt.Sprintf(`V:\素材\小图\%03d\%d.jpg`, i/200, i), []byte("cbill"), 0o644)
	}

	l := a.Disks()
	i := slices.IndexFunc(l, func(x DiskInfo) bool { return x.V == "V" })
	mark(i > 0 && !l[i].On && l[i].Why == "" && l[i].Label == "cbill" && a.StateOf("V:", 1).Phase == "off", fmt.Sprintf("别的盘：新盘列出来了，没点之前不记（%d 个盘）", len(l)))
	if i <= 0 {
		say("     %+v\n", l)
		return
	}
	time.Sleep(20 * time.Second)
	c0 := cpuTime()
	time.Sleep(60 * time.Second)
	cpu0 := cpuTime() - c0
	heap := func() int64 { // 这么问不受“把用不到的内存还回去”的影响
		var m runtime.MemStats
		a.do(func() { a.eng.L.Tidy() })
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	mem0 := heap()
	t := time.Now()
	err := a.Track("V:")
	until(90*time.Second, func() bool { b := a.bookOf("V:"); return b == nil || b.ready.Load() })
	b := a.bookOf("V:")
	if b == nil || !b.ready.Load() {
		mark(false, fmt.Sprintf("别的盘：没能开始记 %v %+v", err, a.StateOf("V:", 1)))
		return
	}
	used := time.Since(t).Round(100 * time.Millisecond)
	totals := func() (m map[string]int64) {
		a.do(func() {
			m = map[string]int64{}
			if b.eng != nil {
				for k, v := range b.eng.L.totals {
					m[k] = v
				}
			}
		})
		return
	}
	bill := func(bucket, who string) (n int64) {
		a.do(func() {
			for _, d := range b.eng.B.Days {
				for k, v := range d.G {
					if k.bucket == bucket && (who == "*" || strings.EqualFold(hostOf(k.who), who)) {
						n += v
					}
				}
			}
		})
		return
	}
	near := func(x int64, mb int64) bool { return abs(x-mb<<20) < 1<<20 }
	m := totals()
	mem1 := heap()
	mark(near(m[`V:\照片\2023\`], 50) && near(m[`V:\SteamLibrary\steamapps\common\Test Game\`], 80) && near(m[`V:\`], 10) && near(m[`V:\资料\`], 316) && near(m[`V:\BaiduNetdiskDownload\软件\`], 20),
		fmt.Sprintf("别的盘：清点对得上，用时 %s，%d 个文件、%d 个文件夹，%s；多记它，内存里多放 %s", used, b.eng.L.files, b.eng.L.DirCount(), b.how, Plain(mem1-mem0)))

	put(`V:\照片\新的.bin`, 100)
	w := until(20*time.Second, func() bool { return near(bill(`V:\照片\`, "fsutil.exe"), 100) })
	mark(near(bill(`V:\照片\`, "fsutil.exe"), 100), fmt.Sprintf("别的盘：写入记得到，也知道是谁写的（%s 后入账）", w))
	os.Rename(`V:\照片\新的.bin`, `V:\资料\改名.bin`)
	w = until(20*time.Second, func() bool { return near(totals()[`V:\资料\`], 416) })
	mark(near(totals()[`V:\资料\`], 416) && totals()[`V:\照片\`] == 0, fmt.Sprintf("别的盘：改名搬走跟得上（%s）", w))
	os.Remove(`V:\资料\改名.bin`)
	w = until(20*time.Second, func() bool { return near(totals()[`V:\资料\`], 316) })
	mark(near(totals()[`V:\资料\`], 316), fmt.Sprintf("别的盘：删除记得到（%s）", w))

	// 删除、撤销、回收站、保护
	d := a.web.desk
	del := func(paths ...string) Task {
		d.Delete(paths, false)
		until(60*time.Second, func() bool { return !d.Task().Busy })
		return d.Task()
	}
	k := del(`V:\照片\2023\a.bin`)
	bin := ""
	if len(d.moved) == 1 {
		bin = d.moved[0].Bin
	}
	until(20*time.Second, func() bool { return near(totals()[`V:\$RECYCLE.BIN\`], 50) })
	mark(k.Count == 1 && !there(`V:\照片\2023\a.bin`) && strings.HasPrefix(strings.ToUpper(bin), `V:\$RECYCLE.BIN\`) && near(totals()[`V:\$RECYCLE.BIN\`], 50), fmt.Sprintf("别的盘：删除进了它自己的回收站 %v", k.Fail))
	d.Undo()
	until(30*time.Second, func() bool { return !d.Task().Busy })
	mark(there(`V:\照片\2023\a.bin`), fmt.Sprintf("别的盘：撤销能放回原处 %v", d.Task().Fail))
	keep := filepath.Join(dir, "disk_keep")
	os.MkdirAll(keep, 0o755)
	os.WriteFile(filepath.Join(keep, "keep.txt"), make([]byte, 1<<20), 0o644)
	hidden("cmd.exe", "/c", "mklink", "/J", `V:\入口`, keep)
	os.MkdirAll(`V:\Windows\System32`, 0o755)
	k = del(`V:\入口`, `V:\入口\keep.txt`, `V:\Windows`, `V:\System Volume Information`, `V:\`, `V:\SteamLibrary\steamapps\common`, `V:\照片\..\Windows`)
	mark(k.Count == 0 && len(k.Fail) == 7 && there(filepath.Join(keep, "keep.txt")) && there(`V:\Windows\System32`), fmt.Sprintf("别的盘：入口、系统的、整个游戏库都不让删 %v", k.Fail))
	hidden("cmd.exe", "/c", "rd", `V:\入口`)
	os.RemoveAll(`V:\Windows`)
	bin0 := recycleSize(`C:\`)
	del(`V:\照片\2023\a.bin`)
	items := a.web.listOn("V:")
	r := *ruleByID("recycle")
	r.At = "V:"
	res := winCleaner{}.Clean(r)
	mark(len(items) == 1 && near(items[0].Size, 50) && near(res.Freed, 50) && recycleSize(`V:\`) == 0 && recycleSize(`C:\`) == bin0, fmt.Sprintf("别的盘：只清它自己的回收站，C 盘的不动（%s）", Plain(res.Freed)))
	var fs []Find
	until(100*time.Second, func() bool { busy := false; fs, busy = d.FindsOn("V:", false); return !busy })
	got := map[string]int{}
	for _, f := range fs {
		got[f.ID] = f.Count
	}
	mark(got["installer"] == 1 && got["old"] == 1 && got["dup"] == 1, fmt.Sprintf("别的盘：安装包、很久没动的、重复的都找得到 %v", got))
	ls := d.List(`V:\`, false)
	mark(ls.Err == "" && ls.Name == "V 盘" && len(ls.Items) >= 6, fmt.Sprintf("别的盘：文件页看得到（%d 项）%s", len(ls.Items), ls.Err))

	// 安静下来以后自己松手，别的程序能独占这个盘；这时候一次都不去读硬盘
	held := func() (h bool) { a.do(func() { h = b.j != nil && b.j.vol != 0 }); return }
	w = until(4*time.Minute, func() bool { return !held() })
	free := !held()
	look := func() (int, bool) { // 安静时的那一眼，连着看 100 次，真正读了几次盘
		n0, ok0 := diskReads("V:")
		for i := 0; i < 100; i++ {
			a.do(func() {
				if b.eng != nil {
					a.visit(b, time.Now(), 30-b.turn%30)
				}
			})
		}
		n1, ok1 := diskReads("V:")
		return int(n1 - n0), ok0 && ok1
	}
	n1, ok1 := look()
	h, err := syscall.CreateFile(u16(`\\.\V:`), syscall.GENERIC_READ|syscall.GENERIC_WRITE, 3, nil, syscall.OPEN_EXISTING, 0, 0)
	if err == nil {
		var x uint32
		err = syscall.DeviceIoControl(h, 0x90018, nil, 0, nil, 0, &x, nil)
		syscall.DeviceIoControl(h, 0x9001c, nil, 0, nil, 0, &x, nil)
		syscall.CloseHandle(h)
	}
	mark(free && err == nil, fmt.Sprintf("别的盘：没动静以后 %s 自己松手，不妨碍格式化和弹出 %v", w, err))
	n2, ok2 := look() // 刚才独占的时候，系统把这个盘的缓存全倒掉了：最冷的情形
	c2, _ := diskReads("V:")
	if h, err := syscall.CreateFile(u16(`\\.\V:`), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, 0x20000000, 0); err == nil { // 对照：真读一次，计数要会动
		volume(h).ReadAt(aligned()[:4096], 1<<30)
		syscall.CloseHandle(h)
	}
	c3, _ := diskReads("V:")
	mark(ok1 && ok2 && n1 == 0 && n2 == 0 && c3 > c2, fmt.Sprintf("别的盘：安静时看 100 眼，读盘 %d 次；缓存全倒掉以后再看 100 眼，读盘 %d 次（对照：真读一次，计数从 %d 到 %d）", n1, n2, c2, c3))
	c1, t1 := cpuTime(), time.Now()
	time.Sleep(60 * time.Second)
	say("     处理器：没记别的盘时一分钟 %.0f 毫秒，多记一个安静的盘 %.0f 毫秒（占整台电脑 %.3f%%）\n", float64(cpu0.Milliseconds()), float64((cpuTime() - c1).Milliseconds()), 100*(cpuTime()-c1).Seconds()/time.Since(t1).Seconds()/float64(numCPU))

	// 程序没开着的时候改的，再打开时补上
	a.do(func() { a.saveFar(b); b.again = time.Now().Add(time.Hour); a.lose(b) })
	put(`V:\照片\关着时写的.bin`, 60)
	os.Remove(`V:\资料\手册(1).pdf`)
	b.how = ""
	a.do(func() { b.again = time.Time{}; a.seek(time.Now(), true) })
	until(60*time.Second, b.ready.Load)
	mark(b.ready.Load() && b.how == "" && near(bill(`V:\照片\`, whoOffline), 60) && near(bill(`V:\资料\`, whoOffline), -8), fmt.Sprintf("别的盘：没开着的时候改的，再打开时补上了，不用重新清点 %s", b.how))

	// 突然拔掉，换个盘符插回来
	put(`V:\照片\拔之前写的.bin`, 30)
	time.Sleep(3 * time.Second)
	m = totals()
	e := diskpart(`select vdisk file="`+img+`"`, "detach vdisk")
	w = until(100*time.Second, func() bool { return !b.ready.Load() })
	st := a.StateOf("V:", 1)
	l = a.Disks()
	i = slices.IndexFunc(l, func(x DiskInfo) bool { return x.ID == b.id })
	mark(!b.ready.Load() && i > 0 && l[i].Gone && there(b.file) && a.ready.Load(), fmt.Sprintf("别的盘：拔掉以后（%s 发现）存好账等着，C 盘照常 %s %s", w, e, st.Phase))
	b.how = ""
	diskpart(`select vdisk file="`+img+`"`, "attach vdisk", "select partition 1", "remove letter=V noerr", "assign letter=W")
	w = until(100*time.Second, func() bool { return b.ready.Load() && b.v == "W:" })
	until(10*time.Second, func() bool { return near(totals()[`W:\照片\`], 90) })
	m1 := totals()
	mark(b.ready.Load() && b.v == "W:" && b.how == "" && near(m1[`W:\照片\`], 90) && m1[`W:\SteamLibrary\steamapps\common\Test Game\`] == m[`V:\SteamLibrary\steamapps\common\Test Game\`] && near(bill(`W:\照片\`, "*"), 190-100-0+0), fmt.Sprintf("别的盘：换成 W 盘插回来还认得（%s），账接着记，没有算成删光 %s", w, b.how))
	put(`W:\照片\回来以后.bin`, 40)
	until(20*time.Second, func() bool { return near(totals()[`W:\照片\`], 130) })
	mark(near(totals()[`W:\照片\`], 130), "别的盘：回来以后接着实时记")

	// 格式化就是另一个盘了；停掉以后什么都不留
	diskpart("select volume W", `format fs=ntfs label="cbill" quick override`)
	w = until(100*time.Second, func() bool { return !b.ready.Load() })
	a.volT = time.Time{}
	l = a.Disks()
	i = slices.IndexFunc(l, func(x DiskInfo) bool { return x.V == "W" && !x.Gone })
	j := slices.IndexFunc(l, func(x DiskInfo) bool { return x.ID == b.id })
	mark(i > 0 && !l[i].On && j > 0 && l[j].Gone, fmt.Sprintf("别的盘：格式化以后当成新的盘（%s），原来的记录还留着", w))
	a.Untrack(b.id)
	mark(!there(b.file) && !there(a.notesFile()) && len(a.books()) == 0, "别的盘：停掉以后，它的记录都删了")
	time.Sleep(3 * time.Second)
	say("     停掉以后内存 %s\n", memText())
}
