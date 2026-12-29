package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 窗口里显示的内容从这里来，只在本机打开。
// 关掉窗口后，几分钟内这里也会停掉，后台只剩记账。

//go:embed ui/index.html
var page string

//go:embed ui/en.json
var pageEnglish string

func pageNow() string {
	s, table, en := page, pageEnglish, english.Load()
	if say != nil {
		s, table = say.page(s, table, en)
	}
	s = strings.Replace(s, `data-os="windows"`, `data-os="`+sysKind+`"`, 1)
	if !en {
		return s
	}
	s = strings.Replace(s, `<html lang="zh-CN"`, `<html lang="en"`, 1)
	return strings.Replace(s, "{/*EN*/}", strings.ReplaceAll(table, "</", `<\/`), 1)
}

type Self struct {
	CPU  float64 `json:"cpu"` // 占整台电脑的百分比
	Mem  int64   `json:"mem"`
	Up   int64   `json:"up"`
	Lost uint64  `json:"lost"`
}

type Place struct {
	What    string `json:"what"`
	Kind    string `json:"kind"`
	Verdict string `json:"v"`
	Advice  string `json:"advice"`
	Bucket  string `json:"b"`
	Size    int64  `json:"size"`
	Clean   string `json:"clean,omitempty"`
	Parts   []Part `json:"parts,omitempty"` // 由哪几个位置组成
}

type Job struct {
	Running bool   `json:"running"`
	Now     string `json:"now"`
	Freed   int64  `json:"freed"`
	Files   int    `json:"files"`
	Skipped int    `json:"skipped"`
	Done    int64  `json:"done"` // 完成时间
	Note    string `json:"note"`
}

type State struct {
	Phase  string      `json:"phase"` // scan 正在记期初余额；run 正常
	Files  int         `json:"files"`
	Free   int64       `json:"free"`
	Total  int64       `json:"total"`
	Since  int64       `json:"since"`
	Now    int64       `json:"now"`
	Self   Self        `json:"self"`
	Sheet  Sheet       `json:"sheet"`
	Events []LiveEvent `json:"events"`
	Series []Point     `json:"series"`
	Places []Place     `json:"places"`
	Job    Job         `json:"job"`
	Auto   bool        `json:"auto"`
	Look   string      `json:"look"`         // 外观：auto light dark
	Lang   string      `json:"lang"`         // 语言：auto zh en
	Notify bool        `json:"notify"`       // 有大变化时提醒
	Week   Week        `json:"week"`         // 最近七天的小结
	New    bool        `json:"new"`          // 还没看过第一次的体检结果
	Go     string      `json:"go,omitempty"` // 点了提醒进来的，直接去那一页
	Home   string      `json:"home"`
	Ver    string      `json:"ver"`
	Drive  string      `json:"drive,omitempty"` // 说的是哪个盘；空着是 C 盘
	Disks  []DiskInfo  `json:"disks,omitempty"` // 不止一个盘时才有
	Error  string      `json:"error,omitempty"`
	Shut   bool        `json:"shut,omitempty"`  // Mac：还没允许看整个硬盘，有些地方没算进来
	Part   string      `json:"part,omitempty"`  // Linux：没拿到权限，只看得到一部分变化。写的是原因
	Stuck  bool        `json:"stuck,omitempty"` // 而且允许了也没用
}

type LiveEvent struct {
	T     int64  `json:"t"`
	Delta int64  `json:"d"`
	Who   string `json:"who"`
	What  string `json:"what"`
}

type Host interface {
	State(days int) State
	SetAuto(on bool) error
	SetLook(look string)
	SetLang(lang string)
	SetNotify(on bool)
	Met() // 看过体检结果了
	Quit()
	Who(path string) []string // 最近是哪些程序在往这里写
}

type Web struct {
	host    Host
	cleaner Cleaner
	desk    *Desk
	mover   *Mover // 搬到别的盘；没有就不提供
	setup   Setup  // 安装和卸载；没有就不提供
	key     string // 窗口的钥匙
	once    string // 打开窗口时用的一次性钥匙，用过就作废
	mu      sync.Mutex
	ln      net.Listener
	last    time.Time
	job     Job
	items   []CleanItem
	itemsAt time.Time
	measure sync.Mutex
}

func NewWeb(h Host, c Cleaner, sh Shell, ai *AI) *Web {
	d := NewDesk(sh)
	d.ai, d.who = ai, h.Who
	return &Web{host: h, cleaner: c, desk: d, key: secret()}
}

func secret() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Open 需要时才开始监听，返回带一次性钥匙的地址
func (w *Web) Open(addr string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last = time.Now()
	if w.ln == nil {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return "", err
		}
		w.ln = ln
		srv := &http.Server{Handler: w.guard(ln.Addr().String()), ReadHeaderTimeout: 5 * time.Second}
		go srv.Serve(ln)
		go func() {
			for {
				time.Sleep(20 * time.Second)
				w.mu.Lock()
				idle := time.Since(w.last) > 5*time.Minute && !w.job.Running && !w.desk.Task().Busy
				if idle {
					w.ln = nil
				}
				w.mu.Unlock()
				if idle {
					srv.Close()
					w.desk.Reset()
					return
				}
			}
		}()
	}
	w.once = secret()
	return "http://" + w.ln.Addr().String() + "/?k=" + w.once, nil
}

// Closed 窗口关了，尽快收拾，不等五分钟
func (w *Web) Closed() {
	w.mu.Lock()
	w.last = time.Now().Add(-5*time.Minute + 5*time.Second)
	w.mu.Unlock()
}

func (w *Web) Active() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ln != nil && time.Since(w.last) < 10*time.Second
}

func (w *Web) Job() Job {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.job
}

// 程序有管理员权限，所以别的网页、别的程序都不能随便调用这里：
// 只认本机地址，只认带钥匙的窗口，改动类操作还要求专门的请求头。
func (w *Web) guard(host string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(rw, pageNow())
	})
	m.HandleFunc("GET /api/state", func(rw http.ResponseWriter, r *http.Request) {
		d, _ := strconv.Atoi(r.URL.Query().Get("days"))
		s := w.state(driveParam(r), min(max(d, 1), 45))
		s.Job, s.Home = w.Job(), w.desk.sh.Home()
		reply(rw, s)
	})
	d := w.desk
	m.HandleFunc("GET /api/ls", func(rw http.ResponseWriter, r *http.Request) {
		reply(rw, d.List(r.URL.Query().Get("p"), r.URL.Query().Has("fresh")))
	})
	m.HandleFunc("GET /api/shortcuts", func(rw http.ResponseWriter, r *http.Request) {
		if v := driveParam(r); v != "C:" {
			reply(rw, append([]Folder{}, d.placesOn(v)...))
			return
		}
		reply(rw, append([]Folder{{tr("我的文件"), d.sh.Home()}}, d.places()...))
	})
	m.HandleFunc("GET /api/apps", func(rw http.ResponseWriter, r *http.Request) {
		l, busy := d.Softs()
		var said int64 // Windows 的应用列表里写着的大小，加起来有多少
		for _, s := range l {
			if s.Store || posix() {
				said += max(0, s.Size)
			} else {
				said += s.guess
			}
		}
		reply(rw, map[string]any{"list": l, "busy": busy, "said": said})
	})
	m.HandleFunc("GET /api/finds", func(rw http.ResponseWriter, r *http.Request) {
		l, busy := d.FindsOn(driveParam(r), r.URL.Query().Has("fresh"))
		reply(rw, map[string]any{"list": l, "busy": busy})
	})
	m.HandleFunc("GET /api/task", func(rw http.ResponseWriter, r *http.Request) { reply(rw, d.Task()) })
	m.HandleFunc("GET /api/icon", func(rw http.ResponseWriter, r *http.Request) {
		b := d.sh.Icon(r.URL.Query().Get("k"))
		if len(b) == 0 {
			rw.WriteHeader(404)
			return
		}
		rw.Header().Set("Content-Type", "image/png")
		rw.Header().Set("Cache-Control", "private, max-age=3600")
		rw.Write(b)
	})
	type ask struct {
		Path, ID, Look, Lang string
		Paths                []string
		Forever, On          bool
	}
	act := func(path string, f func(ask) error) {
		m.HandleFunc("POST "+path, func(rw http.ResponseWriter, r *http.Request) {
			var in ask
			if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 4<<20)).Decode(&in) != nil {
				http.Error(rw, tr("请求不对"), 400)
				return
			}
			if err := f(in); err != nil {
				http.Error(rw, err.Error(), 409)
				return
			}
			reply(rw, d.Task())
		})
	}
	act("/api/open", func(a ask) error { return d.Reveal(a.Path) })
	act("/api/delete", func(a ask) error { return d.Delete(a.Paths, a.Forever) })
	act("/api/undo", func(ask) error { return d.Undo() })
	act("/api/uninstall", func(a ask) error { return d.Uninstall(a.ID) })
	act("/api/look", func(a ask) error {
		if a.Look != "light" && a.Look != "dark" {
			a.Look = "auto"
		}
		w.host.SetLook(a.Look)
		return nil
	})
	act("/api/met", func(ask) error { w.host.Met(); return nil })
	act("/api/allow", func(ask) error { // Mac：打开系统设置里“完全磁盘访问权限”那一页。只有苹果的这个地方能给
		if h, ok := w.host.(interface{ Allow() error }); ok {
			return h.Allow()
		}
		return nil
	})
	act("/api/notify", func(a ask) error { w.host.SetNotify(a.On); return nil })
	act("/api/lang", func(a ask) error {
		if a.Lang != "zh" && a.Lang != "en" {
			a.Lang = "auto"
		}
		w.host.SetLang(a.Lang)
		d.Again()
		w.measure.Lock()
		w.itemsAt = time.Time{}
		w.measure.Unlock()
		return nil
	})
	say := func(path string, f func(talkAsk) (any, error)) {
		m.HandleFunc("POST /api/ai/"+path, func(rw http.ResponseWriter, r *http.Request) {
			var in talkAsk
			if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&in) != nil {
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
	m.HandleFunc("GET /api/ai", func(rw http.ResponseWriter, r *http.Request) { reply(rw, d.ai.View()) })
	say("models", func(t talkAsk) (any, error) { return d.ai.Models(t.URL, t.Key) })
	say("save", func(t talkAsk) (any, error) {
		if err := d.ai.Save(t.URL, t.Key, t.Model); err != nil {
			return nil, err
		}
		if _, err := d.ai.Chat(aiMsg{"user", tr("只回复两个字：可以")}); err != nil {
			return nil, err
		}
		return d.ai.View(), nil
	})
	say("easy", func(t talkAsk) (any, error) { err := d.ai.Easy(t.URL, t.Key); return d.ai.View(), err })
	say("page", func(t talkAsk) (any, error) { // 打开申请密钥的网页，只认自己备好的那几个地址
		if s := siteOf(t.URL); s.Page != "" {
			return true, d.sh.Browse(s.Page)
		}
		return nil, errors.New(tr("请求不对"))
	})
	say("clear", func(talkAsk) (any, error) { return d.ai.View(), d.ai.Clear() })
	say("preview", func(t talkAsk) (any, error) {
		if t.All {
			return map[string]any{"count": 1, "text": w.whole(driveIn(t.Drive))}, nil
		}
		keys, texts, err := d.material(t.Paths, t.ID)
		return map[string]any{"count": len(keys), "text": strings.Join(texts, "\n")}, err
	})
	say("ask", func(t talkAsk) (any, error) {
		keys, texts, err := d.material(t.Paths, t.ID)
		if err != nil {
			return nil, err
		}
		if t.Quiet {
			d.ai.Quiet()
		}
		return d.ai.Ask(keys, texts)
	})
	say("quiet", func(talkAsk) (any, error) { d.ai.Quiet(); return true, nil })
	say("talk", func(t talkAsk) (any, error) { return map[string]any{"turns": d.ai.Turns(talkKey(t.keys()))}, nil })
	say("forget", func(t talkAsk) (any, error) { d.ai.Forget(talkKey(t.keys())); return true, nil })
	w.talkRoutes(m)
	w.moveRoutes(m)
	w.ideaRoutes(m)
	w.setupRoutes(m)
	w.diskRoutes(m)
	act("/api/quit", func(ask) error { go func() { time.Sleep(200 * time.Millisecond); w.host.Quit() }(); return nil })
	m.HandleFunc("GET /api/clean", func(rw http.ResponseWriter, r *http.Request) {
		if v := driveParam(r); v != "C:" {
			reply(rw, w.listOn(v))
			return
		}
		reply(rw, w.list(r.URL.Query().Has("fresh")))
	})
	m.HandleFunc("POST /api/clean", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs   []string
			Drive string
		}
		if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 4096)).Decode(&in) != nil || !w.startOn(in.IDs, driveIn(in.Drive)) {
			http.Error(rw, tr("正在清理，或没有选中项目"), 409)
			return
		}
		reply(rw, w.Job())
	})
	m.HandleFunc("POST /api/auto", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if json.NewDecoder(http.MaxBytesReader(rw, r.Body, 256)).Decode(&in) != nil {
			http.Error(rw, tr("请求不对"), 400)
			return
		}
		if err := w.host.SetAuto(in.On); errors.Is(err, errInstallFirst) {
			http.Error(rw, tr("开机自动开始记，要先装到电脑上"), 428)
			return
		} else if err != nil {
			http.Error(rw, err.Error(), 500)
			return
		}
		reply(rw, in)
	})
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		h := rw.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.Host != host {
			http.Error(rw, "", 403)
			return
		}
		same := func(a, b string) bool { return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
		w.mu.Lock()
		first := same(r.URL.Query().Get("k"), w.once)
		if first {
			w.once = ""
		}
		w.mu.Unlock()
		if first {
			http.SetCookie(rw, &http.Cookie{Name: "cbill", Value: w.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(rw, r, "/", 302)
			return
		}
		c, err := r.Cookie("cbill")
		if err != nil || !same(c.Value, w.key) || r.Method == "POST" && r.Header.Get("X-CBill") != "1" {
			http.Error(rw, tr("请从右下角的小图标打开"), 403)
			return
		}
		w.mu.Lock()
		w.last = time.Now()
		w.mu.Unlock()
		m.ServeHTTP(rw, r)
	})
}

func reply(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(rw).Encode(v)
}

func (w *Web) list(fresh bool) []CleanItem {
	w.measure.Lock()
	defer w.measure.Unlock()
	if fresh || time.Since(w.itemsAt) >= time.Minute {
		w.items, w.itemsAt = w.weigh(), time.Now()
	}
	out := append([]CleanItem{}, w.items...)
	for i := range out { // 大小可以记一分钟，软件开没开要当场看
		out[i].Busy = w.cleaner.Busy(*ruleByID(out[i].ID))
	}
	return out
}

const (
	weighEach = 2500 * time.Millisecond // 一条规则最多量这么久
	weighAll  = 6 * time.Second         // 全部加起来最多这么久；到点还没量完的，按已经量到的算
)

func (w *Web) weigh() []CleanItem {
	stop := time.Now().Add(weighAll)
	todo := make(chan int)
	size, fuzzy := make([]int64, len(cleanRules)), make([]string, len(cleanRules))
	var wg sync.WaitGroup
	for i := 0; i < min(3, max(1, runtime.NumCPU()/2)); i++ { // 留一半处理器给别的程序
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range todo {
				until := time.Now().Add(weighEach)
				if until.After(stop) {
					until = stop
				}
				size[i], fuzzy[i] = w.cleaner.Measure(cleanRules[i], until)
			}
		}()
	}
	slow := func(r CleanRule) bool { return r.ID == "temp" || r.ID == "oldwin" } // 文件特别多的放最后，不耽误别的
	for _, last := range []bool{false, true} {
		for i, r := range cleanRules {
			if slow(r) == last {
				todo <- i
			}
		}
	}
	close(todo)
	wg.Wait()
	items := []CleanItem{}
	for i, r := range cleanRules {
		if size[i] >= 1<<20 || fuzzy[i] == "none" {
			items = append(items, CleanItem{ID: r.ID, Name: tr(r.Name), Note: tr(r.Note), Size: size[i], On: r.On, Dev: r.Dev, Fuzzy: fuzzy[i]})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.Dev != b.Dev:
			return b.Dev
		case a.On != b.On:
			return a.On
		}
		return a.Size > b.Size
	})
	return items
}

func (w *Web) start(ids []string) bool { return w.startOn(ids, "C:") }

func (w *Web) startOn(ids []string, v string) bool {
	var todo []CleanRule
	for _, r := range cleanRules { // 只执行内置规则，页面传来的只是名字
		for _, id := range ids {
			if r.ID == id && (v == "C:" || r.ID == "recycle") { // 别的盘上只清回收站
				if v != "C:" {
					r.At = v
				}
				todo = append(todo, r)
				break
			}
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(todo) == 0 || w.job.Running {
		return false
	}
	w.job = Job{Running: true}
	go func() {
		var notes []string
		for _, r := range todo {
			w.set(func(j *Job) { j.Now = tr(r.Name) })
			if b := w.cleaner.Busy(r); b != "" { // 页面上看着没开，点的时候可能又开了
				notes = append(notes, tr(r.Name)+tr("：")+trf("先关掉 %s 再清", b))
				continue
			}
			x := w.cleaner.Clean(r)
			if x.Note != "" {
				notes = append(notes, tr(r.Name)+tr("：")+x.Note)
			}
			w.set(func(j *Job) { j.Freed += x.Freed; j.Files += x.Files; j.Skipped += x.Skipped })
		}
		w.measure.Lock()
		w.itemsAt = time.Time{}
		w.measure.Unlock()
		w.set(func(j *Job) {
			j.Running, j.Now, j.Done, j.Note = false, "", time.Now().Unix(), strings.Join(notes, tr("；"))
		})
	}()
	return true
}

func (w *Web) set(f func(*Job)) { w.mu.Lock(); f(&w.job); w.mu.Unlock() }

// 现在 C 盘上都是什么
func Places(totals map[string]int64) []Place {
	by := map[string]*Place{}
	top := map[string]int64{}
	for b, n := range totals {
		if n < 1<<20 && n > -1<<20 {
			continue
		}
		w := Explain(b)
		p := by[w.what]
		if p == nil {
			p = &Place{What: w.what, Kind: w.kind, Verdict: w.verdict, Advice: w.advice, Clean: w.clean}
			by[w.what] = p
		}
		p.Size += n
		if n >= 100<<20 {
			p.Parts = append(p.Parts, Part{b, n})
		}
		if n > top[w.what] {
			top[w.what], p.Bucket = n, b
		}
	}
	out := make([]Place, 0, len(by))
	rest := map[string]int64{}
	for _, p := range by {
		sort.Slice(p.Parts, func(i, j int) bool { return p.Parts[i].Delta > p.Parts[j].Delta })
		if len(p.Parts) > 8 {
			p.Parts = p.Parts[:8]
		}
		if p.Size >= 100<<20 {
			out = append(out, *p)
		} else {
			rest[p.Kind] += p.Size
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	for _, k := range kinds {
		if n := rest[k.ID]; n >= 1<<20 {
			out = append(out, Place{What: tr("其他零碎"), Kind: k.ID, Verdict: "ok", Size: n})
		}
	}
	return out
}

func LiveEvents(ev []Event) []LiveEvent {
	out := make([]LiveEvent, 0, len(ev))
	for i := len(ev) - 1; i >= 0; i-- {
		e := ev[i]
		out = append(out, LiveEvent{e.T, e.Delta, Program(e.Who), Explain(e.Bucket).what})
	}
	return out
}
