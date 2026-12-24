package main

import (
	"encoding/json"
	"net/http"
)

// 搬到别的盘的网页接口

func (w *Web) moveRoutes(m *http.ServeMux) {
	v := w.mover
	if v == nil {
		return
	}
	m.HandleFunc("GET /api/move/drives", func(rw http.ResponseWriter, r *http.Request) { reply(rw, v.Drives()) })
	m.HandleFunc("GET /api/move/state", func(rw http.ResponseWriter, r *http.Request) { reply(rw, v.State()) })
	m.HandleFunc("GET /api/move/list", func(rw http.ResponseWriter, r *http.Request) { reply(rw, v.List()) })
	type ask struct{ Path, Drive, ID string }
	act := func(name string, f func(ask) (any, error)) {
		m.HandleFunc("POST /api/move/"+name, func(rw http.ResponseWriter, r *http.Request) {
			var in ask
			if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<17)).Decode(&in) != nil {
				http.Error(rw, tr("请求不对"), 400)
				return
			}
			out, err := f(in)
			if err != nil {
				http.Error(rw, err.Error(), 409)
				return
			}
			reply(rw, out)
		})
	}
	act("check", func(a ask) (any, error) { return v.Check(a.Path, a.Drive), nil })
	act("start", func(a ask) (any, error) { return after(v, v.Start(a.Path, a.Drive)) })
	act("back", func(a ask) (any, error) { return after(v, v.Back(a.ID)) })
	act("cancel", func(ask) (any, error) { v.Cancel(); return v.State(), nil })
	act("forget", func(a ask) (any, error) { err := v.Forget(a.ID); return v.List(), err }) // 从列表里去掉一条，不动文件
}

func after(v *Mover, err error) (any, error) { return v.State(), err }
