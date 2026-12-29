package main

// 别的盘（D 盘、E 盘……）用到的英文
func init() {
	addEnglish(map[string]string{
		"读不了 %s 盘的变更日志：%v": "Can't read the change journal of drive %s: %v", "这个盘刚刚换过，请再试一次": "This drive was just swapped; please try again", "这个盘已经不在了": "This drive is gone",
		"C 盘还没清点完，等一下再来":                      "Drive C is still being counted; try again in a moment",
		"这个盘用 BitLocker 锁着，先在文件资源管理器里双击它解锁":   "Locked by BitLocker. Double-click it in File Explorer to unlock it first",
		"这个盘的格式是 %s，Windows 不会记下它上面的变化，所以记不了": "This drive uses %s, and Windows keeps no record of changes on it, so it can't be tracked",

		"从 C 盘搬来的":            "Moved from C",
		"在“清理”页能搬回去":          "You can move it back on the Clean up page",
		"从 C 盘搬来的，在“清理”页能搬回去": "Moved here from C; you can move it back on the Clean up page",
		"从 C 盘搬来的，软件还在用，别手动删；在“清理”页能搬回去": "Moved here from C and still in use; don't delete it by hand. You can move it back on the Clean up page",

		"这个盘上的另一套 Windows": "Another copy of Windows on this drive", "装过两个系统，或者是换硬盘前的旧系统。拿不准就先别动": "From a second system, or from before a disk was replaced. Leave it if you're not sure",
		"Windows 启动要用的文件": "Files Windows needs to start", "Office 的卸载和修复文件": "Office uninstall and repair files", "Windows 检查硬盘时捡回来的碎片": "Fragments Windows recovered during a disk check",
		"另一个用户文件夹": "Another user folder", "多半是以前的系统留下的，先看看里面有什么": "Probably left over from an earlier system; look inside first", "另一个用户文件夹里软件的数据": "App data in another user folder",
		"放在 %s 盘最外面的文件": "Files at the top of drive %s", "你自己的文件夹，删不删由你定": "Your own folder; keep or delete as you like", "里面是装好的软件，不用了可以直接卸载": "Installed apps live here; uninstall the ones you don't use",

		"不玩了可以直接卸载": "Uninstall it when you're done playing", "%s 的游戏": "%s games", "%s 游戏平台": "%s launcher",
		"一个游戏":   "A game",
		"米哈游启动器": "miHoYo Launcher", "网易游戏": "NetEase Games", "暴雪战网": "Battle.net", "腾讯游戏": "Tencent Games", "暴雪游戏": "Blizzard games",

		"Hugging Face 的模型和数据集": "Hugging Face models and datasets", "不用的可以删，再用会重新下载": "Delete what you don't use; it can be downloaded again",
		"ComfyUI 和它的模型": "ComfyUI and its models", "Stable Diffusion 和它的模型": "Stable Diffusion and its models", "里面有画图用的模型和你生成的图，删之前先进去看清楚": "Holds image models and the pictures you made; look inside before deleting",
		"LM Studio 下载的模型": "Models from LM Studio", "多半是 AI 模型，不用的可以删，再用会重新下载": "Probably AI models; delete what you don't use, it can be downloaded again",
		"虚拟机": "Virtual machines", "VirtualBox 的虚拟机": "VirtualBox virtual machines", "VMware 的虚拟机": "VMware virtual machines", "Hyper-V 的虚拟机": "Hyper-V virtual machines",
		"苹果手机的备份": "iPhone backups", "华为手机的备份": "Huawei phone backups", "看完、装完的可以删": "Delete what you've read or installed",
		"坚果云同步的文件": "Files synced by Nutstore", "百度网盘同步的文件": "Files synced by Baidu Netdisk",

		"这是整个盘，不能删。":                  "This is the whole drive and can't be deleted.",
		"这是从 C 盘搬来的软件数据，软件还在用，删了就没了。": "This is app data moved here from C. The app still uses it; once deleted it's gone.",
		"这里放着平台装的所有游戏，请在平台里一个个卸载。":    "All games from this launcher live here. Uninstall them one by one in the launcher.",
		"这是游戏的程序文件，但没找到装它的平台，可能是重装系统前留下的。还在玩的话，请在那个平台里卸载。": "These are game files, but the launcher that installed them wasn't found. They may be left over from before Windows was reinstalled. If you still play it, uninstall it in its launcher.",
		"这是 %s 装的游戏，直接删会留下残余。请用卸载；软件列表里没有它的话，在 %s 里卸载。":    "This game was installed by %s, and deleting its folder leaves things behind. Uninstall it instead; if it isn't in the app list, use %s.",
	})
}
