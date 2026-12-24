package main

// 提醒、体检、接 AI 这几块的英文
func init() {
	addEnglish(map[string]string{
		"智谱":         "Zhipu (GLM)",
		"通义千问":       "Qwen (Alibaba)",
		"硅基流动":       "SiliconFlow",
		"本机的 Ollama": "Ollama on this PC",
		"手机号注册，有长期免费的模型，不用充钱": "Free models, no top-up needed. Sign-up takes a phone number",
		"很便宜，要先充一点钱":          "Very cheap, but needs a small top-up first",
		"用阿里云账号，新开通的有免费额度":    "Uses an Alibaba Cloud account; new ones get free credit",
		"要先充一点钱":              "Needs a small top-up first",
		"很多家的模型都有，部分免费":       "Models from many makers, some of them free",
		"要先充钱": "Needs a top-up first",
		"模型在你自己电脑上跑，不联网，不用密钥": "The model runs on your own PC. Offline, no key",
		"正在搬东西，等搬完再卸载":        "Files are being moved. Uninstall after that",
		"正在搬东西，等搬完再装":         "Files are being moved. Install after that",
		"还没有粘贴密钥":             "Paste the key first",
		"没有找到能用的模型，请自己填模型名":   "No usable model found. Please fill in a model name yourself",

		"点开看看哪些可以清掉":             "Click to see what can go",
		"再满下去，软件可能打不开、系统更新也装不上。": "If it gets any fuller, apps may not open and Windows updates may fail. ",
		"C 盘快满了，只剩 %s":           "Drive C is almost full: %s left",
		"照这样下去，大约 %d 天后会满":       "At this rate it will be full in about %d days",
		"这一周 C 盘少了 %s":           "Drive C lost %s this week",
		"浏览器没有打开，请自己打开这个网页：":     "The browser did not open. Please open this page yourself: ",
	})
}
