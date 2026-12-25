package main

import "strings"

// 对照表：文件夹叫什么 → 是哪个软件的。LarkShell 其实是飞书，b1 其实是《黑神话：悟空》。
//
// 欢迎补充，每行一个：
//   dir     文件夹名，全小写。同一家公司名下的写成 公司\软件；结尾的 * 表示后面还可以跟着版本号之类的
//   at      放在哪里才算数。空着 = 软件放程序和数据的地方（L W R P F）都算；别的地方必须写明，免得把你自己的文件夹认错：
//           L AppData\Local　W AppData\LocalLow　R AppData\Roaming　P ProgramData　F Program Files 和 Local\Programs
//           K 应用商店的软件　U 用户文件夹　D 文档　S 保存的游戏　C C 盘最外层
//   zh en   软件叫什么。没有中文名的，两边写一样
//   say     里面是什么、能不能删，见下面的 says；空着 = 软件自己的数据，别手动删
// 只收确定的：真实电脑上见过，或者查得到可靠的资料。拿不准就别写，认不出好过认错。
//
// 从上到下写在哪都行，同时对上几条时，写得最具体的那条说了算。
// 整张表是写死在程序里的只读数据，用到时顺着找一遍，不在内存里另建索引。

type Name struct{ dir, at, zh, en, say string }

type Say struct {
	id, tail, advice, kind, verdict string

	prog string // 装在 Program Files 里时的建议；空着 = 不用了可以直接卸载
	many bool   // 一家公司的总文件夹，里面还分好几个软件，要再往下看一层
}

var says = []Say{
	{id: "", tail: "的数据", advice: "软件自己的数据，别手动删", kind: "data", verdict: "ok"},
	{id: "maker", tail: "的数据", advice: "软件自己的数据，可以先进去看看是哪个", kind: "data", verdict: "ok", many: true},
	{id: "windows", tail: "的数据", advice: "正常，不用管", kind: "data", verdict: "ok", many: true},
	{id: "sys", tail: "", advice: "系统要用，别删", kind: "sys", verdict: "ok"},
	{id: "fine", tail: "", advice: "正常，不用管", kind: "sys", verdict: "ok"},

	{id: "chat", tail: "的数据", advice: "聊天记录也在这里，删之前先进去看清楚", kind: "data", verdict: "ok"},
	{id: "mail", tail: "的数据", advice: "邮件可能只存在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "note", tail: "的数据", advice: "你写的笔记可能只存在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "draft", tail: "的数据", advice: "草稿和没存的文件可能在这里，删之前先进去看清楚", kind: "data", verdict: "ok"},
	{id: "drafts", tail: "", advice: "草稿在这里，删了就没了", kind: "data", verdict: "ok"},
	{id: "web", tail: "的数据", advice: "网页缓存、密码和登录状态都在这里，别整个删", kind: "data", verdict: "ok"},
	{id: "tidy", tail: "的数据", advice: "想腾地方，去它自己的设置里清缓存，别手动删", kind: "data", verdict: "ok"},
	{id: "later", tail: "的数据", advice: "还没同步上去的内容可能只在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "auto", tail: "", advice: "没来得及保存的内容可能在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "rec", tail: "的数据", advice: "你录的东西可能只存在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "word", tail: "的数据", advice: "你打字攒下的词库在这里，别手动删", kind: "data", verdict: "ok"},
	{id: "ask", tail: "的数据", advice: "和 AI 的聊天记录可能在这里，别手动删", kind: "data", verdict: "ok"},

	{id: "save", tail: "的存档和设置", advice: "删了游戏进度可能就没了，要留着", kind: "data", verdict: "ok"},
	{id: "play", tail: "的数据", advice: "不玩了可以直接卸载，别手动删", kind: "data", verdict: "ok", prog: "不玩了可以直接卸载"},
	{id: "emu", tail: "的数据", advice: "模拟器里的游戏和账号可能在这里，别手动删", kind: "data", verdict: "ok", prog: "里面装的手机游戏也在这里，不用了可以直接卸载"},

	{id: "drive", tail: "的数据", advice: "硬件要用，别手动删", kind: "data", verdict: "ok", prog: "硬件要靠它工作，别删"},
	{id: "share", tail: "", advice: "几个软件一起用的，别手动删", kind: "app", verdict: "ok", prog: "几个软件一起用的，别手动删"},
	{id: "fix", tail: "", advice: "别删，删了以后软件会卸不掉", kind: "sys", verdict: "ok"},
	{id: "shader", tail: "的画面加速文件", advice: "平时不用管；空间紧张时可以清，下次进游戏会慢一会儿", kind: "cache", verdict: "ok"},
	{id: "setup", tail: "留下的安装文件", advice: "装完就用不上了，可以删", kind: "cache", verdict: "ask"},
	{id: "media", tail: "留下的安装文件", advice: "装完一般用不上了，以后打补丁可能还要用，建议挪到别的盘", kind: "cache", verdict: "ask"},
	{id: "driver", tail: "", advice: "可以进去删 latest 和名字像乱码的文件夹，别的留着", kind: "cache", verdict: "ask"},
	{id: "cache", tail: "的缓存", advice: "可以删，再用会自动重建", kind: "cache", verdict: "ask"},
	{id: "phone", tail: "的备份", advice: "手机里的照片和聊天记录可能只备份在这里，确定不要了再删", kind: "data", verdict: "ask"},

	{id: "got", tail: "下载的文件", advice: "看完、装完的可以删，想留的建议搬到别的盘", kind: "mine", verdict: "ask"},
	{id: "sync", tail: "同步的文件", advice: "同步的文件，删了云端也会一起删", kind: "mine", verdict: "ask"},
	{id: "work", tail: "里的项目", advice: "多半是你自己做的东西，别误删", kind: "mine", verdict: "ask"},
	{id: "mine", tail: "", advice: "多半是你自己存的东西，别误删", kind: "mine", verdict: "ask"},
	{id: "vm", tail: "的虚拟机", advice: "每个虚拟机都是一整套系统，删了里面的东西就全没了", kind: "mine", verdict: "ask"},

	{id: "dev", tail: "的数据", advice: "开发工具自己的设置和数据，别手动删", kind: "model", verdict: "ok"},
	{id: "edit", tail: "的设置和缓存", advice: "别手动删", kind: "model", verdict: "ok"},
	{id: "db", tail: "的数据", advice: "数据库里的内容可能在这里，删了就没了", kind: "model", verdict: "ok", prog: "数据库里的内容可能也在这里，确定不要了再卸载"},
	{id: "site", tail: "的数据", advice: "你做的网站和数据库可能都在这里，别手动删", kind: "model", verdict: "ok"},
	{id: "pkg", tail: "下载的安装包", advice: "不用了可以删，再用会重新下载", kind: "model", verdict: "ask"},
	{id: "again", tail: "", advice: "不用了可以删，再用会重新下载", kind: "model", verdict: "ask"},
	{id: "tool", tail: "", advice: "不做开发可以删，再用要重新安装", kind: "model", verdict: "ask"},
	{id: "env", tail: "", advice: "不用的环境可以进去删掉", kind: "model", verdict: "ask"},
	{id: "plug", tail: "的插件", advice: "不用的插件可以在编辑器里卸载", kind: "model", verdict: "ok"},
	{id: "model", tail: "下载的模型", advice: "不用的模型可以删，再用会重新下载", kind: "model", verdict: "ask"},
	{id: "agent", tail: "的数据", advice: "和 AI 的对话记录和设置在这里，别手动删", kind: "model", verdict: "ok"},
	{id: "key", tail: "", advice: "登录别的电脑或服务器用的，删了可能就登不上了", kind: "model", verdict: "ok"},
	{id: "linux", tail: "系统", advice: "里面是一整套 Linux 系统，删了就全没了", kind: "model", verdict: "ok"},
}

var names = []Name{
	// ---- 腾讯 ----
	{`tencent`, ``, "腾讯软件", "Tencent", "maker"},
	{`tencent\qq`, ``, "QQ", "QQ", "chat"},
	{`tencent\qqnt`, ``, "QQ", "QQ", "chat"},
	{`tencent\tim`, ``, "TIM", "TIM", "chat"},
	{`tencent\wechat`, ``, "微信", "WeChat", "chat"},
	{`tencent\weixin`, ``, "微信", "WeChat", "chat"},
	{`tencent\xwechat`, ``, "微信", "WeChat", "chat"},
	{`tencent\wxwork`, ``, "企业微信", "WeCom", "chat"},
	{`tencent\wemeet`, ``, "腾讯会议", "Tencent Meeting", ""},
	{`tencent\voovmeeting`, ``, "腾讯会议国际版", "VooV Meeting", ""},
	{`tencent\qqlive`, ``, "腾讯视频", "Tencent Video", ""},
	{`tencent\qqmusic`, ``, "QQ 音乐", "QQMusic", ""},
	{`tencent\qqbrowser`, ``, "QQ 浏览器", "QQ Browser", "web"},
	{`tencent\qqpcmgr`, ``, "腾讯电脑管家", "Tencent PC Manager", ""},
	{`tencent\qqpinyin`, ``, "QQ 拼音输入法", "QQ Pinyin", "word"},
	{`tencent\wetype`, ``, "微信输入法", "WeType", "word"},
	{`tencent\wegame`, ``, "WeGame", "WeGame", "play"},
	{`tencent\mobilegamepc`, ``, "腾讯手游助手", "Tencent GameLoop", "emu"},
	{`tencent\androws`, ``, "腾讯应用宝", "Tencent Androws", "emu"},
	{`tencent\yuanbao`, ``, "腾讯元宝", "Tencent Yuanbao", "ask"},
	{`tencent\deskgo`, ``, "腾讯桌面整理", "Tencent DeskGo", ""},
	{`tencent\foxmail`, ``, "Foxmail", "Foxmail", "mail"},
	{`tencent\start`, ``, "START 云游戏", "START Cloud Gaming", "play"},
	{`tencent\微信开发者工具`, ``, "微信开发者工具", "WeChat DevTools", "dev"},
	{`qq`, `RL`, "QQ", "QQ", "chat"},
	{`qqex`, `R`, "QQ 小程序", "QQ mini programs", ""},
	{`qq_guild`, `R`, "QQ 频道", "QQ Channels", "chat"},
	{`qqnt`, `F`, "QQ", "QQ", "chat"},
	{`wechat`, `LRF`, "微信", "WeChat", "chat"},
	{`weixin`, `LRF`, "微信", "WeChat", "chat"},
	{`wxwork`, `F`, "企业微信", "WeCom", "chat"},
	{`wemeet`, `F`, "腾讯会议", "Tencent Meeting", ""},
	{`qqmusic`, `LF`, "QQ 音乐", "QQMusic", ""},
	{`qqpcmgr`, ``, "腾讯电脑管家", "Tencent PC Manager", ""},
	{`qqbrowser`, `LF`, "QQ 浏览器", "QQ Browser", "web"},
	{`wegame`, ``, "WeGame", "WeGame", "play"},
	{`wegameminiloader*`, `LR`, "WeGame", "WeGame", "play"},
	{`wegameapps`, `CF`, "WeGame 游戏", "WeGame games", "play"},
	{`txgameassistant`, ``, "腾讯手游助手", "Tencent GameLoop", "emu"},
	{`anticheatexpert`, `PF`, "腾讯 ACE 防作弊", "AntiCheatExpert", ""},
	{`foxmail*`, `RF`, "Foxmail", "Foxmail", "mail"},
	{`ima.copilot`, `LR`, "腾讯 ima", "Tencent ima", "ask"},
	{`微信开发者工具`, `LR`, "微信开发者工具", "WeChat DevTools", "dev"},
	{`xwechat_files`, `UD`, "微信", "WeChat", "chat"},
	{`wechat files`, `UD`, "微信", "WeChat", "chat"},
	{`wxwork`, `UD`, "企业微信", "WeCom", "chat"},
	{`tencent files`, `UD`, "QQ", "QQ", "chat"},
	{`qmdownload`, `C`, "腾讯电脑管家", "Tencent PC Manager", "got"},

	// ---- 字节跳动 ----
	{`bytedance`, ``, "字节跳动软件", "ByteDance", "maker"},
	{`larkshell`, `LR`, "飞书", "Feishu (Lark)", "chat"},
	{`larkinternational`, `LR`, "飞书国际版", "Lark", "chat"},
	{`feishu`, `LF`, "飞书", "Feishu (Lark)", ""},
	{`lark`, `LRF`, "飞书国际版", "Lark", "chat"},
	{`jianyingpro`, ``, "剪映", "JianyingPro (CapCut)", "draft"},
	{`jianyingpro drafts`, `UDC`, "剪映的草稿", "JianyingPro (CapCut) drafts", "drafts"},
	{`capcut`, `LRPF`, "剪映国际版", "CapCut", "draft"},
	{`capcut drafts`, `UDC`, "剪映国际版的草稿", "CapCut drafts", "drafts"},
	{`douyin`, ``, "抖音", "Douyin", ""},
	{`webcast_mate`, `RLF`, "抖音直播伴侣", "Douyin Live Companion", ""},
	{`tiktok live studio`, `RLF`, "TikTok 直播工具", "TikTok LIVE Studio", ""},
	{`doubao`, ``, "豆包", "Doubao", "ask"},
	{`sodamusic`, `LRF`, "汽水音乐", "Soda Music", ""},
	{`soda music`, `LRF`, "汽水音乐", "Soda Music", ""},
	{`trae`, `F`, "Trae", "Trae", ""},
	{`trae cn`, `R`, "代码编辑器", "Code editor", "edit"},
	{`trae cn`, `F`, "Trae", "Trae", ""},

	// ---- 阿里巴巴 ----
	{`alibaba`, ``, "阿里巴巴软件", "Alibaba", "maker"},
	{`dingtalk*`, ``, "钉钉", "DingTalk", "chat"},
	{`dingding`, `F`, "钉钉", "DingTalk", "chat"},
	{`dingtalk`, `D`, "钉钉", "DingTalk", "chat"},
	{`aliworkbench`, `RLF`, "千牛", "Qianniu", "chat"},
	{`aliim`, `RL`, "阿里旺旺", "AliWangWang", "chat"},
	{`aliwangwang`, ``, "阿里旺旺", "AliWangWang", "chat"},
	{`adrive`, `RLF`, "阿里云盘", "aDrive (Aliyun Drive)", ""},
	{`quark`, ``, "夸克", "Quark", "web"},
	{`quark-cloud-drive`, `R`, "夸克网盘", "Quark Drive", ""},
	{`uc`, `L`, "UC 浏览器", "UC Browser", "web"},
	{`ucbrowser`, `LRF`, "UC 浏览器", "UC Browser", "web"},
	{`youku*`, `LRF`, "优酷", "Youku", ""},
	{`tongyi`, `R`, "通义千问", "Tongyi Qianwen", "ask"},
	{`yuque-desktop`, `R`, "语雀", "Yuque", "later"},
	{`taobao`, `RL`, "淘宝", "Taobao", ""},

	// ---- 百度 ----
	{`baidu`, ``, "百度软件", "Baidu", "maker"},
	{`baidunetdisk`, ``, "百度网盘", "Baidu Netdisk", ""},
	{`baiduyunguanjia`, `RF`, "百度网盘", "Baidu Netdisk", ""},
	{`baiduyunkernel`, `RL`, "百度网盘", "Baidu Netdisk", ""},
	{`baidunetdiskdownload`, `CUD`, "百度网盘", "Baidu Netdisk", "got"},
	{`baidusyncdisk`, `CUD`, "百度网盘", "Baidu Netdisk", "sync"},
	{`baidupinyin`, `WRPLF`, "百度输入法", "Baidu Input", "word"},
	{`bdtranslateclient`, `R`, "百度翻译", "Baidu Translate", ""},

	// ---- 网易 ----
	{`netease`, ``, "网易软件", "NetEase", "maker"},
	{`cloudmusic`, `LRF`, "网易云音乐", "NetEase Cloud Music", "tidy"},
	{`netease\cloudmusic`, ``, "网易云音乐", "NetEase Cloud Music", "tidy"},
	{`cloudmusic`, `C`, "网易云音乐", "NetEase Cloud Music", "got"},
	{`netease\uu`, ``, "网易 UU 加速器", "NetEase UU Booster", ""},
	{`gameviewer`, ``, "网易 UU 远程", "NetEase UU Remote", ""},
	{`mailmaster`, ``, "网易邮箱大师", "NetEase Mail Master", "mail"},
	{`mailmasterdata`, `CUD`, "网易邮箱大师", "NetEase Mail Master", "mail"},
	{`mumu*`, ``, "网易 MuMu 模拟器", "MuMu Player", "emu"},
	{`mumusharedfolder`, `D`, "网易 MuMu 模拟器和电脑共用的文件夹", "Folder shared with MuMu Player", "mine"},
	{`youdao`, ``, "有道软件", "Youdao", "maker"},
	{`youdao\dict`, ``, "有道词典", "Youdao Dictionary", ""},
	{`youdao\deskdict`, ``, "有道词典", "Youdao Dictionary", ""},
	{`yodao`, `L`, "有道词典", "Youdao Dictionary", ""},
	{`ynote`, ``, "有道云笔记", "Youdao Note", "later"},
	{`ynote-desktop`, `LR`, "有道云笔记", "Youdao Note", "later"},
	{`youdaonote`, ``, "有道云笔记", "Youdao Note", "later"},
	{`fevergames`, `LRPF`, "网易发烧游戏", "NetEase FeverGames", "play"},

	// ---- 听歌、看视频 ----
	{`kugou*`, `LRPF`, "酷狗音乐", "KuGou Music", ""},
	{`kugou`, `C`, "酷狗音乐", "KuGou Music", "got"},
	{`kuwo*`, `LRPF`, "酷我音乐", "Kuwo Music", ""},
	{`kwmusic`, `LRPF`, "酷我音乐", "Kuwo Music", ""},
	{`kwdownload`, `CUD`, "酷我音乐", "Kuwo Music", "got"},
	{`iqiyi`, ``, "爱奇艺", "iQIYI", ""},
	{`iqiyi video`, ``, "爱奇艺", "iQIYI", ""},
	{`qycache`, `C`, "爱奇艺", "iQIYI", "got"},
	{`bilibili`, `LRF`, "哔哩哔哩", "Bilibili", ""},
	{`livehime`, `LRF`, "哔哩哔哩直播姬", "Bilibili Livehime", ""},
	{`bcut`, `LR`, "必剪", "Bcut", "draft"},
	{`mgtv`, `LRF`, "芒果 TV", "Mango TV", ""},
	{`芒果tv`, `LR`, "芒果 TV", "Mango TV", ""},
	{`kwai`, `LRF`, "快手", "Kuaishou", ""},
	{`kwailive`, `LRF`, "快手直播伴侣", "Kuaishou Live Companion", ""},
	{`huyapclive`, `LR`, "虎牙直播伴侣", "Huya Live Companion", ""},
	{`huyaclient`, `LRF`, "虎牙直播", "Huya", ""},
	{`douyupc`, `LR`, "斗鱼直播", "Douyu", ""},
	{`douyulive`, `LR`, "斗鱼直播", "Douyu", ""},
	{`potplayer*`, ``, "PotPlayer 播放器", "PotPlayer", ""},
	{`daum`, `RLPF`, "PotPlayer 播放器", "PotPlayer", ""},
	{`vlc`, `RL`, "VLC 播放器", "VLC media player", ""},
	{`videolan`, `F`, "VLC 播放器", "VLC media player", ""},
	{`foobar2000*`, `RLF`, "foobar2000 播放器", "foobar2000", ""},
	{`spotify`, `LRF`, "Spotify", "Spotify", "tidy"},
	{`lx-music-desktop`, `LRF`, "洛雪音乐", "LX Music", ""},
	{`ximalaya*`, `LRF`, "喜马拉雅", "Ximalaya", ""},

	// ---- 网盘、下载、传文件 ----
	{`thunder network`, ``, "迅雷", "Xunlei (Thunder)", ""},
	{`thunder`, `LRF`, "迅雷", "Xunlei (Thunder)", ""},
	{`thunderx`, `R`, "迅雷", "Xunlei (Thunder)", ""},
	{`xunlei`, `LRPF`, "迅雷", "Xunlei (Thunder)", ""},
	{`迅雷下载`, `CUD`, "迅雷", "Xunlei (Thunder)", "got"},
	{`tddownload`, `CUD`, "迅雷", "Xunlei (Thunder)", "got"},
	{`thunderdownload`, `CUD`, "迅雷", "Xunlei (Thunder)", "got"},
	{`115chrome`, `LF`, "115 浏览器", "115 Browser", "web"},
	{`123pan`, `LRF`, "123 云盘", "123Pan", ""},
	{`ecloud`, `R`, "天翼云盘", "China Telecom eCloud", ""},
	{`weiyunapp`, `R`, "腾讯微云", "Tencent Weiyun", ""},
	{`pikpak`, `LRF`, "PikPak 网盘", "PikPak", ""},
	{`idm`, `R`, "IDM 下载器", "Internet Download Manager", ""},
	{`internet download manager`, `F`, "IDM 下载器", "Internet Download Manager", ""},
	{`motrix`, `LRF`, "Motrix 下载器", "Motrix", ""},
	{`qbittorrent`, `LRF`, "qBittorrent 下载器", "qBittorrent", ""},
	{`transmission`, `LRPF`, "Transmission 下载器", "Transmission", ""},
	{`bittorrent`, `RLF`, "BitTorrent 下载器", "BitTorrent", ""},
	{`utorrent`, `RLF`, "µTorrent 下载器", "uTorrent", ""},
	{`dropbox`, `LRPF`, "Dropbox 网盘", "Dropbox", ""},
	{`dropbox`, `U`, "Dropbox 网盘", "Dropbox", "sync"},
	{`iclouddrive`, `U`, "iCloud 云盘", "iCloud Drive", "sync"},
	{`icloudphotos`, `U`, "iCloud 照片", "iCloud Photos", "sync"},
	{`synologydrive`, `L`, "群晖 Drive", "Synology Drive", ""},
	{`synologydrive`, `U`, "群晖 Drive", "Synology Drive", "sync"},
	{`org.localsend`, `RL`, "LocalSend 传文件", "LocalSend", ""},
	{`localsend`, `F`, "LocalSend 传文件", "LocalSend", ""},

	// ---- 手机、远程控制 ----
	{`o+connect`, `RLPF`, "OPPO 互联", "OPPO O+ Connect", ""},
	{`pcsuite`, `R`, "vivo 办公套件", "vivo Office Kit", "later"},
	{`hisuite`, `LRPF`, "华为手机助手", "Huawei HiSuite", ""},
	{`hisuite`, `D`, "华为手机", "Huawei phone", "phone"},
	{`apple computer\mobilesync`, `R`, "iPhone 和 iPad", "iPhone and iPad", "phone"},
	{`apple\mobilesync`, `UR`, "iPhone 和 iPad", "iPhone and iPad", "phone"},
	{`apple computer`, `R`, "iTunes 和 iPhone", "iTunes and iPhone", "phone"},
	{`apple computer`, `LP`, "iTunes", "iTunes", ""},
	{`apple`, `PF`, "苹果软件", "Apple", ""},
	{`itunes`, `F`, "iTunes", "iTunes", ""},
	{`i4tools*`, `RLF`, "爱思助手", "i4Tools", ""},
	{`oray`, ``, "向日葵远程控制", "Sunlogin (AweSun)", ""},
	{`todesk`, ``, "ToDesk 远程控制", "ToDesk", ""},
	{`teamviewer`, ``, "TeamViewer 远程控制", "TeamViewer", ""},
	{`anydesk`, `RPF`, "AnyDesk 远程控制", "AnyDesk", ""},
	{`rustdesk`, `RLF`, "RustDesk 远程控制", "RustDesk", ""},
	{`parsec`, `RPF`, "Parsec 远程控制", "Parsec", ""},

	// ---- 办公、笔记、邮件 ----
	{`kingsoft`, ``, "WPS", "WPS", "draft"},
	{`wps office`, `LF`, "WPS", "WPS Office", ""},
	{`kingsoft\wps cloud files`, `LR`, "WPS 云文档", "WPS cloud documents", "later"},
	{`wps cloud files`, `UD`, "WPS 云文档", "WPS cloud documents", "later"},
	{`wpsdrive`, `UD`, "WPS 云文档", "WPS cloud documents", "later"},
	{`foxit software`, ``, "福昕 PDF", "Foxit PDF", ""},
	{`sogoupdf`, `LRF`, "搜狗 PDF", "Sogou PDF", ""},
	{`wondershare`, ``, "万兴软件", "Wondershare", "maker"},
	{`edrawsoft`, ``, "亿图图示", "EdrawMax", "draft"},
	{`xmind*`, `RLF`, "Xmind 思维导图", "Xmind", "draft"},
	{`evernote`, `LRF`, "Evernote 笔记", "Evernote", "later"},
	{`yinxiang biji`, `LRF`, "印象笔记", "Yinxiang Biji", "later"},
	{`notion`, `LRF`, "Notion 笔记", "Notion", "later"},
	{`obsidian`, `LRF`, "Obsidian 笔记", "Obsidian", ""},
	{`typora`, `RLF`, "Typora", "Typora", "draft"},
	{`joplin`, `RF`, "Joplin 笔记", "Joplin", "note"},
	{`.config\joplin-desktop`, `U`, "Joplin 笔记", "Joplin", "note"},
	{`siyuan`, `U`, "思源笔记", "SiYuan", "note"},
	{`logseq`, `RLF`, "Logseq 笔记", "Logseq", ""},
	{`mubu`, `LRF`, "幕布", "Mubu", "later"},
	{`shimo`, `LRF`, "石墨文档", "Shimo Docs", ""},
	{`zotero`, `LRF`, "Zotero 文献管理", "Zotero", ""},
	{`zotero`, `U`, "你用 Zotero 收藏的文献", "Your Zotero library", "mine"},
	{`endnote`, `RF`, "EndNote 文献管理", "EndNote", ""},
	{`ttkn`, `RLPF`, "CAJViewer 知网阅读器", "CAJViewer", ""},
	{`calibre`, `R`, "Calibre 电子书管理", "calibre", ""},
	{`calibre-cache`, `L`, "Calibre 电子书管理", "calibre", "cache"},
	{`calibre library`, `UD`, "你放进 Calibre 的电子书", "Your calibre library", "mine"},
	{`libreoffice`, `RLF`, "LibreOffice", "LibreOffice", ""},
	{`thunderbird`, `RL`, "Thunderbird 邮件", "Thunderbird", "mail"},
	{`mozilla thunderbird`, `F`, "Thunderbird 邮件", "Thunderbird", "mail"},
	{`geogebra*`, `LRF`, "GeoGebra 数学画板", "GeoGebra", ""},
	{`seewo`, ``, "希沃白板", "Seewo EasiNote", "draft"},
	{`cxstudy`, `LRF`, "学习通", "Chaoxing Study", ""},
	{`grandsoft`, ``, "广联达软件", "Glodon", ""},
	{`grandsoft projects`, `D`, "广联达", "Glodon", "work"},
	{`islide`, `RLPF`, "iSlide PPT 插件", "iSlide", ""},
	{`officeplus`, `L`, "微软 OfficePLUS", "Microsoft OfficePLUS", ""},
	{`microsoft officeplus`, `PF`, "微软 OfficePLUS", "Microsoft OfficePLUS", ""},

	// ---- 输入法 ----
	{`sogou`, ``, "搜狗软件", "Sogou", "maker"},
	{`sogouinput*`, ``, "搜狗输入法", "Sogou Input", "word"},
	{`sogoupy*`, `WLR`, "搜狗输入法", "Sogou Input", "word"},
	{`sogouwb*`, `WLR`, "搜狗五笔输入法", "Sogou Wubi", "word"},
	{`sogouexplorer`, `RLF`, "搜狗浏览器", "Sogou Browser", "web"},
	{`iflytek`, ``, "讯飞输入法和讯飞软件", "iFlytek", ""},
	{`ifly info tek`, `F`, "讯飞输入法", "iFlytek Input", ""},
	{`rime`, `R`, "小狼毫输入法", "Weasel (Rime)", "word"},

	// ---- 安全、清理、驱动 ----
	{`360*`, `F`, "360 安全软件", "360", ""},
	{`360safe`, `RLPF`, "360 安全卫士", "360 Total Security", ""},
	{`360zip`, `RF`, "360 压缩", "360Zip", ""},
	{`360se6`, `RF`, "360 安全浏览器", "360 Secure Browser", "web"},
	{`360chrome`, `LF`, "360 极速浏览器", "360 Extreme Browser", "web"},
	{`360chromex`, `LF`, "360 极速浏览器", "360 Extreme Browser", "web"},
	{`360downloads`, `C`, "360", "360", "got"},
	{`360sandbox`, `C`, "360 隔离沙箱", "360 sandbox", ""},
	{`huorong`, ``, "火绒安全软件", "Huorong Security", ""},
	{`ludashi`, ``, "鲁大师", "Ludashi", ""},
	{`2345soft`, ``, "2345 软件", "2345", ""},
	{`2345explorer`, `LRF`, "2345 浏览器", "2345 Browser", "web"},
	{`haozip`, `RF`, "2345 好压", "HaoZip", ""},
	{`drivethelife`, ``, "驱动人生", "DriveTheLife", ""},
	{`dtlsoft`, ``, "驱动人生", "DriveTheLife", ""},
	{`kaspersky lab`, `PF`, "卡巴斯基杀毒软件", "Kaspersky", ""},
	{`avast software`, `PF`, "Avast 杀毒软件", "Avast", ""},
	{`avg`, `PF`, "AVG 杀毒软件", "AVG", ""},
	{`eset`, `PF`, "ESET 杀毒软件", "ESET", ""},
	{`mcafee`, `PF`, "迈克菲杀毒软件", "McAfee", ""},
	{`malwarebytes`, `PF`, "Malwarebytes 杀毒软件", "Malwarebytes", ""},
	{`iobit`, ``, "IObit 软件", "IObit", ""},

	// ---- 聊天、开会 ----
	{`telegram desktop`, `RF`, "Telegram", "Telegram", "chat"},
	{`whatsapp`, `LR`, "WhatsApp", "WhatsApp", "chat"},
	{`discord*`, `LR`, "Discord", "Discord", ""},
	{`slack`, `LR`, "Slack", "Slack", ""},
	{`zoom`, `RLPF`, "Zoom 会议", "Zoom", ""},
	{`zoom`, `D`, "Zoom 会议的录像", "Zoom recordings", "mine"},
	{`skype`, `RLP`, "Skype", "Skype", "chat"},
	{`signal`, `R`, "Signal", "Signal", "chat"},
	{`line`, `L`, "LINE", "LINE", "chat"},
	{`kakao`, `LRF`, "KakaoTalk", "KakaoTalk", "chat"},
	{`viberpc`, `R`, "Viber", "Viber", "chat"},
	{`viber`, `L`, "Viber", "Viber", ""},
	{`kook`, `RLF`, "KOOK 语音", "KOOK", ""},
	{`kaiheila`, `RLF`, "KOOK 语音", "KOOK", ""},
	{`oopz`, `RLF`, "Oopz 语音", "Oopz", ""},
	{`oopz.cn`, `R`, "Oopz 语音", "Oopz", ""},
	{`duowan`, `RLPF`, "YY 语音", "YY", ""},
	{`ts3client`, `R`, "TeamSpeak 语音", "TeamSpeak", ""},

	// ---- 浏览器 ----
	{`google`, ``, "谷歌软件（Chrome 等）", "Google", "maker"},
	{`google\chrome`, ``, "Chrome 浏览器", "Google Chrome", "web"},
	{`google\chrome beta`, `LF`, "Chrome 浏览器测试版", "Google Chrome Beta", "web"},
	{`google\drivefs`, `L`, "Google 云端硬盘", "Google Drive", ""},
	{`google\googleupdater`, `LF`, "Chrome 自动更新", "Google updater", ""},
	{`google\update`, `LPF`, "Chrome 自动更新", "Google updater", ""},
	{`google\androidstudio*`, `LR`, "Android Studio", "Android Studio", "dev"},
	{`chromium`, `LF`, "Chromium 浏览器", "Chromium", "web"},
	{`mozilla`, `RLP`, "火狐浏览器", "Mozilla Firefox", "web"},
	{`mozilla firefox`, `F`, "火狐浏览器", "Mozilla Firefox", "web"},
	{`bravesoftware`, `LPF`, "Brave 浏览器", "Brave", "web"},
	{`opera software`, `RL`, "Opera 浏览器", "Opera", "web"},
	{`opera*`, `F`, "Opera 浏览器", "Opera", "web"},
	{`vivaldi`, `LF`, "Vivaldi 浏览器", "Vivaldi", "web"},
	{`zen`, `LR`, "Zen 浏览器", "Zen Browser", "web"},
	{`centbrowser`, `LF`, "百分浏览器", "Cent Browser", "web"},
	{`catsxpsoftware`, `LF`, "Catsxp 浏览器", "Catsxp Browser", "web"},
	{`maxthon*`, `RLF`, "傲游浏览器", "Maxthon", "web"},
	{`twinkstar`, `LF`, "星愿浏览器", "Twinkstar", "web"},
	{`the quark authors`, `R`, "夸克", "Quark", ""},

	// ---- AI 软件 ----
	{`claude`, `RLP`, "Claude 桌面版", "Claude desktop", "ask"},
	{`claude-3p`, `RL`, "Claude 桌面版", "Claude desktop", "ask"},
	{`openai`, `LR`, "ChatGPT 和 Codex", "OpenAI (ChatGPT, Codex)", "ask"},
	{`codex`, `RL`, "Codex", "Codex", "agent"},
	{`cherrystudio`, `RLF`, "Cherry Studio AI 助手", "Cherry Studio", "ask"},
	{`xyz.chatboxapp.app`, `RL`, "Chatbox AI 助手", "Chatbox", "ask"},
	{`kimi-desktop`, `RL`, "Kimi", "Kimi", "ask"},
	{`workbuddy`, `RLPF`, "腾讯 WorkBuddy", "Tencent WorkBuddy", "ask"},
	{`lm studio`, `RLF`, "LM Studio", "LM Studio", ""},
	{`lm-studio`, `LF`, "LM Studio", "LM Studio", ""},
	{`nomic.ai`, `LF`, "GPT4All", "GPT4All", "model"},
	{`comfyui`, `D`, "ComfyUI 的模型和画出来的图", "ComfyUI models and images", "mine"},
	{`comfyui`, `R`, "ComfyUI", "ComfyUI", ""},
	{`@comfyorgcomfyui-electron`, `LF`, "ComfyUI", "ComfyUI", ""},
	{`deepl_se`, `L`, "DeepL 翻译", "DeepL", ""},
	{`topaz labs*`, `LPF`, "Topaz 画质增强", "Topaz Labs", ""},
	{`.lmstudio`, `U`, "LM Studio", "LM Studio", "agent"},
	{`.lmstudio\models`, `U`, "LM Studio", "LM Studio", "model"},
	{`.cache\lm-studio`, `U`, "LM Studio", "LM Studio", "model"},
	{`.cherrystudio`, `U`, "Cherry Studio AI 助手", "Cherry Studio", "agent"},
	{`.claude`, `U`, "Claude Code", "Claude Code", "agent"},
	{`.codex`, `U`, "Codex", "Codex", "agent"},
	{`.cache\codex-runtimes`, `U`, "Codex 下载的运行环境", "Codex runtimes", "again"},
	{`.gemini`, `U`, "Gemini CLI", "Gemini CLI", "agent"},
	{`.opencode`, `U`, "OpenCode", "OpenCode", "agent"},
	{`.cache\opencode`, `U`, "OpenCode", "OpenCode", "cache"},
	{`.local\share\opencode`, `U`, "OpenCode", "OpenCode", "agent"},
	{`.openclaw`, `U`, "OpenClaw", "OpenClaw", "agent"},
	{`.copilot`, `U`, "GitHub Copilot", "GitHub Copilot", "agent"},
	{`.continue`, `U`, "Continue AI 编程插件", "Continue", "agent"},
	{`.qwen`, `U`, "通义千问 Qwen Code", "Qwen Code", "agent"},
	{`.lingma`, `U`, "通义灵码", "Tongyi Lingma", "agent"},
	{`.codeium`, `U`, "Windsurf 和 Codeium", "Windsurf (Codeium)", "agent"},
	{`.workbuddy`, `U`, "腾讯 WorkBuddy", "Tencent WorkBuddy", "agent"},
	{`opencode`, `LR`, "OpenCode", "OpenCode", "agent"},
	{`@opencode-aidesktop`, `F`, "OpenCode", "OpenCode", ""},
	{`ai.opencode.desktop`, `LR`, "OpenCode", "OpenCode", "agent"},
	{`.claude-mem`, `U`, "Claude Code 记忆插件", "claude-mem", "agent"},
	{`.triton`, `U`, "AI 加速组件 Triton", "Triton", "cache"},
	{`.torch`, `U`, "PyTorch", "PyTorch", "model"},
	{`.hermes`, `U`, "Hermes AI 助手", "Hermes Agent", "agent"},
	{`.easyocr`, `U`, "EasyOCR 文字识别", "EasyOCR", "model"},
	{`.u2net`, `U`, "rembg 抠图", "rembg", "model"},
	{`.insightface`, `U`, "InsightFace 人脸识别", "InsightFace", "model"},
	{`.deepface`, `U`, "DeepFace 人脸识别", "DeepFace", "model"},
	{`nltk_data`, `RU`, "NLTK 下载的语言数据", "NLTK language data", "again"},
	{`scikit_learn_data`, `U`, "scikit-learn 下载的示例数据", "scikit-learn sample data", "again"},
	{`tabnine`, `RL`, "Tabnine AI 编程插件", "Tabnine", "dev"},

	// ---- 设计、剪辑、三维 ----
	{`adobe`, ``, "Adobe 软件", "Adobe", "maker"},
	{`adobe`, `D`, "Adobe 软件存的项目和预设", "Projects and presets from Adobe apps", "mine"},
	{`adobe\common`, `LR`, "Adobe 剪辑软件", "Adobe video apps", "tidy"},
	{`adobe\adobe photoshop*`, `LRPF`, "Photoshop", "Adobe Photoshop", ""},
	{`adobe\adobe illustrator*`, `LRPF`, "Illustrator", "Adobe Illustrator", ""},
	{`adobe\adobe indesign*`, `LRPF`, "InDesign", "Adobe InDesign", ""},
	{`adobe\adobe premiere pro*`, `LRPF`, "Premiere 剪辑软件", "Adobe Premiere Pro", ""},
	{`adobe\premiere pro`, `LR`, "Premiere 剪辑软件", "Adobe Premiere Pro", ""},
	{`adobe\adobe after effects*`, `LRPF`, "After Effects", "Adobe After Effects", ""},
	{`adobe\after effects`, `LR`, "After Effects", "Adobe After Effects", ""},
	{`adobe\adobe audition*`, `LRPF`, "Audition", "Adobe Audition", ""},
	{`adobe\adobe media encoder*`, `LRPF`, "Adobe Media Encoder", "Adobe Media Encoder", ""},
	{`adobe\adobe lightroom*`, `LRPF`, "Lightroom", "Adobe Lightroom", ""},
	{`adobe\lightroom*`, `LR`, "Lightroom", "Adobe Lightroom", ""},
	{`adobe\adobe bridge*`, `LRPF`, "Adobe Bridge", "Adobe Bridge", ""},
	{`adobe\adobe creative cloud*`, `LRPF`, "Adobe Creative Cloud", "Adobe Creative Cloud", ""},
	{`adobe\acrobat*`, `LRPFW`, "Adobe Acrobat", "Adobe Acrobat", ""},
	{`adobe\coresync`, `LR`, "Adobe 云同步", "Adobe cloud sync", ""},
	{`com.adobe.dunamis`, `R`, "Adobe 软件", "Adobe", ""},
	{`autodesk`, ``, "Autodesk 软件", "Autodesk", "maker"},
	{`autodesk\autocad*`, `LRPF`, "AutoCAD", "AutoCAD", ""},
	{`autodesk\3ds*`, `LRPF`, "3ds Max", "3ds Max", ""},
	{`autodesk\maya*`, `LRPF`, "Maya", "Maya", ""},
	{`autodesk\revit*`, `LRPF`, "Revit", "Revit", ""},
	{`autodesk`, `C`, "Autodesk 软件", "Autodesk", "media"},
	{`blackmagic design`, ``, "达芬奇剪辑软件", "DaVinci Resolve", "draft"},
	{`blender foundation`, `RLF`, "Blender", "Blender", ""},
	{`maxon*`, ``, "Cinema 4D 和 Maxon 软件", "Cinema 4D (Maxon)", ""},
	{`sketchup`, `RLPF`, "SketchUp 草图大师", "SketchUp", ""},
	{`mcneel`, ``, "Rhino 犀牛", "Rhino", ""},
	{`dassaultsystemes`, `LRPF`, "达索软件", "Dassault Systemes", ""},
	{`solidworks*`, `LRPF`, "SOLIDWORKS", "SOLIDWORKS", ""},
	{`solidworks data*`, `C`, "SOLIDWORKS 标准零件库", "SOLIDWORKS Toolbox", ""},
	{`mathworks`, `LRP`, "MATLAB", "MATLAB", ""},
	{`matlab`, `F`, "MATLAB", "MATLAB", ""},
	{`originlab`, `LRPF`, "Origin 绘图软件", "OriginLab Origin", ""},
	{`lceda-pro`, `RLF`, "嘉立创 EDA", "LCEDA Pro", ""},
	{`lceda-pro`, `D`, "嘉立创 EDA", "LCEDA Pro", "work"},
	{`altium`, ``, "Altium Designer", "Altium Designer", ""},
	{`corel`, ``, "Corel 软件", "Corel", ""},
	{`figma`, `LR`, "Figma", "Figma", ""},
	{`figmaagent`, `L`, "Figma", "Figma", ""},
	{`meitu`, ``, "美图秀秀", "Meitu", ""},
	{`eagle`, `RLF`, "Eagle 素材管理", "Eagle", ""},
	{`gimp*`, `RLF`, "GIMP", "GIMP", ""},
	{`krita`, `RL`, "Krita 绘画", "Krita", ""},
	{`obs-studio`, `RPF`, "OBS 录屏直播", "OBS Studio", ""},
	{`bandicam*`, `RPF`, "Bandicam 录屏", "Bandicam", ""},
	{`audacity`, `RLF`, "Audacity 录音", "Audacity", ""},
	{`techsmith`, `LPF`, "Camtasia 和 Snagit", "TechSmith (Camtasia, Snagit)", "draft"},
	{`bambustudio`, `RF`, "拓竹 3D 打印", "Bambu Studio", ""},
	{`lively wallpaper`, `L`, "Lively 动态壁纸", "Lively Wallpaper", ""},

	// ---- 小工具 ----
	{`everything`, `RLF`, "Everything 搜索", "Everything", ""},
	{`utools`, `RLF`, "uTools", "uTools", ""},
	{`snipaste`, `RLF`, "Snipaste 截图", "Snipaste", ""},
	{`pixpin`, `RLF`, "PixPin 截图", "PixPin", ""},
	{`listary*`, `RF`, "Listary 搜索", "Listary", ""},
	{`flowlauncher`, `RL`, "Flow Launcher", "Flow Launcher", ""},
	{`ditto`, `RLF`, "Ditto 剪贴板", "Ditto", ""},
	{`trafficmonitor`, `RF`, "TrafficMonitor 网速显示", "TrafficMonitor", ""},
	{`rainmeter`, `RF`, "雨滴桌面 Rainmeter", "Rainmeter", ""},
	{`bandizip`, `RLF`, "Bandizip 压缩", "Bandizip", ""},
	{`winrar`, `RF`, "WinRAR 压缩", "WinRAR", ""},
	{`7-zip`, `RF`, "7-Zip 压缩", "7-Zip", ""},
	{`honeyview`, `RF`, "Honeyview 看图", "Honeyview", ""},
	{`xnview*`, `RF`, "XnView 看图", "XnView", ""},
	{`notepad++`, `RLF`, "Notepad++", "Notepad++", "draft"},
	{`sandboxie*`, `LF`, "Sandboxie 沙盒", "Sandboxie", ""},
	{`msi afterburner`, `F`, "微星显卡超频工具", "MSI Afterburner", ""},
	{`rivatuner statistics server`, `F`, "RTSS 帧数显示", "RivaTuner Statistics Server", ""},
	{`cpuid`, `F`, "CPU-Z 等硬件检测工具", "CPUID tools", ""},
	{`gamepp*`, `LRPF`, "游戏加加", "GamePP", ""},
	{`futuremark`, `LPF`, "3DMark 跑分软件", "3DMark", ""},
	{`ul`, `LP`, "3DMark 跑分软件", "3DMark", ""},
	{`io.github.clash-verge-rev.clash-verge-rev`, `LR`, "Clash Verge", "Clash Verge", ""},
	{`clash verge`, `F`, "Clash Verge", "Clash Verge", ""},
	{`clash_win`, `R`, "Clash for Windows", "Clash for Windows", ""},
	{`windowsinstallationassistant`, `F`, "Windows 升级助手", "Windows Installation Assistant", ""},
	{`quicker`, `LRPF`, "Quicker", "Quicker", ""},

	// ---- 游戏平台、加速器 ----
	{`steam`, ``, "Steam", "Steam", "play"},
	{`steam\steamapps`, `F`, "Steam 游戏", "Steam games", "play"},
	{`steamlibrary`, `C`, "Steam 游戏", "Steam games", "play"},
	{`epic games`, `F`, "Epic 游戏平台", "Epic Games", "maker"},
	{`epic games`, `PC`, "Epic 游戏", "Epic games", "play"},
	{`epicgameslauncher`, `L`, "Epic 游戏平台", "Epic Games Launcher", "play"},
	{`epic`, `P`, "Epic 游戏平台", "Epic Games", "play"},
	{`epic online services`, `LF`, "Epic 联机服务", "Epic Online Services", ""},
	{`ubisoft`, ``, "育碧", "Ubisoft", "maker"},
	{`ubisoft game launcher`, ``, "育碧游戏平台", "Ubisoft Connect", "play"},
	{`ea desktop`, ``, "EA 游戏平台", "EA app", "play"},
	{`eadesktop`, `L`, "EA 游戏平台", "EA app", "play"},
	{`electronic arts`, `LPF`, "EA 游戏平台", "EA app", "maker"},
	{`electronic arts`, `D`, "EA 游戏", "EA games", "save"},
	{`ea games`, `F`, "EA 游戏", "EA games", "maker"},
	{`ea games`, `C`, "EA 游戏", "EA games", "play"},
	{`origin`, `LRPF`, "EA Origin 游戏平台", "EA Origin", "play"},
	{`battle.net`, ``, "暴雪战网", "Battle.net", "play"},
	{`blizzard entertainment`, ``, "暴雪游戏", "Blizzard", "maker"},
	{`blizzard`, ``, "暴雪游戏", "Blizzard", "maker"},
	{`blizzard\hearthstone`, ``, "炉石传说", "Hearthstone", ""},
	{`blizzard entertainment\hearthstone`, ``, "炉石传说", "Hearthstone", ""},
	{`blizzard entertainment\overwatch`, ``, "守望先锋", "Overwatch", ""},
	{`blizzard entertainment\battle.net`, ``, "暴雪战网", "Battle.net", "play"},
	{`riot games`, `LPFC`, "拳头游戏（英雄联盟、无畏契约）", "Riot Games", "play"},
	{`riot vanguard`, `F`, "拳头 Vanguard 防作弊", "Riot Vanguard", ""},
	{`easyanticheat*`, `RPF`, "小蓝熊 EAC 防作弊", "Easy Anti-Cheat", ""},
	{`gog.com`, `LPF`, "GOG 游戏平台", "GOG Galaxy", "play"},
	{`gog galaxy`, `F`, "GOG 游戏平台", "GOG Galaxy", "play"},
	{`rockstar games`, `LPF`, "R 星游戏平台", "Rockstar Games Launcher", "play"},
	{`rockstar games`, `D`, "R 星游戏", "Rockstar games", "save"},
	{`socialclub`, `P`, "R 星游戏平台", "Rockstar Social Club", "play"},
	{`wargaming.net`, `RPF`, "战游（坦克世界、战舰世界）", "Wargaming", "play"},
	{`roblox*`, `LF`, "Roblox", "Roblox", "play"},
	{`overwolf`, `LRPF`, "Overwolf 游戏助手", "Overwolf", ""},
	{`wemod`, `LR`, "WeMod 游戏修改器", "WeMod", ""},
	{`curseforge`, `U`, "CurseForge 装的《我的世界》整合包和存档", "Minecraft modpacks and saves from CurseForge", "mine"},
	{`heyboxdesktop`, `LRF`, "小黑盒", "Heybox", ""},
	{`heybox*`, `LRF`, "小黑盒", "Heybox", ""},
	{`taptap`, `LRF`, "TapTap", "TapTap", "play"},
	{`wmpvp`, `LRF`, "完美世界竞技平台", "Perfect World Arena", "play"},
	{`perfectworldarena*`, `LRF`, "完美世界竞技平台", "Perfect World Arena", "play"},
	{`5eclient`, `LRF`, "5E 对战平台", "5EPlay", "play"},
	{`leigod*`, `LRPF`, "雷神加速器", "LeiGod Booster", ""},
	{`xunyou`, `LRPF`, "迅游加速器", "Xunyou Booster", ""},
	{`mihoyo`, `LRPF`, "米哈游启动器", "miHoYo Launcher", "play"},
	{`mihoyo`, `W`, "米哈游游戏", "miHoYo games", "play"},
	{`mihoyo\原神`, `W`, "《原神》", "Genshin Impact", "play"},
	{`mihoyo\崩坏：星穹铁道`, `W`, "《崩坏：星穹铁道》", "Honkai: Star Rail", "play"},
	{`mihoyo\绝区零`, `W`, "《绝区零》", "Zenless Zone Zero", "play"},
	{`mihoyo launcher`, `F`, "米哈游启动器和游戏", "miHoYo Launcher and games", "play"},
	{`hoyoplay`, `LRF`, "米哈游国际服启动器", "HoYoPlay", "play"},
	{`cognosphere`, `RW`, "米哈游国际服游戏", "HoYoverse games", "play"},
	{`genshin impact`, `FC`, "《原神》", "Genshin Impact", "play"},
	{`star rail`, `FC`, "《崩坏：星穹铁道》", "Honkai: Star Rail", "play"},
	{`hypergryph*`, `LRWPF`, "鹰角网络游戏", "Hypergryph", "play"},
	{`hypergryph\endfield`, `W`, "《明日方舟：终末地》", "Arknights: Endfield", "play"},
	{`krlauncher`, `R`, "库洛游戏启动器", "Kuro Games Launcher", "play"},
	{`kurogame`, `W`, "库洛游戏", "Kuro Games", "play"},
	{`wuthering waves`, `FC`, "《鸣潮》", "Wuthering Waves", "play"},
	{`infinitynikki launcher`, `LF`, "《无限暖暖》启动器", "Infinity Nikki launcher", "play"},

	// ---- 安卓模拟器 ----
	{`leidian*`, `RLPFC`, "雷电模拟器", "LDPlayer", "emu"},
	{`ldplayer*`, `RLPFC`, "雷电模拟器", "LDPlayer", "emu"},
	{`xuanzhi*`, `R`, "雷电模拟器", "LDPlayer", "emu"},
	{`xuanzhi*`, `D`, "雷电模拟器和电脑共用的文件夹", "Folder shared with LDPlayer", "mine"},
	{`changzhi*`, `RLFC`, "雷电模拟器", "LDPlayer", "emu"},
	{`bluestacks*`, `RLPF`, "蓝叠模拟器", "BlueStacks", "emu"},
	{`nox`, `LRF`, "夜神模拟器", "NoxPlayer", "emu"},
	{`bignox`, `LRF`, "夜神模拟器", "NoxPlayer", "emu"},
	{`.bignox`, `U`, "夜神模拟器", "NoxPlayer", "emu"},
	{`nox_share`, `U`, "夜神模拟器和电脑共用的文件夹", "Folder shared with NoxPlayer", "mine"},
	{`microvirt`, `LRF`, "逍遥模拟器", "MEmu Play", "emu"},

	// ---- 游戏存档 ----
	{`my games`, `D`, "好几个游戏", "Several games", "save"},
	{`saved games`, `D`, "好几个游戏", "Several games", "save"},
	{`b1`, `L`, "《黑神话：悟空》", "Black Myth: Wukong", "save"},
	{`projectpbz`, `L`, "《影之刃零》", "Phantom Blade Zero", "save"},
	{`pbz`, `P`, "《影之刃零》", "Phantom Blade Zero", "save"},
	{`eldenring`, `R`, "《艾尔登法环》", "Elden Ring", "save"},
	{`nightreign`, `R`, "《艾尔登法环：黑夜君临》", "Elden Ring Nightreign", "save"},
	{`sekiro`, `R`, "《只狼》", "Sekiro", "save"},
	{`darksoulsiii`, `R`, "《黑暗之魂 3》", "Dark Souls III", "save"},
	{`darksoulsii`, `R`, "《黑暗之魂 2》", "Dark Souls II", "save"},
	{`armoredcore6`, `R`, "《装甲核心 6》", "Armored Core VI", "save"},
	{`pal`, `L`, "《幻兽帕鲁》", "Palworld", "save"},
	{`sandfall`, `L`, "《光与影：33号远征队》", "Clair Obscur: Expedition 33", "save"},
	{`sb`, `L`, "《剑星》", "Stellar Blade", "save"},
	{`liesofp`, `L`, "《匹诺曹的谎言》", "Lies of P", "save"},
	{`hogwarts legacy`, `LP`, "《霍格沃茨之遗》", "Hogwarts Legacy", "save"},
	{`tslgame`, `L`, "《绝地求生》", "PUBG", "play"},
	{`fortnitegame`, `L`, "《堡垒之夜》", "Fortnite", "play"},
	{`valorant`, `L`, "《无畏契约》", "VALORANT", "play"},
	{`discovery`, `L`, "《THE FINALS》", "THE FINALS", "play"},
	{`marvel`, `L`, "《漫威争锋》", "Marvel Rivals", "play"},
	{`marvelrivals_launcher`, `L`, "《漫威争锋》启动器", "Marvel Rivals launcher", "play"},
	{`calabiyau`, `L`, "《卡拉彼丘》", "Strinova (CalabiYau)", "play"},
	{`pioneergame`, `L`, "《ARC Raiders》", "ARC Raiders", "play"},
	{`warframe`, `L`, "《星际战甲》", "Warframe", "play"},
	{`deadbydaylight`, `L`, "《黎明杀机》", "Dead by Daylight", "play"},
	{`readyornot`, `L`, "《严阵以待》", "Ready or Not", "save"},
	{`scum`, `L`, "《SCUM》", "SCUM", "save"},
	{`stalker2`, `L`, "《潜行者 2》", "S.T.A.L.K.E.R. 2", "save"},
	{`remnant2`, `LS`, "《遗迹 2》", "Remnant II", "save"},
	{`factorygame`, `L`, "《幸福工厂》", "Satisfactory", "save"},
	{`manorlords`, `L`, "《庄园领主》", "Manor Lords", "save"},
	{`ittakestwo`, `L`, "《双人成行》", "It Takes Two", "save"},
	{`splitfiction`, `L`, "《双影奇境》", "Split Fiction", "save"},
	{`sifu`, `L`, "《师父》", "Sifu", "save"},
	{`hk_project`, `L`, "《迷失》", "Stray", "save"},
	{`swgame`, `L`, "《星球大战 绝地》", "Star Wars Jedi", "save"},
	{`tekken 8`, `L`, "《铁拳 8》", "Tekken 8", "save"},
	{`subnautica2`, `L`, "《深海迷航 2》", "Subnautica 2", "save"},
	{`undertale`, `L`, "《传说之下》", "Undertale", "save"},
	{`deltarune`, `L`, "《三角符文》", "Deltarune", "save"},
	{`geometrydash`, `L`, "《几何冲刺》", "Geometry Dash", "save"},
	{`beamng*`, `L`, "《BeamNG 赛车》", "BeamNG.drive", "save"},
	{`forzahorizon4`, `L`, "《极限竞速：地平线 4》", "Forza Horizon 4", "save"},
	{`forzahorizon5`, `L`, "《极限竞速：地平线 5》", "Forza Horizon 5", "save"},
	{`forzahorizon6`, `L`, "《极限竞速：地平线 6》", "Forza Horizon 6", "save"},
	{`larian studios`, `LD`, "《博德之门 3》和《神界：原罪》", "Larian games (Baldur's Gate 3)", "save"},
	{`cd projekt red`, `LS`, "《赛博朋克 2077》", "Cyberpunk 2077", "save"},
	{`the witcher 3`, `D`, "《巫师 3》", "The Witcher 3", "save"},
	{`firaxis games`, `L`, "《文明》", "Civilization", "save"},
	{`the creative assembly`, `R`, "《全面战争》", "Total War", "save"},
	{`paradox interactive`, `LRD`, "P 社游戏（钢铁雄心、群星等）", "Paradox games", "save"},
	{`colossal order`, `LW`, "《都市：天际线》", "Cities: Skylines", "save"},
	{`frontier developments`, `LS`, "《动物园之星》等", "Planet Zoo and other Frontier games", "save"},
	{`arrowhead`, `R`, "《绝地潜兵 2》", "Helldivers 2 (Arrowhead)", "save"},
	{`.minecraft`, `RU`, "《我的世界》", "Minecraft", "save"},
	{`minecraft bedrock*`, `R`, "《我的世界》基岩版", "Minecraft Bedrock", "save"},
	{`modrinthapp`, `R`, "Modrinth 装的《我的世界》整合包", "Modrinth (Minecraft)", "save"},
	{`prismlauncher`, `RLF`, "《我的世界》Prism 启动器", "Prism Launcher (Minecraft)", "save"},
	{`.hmcl`, `RU`, "《我的世界》HMCL 启动器", "HMCL (Minecraft)", ""},
	{`stardewvalley`, `R`, "《星露谷物语》", "Stardew Valley", "save"},
	{`balatro`, `R`, "《小丑牌》", "Balatro", "save"},
	{`cuphead`, `R`, "《茶杯头》", "Cuphead", "save"},
	{`factorio`, `R`, "《异星工厂》", "Factorio", "save"},
	{`slaythespire2`, `R`, "《杀戮尖塔 2》", "Slay the Spire 2", "save"},
	{`7daystodie`, `R`, "《七日杀》", "7 Days to Die", "save"},
	{`hellogames`, `R`, "《无人深空》", "No Man's Sky", "save"},
	{`vampire_survivors*`, `R`, "《吸血鬼幸存者》", "Vampire Survivors", "save"},
	{`renpy`, `R`, "用 Ren'Py 做的视觉小说", "Ren'Py visual novels", "save"},
	{`battlestate games`, `RF`, "《逃离塔科夫》", "Escape from Tarkov", "play"},
	{`osu!`, `L`, "《osu!》", "osu!", "play"},
	{`osu`, `R`, "《osu!》", "osu!", "play"},
	{`team cherry`, `W`, "《空洞骑士》", "Hollow Knight", "save"},
	{`ludeon studios`, `W`, "《环世界》", "RimWorld", "save"},
	{`irongate`, `W`, "《英灵神殿》", "Valheim", "save"},
	{`innersloth`, `W`, "《Among Us》", "Among Us", "save"},
	{`kinetic games`, `W`, "《恐鬼症》", "Phasmophobia", "save"},
	{`semiwork`, `W`, "《R.E.P.O.》", "R.E.P.O.", "save"},
	{`zeekerssrblx`, `W`, "《致命公司》", "Lethal Company", "save"},
	{`teamsoda`, `W`, "《逃离鸭科夫》", "Escape from Duckov", "save"},
	{`redbeet interactive`, `W`, "《木筏求生》", "Raft", "save"},
	{`endnight`, `W`, "《森林之子》", "Sons of the Forest", "save"},
	{`sks`, `W`, "《森林》", "The Forest", "save"},
	{`unknown worlds`, `W`, "《深海迷航》", "Subnautica", "save"},
	{`stunlock studios`, `W`, "《夜族崛起》", "V Rising", "save"},
	{`pugstorm`, `W`, "《地心护核者》", "Core Keeper", "save"},
	{`tvgs`, `W`, "《Schedule I》", "Schedule I", "save"},
	{`nokta games`, `W`, "《超市模拟器》", "Supermarket Simulator", "save"},
	{`redcandlegames`, `W`, "《九日》", "Nine Sols", "save"},
	{`24entertainment`, `W`, "《永劫无间》", "Naraka: Bladepoint", "play"},
	{`doublecross`, `W`, "《苏丹的游戏》", "Sultan's Game", "save"},
	{`badmudstudio`, `W`, "《暖雪》", "Warm Snow", "save"},
	{`klei`, `D`, "《饥荒》和《缺氧》", "Klei games (Don't Starve)", "save"},
	{`dyson sphere program`, `D`, "《戴森球计划》", "Dyson Sphere Program", "save"},
	{`mount and blade ii bannerlord`, `D`, "《骑马与砍杀 2》", "Bannerlord", "save"},
	{`mount&blade warband*`, `D`, "《骑马与砍杀：战团》", "Mount & Blade: Warband", "save"},
	{`euro truck simulator 2`, `D`, "《欧洲卡车模拟 2》", "Euro Truck Simulator 2", "save"},
	{`american truck simulator`, `D`, "《美国卡车模拟》", "American Truck Simulator", "save"},
	{`assassin's creed*`, `D`, "《刺客信条》", "Assassin's Creed", "save"},
	{`battlefield*`, `D`, "《战地》", "Battlefield", "save"},
	{`call of duty*`, `D`, "《使命召唤》", "Call of Duty", "save"},
	{`need for speed*`, `D`, "《极品飞车》", "Need for Speed", "save"},
	{`dying light*`, `D`, "《消逝的光芒》", "Dying Light", "save"},
	{`horizon zero dawn`, `D`, "《地平线：零之曙光》", "Horizon Zero Dawn", "save"},
	{`horizon forbidden west*`, `D`, "《地平线：西之绝境》", "Horizon Forbidden West", "save"},
	{`marvel's spider-man*`, `D`, "《漫威蜘蛛侠》", "Marvel's Spider-Man", "save"},
	{`koeitecmo`, `LD`, "光荣特库摩游戏（仁王、三国志等）", "Koei Tecmo games", "save"},
	{`bioware`, `D`, "《质量效应》和《龙腾世纪》", "BioWare games", "save"},
	{`anno 1800`, `D`, "《纪元 1800》", "Anno 1800", "save"},
	{`arma 3*`, `D`, "《武装突袭 3》", "Arma 3", "save"},
	{`dayz`, `D`, "《DayZ》", "DayZ", "save"},
	{`assetto corsa*`, `D`, "《神力科莎》", "Assetto Corsa", "save"},
	{`overwatch`, `D`, "《守望先锋》", "Overwatch", "save"},
	{`diablo iv`, `D`, "《暗黑破坏神 4》", "Diablo IV", "save"},
	{`starcraft ii`, `D`, "《星际争霸 2》", "StarCraft II", "save"},
	{`warcraft iii*`, `D`, "《魔兽争霸 3》", "Warcraft III", "save"},
	{`heroes of the storm`, `D`, "《风暴英雄》", "Heroes of the Storm", "save"},
	{`god of war`, `S`, "《战神》", "God of War", "save"},
	{`hades*`, `S`, "《哈迪斯》", "Hades", "save"},
	{`kingdomcome`, `S`, "《天国：拯救》", "Kingdom Come: Deliverance", "save"},
	{`kingdomcome2`, `S`, "《天国：拯救 2》", "Kingdom Come: Deliverance II", "save"},
	{`respawn`, `SD`, "《Apex 英雄》和《星球大战 绝地》", "Respawn games (Apex Legends)", "save"},
	{`id software`, `S`, "《毁灭战士》", "DOOM", "save"},
	{`quantic dream`, `S`, "《底特律：化身为人》", "Detroit: Become Human", "save"},
	{`the last of us part i`, `S`, "《最后生还者》", "The Last of Us Part I", "save"},

	// ---- 电脑和外设的驱动、管家 ----
	{`nvidia`, `LWRP`, "NVIDIA 显卡", "NVIDIA", "drive"},
	{`nvidia\dxcache`, `W`, "NVIDIA 显卡", "NVIDIA", "shader"},
	{`nvidia\perdriverversion`, `W`, "NVIDIA 显卡", "NVIDIA", "shader"},
	{`nvidia corporation`, ``, "NVIDIA 显卡", "NVIDIA", "drive"},
	{`nvidia corporation\nv_cache`, `LP`, "NVIDIA 显卡", "NVIDIA", "shader"},
	{`nvidia corporation\downloader`, `P`, "下载过的 NVIDIA 驱动安装包", "Downloaded NVIDIA driver installers", "driver"},
	{`nvidia corporation\nvidia app`, ``, "NVIDIA App", "NVIDIA App", ""},
	{`nvidia corporation\nvidia geforce experience`, `LPF`, "GeForce Experience", "GeForce Experience", ""},
	{`nvidia gpu computing toolkit`, `F`, "CUDA 开发工具", "NVIDIA CUDA", ""},
	{`nvidia`, `C`, "NVIDIA 显卡驱动", "NVIDIA driver", "setup"},
	{`amd`, `LWRPF`, "AMD 显卡", "AMD", "drive"},
	{`amd\dxcache`, `LW`, "AMD 显卡", "AMD", "shader"},
	{`amd\dxccache`, `LW`, "AMD 显卡", "AMD", "shader"},
	{`amd\vkcache`, `LW`, "AMD 显卡", "AMD", "shader"},
	{`amd\glcache`, `LW`, "AMD 显卡", "AMD", "shader"},
	{`radeonsoftware`, `L`, "AMD 显卡", "AMD", "drive"},
	{`amd`, `C`, "AMD 驱动", "AMD driver", "media"},
	{`intel`, `LWRPF`, "英特尔驱动", "Intel", "drive"},
	{`intel\shadercache`, `LW`, "英特尔显卡", "Intel graphics", "shader"},
	{`intel`, `CU`, "英特尔驱动的安装记录", "Intel driver logs", "fine"},
	{`realtek`, `LRPF`, "Realtek 声卡和网卡驱动", "Realtek", "drive"},
	{`dolby`, `LPF`, "杜比音效", "Dolby", "drive"},
	{`lghub`, ``, "罗技 G HUB", "Logitech G HUB", "drive"},
	{`logishrd`, ``, "罗技外设", "Logitech", "drive"},
	{`logitech`, ``, "罗技外设", "Logitech", "drive"},
	{`logi`, `LRPF`, "罗技外设", "Logitech", "drive"},
	{`logioptionsplus`, ``, "罗技 Options+", "Logi Options+", "drive"},
	{`razer`, ``, "雷蛇外设", "Razer", "drive"},
	{`razer chroma sdk`, ``, "雷蛇灯光", "Razer Chroma", "drive"},
	{`corsair`, ``, "海盗船 iCUE", "Corsair iCUE", "drive"},
	{`steelseries*`, ``, "赛睿 GG", "SteelSeries GG", "drive"},
	{`asus`, ``, "华硕（奥创中心等）", "ASUS (Armoury Crate)", "drive"},
	{`lightingservice`, `F`, "华硕灯光控制", "ASUS AURA lighting", "drive"},
	{`armoury crate*`, ``, "华硕奥创中心", "ASUS Armoury Crate", "drive"},
	{`betopgame`, `RLF`, "北通手柄", "Betop controller", "drive"},
	{`msi`, `LRPF`, "微星软件", "MSI", "drive"},
	{`gigabyte`, `LRPF`, "技嘉软件", "GIGABYTE", "drive"},
	{`alienware`, `LRPF`, "外星人（Alienware）软件", "Alienware", "drive"},
	{`dell`, `LRPFC`, "戴尔软件", "Dell", "drive"},
	{`acer`, `LRPF`, "宏碁软件", "Acer", "drive"},
	{`hp`, `LRPFC`, "惠普软件和打印机", "HP", "drive"},
	{`hewlett-packard`, `LRPF`, "惠普软件和打印机", "HP", "drive"},
	{`swsetup`, `C`, "惠普驱动", "HP driver", "setup"},
	{`lenovo`, ``, "联想软件", "Lenovo", "drive"},
	{`lenovo\pcmanager`, `LRPF`, "联想电脑管家", "Lenovo PC Manager", "drive"},
	{`lenovo\slbrowser`, `LRPF`, "联想浏览器", "Lenovo Browser", "web"},
	{`huawei`, ``, "华为软件", "Huawei", "drive"},
	{`huawei\hisuite`, ``, "华为手机助手", "Huawei HiSuite", ""},
	{`huawei\pcmanager`, `PF`, "华为电脑管家", "Huawei PC Manager", "drive"},
	{`comms`, `P`, "华为或荣耀电脑管家", "Huawei or Honor PC Manager", "drive"},
	{`honor`, `LRPF`, "荣耀软件", "Honor", "drive"},
	{`honorsdk`, `P`, "荣耀电脑管家", "Honor PC Manager", "drive"},
	{`honorsuite`, `LRPF`, "荣耀手机助手", "Honor Suite", ""},
	{`mi`, `PF`, "小米电脑管家", "Xiaomi PC Manager", "drive"},
	{`xiaomi`, `LRPF`, "小米软件", "Xiaomi", ""},
	{`canon*`, `LRPF`, "佳能打印机", "Canon printer", "drive"},
	{`epson*`, `LRPF`, "爱普生打印机", "Epson printer", "drive"},
	{`brother`, `LRPF`, "兄弟打印机", "Brother printer", "drive"},

	// ---- Windows 和微软 ----
	{`microsoft`, `LWR`, "Windows 和 Office", "Windows and Office", "windows"},
	{`microsoft`, `P`, "Windows 系统", "Windows", "windows"},
	{`microsoft`, `F`, "微软软件", "Microsoft", "maker"},
	{`microsoft\edge*`, ``, "Edge 浏览器", "Microsoft Edge", "web"},
	{`microsoft\edgewebview`, `LF`, "软件内嵌的浏览器 WebView2", "Edge WebView2 (used inside apps)", "share"},
	{`microsoft\edgeupdate`, `LPF`, "Edge 浏览器的自动更新程序", "Edge updater", "share"},
	{`microsoft\edgecore`, `F`, "Edge 浏览器的程序文件", "Edge program files", "share"},
	{`microsoft\inputmethod`, `LR`, "微软拼音输入法", "Microsoft Pinyin", "word"},
	{`microsoft\clicktorun`, `P`, "Office 更新用的文件", "Office update files", "fine"},
	{`microsoft\diagnosis`, `P`, "Windows 的诊断记录", "Windows diagnostic records", "fine"},
	{`microsoft\onedrive`, `L`, "OneDrive", "OneDrive", ""},
	{`microsoft\olk`, `L`, "新版 Outlook 邮件", "New Outlook", "mail"},
	{`microsoft\outlook`, `LR`, "Outlook 邮件", "Outlook", "mail"},
	{`microsoft\onenote`, `LR`, "OneNote 笔记", "OneNote", "later"},
	{`microsoft\teams*`, `LR`, "Teams 会议", "Microsoft Teams", "chat"},
	{`microsoft\office`, `LR`, "Office", "Microsoft Office", "draft"},
	{`microsoft\word`, `R`, "Word 自动保存的文档", "Word AutoRecover files", "auto"},
	{`microsoft\excel`, `R`, "Excel 自动保存的表格", "Excel AutoRecover files", "auto"},
	{`microsoft\powerpoint`, `R`, "PowerPoint 自动保存的文稿", "PowerPoint AutoRecover files", "auto"},
	{`microsoft\visualstudio*`, `LR`, "Visual Studio", "Visual Studio", "dev"},
	{`microsoft\vscode-cpptools`, `L`, "VS Code 的 C++ 插件", "VS Code C++ extension", "cache"},
	{`microsoft\typescript`, `L`, "TypeScript 类型文件", "TypeScript typings", "cache"},
	{`microsoft\winget`, `L`, "winget 安装工具", "winget", ""},
	{`microsoft\powertoys`, `L`, "PowerToys 小工具", "PowerToys", ""},
	{`microsoft\power bi desktop*`, `L`, "Power BI", "Power BI Desktop", "draft"},
	{`microsoft onedrive`, `PF`, "OneDrive", "OneDrive", ""},
	{`microsoft office*`, `F`, "Office", "Microsoft Office", ""},
	{`microsoft visual studio*`, `PF`, "Visual Studio", "Visual Studio", ""},
	{`microsoft vs code*`, `F`, "VS Code 代码编辑器", "Visual Studio Code", ""},
	{`microsoft sql server*`, `F`, "SQL Server 数据库", "SQL Server", "db"},
	{`microsoft sdks`, `F`, "Windows 开发工具包", "Windows SDK", ""},
	{`windows kits`, `F`, "Windows 开发工具包", "Windows SDK", ""},
	{`msbuild`, `F`, "Windows 开发组件", "Windows build components", "share"},
	{`reference assemblies`, `F`, "Windows 开发组件", "Windows build components", "share"},
	{`dotnet`, `F`, "很多软件都要用的 .NET 运行库", ".NET runtime, needed by many apps", "share"},
	{`microsoft.net`, `F`, "很多软件都要用的 .NET 运行库", ".NET runtime, needed by many apps", "share"},
	{`installshield installation information`, `F`, "软件的卸载和修复信息", "Uninstall and repair data for apps", "fix"},
	{`uninstall information`, `F`, "软件的卸载和修复信息", "Uninstall and repair data for apps", "fix"},
	{`downloaded installations`, `L`, "软件的卸载和修复信息", "Uninstall and repair data for apps", "fix"},
	{`package cache`, `L`, "软件的卸载和修复信息", "Uninstall and repair data for apps", "fix"},
	{`microsoft shared`, `F`, "Office 和 Windows 共用的文件", "Files shared by Office and Windows", "share"},
	{`internet explorer`, `F`, "Windows 自带的 IE", "Internet Explorer", "sys"},
	{`windows defender*`, `F`, "Windows 安全中心", "Windows Security", "sys"},
	{`windows mail`, `F`, "Windows 自带的程序", "Built-in Windows program", "sys"},
	{`windows media player`, `F`, "Windows 自带的播放器", "Windows Media Player", "sys"},
	{`windows nt`, `F`, "Windows 自带的程序", "Built-in Windows program", "sys"},
	{`windows photo viewer`, `F`, "Windows 自带的看图程序", "Windows Photo Viewer", "sys"},
	{`windows portable devices`, `F`, "Windows 自带的程序", "Built-in Windows program", "sys"},
	{`windows security`, `F`, "Windows 安全中心", "Windows Security", "sys"},
	{`windows sidebar`, `F`, "Windows 自带的程序", "Built-in Windows program", "sys"},
	{`windowspowershell`, `F`, "Windows 自带的 PowerShell", "Windows PowerShell", "sys"},
	{`modifiablewindowsapps`, `F`, "应用商店软件用的文件夹", "Folder used by Store apps", "sys"},
	{`connecteddevicesplatform`, `L`, "Windows 跨设备同步的记录", "Windows cross-device sync records", "fine"},
	{`comms`, `L`, "Windows 邮件、日历和联系人的数据", "Windows Mail, Calendar and People data", "fine"},
	{`peerdistrepub`, `L`, "Windows 更新共享用的缓存", "Windows BranchCache files", "fine"},
	{`placeholdertilelogofolder`, `L`, "开始菜单的图标", "Start menu tile icons", "fine"},
	{`publishers`, `L`, "应用商店软件共用的数据", "Data shared by Store apps", "fine"},
	{`virtualstore`, `L`, "老软件存的设置和数据", "Settings and data from older apps", "share"},
	{`elevateddiagnostics`, `L`, "Windows 疑难解答的记录", "Windows troubleshooter records", "fine"},
	{`flutter_webview_windows`, `LR`, "几个软件内嵌浏览器的数据", "Data of browsers built into several apps", "share"},
	{`agora*`, `L`, "几个软件用的语音组件", "Voice component used by several apps", "share"},
	{`squirreltemp`, `L`, "软件更新时的临时文件", "Temporary files from app updates", "fine"},
	{`usoprivate`, `P`, "Windows 更新的记录", "Windows Update records", "sys"},
	{`ssh`, `P`, "Windows 远程登录（SSH）的设置", "Windows OpenSSH settings", "sys"},
	{`perflogs`, `C`, "Windows 性能记录", "Windows performance logs", "fine"},
	{`inetpub`, `C`, "Windows 自带网站服务的文件夹", "Windows web server (IIS) folder", "sys"},
	{`msocache`, `C`, "Office 的卸载和修复文件", "Office uninstall and repair files", "fix"},
	{`onedrivetemp`, `C`, "OneDrive 的临时文件", "OneDrive temporary files", "fine"},
	{`windows10upgrade`, `C`, "Windows 10 升级助手", "Windows 10 Update Assistant", "setup"},

	// ---- 应用商店的软件（Packages 里的名字，下划线后面的不用写） ----
	{`microsoft.windowsstore`, `K`, "微软应用商店", "Microsoft Store", ""},
	{`microsoft.windows.photos`, `K`, "照片", "Photos", ""},
	{`microsoft.windowscalculator`, `K`, "计算器", "Calculator", ""},
	{`microsoft.windowsnotepad`, `K`, "记事本", "Notepad", "draft"},
	{`microsoft.windowsterminal*`, `K`, "Windows 终端", "Windows Terminal", ""},
	{`microsoft.screensketch`, `K`, "截图工具", "Snipping Tool", ""},
	{`microsoft.paint`, `K`, "画图", "Paint", ""},
	{`microsoft.mspaint`, `K`, "画图 3D", "Paint 3D", ""},
	{`microsoft.zunemusic`, `K`, "媒体播放器", "Media Player", ""},
	{`microsoft.zunevideo`, `K`, "电影和电视", "Movies & TV", ""},
	{`microsoft.yourphone`, `K`, "手机连接", "Phone Link", ""},
	{`microsoftwindows.crossdevice`, `K`, "手机连接", "Phone Link", ""},
	{`microsoft.windowscommunicationsapps`, `K`, "邮件和日历", "Mail and Calendar", "mail"},
	{`microsoft.outlookforwindows`, `K`, "新版 Outlook 邮件", "New Outlook", "mail"},
	{`msteams`, `K`, "Teams 会议", "Microsoft Teams", "chat"},
	{`microsoftteams`, `K`, "Teams 会议", "Microsoft Teams", "chat"},
	{`microsoft.gamingapp`, `K`, "Xbox", "Xbox", "play"},
	{`microsoft.xboxapp`, `K`, "Xbox", "Xbox", "play"},
	{`microsoft.xboxgamingoverlay`, `K`, "Xbox Game Bar 录屏", "Xbox Game Bar", ""},
	{`microsoft.xboxgameoverlay`, `K`, "Xbox Game Bar 录屏", "Xbox Game Bar", ""},
	{`microsoft.xboxidentityprovider`, `K`, "Xbox 登录", "Xbox sign-in", ""},
	{`microsoft.xbox.tcui`, `K`, "Xbox", "Xbox", ""},
	{`microsoft.gethelp`, `K`, "获取帮助", "Get Help", ""},
	{`microsoft.getstarted`, `K`, "使用技巧", "Tips", ""},
	{`microsoft.bingweather`, `K`, "天气", "Weather", ""},
	{`microsoft.bingnews`, `K`, "资讯", "News", ""},
	{`microsoft.bingsearch`, `K`, "必应搜索", "Bing Search", ""},
	{`microsoft.microsoftstickynotes`, `K`, "便笺", "Sticky Notes", "note"},
	{`microsoft.microsoftsolitairecollection`, `K`, "微软纸牌", "Microsoft Solitaire", "play"},
	{`microsoft.windowsalarms`, `K`, "时钟", "Clock", ""},
	{`microsoft.windowscamera`, `K`, "相机", "Camera", ""},
	{`microsoft.windowsmaps`, `K`, "地图", "Maps", ""},
	{`microsoft.windowssoundrecorder`, `K`, "录音机", "Sound Recorder", "rec"},
	{`microsoft.windowsfeedbackhub`, `K`, "反馈中心", "Feedback Hub", ""},
	{`microsoft.people`, `K`, "人脉", "People", ""},
	{`microsoft.skypeapp`, `K`, "Skype", "Skype", "chat"},
	{`microsoft.office.onenote`, `K`, "OneNote 笔记", "OneNote", "later"},
	{`microsoft.microsoftofficehub`, `K`, "Microsoft 365", "Microsoft 365", ""},
	{`microsoft.todos`, `K`, "微软待办", "Microsoft To Do", ""},
	{`microsoft.powerautomatedesktop`, `K`, "Power Automate 自动化", "Power Automate", ""},
	{`microsoft.microsoftpcmanager`, `K`, "微软电脑管家", "Microsoft PC Manager", ""},
	{`microsoft.copilot`, `K`, "微软 Copilot", "Microsoft Copilot", "ask"},
	{`microsoft.549981c3f5f10`, `K`, "Cortana 小娜", "Cortana", ""},
	{`microsoft.mixedreality.portal`, `K`, "混合现实门户", "Mixed Reality Portal", ""},
	{`microsoft.desktopappinstaller`, `K`, "应用安装程序", "App Installer", ""},
	{`microsoft.storepurchaseapp`, `K`, "应用商店付款", "Store purchases", ""},
	{`microsoft.languageexperiencepack*`, `K`, "Windows 语言包", "Windows language pack", "sys"},
	{`microsoft.sechealthui`, `K`, "Windows 安全中心", "Windows Security", "sys"},
	{`microsoft.windows.sechealthui`, `K`, "Windows 安全中心", "Windows Security", "sys"},
	{`microsoftwindows.client.webexperience`, `K`, "Windows 小组件", "Windows Widgets", "sys"},
	{`microsoftwindows.client.*`, `K`, "Windows 桌面的一部分", "Part of the Windows desktop", "sys"},
	{`microsoft.windows.search`, `K`, "Windows 搜索", "Windows Search", "sys"},
	{`microsoft.windows.cortana`, `K`, "Windows 搜索", "Windows Search", "sys"},
	{`microsoft.windows.startmenuexperiencehost`, `K`, "开始菜单", "Start menu", "sys"},
	{`microsoft.windows.shellexperiencehost`, `K`, "Windows 桌面的一部分", "Part of the Windows desktop", "sys"},
	{`microsoft.windows.contentdeliverymanager`, `K`, "锁屏壁纸和 Windows 推荐内容", "Lock screen pictures and Windows suggestions", "fine"},
	{`microsoft.aad.brokerplugin`, `K`, "微软账号登录", "Microsoft account sign-in", "sys"},
	{`microsoft.accountscontrol`, `K`, "微软账号登录", "Microsoft account sign-in", "sys"},
	{`microsoft.lockapp`, `K`, "锁屏", "Lock screen", "sys"},
	{`microsoft.vclibs*`, `K`, "商店软件共用的组件", "Component shared by Store apps", "share"},
	{`microsoft.net.native*`, `K`, "商店软件共用的组件", "Component shared by Store apps", "share"},
	{`microsoft.ui.xaml*`, `K`, "商店软件共用的组件", "Component shared by Store apps", "share"},
	{`microsoft.windowsappruntime*`, `K`, "商店软件共用的组件", "Component shared by Store apps", "share"},
	{`microsoftcorporationii.winappruntime*`, `K`, "商店软件共用的组件", "Component shared by Store apps", "share"},
	{`microsoftcorporationii.quickassist`, `K`, "快速助手", "Quick Assist", ""},
	{`microsoftcorporationii.windowssubsystemforlinux`, `K`, "WSL", "WSL", "dev"},
	{`microsoftcorporationii.windowssubsystemforandroid`, `K`, "Windows 安卓子系统", "Windows Subsystem for Android", "emu"},
	{`canonicalgrouplimited.*`, `K`, "WSL 里的 Ubuntu", "Ubuntu (WSL)", "linux"},
	{`thedebianproject.debiangnulinux`, `K`, "WSL 里的 Debian", "Debian (WSL)", "linux"},
	{`kalilinux.*`, `K`, "WSL 里的 Kali", "Kali (WSL)", "linux"},
	{`pythonsoftwarefoundation.python*`, `K`, "Python 和它装的包", "Python and its packages", "tool"},
	{`microsoft.minecraftuwp`, `K`, "《我的世界》基岩版", "Minecraft Bedrock", "save"},
	{`microsoft.4297127d64ec6`, `K`, "《我的世界》启动器", "Minecraft Launcher", "play"},
	{`microsoft.624f8b84b80`, `K`, "《极限竞速：地平线 5》", "Forza Horizon 5", "save"},
	{`microsoft.sunrisebasegame`, `K`, "《极限竞速：地平线 4》", "Forza Horizon 4", "save"},
	{`microsoft.flightsimulator`, `K`, "《微软飞行模拟》", "Microsoft Flight Simulator", "save"},
	{`microsoft.limitless`, `K`, "《微软飞行模拟 2024》", "Microsoft Flight Simulator 2024", "save"},
	{`5319275a.whatsappdesktop`, `K`, "WhatsApp", "WhatsApp", "chat"},
	{`903db504.*`, `K`, "QQ", "QQ", "chat"},
	{`telegrammessengerllp.telegramdesktop`, `K`, "Telegram", "Telegram", "chat"},
	{`spotifyab.spotifymusic`, `K`, "Spotify", "Spotify", "tidy"},
	{`appleinc.itunes`, `K`, "iTunes", "iTunes", ""},
	{`appleinc.icloud`, `K`, "iCloud", "iCloud", ""},
	{`appleinc.appledevices`, `K`, "Apple 设备", "Apple Devices", ""},
	{`appleinc.applemusicwin`, `K`, "Apple Music", "Apple Music", ""},
	{`clipchamp.clipchamp`, `K`, "Clipchamp 剪辑", "Clipchamp", ""},
	{`claude`, `K`, "Claude 桌面版", "Claude desktop", "ask"},
	{`openai.*`, `K`, "ChatGPT 和 Codex", "OpenAI (ChatGPT, Codex)", "ask"},
	{`nvidiacorp.nvidiacontrolpanel`, `K`, "NVIDIA 控制面板", "NVIDIA Control Panel", "drive"},
	{`advancedmicrodevicesinc-2.amdradeonsoftware`, `K`, "AMD 显卡设置", "AMD Radeon Software", "drive"},
	{`appup.intelgraphics*`, `K`, "英特尔显卡设置", "Intel graphics settings", "drive"},
	{`realteksemiconductorcorp.realtekaudiocontrol`, `K`, "Realtek 声卡设置", "Realtek Audio Control", "drive"},
	{`b9eced6f.armourycrate`, `K`, "华硕奥创中心", "ASUS Armoury Crate", "drive"},
	{`b9eced6f.asuspcassistant`, `K`, "华硕电脑管家 MyASUS", "MyASUS", "drive"},
	{`e046963f.lenovocompanion`, `K`, "联想 Vantage", "Lenovo Vantage", "drive"},
	{`ad2f1837.hpprintercontrol`, `K`, "惠普打印机 HP Smart", "HP Smart", "drive"},
	{`a-volute.*`, `K`, "声卡音效", "Sound card effects (A-Volute)", "drive"},
	{`dolbylaboratories.*`, `K`, "杜比音效", "Dolby", "drive"},
	{`dtsinc.*`, `K`, "DTS 音效", "DTS audio", "drive"},

	// ---- 开发工具 ----
	{`jetbrains`, `LRWP`, "JetBrains 开发工具", "JetBrains", "dev"},
	{`jetbrains`, `F`, "JetBrains 开发工具", "JetBrains", "maker"},
	{`android`, `LF`, "安卓开发工具", "Android SDK", "tool"},
	{`githubdesktop`, `L`, "GitHub Desktop", "GitHub Desktop", "dev"},
	{`github desktop`, `R`, "GitHub Desktop", "GitHub Desktop", "dev"},
	{`github cli`, `LRF`, "GitHub CLI", "GitHub CLI", "dev"},
	{`postman`, `LR`, "Postman", "Postman", "dev"},
	{`apifox`, `LRF`, "Apifox", "Apifox", "dev"},
	{`dbeaverdata`, `R`, "DBeaver 数据库工具", "DBeaver", "dev"},
	{`navicat*`, `RF`, "Navicat 数据库工具", "Navicat", "dev"},
	{`mysql`, `PRF`, "MySQL 数据库", "MySQL", "db"},
	{`mongodb`, `F`, "MongoDB 数据库", "MongoDB", "db"},
	{`postgresql`, `F`, "PostgreSQL 数据库", "PostgreSQL", "db"},
	{`docker*`, `RPF`, "Docker", "Docker", "dev"},
	{`.docker`, `U`, "Docker", "Docker", "dev"},
	{`hbuilder x`, `R`, "HBuilderX", "HBuilderX", "dev"},
	{`qoder`, `RF`, "代码编辑器 Qoder", "Qoder", "edit"},
	{`windsurf`, `RF`, "代码编辑器 Windsurf", "Windsurf", "edit"},
	{`kiro`, `RF`, "代码编辑器 Kiro", "Kiro", "edit"},
	{`codebuddy*`, `RF`, "代码编辑器 CodeBuddy", "CodeBuddy", "edit"},
	{`antigravity*`, `RF`, "代码编辑器 Antigravity", "Antigravity", "edit"},
	{`code - insiders`, `R`, "代码编辑器 VS Code 测试版", "VS Code Insiders", "edit"},
	{`vscodium`, `RF`, "代码编辑器 VSCodium", "VSCodium", "edit"},
	{`zed`, `LRF`, "代码编辑器 Zed", "Zed", "edit"},
	{`sublime text*`, `RLF`, "Sublime Text", "Sublime Text", "edit"},
	{`eclipse adoptium`, `F`, "Java 运行环境", "Java (Eclipse Temurin)", ""},
	{`java`, `F`, "Java 运行环境", "Java", ""},
	{`nodejs`, `F`, "Node.js", "Node.js", ""},
	{`npm`, `R`, "用 npm 装的工具", "Tools installed with npm", "tool"},
	{`git`, `F`, "Git", "Git", ""},
	{`go`, `F`, "Go 开发工具", "Go", ""},
	{`python`, `R`, "Python 装的包", "Python packages", "tool"},
	{`godot`, `RL`, "Godot 游戏引擎", "Godot", "dev"},
	{`unity`, `LRP`, "Unity 游戏引擎", "Unity", "dev"},
	{`unity`, `W`, "用 Unity 做的游戏", "Unity games", ""},
	{`unity`, `F`, "Unity 游戏引擎", "Unity", ""},
	{`unity hub`, `F`, "Unity Hub", "Unity Hub", ""},
	{`unityhub`, `R`, "Unity Hub", "Unity Hub", "dev"},
	{`tuanjie`, `LRPF`, "团结引擎", "Tuanjie Engine", "dev"},
	{`unrealengine`, `LR`, "虚幻引擎", "Unreal Engine", "dev"},
	{`unreal engine`, `R`, "虚幻引擎", "Unreal Engine", "dev"},
	{`unreal projects`, `D`, "虚幻引擎", "Unreal Engine", "work"},
	{`cocos`, `P`, "Cocos 游戏引擎", "Cocos Creator", "dev"},
	{`arduino15`, `L`, "Arduino 的开发板文件", "Arduino boards", "tool"},
	{`arduino`, `D`, "Arduino", "Arduino", "work"},
	{`keil_v5`, `LC`, "Keil 单片机开发工具", "Keil MDK", "dev"},
	{`arm`, `L`, "Keil 单片机芯片支持包", "Arm device packs (Keil)", "tool"},
	{`miktex`, ``, "MiKTeX 排版软件", "MiKTeX", ""},
	{`texlive`, `C`, "TeX Live 排版软件", "TeX Live", "tool"},
	{`rstudio`, `LRF`, "RStudio", "RStudio", "dev"},
	{`electron`, `L`, "Electron 开发组件", "Electron components", "again"},
	{`electron-builder`, `L`, "Electron 开发组件", "Electron components", "again"},
	{`node-gyp`, `L`, "Node.js 编译用的文件", "Node.js build files", "again"},
	{`yarn`, `LR`, "Yarn", "Yarn", "pkg"},
	{`pnpm`, `L`, "pnpm", "pnpm", "dev"},
	{`pnpm-cache`, `L`, "pnpm", "pnpm", "pkg"},
	{`deno`, `L`, "Deno", "Deno", "pkg"},
	{`nuget`, `L`, "NuGet", "NuGet", "pkg"},
	{`composer`, `L`, "Composer", "Composer", "pkg"},
	{`go-build`, `L`, "Go 编译", "Go build", "cache"},
	{`cypress`, `L`, "自动化工具用的浏览器", "Automation browsers", "again"},
	{`selenium`, `L`, "自动化工具用的浏览器", "Automation browsers", "again"},
	{`ms-playwright-go`, `L`, "自动化工具用的浏览器", "Automation browsers", "again"},
	{`vcpkg`, `L`, "vcpkg", "vcpkg", "pkg"},
	{`pub`, `L`, "Flutter 和 Dart", "Flutter and Dart", "pkg"},
	{`conda`, `LR`, "Conda", "Conda", "dev"},
	{`.anaconda`, `R`, "Anaconda", "Anaconda", "dev"},
	{`jupyter`, `R`, "Jupyter", "Jupyter", "dev"},
	{`python*`, `F`, "Python", "Python", ""},
	{`anaconda3`, `LP`, "Conda 的 Python 环境", "Conda Python environments", "env"},
	{`miniconda3`, `LP`, "Conda 的 Python 环境", "Conda Python environments", "env"},
	{`miniforge3`, `ULPC`, "Conda 的 Python 环境", "Conda Python environments", "env"},
	{`mambaforge`, `ULPC`, "Conda 的 Python 环境", "Conda Python environments", "env"},
	{`oracle`, `P`, "Java 和 Oracle 软件", "Oracle and Java", ""},
	{`virtualbox vms`, `U`, "VirtualBox", "VirtualBox", "vm"},
	{`.virtualbox`, `U`, "VirtualBox", "VirtualBox", "dev"},
	{`vmware`, `LRPF`, "VMware 虚拟机软件", "VMware", ""},
	{`virtual machines`, `D`, "VMware", "VMware", "vm"},
	{`.nuget`, `U`, "NuGet", "NuGet", "pkg"},
	{`.dotnet`, `U`, ".NET 开发工具", ".NET tools", "tool"},
	{`.vscode-insiders`, `U`, "代码编辑器", "Code editor", "plug"},
	{`.vscode-server`, `U`, "代码编辑器", "Code editor", "plug"},
	{`.trae-cn`, `U`, "代码编辑器", "Code editor", "plug"},
	{`.windsurf`, `U`, "代码编辑器 Windsurf", "Windsurf", "plug"},
	{`.kiro`, `U`, "代码编辑器 Kiro", "Kiro", "plug"},
	{`.qoder`, `U`, "代码编辑器 Qoder", "Qoder", "plug"},
	{`.codebuddy*`, `U`, "代码编辑器 CodeBuddy", "CodeBuddy", "plug"},
	{`.antigravity`, `U`, "代码编辑器 Antigravity", "Antigravity", "plug"},
	{`.jdks`, `U`, "IDEA 下载的 Java", "Java downloaded by IntelliJ IDEA", "tool"},
	{`.eclipse`, `U`, "Eclipse", "Eclipse", "dev"},
	{`.p2`, `U`, "Eclipse 的插件", "Eclipse plug-ins", "tool"},
	{`.ivy2`, `U`, "Ivy 和 sbt", "Ivy and sbt", "pkg"},
	{`.sbt`, `U`, "sbt", "sbt", "pkg"},
	{`.konan`, `U`, "Kotlin/Native 开发工具", "Kotlin/Native", "tool"},
	{`.skiko`, `U`, "Kotlin 界面组件 Skiko", "Skiko (Kotlin UI component)", "again"},
	{`.julia`, `U`, "Julia 装的包", "Julia packages", "tool"},
	{`.pyenv`, `U`, "pyenv 装的 Python", "Python versions from pyenv", "tool"},
	{`.wdm`, `U`, "自动化工具用的浏览器", "Automation browsers", "again"},
	{`.cache\selenium`, `U`, "自动化工具用的浏览器", "Automation browsers", "again"},
	{`.cache\pre-commit`, `U`, "pre-commit", "pre-commit", "pkg"},
	{`.cache\node`, `U`, "Node.js", "Node.js", "pkg"},
	{`.node-gyp`, `U`, "Node.js 编译用的文件", "Node.js build files", "again"},
	{`.yarn`, `U`, "Yarn", "Yarn", "pkg"},
	{`.deno`, `U`, "Deno 开发工具", "Deno", "tool"},
	{`.minikube`, `U`, "minikube 开发环境", "minikube", "tool"},
	{`.kube`, `U`, "Kubernetes", "Kubernetes", "dev"},
	{`.local`, `U`, "命令行工具", "Command-line tools", "dev"},
	{`.config`, `U`, "命令行工具", "Command-line tools", "dev"},
	{`.ssh`, `U`, "SSH 登录密钥", "SSH keys", "key"},
	{`.gnupg`, `U`, "GnuPG 密钥", "GnuPG keys", "key"},
	{`.ipython`, `U`, "IPython", "IPython", "dev"},
	{`.jupyter`, `U`, "Jupyter", "Jupyter", "dev"},
	{`.matplotlib`, `U`, "Matplotlib 画图库", "Matplotlib", "dev"},
	{`scoop`, `U`, "用 Scoop 装的软件", "Apps installed with Scoop", "share"},
	{`chocolatey`, `P`, "用 Chocolatey 装的软件", "Apps installed with Chocolatey", "share"},
	{`go\pkg`, `U`, "Go", "Go", "pkg"},
	{`source\repos`, `U`, "Visual Studio", "Visual Studio", "work"},
	{`pycharmprojects`, `UD`, "PyCharm", "PyCharm", "work"},
	{`ideaprojects`, `UD`, "IDEA", "IntelliJ IDEA", "work"},
	{`androidstudioprojects`, `UD`, "Android Studio", "Android Studio", "work"},
	{`eclipse-workspace`, `U`, "Eclipse", "Eclipse", "work"},
	{`hbuilderprojects`, `UD`, "HBuilderX", "HBuilderX", "work"},
	{`phpstudy_pro`, `C`, "小皮面板 phpStudy", "phpStudy", "site"},
	{`xampp`, `C`, "XAMPP 网站环境", "XAMPP", "site"},
	{`wamp64`, `C`, "WampServer 网站环境", "WampServer", "site"},
	{`msys64`, `C`, "MSYS2 开发环境", "MSYS2", "dev"},
	{`cygwin64`, `C`, "Cygwin 开发环境", "Cygwin", "dev"},
	{`qt`, `C`, "Qt 开发工具", "Qt", "tool"},
}

// 软件放东西的几个地方。先写长的，再写短的
var spots = []struct {
	at  byte
	dir string
}{
	{'F', `~\appdata\local\programs\`}, {'K', `~\appdata\local\packages\`}, {'L', `~\appdata\local\`}, {'W', `~\appdata\locallow\`}, {'R', `~\appdata\roaming\`},
	{'K', `c:\programdata\packages\`}, {'P', `c:\programdata\`},
	{'A', `c:\program files\windowsapps\`}, {'O', `c:\program files\common files\`}, {'O', `c:\program files (x86)\common files\`}, {'F', `c:\program files\`}, {'F', `c:\program files (x86)\`},
	{'D', `~\documents\`}, {'D', `~\onedrive\documents\`}, {'D', `~\onedrive\文档\`}, {'S', `~\saved games\`}, {'U', `~\`},
	{'-', `c:\windows\`}, {'C', `c:\`},
}

// 位置都是小写、以 \ 结尾。返回这是哪种地方，以及地方名有多长
func spotOf(b string) (byte, int) {
	for _, s := range spots {
		if strings.HasPrefix(b, s.dir) {
			return s.at, len(s.dir)
		}
	}
	return '-', 0
}

// 只有软件和系统会往这里放东西，不是你自己的文件夹
func softSpot(b string) bool {
	if posix() {
		return softUnix(b)
	}
	at, _ := spotOf(b)
	return strings.IndexByte("DSUC-", at) < 0
}

func (n *Name) fits(at byte) bool {
	switch at {
	case 'A': // 商店软件的程序，和它的数据用同一个名字
		at = 'K'
	case 'O': // Common Files：几个软件共用的程序
		at = 'F'
	}
	if n.at == "" {
		return strings.IndexByte("LWRPF", at) >= 0
	}
	return strings.IndexByte(n.at, at) >= 0
}

func (n *Name) loose() bool { return n.dir[len(n.dir)-1] == '*' }

// rest 是地方名后面的那一段。对得上就返回对上了多长，对不上是 0
func (n *Name) covers(rest string, store bool) int {
	d := n.dir
	if n.loose() {
		if d = d[:len(d)-1]; strings.HasPrefix(rest, d) {
			return len(d) + strings.IndexByte(rest[len(d):], '\\')
		}
		return 0
	}
	if len(rest) > len(d) && rest[:len(d)] == d {
		if rest[len(d)] == '\\' {
			return len(d)
		}
		if store && rest[len(d)] == '_' { // 商店软件的名字后面跟着版本和编号
			return strings.IndexByte(rest, '\\')
		}
	}
	return 0
}

func sayOf(id string) *Say {
	for i := range says {
		if says[i].id == id {
			return &says[i]
		}
	}
	return &says[0]
}

// 在对照表里找这个位置，返回最具体的那条，和它管到第几个字为止
func nameOf(b string) (best *Name, end int, at byte) {
	at, from := spotOf(b)
	if at == '-' || len(b) <= from {
		return nil, 0, at
	}
	rest, store := b[from:], at == 'K' || at == 'A'
	for i := range names {
		n := &names[i]
		if n.dir[0] != rest[0] || !n.fits(at) { // 多半第一个字就对不上，先看它最快
			continue
		}
		if e := n.covers(rest, store); e > end || e > 0 && e == end && best.loose() && !n.loose() { // 一样长时，写全名的压过带 * 的
			best, end = n, e
		}
	}
	if best == nil {
		return nil, 0, at
	}
	if len(rest) > end+1 && sayOf(best.say).many { // 公司的总文件夹：再往下看一层，比如 Huawei\HiSuite
		sub, skip := rest[end+1:], end+1
		for i := range names {
			n := &names[i]
			if n.dir[0] != sub[0] || !n.fits(at) || sayOf(n.say).many {
				continue
			}
			if e := n.covers(sub, store); e >= 3 && skip+e > end {
				best, end = n, skip+e
			}
		}
	}
	return best, from + end, at
}

// 放在你自己的文件夹里，但删错了很心疼的：存档、聊天记录、手机备份、和云端同步的文件……返回删之前要说的话
func dearOnes(b string) string {
	n, _, at := nameOf(b)
	if n == nil || strings.IndexByte("DSU", at) < 0 {
		return ""
	}
	if s := sayOf(n.say); s.kind == "data" || s.id == "sync" || s.id == "vm" || s.id == "agent" || s.id == "key" {
		return s.advice
	}
	return ""
}

// 换成要显示的话。inner：下面还有一层没认出来
func (n *Name) word(at byte, inner bool) Word {
	s, name := sayOf(n.say), n.zh
	if english.Load() {
		name = strings.TrimSpace(n.en)
	}
	w := Word{n.dir, name, s.advice, s.kind, s.verdict, ""}
	if s.many && inner {
		w.match = "" // 只知道是哪家公司的，说不清是哪个软件，可以再问 AI
	}
	tail := s.tail
	if at == 'C' && (s.id == "play" || s.id == "emu") { // C 盘最外层的游戏和模拟器，是程序不是数据
		at = 'F'
	}
	switch at {
	case 'F', 'A':
		if s.kind == "sys" {
			break
		}
		w.kind, w.verdict, w.advice = "app", "ok", "不用了可以直接卸载"
		if s.prog != "" {
			w.advice = s.prog
		}
		if s.id != "share" && s.id != "tool" && s.id != "linux" {
			tail = "的程序"
		}
	case 'O':
		if s.id != "share" {
			tail = "共用的程序文件"
		}
		w.kind, w.verdict, w.advice = "app", "ok", "几个软件一起用的，别手动删"
	case 'K':
		if s.id == "" {
			w.advice = "卸载对应的软件时会一起清掉"
		}
	}
	if tail != "" {
		w.what = spaced(strings.TrimSuffix(name, " "), tail)
	}
	return w
}

// 有的软件拿一长串编号当文件夹名，取里面看得懂的那段：io.github.xx.clash-verge → clash-verge
func shortName(s string) string {
	s = strings.TrimPrefix(s, "@")
	p := strings.Split(s, ".")
	if len(p) < 3 {
		return s
	}
	switch strings.ToLower(p[0]) {
	case "com", "cn", "io", "net", "org", "me", "dev", "app", "ai", "co", "xyz", "tech", "top", "moe":
	default:
		return s
	}
	last := p[len(p)-1]
	switch strings.ToLower(last) {
	case "app", "desktop", "client", "gui", "win", "windows", "pc", "dev", "main", "stable":
		last = p[len(p)-2]
	}
	if len(last) < 2 {
		return s
	}
	return last
}
