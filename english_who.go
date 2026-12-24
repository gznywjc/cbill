package main

// 程序和服务的英文名（programs.go、who.go）
func init() {
	addEnglish(map[string]string{
		"%s（%s）":           "%s (%s)",
		"%s（由%s启动）":        "%s (started by %s)",
		"Windows 系统服务（%s）": "Windows service (%s)",

		"没有做完，请再试一次": "That didn't finish. Please try again",

		"开始菜单": "Start menu", "Windows 小组件": "Windows Widgets", "Windows 设置": "Windows Settings", "任务管理器": "Task Manager", "Windows 组件": "Windows component",
		"Windows 诊断记录": "Windows diagnostics", "Windows 错误报告": "Windows Error Reporting", "系统还原": "System Restore", "磁盘清理": "Disk Cleanup", "Windows 磁盘整理": "Windows drive optimization", "打印服务": "Print service",
		"Windows 的 .NET 组件": "Windows .NET components", "Windows 应用商店": "Microsoft Store", "截图工具": "Snipping Tool", "记事本": "Notepad", "画图": "Paint", "照片": "Photos", "手机连接": "Phone Link",

		"阿里旺旺": "AliWangWang", "千牛": "Qianniu", "Office 更新": "Office updates", "有道词典": "Youdao Dictionary", "有道云笔记": "Youdao Note",

		"Chrome 更新": "Chrome updates", "Edge 更新": "Edge updates", "Firefox 浏览器": "Firefox", "Brave 浏览器": "Brave", "Opera 浏览器": "Opera", "Vivaldi 浏览器": "Vivaldi",
		"360 安全浏览器": "360 Secure Browser", "360 极速浏览器": "360 Extreme Browser", "QQ 浏览器": "QQ Browser", "搜狗浏览器": "Sogou Explorer", "2345 浏览器": "2345 Explorer", "UC 浏览器": "UC Browser", "傲游浏览器": "Maxthon", "IE 浏览器": "Internet Explorer", "夸克": "Quark",

		"百度网盘": "Baidu Netdisk", "阿里云盘": "Aliyun Drive", "夸克网盘": "Quark Drive", "腾讯微云": "Tencent Weiyun", "坚果云": "Nutstore", "115 浏览器": "115 Browser", "Google 云端硬盘": "Google Drive", "迅雷": "Xunlei", "IDM 下载器": "Internet Download Manager", "比特彗星": "BitComet",

		"必剪": "Bcut", "网易云音乐": "NetEase Cloud Music", "QQ 音乐": "QQ Music", "酷狗音乐": "KuGou Music", "酷我音乐": "KuWo Music", "腾讯视频": "Tencent Video", "爱奇艺": "iQIYI", "优酷": "Youku", "哔哩哔哩": "Bilibili", "抖音": "Douyin", "虚幻引擎": "Unreal Engine",

		"Epic 游戏平台": "Epic Games Launcher", "暴雪战网": "Battle.net", "拳头游戏客户端": "Riot Client", "英雄联盟": "League of Legends", "米哈游启动器": "HoYoPlay", "原神": "Genshin Impact", "崩坏：星穹铁道": "Honkai: Star Rail", "炉石传说": "Hearthstone", "我的世界": "Minecraft",
		"雷电模拟器": "LDPlayer", "夜神模拟器": "NoxPlayer", "MuMu 模拟器": "MuMu Player", "BlueStacks 模拟器": "BlueStacks",

		"360 安全卫士": "360 Total Security", "360 杀毒": "360 Antivirus", "360 压缩": "360 Zip", "火绒": "Huorong Security", "腾讯电脑管家": "Tencent PC Manager", "金山毒霸": "Kingsoft Antivirus", "卡巴斯基": "Kaspersky", "联想电脑管家": "Lenovo PC Manager", "阿里的安全组件": "Alibaba security component",
		"向日葵": "Sunlogin", "好压": "HaoZip", "搜狗输入法": "Sogou Pinyin", "NVIDIA 显卡软件": "NVIDIA software", "通达信": "TongDaXin", "同花顺": "Tonghuashun",

		"豆包": "Doubao", "微信开发者工具": "WeChat DevTools", "安卓模拟器或虚拟机": "Android emulator or virtual machine", "脚本": "Script",

		"Windows 后台下载": "Windows background downloads", "Windows 备份": "Windows Backup", "Windows 预读加速": "Windows SysMain (preloading)", "Windows 存储管理": "Windows storage service", "Windows 兼容性助手": "Windows compatibility assistant", "Windows 防火墙": "Windows Firewall",
		"Windows 系统日志": "Windows event log", "Windows 系统管理": "Windows management", "Windows 计划任务": "Windows Task Scheduler", "Windows 签名检查": "Windows signature checks", "Windows 驱动安装": "Windows driver installation", "Windows 字体": "Windows fonts",
		"Windows 跨设备同步": "Windows cross-device sync", "Windows 邮件和日历": "Windows mail and calendar", "Windows 通知": "Windows notifications", "Windows 剪贴板": "Windows clipboard", "Windows 账户": "Windows account", "Windows 网络": "Windows networking", "扫描仪和相机": "Scanners and cameras",

		"魔搭": "ModelScope", "计划任务": "scheduled task", "复制、移动、删除文件": "copying, moving, deleting files", "缩略图": "thumbnails",
	})
}
