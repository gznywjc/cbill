package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// 在 GitHub 的一次性机器上，把每条清理规则真的跑一遍（-clean-all）。那台机器用完就销毁，清掉什么都不要紧；
// 别的地方一律拒绝。
func cleanAll() {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		fmt.Println("只能在 GitHub 的一次性机器上跑")
		return
	}
	enablePrivileges("SeBackupPrivilege", "SeDebugPrivilege")
	services := func() string {
		var l []string
		for _, s := range []string{"bits", "wuauserv", "dosvc"} {
			out, _ := hidden("sc.exe", "query", s)
			state := "?"
			for _, x := range strings.Split(string(out), "\n") {
				if f := strings.Fields(x); len(f) > 3 && f[0] == "STATE" {
					state = f[3]
				}
			}
			l = append(l, s+" "+state)
		}
		return strings.Join(l, "，")
	}
	fmt.Println("服务：", services())
	c := winCleaner{}
	for _, r := range cleanRules {
		t := time.Now()
		n, fuzzy := c.Measure(r, t.Add(20*time.Second))
		if n < 1<<20 && fuzzy == "" {
			continue
		}
		t1 := time.Since(t)
		fmt.Printf("%s %s：开始\n", time.Now().Format("15:04:05"), r.ID)
		free0, _ := freeBytes(`C:\`)
		t = time.Now()
		x := c.Clean(r)
		t2 := time.Since(t)
		free1, _ := freeBytes(`C:\`)
		left, _ := c.Measure(r, time.Now().Add(20*time.Second))
		fmt.Printf("%-12s 量到 %s %s（%.1f 秒）；清了 %s，%d 个，跳过 %d（%.0f 秒）；C 盘多出 %s；还剩 %s；%s\n", r.ID, Plain(n), fuzzy, t1.Seconds(), Plain(x.Freed), x.Files, x.Skipped, t2.Seconds(), Plain(free1-free0), Plain(left), x.Note)
	}
	fmt.Println("服务：", services())
}
