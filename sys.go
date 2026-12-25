package main

import (
	"encoding/json"
	"strings"
	"sync"
)

// 三个系统共用一套代码。
//
// 里面的路径一律按 Windows 的写法：C:\Users\me\Library。在 Mac 和 Linux 上，“C:\”就是整块硬盘的最外层“/”，
// 只在跟系统打交道的地方换过去（outer），从系统拿回来时再换回来（inner），显示给人看时也换成它本来的样子（showPath）。
// 这样归类、说明、清理、删除的规矩只写一遍。

const (
	onWindows = "windows"
	onMac     = "mac"
	onLinux   = "linux"
)

var sysKind = onWindows // 演示和测试默认也按 Windows；Mac 和 Linux 的 main 会改掉

func posix() bool { return sysKind != onWindows }

var ownHome []string // 你的用户文件夹，拆成一层一层的；Mac 和 Linux 才用

// 文件名里真有反斜杠的（只有 Mac 和 Linux 允许），先换成这个字
const slashInName = "\uf05c"

func inner(p string) string {
	p = strings.ReplaceAll(strings.ReplaceAll(p, `\`, slashInName), "/", `\`)
	if !strings.HasPrefix(p, `\`) {
		p = `\` + p
	}
	return "C:" + p
}

func innerName(n string) string { return strings.ReplaceAll(n, `\`, slashInName) }

func outer(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		p = p[2:]
	}
	if p == "" {
		return "/"
	}
	return strings.ReplaceAll(strings.ReplaceAll(p, `\`, "/"), slashInName, `\`)
}

// 一段给人看的话里的位置，换成这个系统的写法
func showPath(s string) string {
	if !posix() {
		return s
	}
	s = strings.ReplaceAll(s, `C:\`, "/")
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, "/"), slashInName, `\`)
}

// ---------- 说法 ----------

// 同一句话，在 Mac 和 Linux 上要换个说法：没有 C 盘，回收站在 Mac 上叫废纸篓。
// whole 是整句都要改的，parts 是句子里的几个词
type wording struct {
	wholeZh, wholeEn map[string]string // 键都是中文原句
	zh, en           *strings.Replacer
	mu               sync.RWMutex
	memo             [2]map[string]string
}

var say *wording // 空着就是照原样说

func (w *wording) of(key, text string, en bool) string {
	i := 0
	if en {
		i = 1
	}
	w.mu.RLock()
	s, ok := w.memo[i][key]
	w.mu.RUnlock()
	if ok {
		return s
	}
	s = w.change(key, text, en)
	w.mu.Lock()
	if w.memo[i] == nil || len(w.memo[i]) > 4000 {
		w.memo[i] = map[string]string{}
	}
	w.memo[i][key] = s
	w.mu.Unlock()
	return s
}

func (w *wording) change(key, text string, en bool) string {
	if en {
		if s, ok := w.wholeEn[key]; ok {
			return s
		}
		return w.en.Replace(text)
	}
	if s, ok := w.wholeZh[key]; ok {
		return s
	}
	return w.zh.Replace(text)
}

// 整个页面也过一遍。显示英文时页面里的中文是查表用的，不能动，只改表里的英文
func (w *wording) page(page, table string, en bool) (string, string) {
	if en {
		m := map[string]string{}
		if json.Unmarshal([]byte(table), &m) != nil {
			return page, table
		}
		for k, v := range m {
			m[k] = w.change(k, v, true)
		}
		b, _ := json.Marshal(m)
		return page, string(b)
	}
	for k, v := range w.wholeZh {
		page = strings.ReplaceAll(page, `'`+k+`'`, `'`+v+`'`)
		page = strings.ReplaceAll(page, `>`+k+`<`, `>`+v+`<`)
	}
	return w.zh.Replace(page), table
}

// 整段英文，不经过对照表的
func sayEnglish(s string) string {
	if say != nil {
		return say.en.Replace(s)
	}
	return s
}
