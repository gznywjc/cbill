package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func newTestTrace() *Trace {
	return &Trace{attr: NewAttr(), procs: map[uint32]proc{}, ended: map[uint32]time.Time{}}
}

// 真的启动一个命令行，看能不能说出是谁启动的
func TestAskSystem(t *testing.T) {
	me, _ := os.Executable()
	c := exec.Command("cmd.exe", "/c", "echo", "机密 参数", "&", "pause")
	in, _ := c.StdinPipe()
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { in.Close(); c.Process.Kill(); c.Wait() }()
	pid := uint32(c.Process.Pid)
	name, line, up, ok := ask(pid)
	if ntdll.NewProc("wine_get_version").Find() == nil { // Wine 不提供命令行
		line = "机密 参数"
	}
	if !ok || !strings.EqualFold(name, "cmd.exe") || up != uint32(os.Getpid()) || !strings.Contains(line, "机密 参数") {
		t.Fatal(name, line, up, ok)
	}
	want := "cmd.exe:" + filepath.Base(me)
	// 启动事件没赶上：从系统问来；启动前就开着的：从名单里来
	for _, how := range []func(*Trace){func(*Trace) {}, func(x *Trace) { x.listProcs() }, func(x *Trace) { x.listProcs(); x.learn(pid, up, "cmd.exe", "", 0) }} {
		tr := newTestTrace()
		how(tr)
		if len(tr.procs) == 0 {
			tr.learn(uint32(os.Getpid()), 0, filepath.Base(me), "", 0)
		}
		if g := tr.who(pid); !strings.EqualFold(g, want) {
			t.Error(g, "应为", want)
		}
		if g := tr.who(pid); !strings.EqualFold(g, want) || tr.procs[pid].key == "" {
			t.Error("没记住", g)
		}
	}
	if !older(uint32(os.Getpid()), pid) || older(pid, uint32(os.Getpid())) || older(4000001, pid) {
		t.Error("启动先后")
	}
}

func TestUnicodeIn(t *testing.T) {
	b := make([]uint64, 8)
	raw := w16("svchost -s x")
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&b[2])), 48), raw)
	b[0], b[1] = uint64(len(raw)-2), uint64(uintptr(unsafe.Pointer(&b[2])))
	if g := unicodeIn(b); g != "svchost -s x" {
		t.Error(g)
	}
	for _, bad := range []uint64{0, 1 << 40, uint64(uintptr(unsafe.Pointer(&b[7])))} { // 地址不对时不能越界
		if b[1] = bad; unicodeIn(b) != "" {
			t.Error(bad)
		}
	}
}

func TestLearnFromManySources(t *testing.T) {
	const web = `"C:\x\msedgewebview2.exe" --type=renderer --webview-exe-name=WXWork.exe`
	const pid = 4000001
	tr := newTestTrace()
	tr.attr.Name = tr.name
	// 只来了名字、还没来命令行，程序已经退出：先占个位，入账时再问
	tr.learn(pid, 4000000, "msedgewebview2.exe", "", 0)
	tr.attr.Wrote(`C:\a`, tr.who(pid), prWrite, time.Now())
	tr.learn(pid, 4000000, "msedgewebview2", web, 1)
	if g := tr.attr.Find([]string{`C:\a`}, false); g != "WXWork.exe" {
		t.Error(g)
	}
	// 顺序反过来，后到的名字不能把结果冲掉
	tr = newTestTrace()
	tr.learn(pid, 4000000, "msedgewebview2.exe", web, 1)
	tr.learn(pid, 4000000, "msedgewebview2.exe", "", 0)
	if g := tr.who(pid); g != "WXWork.exe" {
		t.Error(g)
	}
	// 编号给了另一个网页进程，不能还算到原来的软件头上
	tr.exited(pid, time.Now().Add(-10*time.Second))
	tr.learn(pid, 4000000, "msedgewebview2.exe", strings.Replace(web, "WXWork", "Teams", 1), 1)
	if g := tr.who(pid); g != "Teams.exe" {
		t.Error(g)
	}
	// 命令行始终没来：几次之后就不再问，按原来的名字记
	tr = newTestTrace()
	tr.learn(pid, 0, "svchost.exe", "", 0)
	for i := 0; i < 5; i++ {
		tr.who(pid)
	}
	if g := tr.who(pid); g != "svchost.exe" || tr.name(pidPrefix+"4000001") != "svchost.exe" {
		t.Error(g)
	}
}

func TestServices(t *testing.T) {
	t.Log(titleOf("eventlog"), titleOf("没有这个服务"))
	tr := newTestTrace()
	tr.listProcs()
	n := 0
	for pid, p := range tr.procs {
		if strings.EqualFold(p.name, "svchost.exe") || strings.EqualFold(p.name, "services.exe") {
			n++
			t.Log(p.name, servicesIn(pid), Program(tr.who(pid)))
		}
	}
}
