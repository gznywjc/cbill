package main

// 安装、更新、卸载（setup.go、setup_windows.go）
func init() {
	addEnglish(map[string]string{
		"开机自动开始记，要先装到电脑上": "Starting with Windows needs the app to be installed first",
		"开机自动开始记，要先装到电脑上。\n\n会放到 C 盘的 Program Files 里，开始菜单和桌面上各放一个图标。现在装吗？": "To start with Windows, the app has to be installed first.\n\nIt goes into Program Files on drive C, with an icon in the Start menu and on the desktop. Install it now?",

		"这里装不了":                   "It can't be installed here",
		"没装成：%v":                  "Installation failed: %v",
		"装好了，但是没能打开：%v":           "It's installed, but couldn't be opened: %v",
		"安装的文件夹被转到了别的地方":          "The installation folder has been redirected somewhere else",
		"%s 里已经有别的东西，没有动":         "Something else is already at %s, so it was left alone",
		"快捷方式没建成":                 "The shortcut couldn't be created",
		"看看 C 盘空间去哪了":             "See where the space on drive C went",
		"新版没有换上去：%v\n\n先打开原来的版本。": "The new version couldn't be put in place: %v\n\nThe version you already have will be opened instead.",
		"写进去的和原来的不一样，可能是磁盘有问题，或者被安全软件拦了": "The copy doesn't match the original. The drive may have a problem, or security software blocked it",

		"需要管理员权限，才能卸载":    "Administrator rights are needed to uninstall",
		"C 盘账本没有装在这台电脑上":  "C Drive Ledger isn't installed on this computer",
		"卸载程序没有启动：%v":     "The uninstaller didn't start: %v",
		"没能卸载，请重新启动电脑后再试": "Couldn't uninstall. Please restart the computer and try again",
		"没能卸载：%v":         "Couldn't uninstall: %v",
		"已经卸载":            "Uninstalled",
		"已经卸载，记录还留着":      "Uninstalled. Your history has been kept",
		"要卸载 C 盘账本。\n\n以前的记录要留着吗？留着的话，以后再装可以接着看。\n\n“是”：卸载，留下记录\n“否”：卸载，记录一起删掉\n“取消”：不卸载了": "C Drive Ledger will be uninstalled.\n\nKeep your history? If you do, it will still be there when you install again.\n\nYes: uninstall and keep the history\nNo: uninstall and delete the history too\nCancel: don't uninstall",
		"C 盘账本一直没有退出，没能卸载。\n\n请右键点右下角的小图标，选“退出，停止记账”，再试一次。":                                "C Drive Ledger didn't exit, so it couldn't be uninstalled.\n\nRight-click its icon near the clock, choose “Quit and stop recording”, then try again.",
	})
}
