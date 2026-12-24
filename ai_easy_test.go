package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestPickModels(t *testing.T) {
	list := []string{"BAAI/bge-m3", "Qwen/Qwen3-VL-8B-Instruct", "deepseek-ai/DeepSeek-V4", "Qwen/Qwen3.5-9B-Instruct", "text-embedding-v4", "zai-org/GLM-4.7-Flash"}
	if g := pickModels(list, nil); g[0] != "zai-org/GLM-4.7-Flash" || slices.Contains(g, "BAAI/bge-m3") || slices.Contains(g, "text-embedding-v4") {
		t.Errorf("挑得不对：%v", g)
	}
	if g := pickModels(list, []string{"没有的", "deepseek-ai/DeepSeek-V4"}); g[0] != "deepseek-ai/DeepSeek-V4" {
		t.Errorf("没有先用推荐的：%v", g)
	}
	if g := pickModels(nil, nil); len(g) != 0 {
		t.Errorf("凭空挑了：%v", g)
	}
	for _, s := range aiSites {
		if _, err := aiBase(s.URL); err != nil || s.Page != "" && !strings.HasPrefix(s.Page, "https://") {
			t.Errorf("%s 的地址不对", s.Name)
		}
	}
}

func TestAIEasy(t *testing.T) {
	var tried []string
	fail := 0
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if fail != 0 {
			http.Error(rw, `{"error":{"message":"no"}}`, fail)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/models") {
			rw.Write([]byte(`{"data":[{"id":"broken-flash"},{"id":"good-mini"},{"id":"embed-1"}]}`))
			return
		}
		var in struct{ Model string }
		json.NewDecoder(r.Body).Decode(&in)
		if tried = append(tried, in.Model); in.Model != "good-mini" {
			http.Error(rw, `{"error":{"message":"not open"}}`, 404)
			return
		}
		rw.Write([]byte(`{"choices":[{"message":{"content":"可以"}}]}`))
	}))
	defer srv.Close()
	same := func(b []byte) ([]byte, error) { return b, nil }
	a := NewAI(t.TempDir(), same, same, nil)
	if err := a.Easy(srv.URL+"/v1", "sk-1"); err != nil {
		t.Fatal(err)
	}
	if v := a.View(); v.Model != "good-mini" || !v.Ready || len(tried) != 2 {
		t.Errorf("没有换到能用的模型：%s %v", v.Model, tried)
	}
	fail, tried = 401, nil
	if err := a.Easy(srv.URL+"/v1", "sk-2"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("密钥不对没说清：%v", err)
	}
	if v := a.View(); v.Model != "good-mini" {
		t.Error("没试通也把原来的冲掉了")
	}
	if err := a.Easy("https://api.deepseek.com", ""); err == nil {
		t.Error("没填密钥也往下走了")
	}
}
