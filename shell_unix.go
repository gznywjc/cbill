//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// 桌面操作在 Mac 和 Linux 上共同的部分。各自的在 shell_darwin.go、shell_linux.go

type unixShell struct {
	home string // 系统自己的写法
	mu   sync.Mutex
	soft map[string]Soft // 上次列出的软件，取图标时用
}

func newShell() *unixShell { return &unixShell{home: homeDir(), soft: map[string]Soft{}} }

func (s *unixShell) Home() string { return inner(s.home) }

func dirThere(p string) bool { fi, err := os.Lstat(p); return err == nil && fi.IsDir() }

func (s *unixShell) Folders() (out []Folder) {
	for _, f := range knownDirs(s.home) {
		if dirThere(f.Path) && f.Path != s.home {
			out = append(out, Folder{f.Name, inner(f.Path)})
		}
	}
	return
}

func (s *unixShell) DataRoots() (out []string) {
	for _, p := range dataRoots(s.home) {
		if dirThere(p) && !hidden(p) {
			out = append(out, inner(p))
		}
	}
	return
}

func (s *unixShell) ChatDirs() []string { return nil }

func (s *unixShell) Read(dir string) ([]Node, error) {
	d := outer(dir)
	if hidden(d) {
		return nil, errors.New(tr("没有权限"))
	}
	l, err := os.ReadDir(d)
	out := make([]Node, 0, len(l))
	for _, e := range l {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		n := Node{Name: innerName(e.Name()), Dir: fi.IsDir(), Mod: fi.ModTime()}
		st, _ := fi.Sys().(*syscall.Stat_t)
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			n.Link = true
			if t, err := os.Stat(under(d, e.Name())); err == nil {
				n.Dir = t.IsDir()
			}
		case n.Dir:
			n.Link = st != nil && !ourDisk(uint64(st.Dev)) || skipDir(under(d, e.Name())) // 别的盘接在这里，或是系统虚拟出来的
		case fi.Mode().IsRegular():
			n.Size, n.Exact = sizeOnDisk(fi), fi.Size()
			if st != nil && st.Nlink > 1 {
				n.ID = st.Ino
			}
		}
		out = append(out, n)
	}
	if len(out) == 0 && err != nil {
		return nil, err
	}
	return out, nil
}

func (s *unixShell) Real(path string) (Node, error) {
	p := outer(path)
	fi, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return Node{}, errors.New(tr("已经不在了"))
		}
		return Node{}, errors.New(tr("打不开"))
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return Node{}, errors.New(tr("这是指向别处的入口，没有动"))
	}
	if up, err := filepath.EvalSymlinks(filepath.Dir(p)); err != nil || up != filepath.Dir(p) {
		return Node{}, errors.New(tr("它实际在别的地方，没有动"))
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !ourDisk(uint64(st.Dev)) || skipDir(p) {
		return Node{}, errors.New(tr("它实际在别的地方，没有动"))
	}
	if fi.IsDir() && holdsMount(p) {
		return Node{}, errors.New(tr("里面接着别的磁盘或网盘，先断开它再删"))
	}
	n := Node{Name: base(path), Dir: fi.IsDir(), Mod: fi.ModTime()}
	if !n.Dir {
		n.Size = sizeOnDisk(fi)
	}
	return n, nil
}

// p 或者它里面，是不是接着别的磁盘、网盘。整个删下去会一直删到那边去；挪进回收站也一样，等清空的时候再删过去
func holdsMount(p string) bool {
	for _, m := range mountPoints() {
		if m == p || strings.HasPrefix(m, p+"/") {
			return true
		}
	}
	return false
}

// 清空回收站里的一个文件夹
func emptyDir(d string, keep func(name string) bool) (c CleanResult) {
	touch(d)
	l, _ := os.ReadDir(d)
	for _, e := range l {
		p := under(d, e.Name())
		if keep(e.Name()) {
			continue
		}
		n, _ := treeSize(p)
		if holdsMount(p) || os.RemoveAll(p) != nil {
			c.Skipped++
			continue
		}
		c.Freed += n
		c.Files++
	}
	return
}

var verTail = regexp.MustCompile(`(?i)[\s_-]*(v?\d+([._]\d+)*|x86[_-]64|x64|amd64|arm64|aarch64|universal|intel|apple|silicon|mac(os)?|osx|darwin|linux|installer|setup|latest|stable|release|current|all|64|bit)\b`)

// 安装包是哪个软件的：看它自己的文件名，去掉版本号
func (s *unixShell) Product(path string) (string, bool) {
	e := ext(path)
	if class(base(path)) != "installer" {
		return "", false
	}
	n := strings.TrimSuffix(base(path), path[len(path)-len(e):])
	if i := strings.IndexByte(n, '('); i > 0 {
		n = n[:i]
	}
	n = strings.Trim(verTail.ReplaceAllString(n, " "), " ._-")
	if len([]rune(n)) < 2 || len([]rune(n)) > 60 {
		return "", true
	}
	return n, true
}

func (s *unixShell) Erase(path string) (r CleanResult) {
	if _, err := s.Real(path); err != nil {
		r.Note = err.Error()
		return
	}
	p := outer(path)
	touch(filepath.Dir(p))
	touch(p)
	before, _ := treeSize(p)
	if err := os.RemoveAll(p); err != nil { // Go 的实现一层一层按文件夹句柄删，不跟着链接走
		left, n := treeSize(p)
		r.Freed, r.Skipped = before-left, max(1, n)
		return
	}
	r.Freed, r.Files = before, 1
	return
}

// 一样东西连同里面，占多大、几个文件
func treeSize(p string) (size int64, files int) {
	fi, err := os.Lstat(p)
	if err != nil {
		return
	}
	if !fi.IsDir() {
		if fi.Mode().IsRegular() {
			return sizeOnDisk(fi), 1
		}
		return 0, 1
	}
	for line := []string{p}; len(line) > 0; {
		d := line[len(line)-1]
		line = line[:len(line)-1]
		l, err := readDir(d)
		if err != nil {
			continue
		}
		size += l.Size
		files += l.Files
		for _, s := range l.Dirs {
			line = append(line, under(d, s.Name))
		}
	}
	return
}

func (s *unixShell) keep(l []Soft) []Soft {
	sort.SliceStable(l, func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) })
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.soft)
	for _, x := range l {
		s.soft[x.ID] = x
	}
	return l
}

func (s *unixShell) known(id string) (Soft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.soft[id]
	return x, ok
}

// 运行一个系统自带的命令，只等这么久
func ask(wait time.Duration, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	var b strings.Builder
	c.Stdout = &b
	var e strings.Builder
	c.Stderr = &e
	if err := c.Start(); err != nil {
		return "", err
	}
	t := time.AfterFunc(wait, func() { c.Process.Kill() })
	err := c.Wait()
	t.Stop()
	if err != nil {
		if x := strings.TrimSpace(e.String()); x != "" {
			err = &failed{lastLine(x), err}
		}
	}
	return b.String(), err
}

type failed struct {
	say string
	err error
}

func (f *failed) Error() string { return f.say }
func (f *failed) Unwrap() error { return f.err }

func lastLine(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return l[len(l)-1]
}
