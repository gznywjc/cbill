package main

import "net/http"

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

func (w *Web) setupRoutes(m *http.ServeMux) {}
