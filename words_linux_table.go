package main

// Linux 上的词典和清理规则，写法同 words_mac.go。

var linuxWords = []Word{
	// 你自己的文件
	{`~\.local\share\trash`, "回收站", "清空以后，空间才会真正回来", "mine", "ask", "trash"},
	{`~\downloads`, "你下载的文件", "看完、装完的可以删", "mine", "ask", ""}, {`~\下载`, "你下载的文件", "看完、装完的可以删", "mine", "ask", ""},
	{`~\desktop`, "桌面上的文件", "你自己决定", "mine", "ask", ""}, {`~\桌面`, "桌面上的文件", "你自己决定", "mine", "ask", ""},
	{`~\documents`, "你的文档", "你自己决定；有些软件也把数据放在这里", "mine", "ask", ""}, {`~\文档`, "你的文档", "你自己决定；有些软件也把数据放在这里", "mine", "ask", ""},
	{`~\videos`, "你的视频", "你自己决定", "mine", "ask", ""}, {`~\视频`, "你的视频", "你自己决定", "mine", "ask", ""},
	{`~\pictures`, "你的图片", "你自己决定", "mine", "ask", ""}, {`~\图片`, "你的图片", "你自己决定", "mine", "ask", ""},
	{`~\music`, "你的音乐", "你自己决定", "mine", "ask", ""}, {`~\音乐`, "你的音乐", "你自己决定", "mine", "ask", ""},

	// 软件
	{`~\.local\share\steam`, "Steam 和它的游戏", "不玩了的游戏在 Steam 里卸载", "app", "ask", ""},
	{`~\.steam`, "Steam 和它的游戏", "不玩了的游戏在 Steam 里卸载", "app", "ask", ""},
	{`~\.local\share\flatpak`, "Flatpak 装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`c:\var\lib\flatpak`, "Flatpak 装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`c:\var\lib\snapd`, "Snap 装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`c:\snap`, "Snap 装的软件", "不用了可以直接卸载", "app", "ok", ""},
	{`c:\opt`, "装在公用位置的软件", "不用了可以直接卸载", "app", "ok", ""},

	{`~\.local\share\cbill`, "硬盘账本自己的记录", "正常，不用管", "data", "ok", ""},

	// 虚拟机、容器
	{`c:\var\lib\docker`, "Docker 的镜像和容器", "别手动删，用 Docker 自己的办法清", "model", "ok", ""},
	{`~\.local\share\docker`, "Docker 的镜像和容器", "别手动删，用 Docker 自己的办法清", "model", "ok", ""},
	{`c:\var\lib\containerd`, "Docker 的镜像和容器", "别手动删，用 Docker 自己的办法清", "model", "ok", ""},
	{`~\.local\share\containers`, "Podman 的镜像和容器", "别手动删，用 Podman 自己的办法清", "model", "ok", ""},
	{`c:\var\lib\libvirt`, "虚拟机", "里面是一整套系统，删了就全没了", "model", "ok", ""},
	{`~\.local\share\gnome-boxes`, "虚拟机", "里面是一整套系统，删了就全没了", "model", "ask", ""},
	{`~\.local\share\pnpm`, "pnpm 留下的依赖", "几个项目共用的，别手动删", "model", "ok", ""},
	{`~\go`, "Go 的依赖和工具", "不写 Go 可以删，再用会重新下载", "model", "ask", ""},

	// 系统
	{`c:\var\cache\apt`, "系统更新和装软件时下载的安装包", "可以清，装好的软件不受影响", "cache", "clean", "pkgs"},
	{`c:\var\cache\pacman`, "系统更新和装软件时下载的安装包", "可以清，装好的软件不受影响", "cache", "clean", "pkgs"},
	{`c:\var\cache\dnf`, "系统更新和装软件时下载的安装包", "可以清，装好的软件不受影响", "cache", "clean", "pkgs"},
	{`c:\var\cache\libdnf5`, "系统更新和装软件时下载的安装包", "可以清，装好的软件不受影响", "cache", "clean", "pkgs"},
	{`c:\var\log\journal`, "系统日志", "可以清，只留最近的", "cache", "clean", "journal"},
	{`c:\var\log`, "系统和软件的日志", "正常，不用管", "sys", "ok", ""},
	{`c:\var\tmp`, "临时文件", "过些天会自己清掉", "sys", "ok", ""},
	{`c:\tmp`, "临时文件", "重启以后会自己消失", "sys", "ok", ""},
	{`c:\var`, "系统和后台服务的数据", "别动", "sys", "ok", ""},
	{`c:\timeshift`, "Timeshift 做的系统快照", "系统出问题时靠它恢复，旧的可以在 Timeshift 里删", "sys", "ask", ""},
	{`c:\boot`, "开机要用的内核", "别动", "sys", "ok", ""},
	{`c:\swapfile`, "虚拟内存", "别动", "sys", "ok", ""}, {`c:\swap.img`, "虚拟内存", "别动", "sys", "ok", ""},
	{`c:\usr\local`, "自己编译或手动装的软件", "别手动删", "app", "ok", ""},
	{`c:\usr\share`, "系统和软件共用的文件", "别动", "sys", "ok", ""}, {`c:\usr\lib`, "系统和软件的程序部件", "别动", "sys", "ok", ""}, {`c:\usr\src`, "内核的源码和头文件", "别手动删", "sys", "ok", ""}, {`c:\usr`, "系统和软件的程序", "别动", "sys", "ok", ""},
	{`c:\etc`, "系统的设置", "别动", "sys", "ok", ""}, {`c:\root`, "系统管理员的文件夹", "别动", "sys", "ok", ""}, {`c:\lib`, "系统和软件的程序部件", "别动", "sys", "ok", ""}, {`c:\lib64`, "系统和软件的程序部件", "别动", "sys", "ok", ""}, {`c:\bin`, "系统和软件的程序", "别动", "sys", "ok", ""}, {`c:\sbin`, "系统和软件的程序", "别动", "sys", "ok", ""},
}

var linuxFixed = map[string]Note{
	`c:`:             {Desc: "你的整块硬盘"},
	`c:\home`:        {Desc: "每个用户自己的文件"},
	`c:\usr`:         {Desc: "系统和软件的程序"},
	`c:\opt`:         {Desc: "装在公用位置的软件"},
	`c:\var`:         {Desc: "系统和后台服务的数据"},
	`c:\etc`:         {Desc: "系统的设置"},
	`c:\mnt`:         {Desc: "接在电脑上的其他磁盘"},
	`c:\media`:       {Desc: "接在电脑上的其他磁盘"},
	`~`:              {Desc: "你的用户文件夹，桌面、下载、文档都在里面"},
	`~\.config`:      {Desc: "软件的设置"},
	`~\.local`:       {Desc: "软件存的数据"},
	`~\.local\share`: {Desc: "软件存的数据"},
	`~\.cache`:       {Desc: "软件的缓存，也有开发工具和 AI 工具下载的东西"},
	`~\.var`:         {Desc: "Flatpak 软件存的数据"},
	`~\.var\app`:     {Desc: "Flatpak 软件存的数据"},
	`~\snap`:         {Desc: "Snap 软件存的数据"},
}

var linuxRules = []CleanRule{
	{ID: "chrome", Name: "Chrome 的网页缓存", Note: webNote, App: "Chrome", Procs: []string{"chrome"}, Dirs: []string{`%HOME%\.cache\google-chrome`}, On: true},
	{ID: "chromium", Name: "Chromium 的网页缓存", Note: webNote, App: "Chromium", Procs: []string{"chromium", "chromium-browser"}, Dirs: []string{`%HOME%\.cache\chromium`}, On: true},
	{ID: "edge", Name: "Edge 的网页缓存", Note: webNote, App: "Edge", Procs: []string{"msedge"}, Dirs: []string{`%HOME%\.cache\microsoft-edge`}, On: true},
	{ID: "firefox", Name: "Firefox 的网页缓存", Note: webNote, App: "Firefox", Procs: []string{"firefox", "firefox-bin"}, Dirs: []string{`%HOME%\.cache\mozilla\firefox`}, On: true},
	{ID: "thumb", Name: "图片和视频的缩略图", Note: "下次打开图片文件夹会慢一点", Dirs: []string{`%HOME%\.cache\thumbnails`}, On: true},
	{ID: "pkgs", Name: "系统更新和装软件时下载的安装包", Note: "装好的软件不受影响。要输一次开机密码", Tool: "pkgs", Say: "own", On: false},
	{ID: "journal", Name: "系统日志", Note: "只留最近 200 MB。要输一次开机密码", Tool: "journal", Say: "own"},

	{ID: "pip", Name: "装 Python 包时留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.cache\pip`}, Dev: true, On: true},
	{ID: "uv", Name: "uv 留下的 Python 安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.cache\uv`}, Dev: true, On: true},
	{ID: "npm", Name: "npm 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.npm\_cacache`}, Dev: true, On: true},
	{ID: "yarn", Name: "Yarn 留下的安装包", Note: "下次安装会重新下载", Dirs: []string{`%HOME%\.cache\yarn`}, Dev: true, On: true},
	{ID: "gobuild", Name: "Go 编译时的中间文件", Note: "下次编译会重新生成", Dirs: []string{`%HOME%\.cache\go-build`}, Keep: []string{"fuzz"}, Dev: true, On: true}, // fuzz 是一点点试出来的，要重新跑很久

	{ID: "trash", Name: "回收站", Note: "里面是你删掉的文件，清空后找不回来", Tool: "trash", Say: "own"},
}
