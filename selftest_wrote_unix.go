//go:build !windows

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// 真机自测：用平时真会用到的办法往自己的测试文件夹里写，看账上记到谁头上。
// 说不准可以，张冠李戴不行：want 里写的是可以接受的说法，“说不准”总是可以的

type writing struct {
	name, line string
	want       string // 名字里要有这几个词之一，用空格分开
	must       bool   // 写得够久，应该认得出来
}

func (x *exam) wrote(a *App, box string) {
	touched.Clear() // 前面几项刚在这里删过东西，不清掉会都算成“你点的清理”
	big := filepath.Join(box, "原料", "big.bin")
	os.MkdirAll(filepath.Dir(big), 0o755)
	exec.Command("/bin/sh", "-c", `head -c 400000000 /dev/urandom > "$0"`, big).Run()
	url := ""
	if l, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		defer l.Close()
		go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="cbill_test.bin"`)
			f, err := os.Open(big)
			if err != nil {
				return
			}
			defer f.Close()
			for b := make([]byte, 1<<20); ; time.Sleep(20 * time.Millisecond) { // 四五十 MB 一秒
				n, _ := f.Read(b)
				if n == 0 {
					return
				} else if _, err := w.Write(b[:n]); err != nil {
					return
				}
			}
		}))
		url = "http://" + l.Addr().String() + "/cbill_test.bin"
	}
	time.Sleep(12 * time.Second) // 原料的账先记完
	list := append([]writing{
		{"cp 一个大文件", `cp "$BIG" a.bin`, "复制 copying", false},
		{"cp 慢慢写", `for i in 1 2 3 4 5 6 7 8; do cat "$BIG" >> a.bin; [ $i = 3 ] && rm a.bin; sleep 1; done`, "命令行 Command", false},
		{"dd", `dd if=/dev/urandom of=a.bin bs=1000000 count=900 2>/dev/null`, "复制 copying", true},
		{"curl 从网上下载", `curl -s -o a.bin "$URL"`, "下载 download", true},
		{"打包再解压", `tar -cf /tmp/cbill_test.tar -C "$(dirname "$BIG")" big.bin; for i in 1 2 3 4; do mkdir $i; tar -C $i -xf /tmp/cbill_test.tar; done; rm /tmp/cbill_test.tar`, "压缩 compressing 命令行 Command", false},
		{"Python 脚本", `python3 -c "
import os,time
f=open('a.bin','wb')
for i in range(60): f.write(os.urandom(8000000)); time.sleep(.1)
"`, "Python", true},
	}, moreWriting(url)...)
	since := func() map[gkey]int64 {
		m := map[gkey]int64{}
		a.do(func() {
			for _, d := range a.eng.B.Days {
				for g, v := range d.G {
					m[g] += v
				}
			}
		})
		return m
	}
	good, blind := 0, 0
	for _, w := range list {
		d := filepath.Join(box, w.name)
		os.MkdirAll(d, 0o755)
		time.Sleep(3 * time.Second)
		was, t0 := since(), time.Now()
		c := exec.Command("/bin/bash", "-c", w.line)
		c.Dir, c.Env = d, append(os.Environ(), "BIG="+big, "URL="+url)
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		var out strings.Builder
		c.Stdout, c.Stderr, c.WaitDelay = &out, &out, time.Second
		err := c.Start()
		stop := time.AfterFunc(90*time.Second, func() { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
		if err == nil {
			err = c.Wait()
		}
		stop.Stop()
		took := time.Since(t0)
		if err != nil {
			fmt.Printf("    %s：没跑成 %v %s\n", w.name, err, cutAt(out.String(), 200))
		}
		time.Sleep(14 * time.Second)
		by := map[string]int64{}
		for g, v := range since() {
			if v -= was[g]; v > 5<<20 && (strings.HasPrefix(g.bucket, `~\cbill_test\`+w.name) || strings.HasPrefix(g.bucket, `~\Downloads\`)) {
				by[g.who] += v
			}
		}
		var say []string
		wrong, right := false, false
		for who, v := range by {
			say = append(say, Program(who)+" "+Plain(v))
			ok := false
			for _, k := range strings.Fields(w.want) {
				ok = ok || strings.Contains(Program(who), k)
			}
			right = right || ok
			wrong = wrong || !ok && who != whoUnknown
		}
		sort.Strings(say)
		if right {
			good++
		} else {
			blind++
		}
		x.check(!wrong && (right || !w.must), "是谁写的：%s（%.1f 秒）→ %s", w.name, took.Seconds(), strings.Join(say, "，"))
	}
	for _, p := range []string{"cbill_test.bin", "cbill_test (1).bin", "cbill_test-1.bin", "cbill_test-2.bin", "cbill_test.bin.download"} {
		os.RemoveAll(filepath.Join(homeDir(), "Downloads", p))
	}
	x.unknownShare(a)
	fmt.Printf("    %d 种写法里认出来 %d 种，说不准 %d 种\n", good+blind, good, blind)
	a.glance.mu.Lock()
	n, spent := a.glance.looks, a.glance.spent
	a.glance.mu.Unlock()
	fmt.Printf("    看每个程序写了多少：%d 眼，一眼 %.2f 毫秒，占账本运行时间的 %.3f%%\n", n, spent.Seconds()*1000/float64(max(1, n)), 100*spent.Seconds()/time.Since(a.start).Seconds())
}

func cutAt(s string, n int) string { return s[:min(len(s), n)] }

// 整个自测期间，账上有多少说不出是谁写的；按 0.12 的老办法又是多少
func (x *exam) unknownShare(a *App) {
	var all, now, before int64
	top := map[string]int64{}
	a.do(func() {
		for _, d := range a.eng.B.Days {
			for g, v := range d.G {
				v = abs(v)
				all += v
				if g.who == whoUnknown {
					now += v
					top[g.bucket] += v
				}
				n, _, at := ownerOf(strings.Split(strings.TrimSuffix(g.bucket, `\`), `\`))
				_, known := whose(n)
				if g.who != whoSelf && g.who != "C 盘账本" && (at == 0 || !known) {
					before += v
				}
			}
		}
	})
	fmt.Printf("    说不出是谁的：现在 %.0f%%，按老办法 %.0f%%（一共 %s）\n", 100*float64(now)/float64(max(1, all)), 100*float64(before)/float64(max(1, all)), Plain(all))
	var l []string
	for k := range top {
		l = append(l, k)
	}
	sort.Slice(l, func(i, j int) bool { return top[l[i]] > top[l[j]] })
	for _, k := range l[:min(12, len(l))] {
		fmt.Printf("      还说不出的：%10s  %s\n", Plain(top[k]), k)
	}
}
