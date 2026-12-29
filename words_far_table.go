package main

// 别的盘上常见的文件夹。用法在 words_far.go，想补充照着格式加一行就行：
// 第一样都是文件夹名，全小写；说法的英文写在 english_disks.go，words_far_test.go 会查漏

// 游戏库：这一层下面，一个文件夹就是一个游戏。who 是在哪个平台里卸载；空着就是用户自己建的“游戏”文件夹
var gameLibs = []struct{ dir, who string }{
	{`steamapps\common`, "Steam"},
	{`wegameapps\rail_apps`, "WeGame"}, {`wegameapps`, "WeGame"}, {`腾讯游戏`, "WeGame"},
	{`epic games`, "Epic"}, {`epicgames`, "Epic"},
	{`xboxgames`, "Xbox"},
	{`ubisoft game launcher\games`, "Ubisoft Connect"}, {`ubisoft connect\games`, "Ubisoft Connect"}, {`ubisoft games`, "Ubisoft Connect"},
	{`ea games`, "EA"}, {`origin games`, "EA"},
	{`riot games`, "Riot"},
	{`gog games`, "GOG"}, {`gog galaxy\games`, "GOG"},
	{`rockstar games`, "Rockstar"},
	{`mihoyo launcher\games`, "米哈游启动器"}, {`hoyoplay\games`, "HoYoPlay"},
	{`fevergames`, "网易游戏"}, {`网易游戏`, "网易游戏"}, {`neteasegames`, "网易游戏"},
	{`暴雪游戏`, "暴雪战网"}, {`battle.net games`, "暴雪战网"}, {`blizzard games`, "暴雪战网"},
	{`games`, ""}, {`game`, ""}, {`游戏`, ""}, {`pc games`, ""}, {`pcgames`, ""},
}

// 平台自己的程序，也放在它的游戏库里
var libOwn = map[string]bool{"launcher": true, "directxredist": true, "riot client": true, "rail_apps": true, "epic online services": true, "gamesave": true}

// 平台装没装，看登记里有没有名字带这几个词的
var libSigns = map[string][]string{
	"Steam": {"steam"}, "WeGame": {"wegame"}, "Epic": {"epic"}, "Ubisoft Connect": {"ubisoft", "uplay"}, "EA": {"ea app", "ea desktop", "origin"}, "Riot": {"riot", "league of legends", "英雄联盟", "valorant", "无畏契约"},
	"GOG": {"gog"}, "Rockstar": {"rockstar"}, "米哈游启动器": {"米哈游", "mihoyo"}, "HoYoPlay": {"hoyoplay"}, "网易游戏": {"网易", "netease", "fever"}, "暴雪战网": {"battle.net", "战网", "暴雪"},
}

// 游戏的文件夹名 → 叫什么。没写的照文件夹名显示；写在这里的，直接放在盘的最外层也认得
var gameNames = map[string][2]string{
	"world of warcraft": {"《魔兽世界》", "World of Warcraft"}, "hearthstone": {"《炉石传说》", "Hearthstone"}, "overwatch": {"《守望先锋》", "Overwatch"}, "overwatch 2": {"《守望先锋》", "Overwatch"},
	"diablo iii": {"《暗黑破坏神 3》", "Diablo III"}, "diablo iv": {"《暗黑破坏神 4》", "Diablo IV"}, "diablo ii resurrected": {"《暗黑破坏神 2》重制版", "Diablo II: Resurrected"},
	"starcraft": {"《星际争霸》", "StarCraft"}, "starcraft ii": {"《星际争霸 2》", "StarCraft II"}, "warcraft iii": {"《魔兽争霸 3》", "Warcraft III"}, "heroes of the storm": {"《风暴英雄》", "Heroes of the Storm"},
	"genshin impact": {"《原神》", "Genshin Impact"}, "genshin impact game": {"《原神》", "Genshin Impact"}, "yuanshen": {"《原神》", "Genshin Impact"},
	"star rail": {"《崩坏：星穹铁道》", "Honkai: Star Rail"}, "star rail game": {"《崩坏：星穹铁道》", "Honkai: Star Rail"}, "starrail": {"《崩坏：星穹铁道》", "Honkai: Star Rail"},
	"zenlesszonezero": {"《绝区零》", "Zenless Zone Zero"}, "zenlesszonezero game": {"《绝区零》", "Zenless Zone Zero"}, "honkai impact 3rd": {"《崩坏 3》", "Honkai Impact 3rd"}, "honkai impact 3rd game": {"《崩坏 3》", "Honkai Impact 3rd"},
	"wuthering waves": {"《鸣潮》", "Wuthering Waves"}, "wuthering waves game": {"《鸣潮》", "Wuthering Waves"}, "infinitynikki": {"《无限暖暖》", "Infinity Nikki"},
	"league of legends": {"《英雄联盟》", "League of Legends"}, "英雄联盟": {"《英雄联盟》", "League of Legends"}, "valorant": {"《无畏契约》", "VALORANT"}, "无畏契约": {"《无畏契约》", "VALORANT"},
	"地下城与勇士": {"《地下城与勇士》", "Dungeon & Fighter"}, "地下城与勇士：创新世纪": {"《地下城与勇士》", "Dungeon & Fighter"}, "穿越火线": {"《穿越火线》", "CrossFire"}, "三角洲行动": {"《三角洲行动》", "Delta Force"},
	"naraka": {"《永劫无间》", "Naraka: Bladepoint"}, "永劫无间": {"《永劫无间》", "Naraka: Bladepoint"}, "逆水寒": {"《逆水寒》", "Justice"}, "梦幻西游": {"《梦幻西游》", "Fantasy Westward Journey"}, "阴阳师": {"《阴阳师》", "Onmyoji"}, "燕云十六声": {"《燕云十六声》", "Where Winds Meet"},
	"black myth wukong": {"《黑神话：悟空》", "Black Myth: Wukong"}, "blackmythwukong": {"《黑神话：悟空》", "Black Myth: Wukong"}, "stardew valley": {"《星露谷物语》", "Stardew Valley"},
	"counter-strike global offensive": {"CS2", "Counter-Strike 2"}, "dota 2 beta": {"Dota 2", "Dota 2"}, "pubg": {"《绝地求生》", "PUBG"}, "palworld": {"《幻兽帕鲁》", "Palworld"}, "steamworks shared": {"Steam 游戏共用的运行库", "Steam shared runtimes"},
}

// 用户自己建来装软件的文件夹：里面一个文件夹就是一个软件，和 Program Files 一样看
var softHomes = map[string]bool{"program files": true, "program files (x86)": true, "软件": true, "software": true, "softwares": true, "soft": true, "apps": true, "app": true, "programs": true, "应用": true, "程序": true, "应用软件": true, "常用软件": true, "软件安装": true, "install": true, "安装": true}

// 只有系统会用的。动不得，也不用管
var farSystem = []struct{ dir, what, advice string }{
	{"windows", "这个盘上的另一套 Windows", "装过两个系统，或者是换硬盘前的旧系统。拿不准就先别动"},
	{"windows.old", "这个盘上的另一套 Windows", "装过两个系统，或者是换硬盘前的旧系统。拿不准就先别动"},
	{"windowsapps", "应用商店装的软件", "不用了可以直接卸载"},
	{"wpsystem", "应用商店软件的数据", "卸载对应的软件时会一起清掉"},
	{"wudownloadcache", "Windows 更新下载的文件", "系统会自己清理"},
	{"deliveryoptimization", "Windows 更新下载的文件", "系统会自己清理"},
	{"recovery", "Windows 恢复环境", "别动"},
	{"boot", "Windows 启动要用的文件", "别动"},
	{"efi", "Windows 启动要用的文件", "别动"},
	{"config.msi", "安装软件时的临时文件", "装完会自己消失"},
	{"msocache", "Office 的卸载和修复文件", "别删，删了以后软件会卸不掉"},
	{"found.000", "Windows 检查硬盘时捡回来的碎片", "正常，不用管"},
}

// 别的盘最外层常见的。结尾的 * 表示后面还可以跟别的字；what 空着就用文件夹自己的名字
var farWords = []Word{
	{`steamlibrary*`, "Steam 游戏", "不玩了可以直接卸载", "app", "ask", ""},
	{`ollama*`, "Ollama 的本地模型", "不用的模型可以删，再用会重新下载", "model", "ask", ""},
	{`huggingface*`, "Hugging Face 的模型和数据集", "不用的可以删，再用会重新下载", "model", "ask", ""},
	{`modelscope*`, "魔搭的模型和数据集", "不用的可以删，再用会重新下载", "model", "ask", ""},
	{`comfyui*`, "ComfyUI 和它的模型", "里面有画图用的模型和你生成的图，删之前先进去看清楚", "model", "ask", ""},
	{`stable-diffusion*`, "Stable Diffusion 和它的模型", "里面有画图用的模型和你生成的图，删之前先进去看清楚", "model", "ask", ""},
	{`sd-webui*`, "Stable Diffusion 和它的模型", "里面有画图用的模型和你生成的图，删之前先进去看清楚", "model", "ask", ""},
	{`lm studio*`, "LM Studio 下载的模型", "不用的模型可以删，再用会重新下载", "model", "ask", ""},
	{`models`, "", "多半是 AI 模型，不用的可以删，再用会重新下载", "model", "ask", ""},
	{`模型`, "", "多半是 AI 模型，不用的可以删，再用会重新下载", "model", "ask", ""},
	{`ai模型`, "", "多半是 AI 模型，不用的可以删，再用会重新下载", "model", "ask", ""},
	{`大模型`, "", "多半是 AI 模型，不用的可以删，再用会重新下载", "model", "ask", ""},

	{`virtual machines`, "虚拟机", "每个虚拟机都是一整套系统，删了里面的东西就全没了", "mine", "ask", ""},
	{`virtualbox*`, "VirtualBox 的虚拟机", "每个虚拟机都是一整套系统，删了里面的东西就全没了", "mine", "ask", ""},
	{`vmware*`, "VMware 的虚拟机", "每个虚拟机都是一整套系统，删了里面的东西就全没了", "mine", "ask", ""},
	{`hyper-v*`, "Hyper-V 的虚拟机", "每个虚拟机都是一整套系统，删了里面的东西就全没了", "mine", "ask", ""},
	{`虚拟机`, "虚拟机", "每个虚拟机都是一整套系统，删了里面的东西就全没了", "mine", "ask", ""},
	{`wsl*`, "WSL 里的 Linux 系统", "里面是一整套 Linux 系统，删了就全没了", "model", "ask", ""},
	{`docker*`, "Docker 的镜像和容器", "镜像和容器都在一个大文件里，删了就全没了", "model", "ask", ""},

	{`mobilesync`, "苹果手机的备份", "手机里的照片和聊天记录可能只备份在这里，确定不要了再删", "data", "ask", ""},
	{`hisuite*`, "华为手机的备份", "手机里的照片和聊天记录可能只备份在这里，确定不要了再删", "data", "ask", ""},
	{`手机备份*`, "", "手机里的照片和聊天记录可能只备份在这里，确定不要了再删", "data", "ask", ""},

	{`下载`, "你下载的文件", "看完、装完的可以删", "mine", "ask", ""},
	{`download`, "你下载的文件", "看完、装完的可以删", "mine", "ask", ""},
	{`我的坚果云`, "坚果云同步的文件", "同步的文件，删了云端也会一起删", "mine", "ask", ""},
	{`百度网盘同步空间`, "百度网盘同步的文件", "同步的文件，删了云端也会一起删", "mine", "ask", ""},
}

// 聊天软件存记录的文件夹，可以被改到任何地方。下面一层是账号，不能再往下分
var farChats = map[string]bool{"xwechat_files": true, "wechat files": true, "wxwork": true, "tencent files": true, "wechat_data": true}

// 装好的软件里面，这几种文件夹是你自己的东西，不算软件本体
var yoursInside = map[string]bool{"download": true, "downloads": true, "下载": true, "screenshots": true, "screenshot": true, "截图": true, "录像": true, "录屏": true, "video": true, "videos": true, "baidunetdiskdownload": true, "迅雷下载": true, "cloudmusic": true}
