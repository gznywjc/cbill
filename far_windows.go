package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// 和 Windows 外壳打交道的活（图标、回收站、应用名单、安装包的名字、卸载）交给另一个进程做。
// 外壳会把网盘、压缩软件装的扩展一起带进来，进来了就一直占着内存；放在单独的进程里，用完整个退出，全部还回去，
// 它们出了毛病也碰不到记账。
//
// 只认自己启动的那一个，用匿名管道说话，别的程序插不进来。它拿不到比原来更多的权限，做的事也和原来一模一样。

type farAsk struct {
	N         int
	Do        string
	En        bool // 用英文说话
	Path, Bin string
	Soft      *farSoft
}

type farReply struct {
	N     int
	Err   string
	Moved Moved
	Name  string
	Setup bool
	PNG   []byte
	Softs []farSoft
}

// 卸载命令这些不给界面看的，两个进程之间要传
type farSoft struct {
	Soft
	Cmd, Key, Pic string
	User          bool
	Rough         int64
}

func packSoft(x Soft) farSoft { return farSoft{x, x.cmd, x.key, x.icon, x.user, x.guess} }

func (f farSoft) open() Soft {
	x := f.Soft
	x.cmd, x.key, x.icon, x.user, x.guess = f.Cmd, f.Key, f.Pic, f.User, f.Rough
	return x
}

func (r farReply) err() error {
	if r.Err == "" {
		return nil
	}
	return errors.New(r.Err)
}

type farShell struct {
	mu   sync.Mutex
	now  *farProc      // 正在跑的那个；空着表示没在跑
	hold time.Duration // 闲多久就让它退出
}

type farProc struct {
	in   io.WriteCloser
	wait map[int]chan farReply
	n    int
	last time.Time
}

func newFar() *farShell { return &farShell{hold: time.Minute} }

// 返回 false 表示帮手没起来，由自己来做；起来以后又断了的，算没做成，不能再做一遍
func (f *farShell) call(a farAsk) (farReply, bool) {
	if f == nil {
		return farReply{}, false
	}
	ch := make(chan farReply, 1)
	f.mu.Lock()
	if f.now == nil && f.start() != nil {
		f.mu.Unlock()
		return farReply{}, false
	}
	p := f.now
	p.n++
	a.N, a.En, p.last = p.n, english.Load(), time.Now()
	p.wait[a.N] = ch
	b, _ := json.Marshal(a)
	p.in.Write(append(b, '\n')) // 写不进去，说明它刚出了毛病，下面会收到断开的消息
	f.mu.Unlock()
	return <-ch, true
}

func (f *farShell) start() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, "-shell")
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	out, err := c.StdoutPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		in.Close()
		return err
	}
	p := &farProc{in: in, wait: map[int]chan farReply{}, last: time.Now()}
	f.now = p
	go func() {
		d := json.NewDecoder(bufio.NewReader(out))
		for {
			var r farReply
			if d.Decode(&r) != nil {
				break
			}
			f.mu.Lock()
			ch := p.wait[r.N]
			delete(p.wait, r.N)
			p.last = time.Now()
			f.mu.Unlock()
			if ch != nil {
				ch <- r
			}
		}
		f.mu.Lock() // 断了：还在等的都算没做成
		if f.now == p {
			f.now = nil
		}
		for n, ch := range p.wait {
			delete(p.wait, n)
			ch <- farReply{Err: tr("没有做完，请再试一次")}
		}
		f.mu.Unlock()
		in.Close()
		c.Wait()
	}()
	go func() {
		for f.alive(p) {
			time.Sleep(f.hold / 4)
			f.rest(p, f.hold)
		}
	}()
	return nil
}

func (f *farShell) alive(p *farProc) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now == p
}

// 闲够了就让它走：它读到结尾会自己退出。之后再要用，另起一个
func (f *farShell) rest(p *farProc, hold time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p != nil && f.now == p && len(p.wait) == 0 && time.Since(p.last) >= hold {
		f.now = nil
		p.in.Close()
	}
}

// 窗口关了，马上让它走，不等到时间
func (f *farShell) quit() {
	if f != nil {
		f.mu.Lock()
		p := f.now
		f.mu.Unlock()
		f.rest(p, 0)
	}
}

// ---------- 帮手那边 ----------

func runShell() { serveShell(os.Stdin, os.Stdout, newWinShell()) }

func serveShell(in io.Reader, out io.Writer, sh *winShell) {
	var mu sync.Mutex
	var busy sync.WaitGroup // 正在搬进回收站的，要搬完才能走
	var list sync.Once
	var pics sync.Mutex // 图标一张一张取，免得几十个线程一起挤进外壳
	d := json.NewDecoder(bufio.NewReader(in))
	for {
		var a farAsk
		if d.Decode(&a) != nil {
			break
		}
		english.Store(a.En)
		if a.Do == "recycle" || a.Do == "restore" {
			busy.Add(1)
		}
		go func() {
			r := farReply{N: a.N}
			fail := func(err error) {
				if err != nil {
					r.Err = err.Error()
				}
			}
			switch a.Do {
			case "recycle":
				var err error
				r.Moved, err = sh.Recycle(a.Path)
				fail(err)
			case "restore":
				fail(sh.Restore(Moved{From: a.Path, Bin: a.Bin}))
			case "product":
				r.Name, r.Setup = sh.Product(a.Path)
			case "icon":
				pics.Lock()
				defer pics.Unlock()
				if strings.HasPrefix(a.Path, "a:") { // 上一个帮手列过名单，这一个还没有
					list.Do(func() {
						sh.mu.Lock()
						n := len(sh.soft)
						sh.mu.Unlock()
						if n == 0 {
							sh.Apps()
						}
					})
				}
				r.PNG = sh.Icon(a.Path)
			case "apps":
				for _, x := range sh.Apps() {
					r.Softs = append(r.Softs, packSoft(x))
				}
			case "uninstall":
				if a.Soft != nil {
					fail(sh.Uninstall(a.Soft.open()))
				}
			}
			b, _ := json.Marshal(r)
			mu.Lock()
			out.Write(append(b, '\n'))
			mu.Unlock()
			if a.Do == "recycle" || a.Do == "restore" {
				busy.Done()
			}
		}()
	}
	busy.Wait()
}
