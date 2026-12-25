package main

import "strings"

// 换到 Mac 或 Linux：词典、清理规则、说法一起换过去。程序启动时调一次。

func useSystem(kind string) {
	sysKind = kind
	if kind == onWindows {
		return
	}
	shared, name, bin := sharedWords(), "macOS 系统", "废纸篓"
	if kind == onMac {
		words, fixedDirs, cleanRules = append(macWords[:len(macWords):len(macWords)], shared...), macFixed, macRules
	} else {
		name, bin = "Linux 系统", "回收站"
		words, fixedDirs, cleanRules = append(linuxWords[:len(linuxWords):len(linuxWords)], shared...), linuxFixed, linuxRules
	}
	dirSpots, fileSpots, deepSpots = indexRules()
	for _, x := range []struct{ class, label, list string }{
		{"installer", "Windows 的软件，这里用不了", ".exe .msi .msix .msixbundle .appx .appxbundle"},
	} {
		for _, e := range strings.Fields(x.list) {
			exts[e] = extInfo{x.class, x.label}
		}
	}
	if kind == onMac {
		exts[".dmg"], exts[".pkg"] = extInfo{"installer", "安装包"}, extInfo{"installer", "安装包"}
		exts[".ipsw"] = extInfo{"installer", "iPhone 的系统更新包"}
		for _, e := range []string{".deb", ".rpm", ".appimage"} {
			exts[e] = extInfo{"installer", "Linux 的安装包，Mac 用不了"}
		}
	} else {
		exts[".dmg"], exts[".pkg"] = extInfo{"installer", "苹果电脑的安装包，这里用不了"}, extInfo{"installer", "苹果电脑的安装包，这里用不了"}
		for _, e := range []string{".deb", ".rpm", ".flatpakref", ".snap"} {
			exts[e] = extInfo{"installer", "安装包"}
		}
		exts[".appimage"] = extInfo{"exe", "程序"} // 它自己就是软件，不是装完就没用的安装包
	}
	computer, open := "Mac", "Show in Finder"
	later, laterE := "装好以后在“应用程序”里就能打开，把下载的这个文件删了也不影响。不想要了，在设置里就能卸载。", "After installing, open it from your Applications folder; you can delete the downloaded file. Uninstall any time in Settings."
	auto := "不打开窗口，只在屏幕顶上的菜单栏放一个小图标"
	put, putE := "会放进“应用程序”文件夹。装好以后窗口会重新打开一次。", "It goes into your Applications folder. The window reopens once when it is done."
	gone, goneE := "会停止记账，把程序移到废纸篓。你的文件一个都不动。", "Recording stops and the app moves to the Trash. None of your files are touched."
	where, whereE := "放进“应用程序”文件夹，下载的那个文件删了也不影响", "Puts it in your Applications folder, so you can delete the downloaded file"
	autoE := "No window, just a small icon in the menu bar"
	if kind == onLinux {
		computer, open = "Linux 电脑", "Show in file manager"
		later, laterE = "装好以后从软件列表就能打开，把下载的这个文件删了也不影响。不想要了，在设置里就能卸载。", "After installing, open it from your app list; you can delete the downloaded file. Uninstall any time in Settings."
		auto, autoE = "不打开窗口，只在后台记", "No window, it just records in the background"
		put, putE = "会放到你自己的用户文件夹里，软件列表里会多一个图标。装好以后窗口会重新打开一次。", "It goes into your home folder and appears in your app list. The window reopens once when it is done."
		gone, goneE = "会停止记账，删掉程序和它的图标。你的文件一个都不动。", "Recording stops, and the program and its icon are removed. None of your files are touched."
		where, whereE = "放到固定的位置，软件列表里能打开，下载的那个文件删了也不影响", "Keeps it in one place and in your app list, so you can delete the downloaded file"
	}
	say = &wording{
		wholeZh: map[string]string{
			"装好以后从开始菜单就能打开，把下载的这个文件删了也不影响。不想要了，在设置里就能卸载。":                          later,
			"会放到 C 盘的 Program Files 里，开始菜单和桌面上各放一个图标。装好以后窗口会重新打开一次。":               put,
			"会停止记账，删掉程序、开始菜单和桌面上的图标。你的文件一个都不动。":                                    gone,
			"放到固定的位置，开始菜单和桌面都能打开，把下载的那个文件删了也不影响":                                   where,
			"不打开窗口，只在右下角放一个小图标":                                                    auto,
			"突然少了很多、快满了、一周下来少了不少，才会在右下角说一声":                                        "突然少了很多、快满了、一周下来少了不少，才会弹一条通知",
			"重新双击 C 盘账本就能继续。":                                                      "重新打开硬盘账本就能继续。",
			"请从右下角的小图标打开":                                                          "请从“硬盘账本”的图标打开",
			"正在加 Windows 应用列表里写着的大小。":                                              "正在量每个软件有多大。",
			"Windows 的应用列表里，写着的大小加起来只有 {0}。":                                       "软件的程序本身，加起来只有 {0}。",
			"列表里写的是刚装上时的大小，很多软件干脆没写。真正占地方的，是用着用着多出来的下面这些。":                         "真正占地方的，常常是用着用着多出来的下面这些。",
			"Windows 自己的 {0} 和你自己的文件 {1} 不算在里面。这里按文件的位置归类，和 Windows 设置里的数字不会完全一样。": "系统自己的 {0} 和你自己的文件 {1} 不算在里面。这里按文件的位置归类，和系统设置里的数字不会完全一样。",
			"已经数了 {0} 个文件。只有第一次需要，大约十秒。":                                           "已经数了 {0} 个文件。第一次大约要一两分钟，数的时候可以照常用电脑。",
			"退出以后不再记录；下次打开会把这段时间的变化补上，但说不出是谁写的":                                    "退出以后不再记录；下次打开会重新数一遍，把这段时间的变化补上，但说不出是谁写的",
			"只看文件的名字、大小、时间、下载来源和安装包自带的产品名。除了你自己接的 AI，不联网":                          "只看文件的名字、大小、时间和下载来源。除了你自己接的 AI，不联网",
		},
		wholeEn: map[string]string{
			"装好以后从开始菜单就能打开，把下载的这个文件删了也不影响。不想要了，在设置里就能卸载。": laterE,
			"C 盘":    "Disk",
			"命令行":    "Command line",
			"打开所在位置": open,
			"会放到 C 盘的 Program Files 里，开始菜单和桌面上各放一个图标。装好以后窗口会重新打开一次。":               putE,
			"会停止记账，删掉程序、开始菜单和桌面上的图标。你的文件一个都不动。":                                    goneE,
			"放到固定的位置，开始菜单和桌面都能打开，把下载的那个文件删了也不影响":                                   whereE,
			"不打开窗口，只在右下角放一个小图标":                                                    autoE,
			"突然少了很多、快满了、一周下来少了不少，才会在右下角说一声":                                        "Only shows a notification when a lot of space goes suddenly, the disk is nearly full, or a week adds up",
			"重新双击 C 盘账本就能继续。":                                                      "Open Disk Ledger again to continue.",
			"请从右下角的小图标打开":                                                          "Please open this from the Disk Ledger icon",
			"正在加 Windows 应用列表里写着的大小。":                                              "Measuring each app.",
			"Windows 的应用列表里，写着的大小加起来只有 {0}。":                                       "The apps themselves add up to just {0}.",
			"列表里写的是刚装上时的大小，很多软件干脆没写。真正占地方的，是用着用着多出来的下面这些。":                         "What really takes up space is usually what builds up as you use them.",
			"Windows 自己的 {0} 和你自己的文件 {1} 不算在里面。这里按文件的位置归类，和 Windows 设置里的数字不会完全一样。": "The system itself ({0}) and your own files ({1}) are not counted. Files are grouped by where they are, so the numbers won't match System Settings exactly.",
			"已经数了 {0} 个文件。只有第一次需要，大约十秒。":                                           "{0} files counted. The first time takes a minute or two; you can keep using your computer.",
			"退出以后不再记录；下次打开会把这段时间的变化补上，但说不出是谁写的":                                    "Nothing is recorded after quitting. Next time it counts again and fills in the changes, but can't say who made them",
			"只看文件的名字、大小、时间、下载来源和安装包自带的产品名。除了你自己接的 AI，不联网":                          "Only looks at file names, sizes, dates and download sources. Never goes online, except to the AI you connect",
			"Windows 系统": strings.Replace(strings.Replace(name, " 系统", "", 1), "Linux", "Linux system", 1),
			"跟随系统":       "Same as system",
			"开机自动开始记":    "Start at login",
			"装好，开机自动记":   "Install and start at login",
			"都是软件和系统留下的，每一样下面写着清掉会怎样。": "Left behind by apps and the system. Each line says what happens when it goes.",
			"C 盘：共 %s，还剩 %s\n":         "Disk: %s in total, %s free\n",
		},
		zh: strings.NewReplacer("Windows 电脑 C 盘", computer+" 硬盘", "改注册表，也不要让他去 Windows 设置里找", "改系统文件", "；把视频、剪映草稿、AI 模型这类大文件搬到别的盘", "", " C 盘", "硬盘",
			"C 盘账本", "硬盘账本", "C盘账本", "硬盘账本", "Windows 系统", name, "C 盘", "硬盘", "回收站", bin, "搬到别的盘", "挪到移动硬盘", "挪到别的盘", "挪到移动硬盘", "右下角", "右上角"),
		en: strings.NewReplacer("C Drive Ledger", "Disk Ledger", "the C: drive of their Windows PC", "the disk of their "+map[string]string{onMac: "Mac", onLinux: "Linux computer"}[kind], "commands, edit the registry or look through Windows Settings", "commands or edit system files",
			"; move large things such as videos, CapCut drafts and AI models to another drive", "", "the Recycle Bin", "the Trash", "Recycle Bin", "Trash", "to another drive", "to an external drive", "this PC", "this computer", "your PC", "your computer", "one harmless record in Windows", "one harmless record in the system", "once the bin is emptied", "once the Trash is emptied", "On C:", "On disk", "on C:", "on your disk", "drive C:", "your disk", "drive C", "your disk", "Drive C", "Your disk"),
	}
	say.wholeZh[whoUnknown], say.wholeEn[whoUnknown] = "说不准是谁", "something we couldn't identify"
	if kind == onLinux { // 各家的密钥环不统一，没有加密，照实说
		k := "密钥是一长串字母和数字，相当于密码，不要发给别人。它会加密存在你的电脑上。"
		say.wholeZh[k] = "密钥是一长串字母和数字，相当于密码，不要发给别人。它存在你的电脑上，只有你自己的账号能读。"
		say.wholeEn[k] = "The key is a long string of letters and numbers. Treat it like a password. It is stored on this computer, readable only by your account."
	}
	cut = 100 // 归类方法和 Windows 版不一样，存档分开算
}
