package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// 安装和卸载这个软件自己

type SetupState struct {
	Can       bool   `json:"can"`               // 这个系统上能不能安装
	Installed bool   `json:"installed"`         // 已经装过
	Here      bool   `json:"here"`              // 现在跑的就是装好的那一份
	Path      string `json:"path,omitempty"`    // 装在哪
	Version   string `json:"version,omitempty"` // 装好的那一份的版本
}

type Setup interface {
	State() SetupState
	Install(desktop bool) error // 装到固定位置，建开始菜单入口；desktop 为真时也放桌面图标
	Remove(keep bool) error     // 卸载；keep 为真时保留账本
}

// 开机启动是以管理员身份运行的，指向的程序必须放在普通程序改不了的地方。
// 还没安装就要打开它时，返回这个；界面看到 428 就来问要不要先安装
var errInstallFirst = errors.New("开机自动开始记，要先装到电脑上")

func (w *Web) setupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/setup", func(rw http.ResponseWriter, r *http.Request) {
		if w.setup == nil {
			reply(rw, SetupState{})
			return
		}
		reply(rw, w.setup.State())
	})
	act := func(path string, f func(desktop, auto, keep bool) error) {
		m.HandleFunc("POST "+path, func(rw http.ResponseWriter, r *http.Request) {
			var in struct{ Desktop, Auto, Keep bool }
			if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 256)).Decode(&in) != nil {
				http.Error(rw, tr("请求不对"), 400)
				return
			}
			if w.setup == nil || !w.setup.State().Can {
				http.Error(rw, tr("这里装不了"), 409)
				return
			}
			if err := f(in.Desktop, in.Auto, in.Keep); err != nil {
				http.Error(rw, err.Error(), 409)
				return
			}
			reply(rw, true)
		})
	}
	act("/api/setup/install", func(desktop, auto, _ bool) error {
		if w.mover.Busy() { // 装好以后要换成另一份程序来跑
			return errors.New(tr("正在搬东西，等搬完再装"))
		}
		if s, ok := w.setup.(interface{ InstallAuto(desktop bool) error }); ok && auto { // 顺便打开开机启动
			return s.InstallAuto(desktop)
		}
		return w.setup.Install(desktop)
	})
	act("/api/setup/remove", func(_, _, keep bool) error {
		if w.mover.Busy() {
			return errors.New(tr("正在搬东西，等搬完再卸载"))
		}
		return w.setup.Remove(keep)
	})
}

// 比较两个版本号：a 新为正，一样为 0，a 旧为负。"0.10.0" 比 "0.9.5" 新，"1.0-beta" 比 "1.0" 旧
func compareVersion(a, b string) int {
	an, at := splitVersion(a)
	bn, bt := splitVersion(b)
	for i := 0; i < max(len(an), len(bn)); i++ {
		var x, y int
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if x != y {
			return x - y
		}
	}
	switch {
	case at == bt:
		return 0
	case at == "": // 正式版比同一个号的试用版新
		return 1
	case bt == "":
		return -1
	}
	return strings.Compare(at, bt)
}

func splitVersion(s string) (nums []int, tail string) {
	s, tail, _ = strings.Cut(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "v"), "-")
	for _, p := range strings.Split(s, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			break
		}
		nums = append(nums, n)
	}
	return
}

// 双击了一份程序，而电脑上已经装着一份：该怎么办
const (
	runThis    = iota // 照常运行这一份
	runOther          // 打开装好的那一份
	upgradeOne        // 先用这一份把装好的换掉，再打开
)

func whichToRun(mine string, s SetupState) int {
	switch {
	case !s.Can || !s.Installed || s.Here:
		return runThis
	case compareVersion(mine, s.Version) > 0:
		return upgradeOne
	}
	return runOther
}

// 计划任务要运行哪个程序。系统存的是一份 XML
func taskCommand(xml string) string {
	_, s, ok := strings.Cut(xml, "<Command>")
	if !ok {
		return ""
	}
	s, _, ok = strings.Cut(s, "</Command>")
	if !ok {
		return ""
	}
	s = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&#34;", `"`, "&#39;", "'", "&amp;", "&").Replace(s)
	return strings.Trim(strings.TrimSpace(s), `"`)
}
