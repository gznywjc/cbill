package main

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// 在真正的 NTFS 映像上核对：直接读总目录，和一个个文件看，结果要一样
func TestMFT(t *testing.T) {
	for _, x := range []string{"mkntfs", "ntfs-3g", "umount"} {
		if _, err := exec.LookPath(x); err != nil || os.Getuid() != 0 {
			t.Skip("这里没有 NTFS 工具")
		}
	}
	for _, c := range []string{"4096", "1024", "65536"} {
		t.Run("每簇"+c, func(t *testing.T) { tryMFT(t, c, false) })
	}
	t.Run("总目录很碎", func(t *testing.T) { tryMFT(t, "512", true) })
}

func tryMFT(t *testing.T, cluster string, shred bool) {
	dir := t.TempDir()
	img, mnt := filepath.Join(dir, "img"), filepath.Join(dir, "m")
	os.Mkdir(mnt, 0o755)
	f, _ := os.Create(img)
	f.Truncate(map[bool]int64{false: 400 << 20, true: 150 << 20}[shred])
	f.Close()
	run := func(a ...string) bool {
		out, err := exec.Command(a[0], a[1:]...).CombinedOutput()
		if err != nil {
			t.Logf("%v：%s", a, out)
		}
		return err == nil
	}
	if !run("mkntfs", "-F", "-q", "-c", cluster, img) || !run("ntfs-3g", "-o", "streams_interface=windows", img, mnt) {
		t.Skip("这里挂不上 NTFS")
	}
	on := true
	off := func() {
		if on {
			run("umount", mnt)
			on = false
		}
	}
	defer off()
	rnd := rand.New(rand.NewSource(1))
	put := func(p string, n int) {
		p = filepath.Join(mnt, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(p, err)
		}
	}
	for i := 0; i < 4000; i++ { // 边写边把数据穿插进去，让总目录自己也变碎
		put(fmt.Sprintf("Users/小明/AppData/Local/软件 %d/d%d/f%d.bin", i%37, i%11, i), rnd.Intn(60000))
	}
	if shred { // 先塞满，再隔一个删一个，逼着总目录往缝里长
		os.RemoveAll(filepath.Join(mnt, "Users"))
		n := 0
		for ; n < 60000; n++ {
			p := filepath.Join(mnt, fmt.Sprintf("fill/%d", n))
			os.MkdirAll(filepath.Dir(p), 0o755)
			if os.WriteFile(p, make([]byte, 7000), 0o644) != nil {
				break
			}
		}
		for i := 0; i < n; i += 2 {
			os.Remove(filepath.Join(mnt, fmt.Sprintf("fill/%d", i)))
		}
		for i := 0; i < 20000; i++ {
			p := filepath.Join(mnt, fmt.Sprintf("many/%d/%d", i%50, i))
			os.MkdirAll(filepath.Dir(p), 0o755)
			if os.WriteFile(p, []byte("x"), 0o644) != nil {
				break
			}
		}
	}
	put("pagefile.sys", 9<<20)
	put("Users/小明/AppData/Local/Google/Chrome/User Data/Default/Cache/Cache_Data/f_1", 3<<20)
	put("Users/小明/Videos/旅行.mp4", 5<<20)
	put("一个名字特别特别长的文件夹"+strings.Repeat("长", 80)+"/x.bin", 1<<20)
	put("a/b/c/d/e/f/g/h/i/j/k/l/deep.bin", 2<<20)
	put("Users/小明/Videos/旅行.mp4:旁边挂着的", 1<<20) // 附带的数据流
	long := "Users/小明/link/"
	put(long+"0.bin", 1<<20)
	for i := 1; i < 60; i++ { // 名字多到一条记录放不下
		os.Link(filepath.Join(mnt, long+"0.bin"), filepath.Join(mnt, fmt.Sprintf("%s%d%s.bin", long, i, strings.Repeat("名", 40))))
	}
	put("Windows/WinSxS/amd64_x/a.dll", 3<<20)
	put("Windows/WinSxS/amd64_old/a.dll", 1<<20) // 换下来的旧的，只在这里有
	os.MkdirAll(filepath.Join(mnt, "Windows/System32"), 0o755)
	os.Link(filepath.Join(mnt, "Windows/WinSxS/amd64_x/a.dll"), filepath.Join(mnt, "Windows/System32/a.dll"))
	if s, err := os.Create(filepath.Join(mnt, "Users/小明/sparse.vhdx")); err == nil {
		s.Truncate(80 << 20)
		s.WriteAt(make([]byte, 1<<20), 40<<20)
		s.Close()
	}
	for i := 0; i < 4000; i += 3 {
		os.Remove(filepath.Join(mnt, fmt.Sprintf("Users/小明/AppData/Local/软件 %d/d%d/f%d.bin", i%37, i%11, i)))
	}
	os.RemoveAll(filepath.Join(mnt, "Users/小明/AppData/Local/软件 5"))
	os.Rename(filepath.Join(mnt, "Users/小明/AppData/Local/软件 6"), filepath.Join(mnt, "Users/小明/搬走的"))

	want, dirs, files, totals := map[uint64]int64{}, map[uint64]string{}, 0, map[string]int64{}
	filepath.Walk(mnt, func(p string, st os.FileInfo, err error) error {
		if err != nil || p == mnt {
			return err
		}
		x, win := st.Sys().(*syscall.Stat_t), `C:`+strings.ReplaceAll(strings.TrimPrefix(p, mnt), "/", `\`)
		if st.IsDir() {
			dirs[x.Ino] = win
			return nil
		}
		if _, ok := want[x.Ino]; ok {
			return nil
		}
		files++
		n := x.Blocks * 512
		if strings.HasPrefix(win, `C:\Windows\WinSxS\amd64_x`) { // 它在 System32 里的那个名字会再遇到
			delete(want, x.Ino)
			files--
			return nil
		}
		if x.Blocks*512 < 4096 {
			n = 0
		}
		want[x.Ino] = n - n%unit
		totals[Bucket(win)] += n - n%unit
		return nil
	})
	off()
	v, _ := os.Open(img)
	defer v.Close()
	led, err := scanMFT(v, "C:", func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := openMFT(v)
	t.Logf("%d 个文件，%d 个文件夹，总目录分成 %d 段", files, len(dirs), len(m.runs))
	if led.files != files || led.DirCount() != len(dirs) {
		t.Errorf("数目不对：文件 %d，应为 %d；文件夹 %d，应为 %d", led.files, files, led.DirCount(), len(dirs))
	}
	for i, n := range want {
		if g := led.Get(i); g != n {
			t.Errorf("编号 %d 大小 %d，应为 %d", i, g, n)
		}
	}
	for i, p := range dirs {
		d, ok := led.Dir(i)
		if !ok {
			t.Errorf("少了文件夹 %s", p)
		} else if g := led.Path(uint64(d.parent), led.dirName(d)); g != p {
			t.Errorf("路径 %s，应为 %s", g, p)
		}
	}
	for b, n := range totals {
		if n > 0 && led.totals[b] != n {
			t.Errorf("%s 合计 %d，应为 %d", b, led.totals[b], n)
		}
	}
	if len(led.totals) > len(totals) {
		t.Errorf("多出了归类：%v", led.totals)
	}
}
