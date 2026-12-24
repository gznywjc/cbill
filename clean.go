package main

import "time"

// 清理规则。只收录“删了会自动重新生成”的东西；聊天记录、草稿、模型、文档一律不在这里。
// 想加一条，请先确认：清掉以后，软件不需要任何人工操作就能恢复正常。

type CleanRule struct {
	ID    string
	Name  string
	Note  string        // 清掉以后会怎样
	Dirs  []string      // %LOCALAPPDATA% 等会展开
	Older time.Duration // 只清多久以前的；0 表示不限
	Unit  bool          // 以最外层文件夹为单位：里面有一个文件正在用，就整个不动
	On    bool          // 默认勾选
}

var cleanRules = []CleanRule{
	{"temp", "软件用过的临时文件", "只清三天前的，正在用的会跳过", []string{`%LOCALAPPDATA%\Temp`, `%SystemRoot%\Temp`}, 72 * time.Hour, true, true},
	{"pip", "装 Python 包时留下的安装包", "下次安装会重新下载", []string{`%LOCALAPPDATA%\pip\cache`}, 0, false, true},
	{"uv", "uv 留下的 Python 安装包", "下次安装会重新下载", []string{`%LOCALAPPDATA%\uv\cache`}, 0, false, true},
	{"npm", "npm 留下的安装包", "下次安装会重新下载", []string{`%LOCALAPPDATA%\npm-cache\_cacache`}, 0, false, true},
	{"dump", "软件崩溃时留下的记录", "没有影响", []string{`%LOCALAPPDATA%\CrashDumps`}, 0, false, true},
	{"shader", "显卡的画面加速文件", "下次进游戏会慢一会儿", []string{`%LOCALAPPDATA%\NVIDIA\DXCache`, `%LOCALAPPDATA%\NVIDIA\GLCache`, `%LOCALAPPDATA%\D3DSCache`}, 0, false, false},
	{"recycle", "回收站", "里面是你删掉的文件，清空后找不回来", nil, 0, false, false},
}

type CleanItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"`
	Size int64  `json:"size"`
	On   bool   `json:"on"`
	Dev  bool   `json:"dev,omitempty"`  // 只有写代码的人才会有的，界面上放后面
	Busy string `json:"busy,omitempty"` // 哪个软件正开着，要先关掉才能清
}

type CleanResult struct {
	Freed   int64
	Files   int
	Skipped int
	Note    string
}

// 平台相关的部分由各系统实现
type Cleaner interface {
	Measure(r CleanRule) int64
	Clean(r CleanRule) CleanResult
}
