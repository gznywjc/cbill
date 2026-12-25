//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func sse(w http.ResponseWriter, l ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, s := range l {
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": s}}}})
		io.WriteString(w, "data: "+string(b)+"\n\n")
		w.(http.Flusher).Flush()
	}
}

func talker(t *testing.T, h http.HandlerFunc) *AI {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	same := func(b []byte) ([]byte, error) { return b, nil }
	a := NewAI(t.TempDir(), same, same, nil)
	if err := a.Save(srv.URL+"/v1", "k", "m"); err != nil {
		t.Fatal(err)
	}
	return a
}

// 第二句要带上第一次的判断和前面的问答，角色一人一句轮着来
func TestTalkRemembers(t *testing.T) {
	var got struct {
		Stream   bool
		Messages []aiMsg
	}
	n := 0
	a := talker(t, func(w http.ResponseWriter, r *http.Request) {
		got.Messages = nil
		json.NewDecoder(r.Body).Decode(&got)
		if n++; n == 1 {
			sse(w, "<thi", "nk>先琢磨一下", "</think>\n\n不会。", "导出的视频\n", "在别处。")
		} else {
			sse(w, "对，", "就是那个。")
		}
		io.WriteString(w, ": 保活\n\ndata: {\"choices\":[],\"usage\":{}}\n\ndata: [DONE]\n\n")
	})
	a.notes["p"] = AINote{What: "剪映的草稿", Can: "ask", Then: "没导出的会丢", Tip: "先导出"}
	var parts []string
	say := func(q string) string {
		parts = nil
		if err := a.Say(context.Background(), []string{"p"}, "文件夹：draft", q, func(s string) { parts = append(parts, s) }); err != nil {
			t.Fatal(err)
		}
		return strings.Join(parts, "")
	}
	if s := say("删了视频会没吗"); s != "不会。导出的视频\n在别处。" || len(parts) < 3 {
		t.Fatalf("%q", parts)
	}
	if !got.Stream || len(got.Messages) != 4 || got.Messages[2].Role != "assistant" || !strings.Contains(got.Messages[2].Content, "没导出的会丢") {
		t.Fatal(got)
	}
	if s := say("你说的别处是“视频”文件夹吗"); s != "对，就是那个。" {
		t.Fatal(s)
	}
	m := got.Messages
	if len(m) != 6 || m[3].Content != "删了视频会没吗" || m[4].Content != "不会。导出的视频\n在别处。" || m[5].Content != "你说的别处是“视频”文件夹吗" {
		t.Fatal(m)
	}
	for i := 1; i < len(m); i++ {
		if m[i].Role == m[i-1].Role {
			t.Fatal("连着两句是同一个人说的", m)
		}
	}
	if b := NewAI(a.dir, a.seal, a.open, nil); len(b.Turns("p")) != 2 || b.about("p") != "文件夹：draft" {
		t.Fatal("重开以后应该还在")
	}
	a.Forget("p")
	if len(a.Turns("p")) != 0 {
		t.Fatal()
	}

	// 没有第一次判断的（问整个 C 盘），资料和问题并成一句
	n = 0
	if err := a.Say(context.Background(), []string{"all"}, "C 盘：共 476 GB", "先清什么", func(string) {}); err != nil || len(got.Messages) != 2 || !strings.Contains(got.Messages[1].Content, "476 GB") || !strings.Contains(got.Messages[1].Content, "先清什么") {
		t.Fatal(err, got.Messages)
	}
}

func TestTalkKeepsItShort(t *testing.T) {
	a := talker(t, nil)
	k := &Talk{}
	for i := 0; i < 30; i++ {
		k.Turns = append(k.Turns, Turn{Q: "问", A: strings.Repeat("答", 100)})
	}
	a.talks["p"] = k
	if n := len(a.script("p", []string{"p"}, "资料", "再问")); n != 2+2*turnsSent {
		t.Error(n) // 资料那句和第一问并在一起
	}
	for i := range k.Turns {
		k.Turns[i].A = strings.Repeat("答", 5000)
	}
	if n := len(a.script("p", []string{"p"}, "资料", "再问")); n != 2+2*2 {
		t.Error(n)
	}
	if talkKey([]string{"a", "b"}) != talkKey([]string{"b", "a"}) || talkKey([]string{"a"}) != "a" {
		t.Error("几样一起问的，换个顺序也该是同一段对话")
	}
}

// 按停：已经说出来的留下，不算出错；同一段对话里不能同时问两句
func TestTalkStops(t *testing.T) {
	gone := make(chan bool, 1)
	a := talker(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		sse(w, "说到一半")
		<-r.Context().Done()
		gone <- true
	})
	ctx, stop := context.WithCancel(context.Background())
	begun, done := make(chan bool), make(chan error)
	go func() {
		done <- a.Say(ctx, []string{"p"}, "资料", "问", func(string) { close(begun) })
	}()
	<-begun
	if err := a.Say(context.Background(), []string{"p"}, "资料", "插一句", func(string) {}); err == nil || !strings.Contains(err.Error(), "还没说完") {
		t.Fatal(err)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-gone:
	case <-time.After(3 * time.Second):
		t.Fatal("对面没有跟着停")
	}
	if l := a.Turns("p"); len(l) != 1 || l[0].A != "说到一半" || !l[0].Cut {
		t.Fatal(l)
	}
}

func TestTalkFails(t *testing.T) {
	how := ""
	a := talker(t, func(w http.ResponseWriter, r *http.Request) {
		switch how {
		case "whole": // 不会一段一段说的
			w.Write([]byte(`{"choices":[{"message":{"content":"<think>嗯</think>整段回的"}}]}`))
		case "429":
			w.WriteHeader(429)
			w.Write([]byte(`{"error":{"message":"slow down"}}`))
		case "inside":
			sse(w, "前半句")
			io.WriteString(w, "data: {\"error\":{\"message\":\"boom\"}}\n\n")
		case "broken":
			sse(w, "前半句")
			panic(http.ErrAbortHandler)
		case "noend":
			sse(w, "说完就断")
		case "empty":
			sse(w, "<think>只琢磨不说话")
		}
	})
	for _, x := range []struct{ how, text, err string }{
		{"whole", "整段回的", ""}, {"429", "", "太频繁"}, {"inside", "前半句", "boom"}, {"broken", "前半句", "断了"}, {"noend", "说完就断", ""}, {"empty", "", "什么都没说"},
	} {
		how = x.how
		s := ""
		err := a.Say(context.Background(), []string{x.how}, "资料", "问", func(p string) { s += p })
		if s != x.text || (err == nil) != (x.err == "") || err != nil && !strings.Contains(err.Error(), x.err) {
			t.Errorf("%s：%q %v", x.how, s, err)
		}
		if l := a.Turns(x.how); (len(l) == 1) != (x.text != "") {
			t.Errorf("%s：%v", x.how, l)
		}
	}
}

func TestAloud(t *testing.T) {
	for in, want := range map[string]string{"你好": "你好", "你好<": "你好", "你好<thi": "你好", "<think>想": "", "<think>想</think>\n好": "好", "a < b": "a < b", "": ""} {
		if g := aloud(in); g != want {
			t.Errorf("%q => %q", in, g)
		}
	}
}

// 从窗口走一遍：一段一段地来；东西已经删掉了也能接着聊
func TestTalkRoute(t *testing.T) {
	var sent string
	a := talker(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		sse(w, "第一段", "第二段")
	})
	d := &demo{t0: time.Now(), b: NewBill(), l: NewLedger("C:", 5), gone: map[string]bool{}}
	d.b.Days[dayOf(time.Now())] = &Day{Free1: 20 << 30}
	f := newFake()
	w := NewWeb(d, d, f, a)
	m := http.NewServeMux()
	w.talkRoutes(m)
	post := func(body string) (int, string) {
		r := httptest.NewRecorder()
		m.ServeHTTP(r, httptest.NewRequest("POST", "/api/ai/more", strings.NewReader(body)))
		return r.Code, r.Body.String()
	}
	p, _ := json.Marshal([]string{fakeHome + `\AppData\Local\b1`})
	if c, s := post(`{"Paths":` + string(p) + `,"Q":"这是什么"}`); c != 200 || s != "{\"t\":\"第一段\"}\n{\"t\":\"第二段\"}\n" {
		t.Fatal(c, s)
	}
	if strings.Contains(sent, "小林") {
		t.Fatal("用户名发出去了")
	}
	if c, _ := post(`{"Q":"没说是哪个"}`); c != 400 {
		t.Fatal(c)
	}

	if c, _ := post(`{"Paths":["C:\\没有的"],"Q":"x"}`); c != 409 {
		t.Fatal(c)
	}
	a.talks[low(`C:\没有的`)] = &Talk{About: "文件夹：没有的\n"}
	if c, _ := post(`{"Paths":["C:\\没有的"],"Q":"还会长回来吗"}`); c != 200 || !strings.Contains(sent, "已经不在了") {
		t.Fatal(c, sent)
	}
	if c, _ := post(`{"All":true,"Q":"先清什么"}`); c != 200 || !strings.Contains(sent, "C 盘：共") || !strings.Contains(sent, "“清理”页能清的") {
		t.Fatal(c, sent)
	}
	if _, err := os.Stat(a.dir + "/ai-talks.json"); err != nil {
		t.Fatal(err)
	}
}
