//go:build !windows

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// 真机自测：搬到别的盘。真的另一块硬盘（Mac 上自己做个映像挂上，Linux 上由试跑脚本挂好），真的搬、真的杀、真的拔

func hashAll(p string) string {
	h := sha256.New()
	filepath.Walk(p, func(q string, fi os.FileInfo, err error) error {
		if err != nil {
			fmt.Fprint(h, err)
			return nil
		}
		if fi.Name() == ".DS_Store" {
			return nil
		}
		fmt.Fprint(h, sameName(strings.TrimPrefix(q, p)), fi.Mode(), fi.IsDir() || fi.ModTime().IsZero())
		if l, err := os.Readlink(q); err == nil {
			fmt.Fprint(h, l)
		} else if fi.Mode().IsRegular() {
			fmt.Fprint(h, fi.ModTime().Unix())
			if f, err := os.Open(q); err == nil {
				io.Copy(h, f)
				f.Close()
			}
		}
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil))
}

// 只看自测搬的，这台电脑上本来就搬走了的不管
func inBox(m *Mover) (out []MovedItem) {
	for _, x := range m.List() {
		if p := outer(x.From); strings.Contains(p, "/cbill_test/") || strings.HasSuffix(p, "/.cache/whisper") {
			out = append(out, x)
		}
	}
	return
}

func (x *exam) moving(a *App, box string) {
	disks, clean := testDisks()
	defer clean()
	if runtime.GOOS == "darwin" && os.Getenv("GITHUB_ACTIONS") == "true" {
		x.check(len(disks) == 2, "自测挂载了 APFS 和 HFS+ 两块盘：%v", disks)
	}
	if len(disks) == 0 {
		fmt.Println("    搬到别的盘：没有给自测用的硬盘，跳过")
		return
	}
	m := a.web.mover
	disk := m.fs.(*unixDisk)
	src := filepath.Join(box, "搬家", "素材 1")
	os.MkdirAll(src+"/里层/空的", 0o755)
	exec.Command("/bin/sh", "-c", `cd "$0" && head -c 700000000 /dev/urandom > 大.mov && head -c 3000 /dev/urandom > 里层/小.txt && chmod 700 里层/小.txt && ln -s 里层/小.txt 链接 && dd if=/dev/zero of=空洞.img bs=1 count=1 seek=300000000 2>/dev/null; i=0; while [ $i -lt 400 ]; do echo $i > 里层/$i.txt; i=$((i+1)); done`, src).Run()
	soft := filepath.Join(homeDir(), ".cache", "whisper")
	want := hashAll(src)
	wait := func() MoveState {
		start := time.Now()
		cancelled := false
		for i := 0; m.Busy(); i++ {
			if i > 0 && i%300 == 0 {
				st := m.State()
				fmt.Printf("    搬家 %.1f 秒：%s %d/%d\n", time.Since(start).Seconds(), st.Step, st.Done, st.Total)
				if !cancelled && st.Busy && time.Since(start) >= 5*time.Minute {
					x.check(false, "搬家超时，正在取消")
					m.Cancel() // 等它收拾好再卸载，不能在搬家途中清理测试文件。
					cancelled = true
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		return m.State()
	}
	for _, at := range disks {
		var to *MoveDrive
		disk.at = time.Time{}
		for _, d := range m.Drives() {
			if v, ok := disk.vol(d.Name); ok && v.At == at {
				to = &d
			}
		}
		x.check(to != nil, "搬到别的盘：看得到 %s %+v", at, to)
		if to == nil {
			continue
		}
		c := m.Check(inner(src), to.Name)
		x.check(c.OK && strings.HasPrefix(outer(c.To), at+"/"), "搬之前看一眼：%s %q %v", outer(c.To), c.Why, c.Tips)
		t0 := time.Now()
		err := m.Start(inner(src), to.Name)
		st := wait()
		there1 := outer(c.To)
		fi, _ := os.Stat(there1 + "/空洞.img")
		thin := fi != nil && sizeOnDisk(fi) < 10<<20
		x.check(err == nil && st.OK && !there(src) && hashAll(there1) == want, "搬过去：%v %q，%.1f 秒；空洞还空着：%v", err, st.Err, time.Since(t0).Seconds(), thin)
		if err != nil || !st.OK {
			return
		}
		l := inBox(m)
		if len(l) == 0 {
			continue
		}
		// 有人开着，不搬
		hold := exec.Command("/bin/sh", "-c", `exec 3<"$0"; sleep 60`, there1+"/大.mov")
		hold.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		hold.Start()
		time.Sleep(500 * time.Millisecond)
		m.Back(l[0].ID)
		st = wait()
		x.check(!st.OK && strings.Contains(st.Err, tr("正开着")) || strings.Contains(st.Err, "in use"), "正有人开着时不搬：%q", st.Err)
		syscall.Kill(-hold.Process.Pid, syscall.SIGKILL)
		hold.Wait()
		err = m.Back(l[0].ID)
		st = wait()
		x.check(err == nil && st.OK && hashAll(src) == want && len(inBox(m)) == 0, "搬回来：%v %q", err, st.Err)

		// 软件的数据：留个入口。这台机器上本来就有的，不碰
		if !there(soft) {
			os.MkdirAll(soft, 0o755)
			os.WriteFile(soft+"/tiny.pt", make([]byte, 5<<20), 0o644)
			was := hashAll(soft)
			err = m.Start(inner(soft), to.Name)
			st = wait()
			b, e2 := os.ReadFile(soft + "/tiny.pt")
			os.WriteFile(soft+"/new.pt", []byte("x"), 0o644) // 软件接着往里存
			l = inBox(m)
			x.check(err == nil && st.OK && e2 == nil && len(b) == 5<<20 && len(l) == 1 && there(outer(l[0].To)+"/new.pt"), "软件的数据搬走，从原来的位置照样读得到、写得进：%v %q", err, st.Err)
			os.Remove(soft + "/new.pt")
			if len(l) == 1 && unplug != nil {
				if err := unplug(at); err == nil {
					disk.at = time.Time{}
					l = inBox(m)
					x.check(!l[0].OK && l[0].Why != "" && m.Back(l[0].ID) != nil, "硬盘拔了：%q", l[0].Why)
					_, e := os.ReadFile(soft + "/tiny.pt")
					err = plugIn(at)
					disk.at = time.Time{}
					_, e2 = os.ReadFile(soft + "/tiny.pt")
					l = inBox(m)
					x.check(e != nil && err == nil && e2 == nil && l[0].OK, "插回来就好：%v %v %q", err, e2, l[0].Why)
				} else {
					x.check(false, "拔不下来：%v", err)
				}
			}
			if len(l) == 1 {
				err = m.Back(l[0].ID)
				st = wait()
				x.check(err == nil && st.OK && hashAll(soft) == was, "软件的数据搬回来：%v %q", err, st.Err)
			}
			os.RemoveAll(soft)
		}

		// 真的杀掉：另开一个自己来搬，搬到一半强行关掉，再收拾
		ok, left := true, ""
		for _, after := range []int{150, 500, 900, 1500, 2300, 3200} {
			c := exec.Command(os.Args[0], "-selftest")
			c.Env = append(os.Environ(), "CBILL_TEST_MOVE="+src, "CBILL_TEST_DATA="+dataDir(), "CBILL_TEST_DISK="+at)
			c.Stdout = os.Stdout
			c.Start()
			time.Sleep(time.Duration(after) * time.Millisecond)
			c.Process.Kill()
			c.Wait()
			m2 := NewMover(newUnixDisk(dataDir(), homeDir(), extDisks), inner(homeDir()), a.web.desk.guard, nil)
			b, _ := os.ReadFile(filepath.Join(dataDir(), moveLogName))
			phase := "没开始"
			if i := strings.Index(string(b), `"Phase": "`); i > 0 {
				phase = string(b)[i+10 : i+14]
			} else if strings.Contains(string(b), `"id"`) {
				phase = "搬完了"
			}
			m2.Recover()
			if l := inBox(m2); len(l) > 0 && l[0].OK { // 已经搬完了：搬回来再试
				m2.begin("", true)
				m2.in(l[0])
			}
			good := hashAll(src) == want && len(inBox(m2)) == 0
			ok = ok && good
			left += fmt.Sprintf(" %d毫秒:%s:%v", after, phase, good)
		}
		x.check(ok, "搬到一半被强行关掉，再打开都收拾好了：%s", left)
		b, _ := os.ReadDir(at)
		var rest []string
		for _, e := range b {
			if strings.Contains(e.Name(), "搬来的") || strings.HasPrefix(e.Name(), "Moved") {
				rest = append(rest, e.Name())
			}
		}
		x.check(len(rest) == 0, "那块硬盘上没有剩下东西 %v", rest)
	}
	os.RemoveAll(filepath.Dir(src))
}

// 上面那个要被杀掉的
func moveChild() int {
	dataAt = os.Getenv("CBILL_TEST_DATA")
	testDrives = []string{os.Getenv("CBILL_TEST_DISK")}
	d := NewDesk(newShell())
	m := newMover(d)
	src := os.Getenv("CBILL_TEST_MOVE")
	for _, x := range m.Drives() {
		if v, ok := m.fs.(*unixDisk).vol(x.Name); ok && v.At == testDrives[0] {
			if err := m.Start(inner(src), x.Name); err != nil {
				fmt.Println("坏  ", err)
			}
			time.Sleep(time.Minute)
		}
	}
	return 0
}
