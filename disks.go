package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// 不止一个盘的电脑：D 盘、E 盘也能各记一本账。只有 Windows 版有；Mac 和 Linux 上“C:\”就是整块硬盘，这里的都用不上。
// 只有一个盘时，界面和占用都和以前一样。

type DiskInfo struct {
	V     string `json:"v"`               // "D"
	ID    string `json:"id,omitempty"`    // 盘自己的编号。盘符会变，它不变
	Label string `json:"label,omitempty"` // 用户给盘起的名字
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
	On    bool   `json:"on"`             // 在记
	Gone  bool   `json:"gone,omitempty"` // 记过，现在不在电脑上
	Why   string `json:"why,omitempty"`  // 不能记的原因
}

// 能管好几个盘的才实现这个
type Disks interface {
	Disks() []DiskInfo // 含 C 盘，排第一个
	StateOf(v string, days int) State
	Track(v string) error    // 开始记这个盘
	Untrack(id string) error // 不记了，把它的记录删掉
}

// 同一句话，换个盘说。只用在写死的句子上：名字里带“C 盘”的东西不能跟着变
func sayDrive(s, v string) string {
	if v = strings.TrimSuffix(v, ":"); v == "C" || v == "" {
		return s
	}
	return strings.NewReplacer("C 盘", v+" 盘", "drive C", "drive "+v, "C: ", v+": ", "C:", v+":").Replace(s)
}

// 请求里说的是哪个盘；没说就是 C 盘
func driveIn(s string) string {
	if s = strings.ToUpper(strings.TrimSuffix(s, ":")); len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z' && !posix() {
		return s + ":"
	}
	return "C:"
}

func driveParam(r *http.Request) string { return driveIn(r.URL.Query().Get("drive")) }

func (w *Web) state(v string, days int) State {
	h, ok := w.host.(Disks)
	if !ok {
		return w.host.State(days)
	}
	var s State
	if v == "C:" {
		s = w.host.State(days)
	} else {
		s = h.StateOf(v, days)
		s.Drive = v[:1]
	}
	if l := h.Disks(); len(l) > 1 {
		s.Disks = l
	}
	return s
}

func (w *Web) diskRoutes(m *http.ServeMux) {
	h, ok := w.host.(Disks)
	if !ok {
		return
	}
	act := func(path string, f func(drive, id string) error) {
		m.HandleFunc("POST /api/disk/"+path, func(rw http.ResponseWriter, r *http.Request) {
			var in struct{ Drive, ID string }
			if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&in) != nil {
				http.Error(rw, tr("请求不对"), 400)
				return
			}
			if err := f(in.Drive, in.ID); err != nil {
				http.Error(rw, err.Error(), 409)
				return
			}
			reply(rw, h.Disks())
		})
	}
	act("start", func(v, _ string) error { return h.Track(driveIn(v)) })
	act("stop", func(_, id string) error { return h.Untrack(id) })
}

// 别的盘上能一点就清的，只有属于它的那部分回收站。软件的缓存都在 C 盘，或者说不准，不动
func (w *Web) listOn(v string) []CleanItem {
	r := *ruleByID("recycle")
	r.At = v
	out := []CleanItem{}
	if n, _ := w.cleaner.Measure(r, soon()); n >= 1<<20 {
		out = append(out, CleanItem{ID: r.ID, Name: tr(r.Name), Note: tr(r.Note), Size: n, On: r.On})
	}
	return out
}
