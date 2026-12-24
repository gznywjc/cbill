package main

// 搬到别的盘：英文
func init() {
	addEnglish(map[string]string{
		// 能不能搬
		"微信自己就能换地方存：打开微信的“设置 → 账号与存储 → 存储位置”，点“更改”":         "WeChat can move this itself: in WeChat, open Settings → Account & Storage → Storage Location and choose Change",
		"微信自己就能换地方存：在微信的“设置”里找“文件管理”或“账号与存储”，点“更改”":         "WeChat can move this itself: in WeChat's Settings, look for File Management or Account & Storage and choose Change",
		"请在企业微信自己的设置里改存放位置，这样最稳妥":                           "Change the storage location in WeCom's own settings; that's the safest way",
		"QQ 自己就能换地方存：打开 QQ 的“设置 → 存储管理”，在那里改保存位置":           "QQ can move this itself: open Settings → Storage in QQ and change the location there",
		"Ollama 的模型搬走后它会认不出来，请按它官网的说明换位置（设置 OLLAMA_MODELS）": "Ollama can't find its models after a move like this. Follow the steps on its website instead (set OLLAMA_MODELS)",
		"这里和云端同步，搬走会影响同步":                                   "This is synced with the cloud; moving it would break syncing",
		"这是软件要用的文件夹，搬走以后它就用不了了":                             "An app needs this folder where it is and would stop working",
		"这个不能搬，搬走了系统或者软件会出问题":                               "This can't be moved; Windows or an app would stop working properly",
		"这里已经是指向别处的入口了，不占地方":                                "This is already just a link to another place and takes no space",
		"这个盘不能放：只能搬到电脑里装着的、NTFS 格式的硬盘":                      "This drive can't be used: only built-in NTFS drives will do",
		"里面的“%s”已经搬走了，请先把它搬回来":                              "“%s” inside it was already moved; move that back first",
		"里面的文件太多了，搬起来太久，没有动":                                "There are too many files in it and moving would take too long; nothing was changed",
		"%s 盘放不下：要 %s，还要给它留 2 GB，现在只剩 %s":                   "Not enough room on %s: this needs %s plus 2 GB to spare, and only %s is free",
		"C 盘放不下：要 %s，还要给它留 5 GB，现在只剩 %s":                    "Not enough room on C: this needs %s plus 5 GB to spare, and only %s is free",
		"里面的文件夹套得太深、名字太长，搬过去会打不开":                           "Its folders are nested too deeply or have names that are too long to open after moving",
		"%s正开着里面的东西，请先把它退出":                                 "Something in it is in use by %s; close that first",
		"有别的程序或文件夹窗口":                                       "another program or folder window",
		"文件夹窗口":                                             "a File Explorer window",
		"没有选搬到哪个盘":                                          "Choose a drive to move it to",
		"那个盘现在打不开":                                          "That drive can't be opened right now",
		"C 盘满得连记录都写不下，请先清出一点空间":                             "Drive C is too full to write even a small record; free up a little space first",

		// 搬之前提醒的
		"搬之前先退出%s，搬的时候也别打开它":                        "Quit%s first, and don't open it while moving",
		"搬走以后软件照常用，以后新存的也直接进 %s 盘。原来的位置会留一个入口，别删它":  "The app keeps working, and anything it saves from now on goes straight to %s:. A link stays in the old place; don't delete it",
		"以后 %s 盘坏了或者拆了，这些东西就打不开了":                   "If drive %s ever fails or is removed, these files go with it",
		"%s 盘是机械硬盘，搬过去以后打开会慢一些":                     "Drive %s is a hard disk, so things will open more slowly there",
		"如果它是某个软件自己建的文件夹，先别搬，搬走后那个软件会找不到它":          "If an app created this folder, don't move it: the app wouldn't find it any more",
		"要是有软件正用着这些文件，比如剪映草稿里的素材，搬走后它会找不到，要重新指一下位置": "Apps that use these files, such as clips in a video project, won't find them after the move until you point them to the new place",
		"原来的快捷方式和“最近打开”会失效，以后到新的位置找":                "Old shortcuts and recent-file lists will stop working; look in the new place from now on",

		// 进行中
		"已经取消，东西都在原处":                      "Cancelled. Everything is where it was",
		"。东西都还在原处，一点没动":                    ". Everything is still where it was, untouched",
		"。东西都还在，一点没少，现在在：%s，下次打开账本时会自动放回去": ". Nothing is lost. It is now at %s and will be put back the next time this app starts",
		"已经搬好了，只是原来的那份还有几个文件没删掉，下次打开时会接着删": "Moved. A few files of the old copy couldn't be deleted yet; that will continue the next time this app starts",
		"复制过去的和原来的对不上":                     "The copy doesn't match the original",
		"复制过去的“%s”和原来的对不上，那个盘可能有问题":        "The copy of “%s” doesn't match the original; that drive may be faulty",
		"搬的时候里面有文件变了，请关掉正在用它的软件再试":         "Files in it changed during the move; close the app using them and try again",
		"新的位置看不到搬过去的东西":                    "The moved files can't be seen in the new place",
		"入口建好了却读不到东西":                      "The link was made but nothing can be read through it",
		"建不了入口（错误 %d）":                     "Couldn't make the link (error %d)",
		"原来的位置不是入口了，没有动":                   "The old place is no longer a link; nothing was changed",

		// 列表、搬回来
		"列表里没有这一条":                    "This isn't in the list",
		"这一条记录不对，没有动":                 "This record isn't valid; nothing was changed",
		"那边的东西已经不在了":                  "It is no longer there",
		"那边的东西已经不在了，可能被删掉或者改了名字":      "It is no longer there; it may have been deleted or renamed",
		"那边的东西现在打不开":                  "It can't be opened right now",
		"%s 盘现在不在这台电脑上":               "Drive %s isn't connected to this PC right now",
		"原来的位置现在指向了别的地方，没有动":          "The old place now points somewhere else; nothing was changed",
		"原来的位置已经有同名的东西了，请先给它换个名字":     "Something with the same name is already in the old place; rename that first",
		"原来位置的入口指向了别的地方":              "The link in the old place now points somewhere else",
		"原来位置的入口没有了，软件会找不到它。点“搬回来”就好": "The link in the old place is gone, so the app can't find this. Choose “Move back” to fix it",
		"原来的位置又有了一个新的文件夹，软件现在用的是那个":   "There is a new folder in the old place, and the app is using that one",
		"那个盘现在不在，等它在的时候再去掉":           "That drive isn't connected; try again when it is",
		"软件还在用它，不能去掉；想恢复原样请点“搬回来”":    "The app is still using it, so it can't be removed from the list. Choose “Move back” to undo the move",

		// 断电以后
		"已经搬好了，这是还没删干净的旧文件，下次打开账本时会接着删":         "The move is done. These are old files that couldn't be deleted yet; that will continue the next time this app starts",
		"上次断在半路，还没收拾完。东西都在，下次打开账本时会接着收拾":        "The last move was interrupted and isn't tidied up yet. Nothing is lost; it will continue the next time this app starts",
		"上次搬到一半断了，这是原来的那份，一点没少。原来的位置现在有了同名的新东西": "The last move was interrupted. This is the complete original; something new now has its old name",
		"上次搬到一半断了，这是搬过去的那份":                     "The last move was interrupted. This is the copy that was made",
		"上次搬到一半断了，原来的那份后来又不见了，这份先别删":            "The last move was interrupted and the original has since disappeared; keep this copy",
		"上次搬到一半断了，这份和原来的不完全一样，先留着":              "The last move was interrupted. This copy differs from the original, so it was kept",
		"上次没搬完，原来的那份后来又不见了，这份先别删":               "The last move didn't finish and the original has since disappeared; keep this copy",
		"上次没搬完剩下的，原来的还在原处":                      "Left over from a move that didn't finish; the original is still in place",
		"上次搬的时候断过电，这是原来的那份。确认软件里的东西都在，就可以删掉它":   "The last move was interrupted by a power cut. This is the original; delete it once you've checked everything is there in the app",

		// 出错
		"“%s”已经不在了":                     "“%s” is gone",
		"“%s”正被别的程序用着":                  "“%s” is in use by another program",
		"“%s”打不开（错误 %d）":                "“%s” can't be opened (error %d)",
		"“%s”实际在别的地方，没有动":               "“%s” is actually somewhere else; nothing was changed",
		"“%s”变成了别的东西，没有动":               "“%s” turned into something else; nothing was changed",
		"“%s”是特殊的文件，没有动":                "“%s” is a special kind of file; nothing was changed",
		"“%s”的名字里有认不出的字，没有动":            "“%s” has unreadable characters in its name; nothing was changed",
		"“%s”和云端同步，内容不全在这台电脑上，没有动":      "“%s” is synced with the cloud and not fully on this PC; nothing was changed",
		"“%s”被 Windows 加密过，搬走会失去保护，没有动": "“%s” is encrypted by Windows and would lose that protection; nothing was changed",
		"“%s”里面有东西正开着，请先关掉用它的软件和文件夹窗口":  "Something inside “%s” is open; close the app and any folder windows using it",
		"里面的“%s”是指向别处的入口，没有动":           "“%s” inside it is a link to another place; nothing was changed",
		"读写“%s”时硬盘出错了，这块盘可能有问题":         "The drive reported an error with “%s”; it may be failing",
		"那个盘放满了":                        "That drive is full",
		"那个盘忽然断开了":                      "That drive was disconnected",
		"那里已经有同名的东西了":                   "Something with the same name is already there",
		"名字不对":                          "Invalid name",

		// 盘上看得见的名字
		"从 C 盘搬来的": rootEn, ".搬家前的原件": ".original before move", ".没搬完": ".unfinished move",
		"从 C 盘搬来的软件数据（别删）": "App data moved from C (keep)", "请别删.txt": "DO NOT DELETE.txt",
		"这里是从 C 盘搬过来的软件数据，软件还在用，删了就没了。\r\n想搬回去，请打开“C 盘账本”。\r\n": "This is app data that was moved here from drive C. Apps are still using it, and deleting it cannot be undone.\r\nTo move it back, open C Drive Ledger.\r\n",
	})
}
