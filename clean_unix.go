//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// 安全删除，规矩和 Windows 那边一样：
//   1. 只在规则写明的文件夹里动手，先确认它没有被转接到别处
//   2. 不跟随任何链接，链接指向的东西一律不碰
//   3. 从打开的文件夹往下删（os.Root），中途被人调包也删不到外面去

type unixCleaner struct{}

func expand(p string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(p, "%HOME%", homeDir()), "%USERPROFILE%", homeDir()), `\`, "/")
}

// 带 * 的那一层，逐个看实际有哪些文件夹
func spread(p string) []string { return spreadFrom(p, 0) }

// 前 at 个字是已经认准的真名字：名字里自己就带 * 的，不能再当成“随便什么”
func spreadFrom(p string, at int) []string {
	i := strings.IndexByte(p[at:], '*')
	if i < 0 {
		return []string{p}
	}
	i += at
	from, to := strings.LastIndexByte(p[:i], '/'), strings.IndexByte(p[i:], '/')
	if to < 0 {
		to = len(p) - i
	}
	if from < 3 {
		return nil
	}
	l, _ := os.ReadDir(p[:from])
	var out []string
	for _, d := range l {
		if d.IsDir() && wild(p[from+1:i+to], d.Name()) {
			out = append(out, spreadFrom(p[:from+1]+d.Name()+p[i+to:], from+1+len(d.Name()))...)
		}
	}
	return out
}

func safeRoot(p string) bool {
	if in, ok := strings.CutPrefix(p, homeDir()+"/"); !ok || !strings.Contains(in, "/") || hidden(p) { // 只清你自己文件夹里的，而且至少隔一层；系统的交给系统工具
		return false
	}
	fi, err := os.Lstat(p)
	if err != nil || !fi.IsDir() {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	real, err := filepath.EvalSymlinks(p)
	return ok && ourDisk(uint64(st.Dev)) && int(st.Uid) == os.Getuid() && err == nil && real == p && !holdsMount(p)
}

func rootsOf(r CleanRule) (out []string) {
	seen := map[string]bool{}
	for _, d := range r.Dirs {
		for _, p := range spread(expand(d)) {
			if !seen[p] && safeRoot(p) {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	if r.ID == "appcache" {
		out = appCaches(out)
	}
	return
}

// “软件的缓存”是一整类：去掉系统自己的、重新弄很费时间的、别的规则已经单独列出来的，以及正开着的软件的
func appCaches(l []string) (out []string) {
	own := map[string]bool{}
	for _, r := range cleanRules {
		if r.ID != "appcache" {
			for _, d := range r.Dirs {
				own[strings.ToLower(expand(d))] = true
			}
		}
	}
	open := openApps()
	var take func(p string, deep bool)
	take = func(p string, deep bool) {
		n := strings.ToLower(filepath.Base(p))
		if own[strings.ToLower(p)] || cacheKeep(n) || open[n] || open[bareID(n)] {
			return
		}
		if deep && has(unixMakers, n) { // 公司名下还分好几个软件
			s, _ := os.ReadDir(p)
			for _, x := range s {
				if x.IsDir() {
					take(under(p, x.Name()), false)
				}
			}
			return
		}
		if s, _ := whose(n); open[strings.ToLower(s.zh)] || open[strings.ToLower(s.en)] {
			return
		}
		if safeRoot(p) {
			out = append(out, p)
		}
	}
	for _, p := range l {
		take(p, true)
	}
	return
}

func young(at time.Time, older time.Duration) bool {
	return older > 0 && at.After(time.Now().Add(-older))
}

func (unixCleaner) Busy(r CleanRule) string {
	if len(r.Procs) > 0 && running(r.Procs) != "" {
		return tr(r.App)
	}
	return ""
}

func (unixCleaner) Measure(r CleanRule, until time.Time) (sum int64, fuzzy string) {
	if r.Tool != "" {
		return toolSize(r)
	}
	n, late := 0, false
	alive := func() bool {
		if n++; n&255 == 0 && !late {
			late = time.Now().After(until)
		}
		return !late
	}
	for _, p := range rootsOf(r) {
		eachFile(p, r, func(dir string, fi os.FileInfo) bool {
			if !fi.IsDir() {
				sum += sizeOnDisk(fi)
			}
			return alive()
		})
	}
	if late {
		fuzzy = "more"
	}
	return
}

// 一个文件夹里这条规则能动的每一样东西。先文件后文件夹，f 返回 false 就停
func eachFile(dir string, r CleanRule, f func(dir string, fi os.FileInfo) bool) (whole, goOn bool) {
	whole = true
	l, err := os.ReadDir(dir)
	if err != nil {
		return false, true
	}
	for _, e := range l {
		fi, err := e.Info()
		if err != nil || r.keeps(e.Name()) {
			whole = false
			continue
		}
		if fi.IsDir() {
			if st, ok := fi.Sys().(*syscall.Stat_t); !ok || !ourDisk(uint64(st.Dev)) {
				whole = false
				continue
			}
			w, g := eachFile(under(dir, e.Name()), r, f)
			if !g {
				return false, false
			}
			if !w || young(fi.ModTime(), r.Older) {
				whole = false
				continue
			}
		} else if young(fi.ModTime(), r.Older) {
			whole = false
			continue
		}
		if !f(dir, fi) {
			return false, false
		}
	}
	return whole, true
}

func (unixCleaner) Clean(r CleanRule) (c CleanResult) {
	if r.Tool != "" {
		return toolClean(r)
	}
	for _, p := range rootsOf(r) {
		root, err := os.OpenRoot(p)
		if err != nil {
			c.Skipped++
			continue
		}
		touch(p)
		eachFile(p, r, func(dir string, fi os.FileInfo) bool {
			rel, err := filepath.Rel(p, under(dir, fi.Name()))
			if err != nil {
				return true
			}
			size := int64(0)
			if fi.Mode().IsRegular() {
				size = sizeOnDisk(fi)
			}
			if root.Remove(rel) != nil {
				if !fi.IsDir() {
					c.Skipped++
				}
			} else if !fi.IsDir() {
				c.Freed += size
				c.Files++
			}
			return true
		})
		root.Close()
	}
	return
}
