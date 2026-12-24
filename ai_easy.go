package main

import (
	"errors"
	"slices"
	"strings"
)

// 接 AI 最难的是找到申请密钥的网页、弄懂接口地址和模型名。
// 常见的几家把这些都备好：选一家，去它的网页复制密钥，粘贴回来就行。

type AISite struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Page string `json:"page,omitempty"` // 申请密钥的网页
	Note string `json:"note,omitempty"`

	models []string // 推荐的模型，从前往后试
}

// 第一家有长期免费的模型，放最前面
var aiSites = []AISite{
	{"智谱", "https://open.bigmodel.cn/api/paas/v4", "https://bigmodel.cn/usercenter/proj-mgmt/apikeys", "手机号注册，有长期免费的模型，不用充钱", []string{"glm-4.7-flash", "glm-4-flash", "glm-4.5-flash"}},
	{"DeepSeek", "https://api.deepseek.com", "https://platform.deepseek.com/api_keys", "很便宜，要先充一点钱", []string{"deepseek-v4-flash", "deepseek-chat"}},
	{"通义千问", "https://dashscope.aliyuncs.com/compatible-mode/v1", "https://help.aliyun.com/zh/model-studio/apikey", "用阿里云账号，新开通的有免费额度", []string{"qwen-flash", "qwen-plus", "qwen-turbo"}},
	{"Kimi", "https://api.moonshot.cn/v1", "https://platform.kimi.com/console/api-keys", "要先充一点钱", []string{"kimi-k3", "kimi-k2.6", "kimi-latest"}},
	{"硅基流动", "https://api.siliconflow.cn/v1", "https://cloud.siliconflow.cn/account/ak", "很多家的模型都有，部分免费", nil},
	{"OpenAI", "https://api.openai.com/v1", "https://platform.openai.com/api-keys", "要先充钱", nil},
	{"本机的 Ollama", "http://127.0.0.1:11434/v1", "", "模型在你自己电脑上跑，不联网，不用密钥", nil},
}

func aiSitesNow() []AISite {
	l := slices.Clone(aiSites)
	for i := range l {
		l[i].Name, l[i].Note = tr(l[i].Name), tr(l[i].Note)
	}
	return l
}

func siteOf(base string) AISite {
	for _, s := range aiSites {
		if host(s.URL) == host(base) {
			return s
		}
	}
	return AISite{}
}

// 从名单里挑一个又快又便宜、能说话的
func pickModels(list, like []string) (out []string) {
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, m := range like {
		if list == nil || slices.Contains(list, m) {
			add(m)
		}
	}
	talks := func(s string) bool { // 只会画画、算向量、听声音的不要
		for _, x := range []string{"embed", "bge", "rerank", "image", "vision", "-vl", "ocr", "audio", "speech", "tts", "whisper", "asr", "video", "dall", "moderation", "realtime", "flux", "diffusion", "kolors", "cogview", "cogvideo", "wan", "babbage", "davinci", "transcribe", "code", "math", "guard", "lora"} {
			if strings.Contains(s, x) {
				return false
			}
		}
		return true
	}
	for _, x := range []string{"flash", "mini", "lite", "turbo", "instruct", ""} {
		for _, m := range list {
			if s := strings.ToLower(m); talks(s) && strings.Contains(s, x) {
				add(m)
				break
			}
		}
	}
	return out[:min(len(out), 4)]
}

// Easy 只要地址和密钥：自己挑模型，试通了才存
func (a *AI) Easy(rawURL, key string) error {
	base, key, err := a.pick(rawURL, key)
	if err != nil {
		return err
	}
	s := siteOf(base)
	if key == "" && s.Page != "" {
		return errors.New(tr("还没有粘贴密钥"))
	}
	var list []string
	var out struct{ Data []struct{ ID string } }
	if e := a.do("GET", base+"/models", key, nil, &out); e == nil {
		for _, m := range out.Data {
			list = append(list, strings.TrimPrefix(m.ID, "models/"))
		}
	} else {
		err = e
	}
	try := pickModels(nil, s.models)
	for _, m := range pickModels(list, s.models) {
		if !slices.Contains(try, m) {
			try = append(try, m)
		}
	}
	for _, m := range try {
		c := AIConf{URL: base, Key: key, Model: m}
		if _, err = a.talk(c, aiMsg{"user", tr("只回复两个字：可以")}); err == nil {
			return a.Save(base, key, m)
		}
		if e := (*aiFail)(nil); errors.As(err, &e) && (e.code == 401 || e.code == 402 || e.code == 403) {
			break // 密钥或余额的问题，换模型没用
		}
	}
	if err == nil {
		err = errors.New(tr("没有找到能用的模型，请自己填模型名"))
	}
	return err
}
