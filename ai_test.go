//go:build !windows

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAIBase(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.deepseek.com":                              "https://api.deepseek.com",
		" https://api.openai.com/v1/ ":                          "https://api.openai.com/v1",
		"api.moonshot.cn/v1":                                    "https://api.moonshot.cn/v1",
		"https://open.bigmodel.cn/api/paas/v4/chat/completions": "https://open.bigmodel.cn/api/paas/v4",
		"http://127.0.0.1:11434/v1":                             "http://127.0.0.1:11434/v1",
		"http://192.168.1.9:1234/v1":                            "http://192.168.1.9:1234/v1",
		"http://api.openai.com/v1":                              "",
		"https://user:pw@x.com":                                 "",
		"file:///c:/x":                                          "",
		"":                                                      "",
	} {
		if g, err := aiBase(in); g != want || (err != nil) != (want == "") {
			t.Errorf("%q => %q %v", in, g, err)
		}
	}
}

func TestParseNotes(t *testing.T) {
	n, err := parseNotes("好的，结果如下：\n```json\n[{\"n\":2,\"what\":\"黑神话：悟空的存档\",\"can\":\"NO\",\"then\":\"进度没了\",\"sure\":\"high\"},{\"n\":\"1\",\"what\":\"x\",\"can\":\"rm -rf\"},{\"n\":9,\"what\":\"越界\"}]\n```", 2)
	if err != nil || len(n) != 2 || n[1].Can != "no" || n[1].Sure != "high" || n[0].Can != "ask" || n[0].Sure != "low" {
		t.Fatal(n, err)
	}
	if n, err = parseNotes(`{"what":"单个对象","can":"yes","tip":"含[括号]"}`, 1); err != nil || n[0].What != "单个对象" {
		t.Fatal(n, err)
	}
	for _, s := range []string{"我不知道", "[]", "[1,2", `[{"n":1}]`} {
		if _, err := parseNotes(s, 1); err == nil {
			t.Error(s)
		}
	}
}

func TestAIAskEndToEnd(t *testing.T) {
	var auth, sent string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		if code != 200 {
			w.WriteHeader(code)
			w.Write([]byte(`{"error":{"message":"Invalid key sk-abc"}}`))
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"m-1"},{"id":"m-2"}]}`))
		case "/v1/chat/completions":
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "<think>嗯[1]</think>[{\"n\":1,\"what\":\"黑神话：悟空的存档\",\"can\":\"no\",\"then\":\"进度会丢\",\"tip\":\"留着\",\"sure\":\"high\"}]"}}}})
		case "/v2/chat/completions":
			http.Redirect(w, r, "http://127.0.0.1:1/steal", 302)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	flip := func(b []byte) ([]byte, error) {
		o := append([]byte(nil), b...)
		for i := range o {
			o[i] ^= 0x5a
		}
		return o, nil
	}
	a := NewAI(dir, flip, flip, nil)
	if _, err := a.Chat(aiMsg{"user", "x"}); err == nil {
		t.Fatal("没配置就不该联网")
	}
	if l, err := a.Models(srv.URL+"/v1", "sk-secret"); err != nil || len(l) != 2 || auth != "Bearer sk-secret" {
		t.Fatal(l, err, auth)
	}
	if err := a.Save(srv.URL+"/v1/", "sk-secret", "m-1"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "ai.dat")); strings.Contains(string(raw), "sk-secret") {
		t.Fatal("密钥没有加密")
	}
	if v, _ := json.Marshal(a.View()); strings.Contains(string(v), "sk-secret") {
		t.Fatal("密钥传回页面了")
	}
	if a.Save("https://other.example/v1", "", "m") == nil {
		t.Fatal("换了地址不该沿用旧密钥")
	}

	f := newFake()
	d := NewDesk(f)
	d.ai, d.who = a, func(string) []string { return []string{"b1-Win64-Shipping"} }
	p := fakeHome + `\AppData\Local\b1`
	keys, texts, err := d.material([]string{p, `D:\x`, `C:\没有`}, "")
	if err != nil || len(keys) != 1 || strings.Contains(texts[0], "小林") || !strings.Contains(texts[0], `~\AppData\Local\b1`) || !strings.Contains(texts[0], "b1-Win64-Shipping") || !strings.Contains(texts[0], `Saved\`) {
		t.Fatal(keys, texts, err)
	}
	got, err := a.Ask(keys, texts)
	if err != nil || got[low(p)].What != "黑神话：悟空的存档" || got[low(p)].Can != "no" {
		t.Fatal(got, err)
	}
	if strings.Contains(sent, "小林") || !strings.Contains(sent, "m-1") {
		t.Fatal(sent)
	}
	if b := NewAI(dir, flip, flip, nil); b.View().Notes[low(p)].What == "" || !b.View().HasKey {
		t.Fatal("重开以后应该还记得")
	}
	code = 401
	if _, err := a.Chat(aiMsg{"user", "x"}); err == nil || !strings.Contains(err.Error(), "密钥不对") {
		t.Fatal(err)
	}
	code = 200
	a.conf.URL = srv.URL + "/v2"
	if _, err := a.Chat(aiMsg{"user", "x"}); err == nil || !strings.Contains(err.Error(), "没有跟过去") {
		t.Fatal(err)
	}
	if a.Clear() != nil || a.View().Ready {
		t.Fatal()
	}
}
