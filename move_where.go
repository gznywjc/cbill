package main

import "strings"

// 搬到别的盘：Mac 和 Linux 上什么能搬、什么不能搬。只看路径，三个系统上都能跑测试；真正动文件的在 move_unix.go

// 可以留入口搬走的，和 Windows 那张表一样的规矩：查清楚软件认链接的才写。
//   - Hugging Face、ModelScope、Whisper：Python 工具，顺着链接找得到，官方也支持放在别处
//   - Gradle、Maven：Java 工具，也是
//   - npm、pip 的缓存：把缓存文件夹换成链接，真的装包、断网装、校验都试过，照常用，链接也还在
//
// 查过、不放的：Ollama（见 move.go）；iPhone 备份（有人能用，也有不少人更新系统以后备份就失败了）；
// Final Cut、iMovie、照片的资源库，剪映 Mac 版：没有确实的说法
var linkUnix = []struct{ at, who string }{
	{`~\.cache\huggingface`, "Hugging Face"}, {`~\.cache\modelscope`, "ModelScope"}, {`~\.modelscope`, "ModelScope"}, {`~\.cache\whisper`, "Whisper"},
	{`~\.gradle`, "Gradle"}, {`~\.m2`, "Maven"}, {`~\.npm`, "npm"}, {`~\.cache\pip`, "pip"}, {`~\Library\Caches\pip`, "pip"},
}

func linkables() []struct{ at, who string } {
	if posix() {
		return linkUnix
	}
	return linkable
}

// 不能搬的，说得出原因的说原因。s 是用户文件夹换成 ~ 以后的样子
func stayUnix(s string, dir bool) string {
	l := strings.ToLower(s)
	for _, x := range strings.Split(l, `\`) {
		switch e := ext(x); {
		case !dir || packed[e] == "":
		case e == ".app":
			return tr("软件要留在原处，搬走以后它可能打不开")
		case has(".photoslibrary .fcpbundle .imovielibrary .musiclibrary .tvlibrary .lrlibrary .cocatalog .sparsebundle .pvm .utm .vmwarevm", e):
			return tr("这是一整个资源库，还没确认过搬走以后软件认不认，先不动它")
		}
	}
	for _, x := range []string{`~\library\application support\mobilesync`, `~\movies\jianyingpro`, `~\movies\capcut`} {
		if l == x || strings.HasPrefix(l, x+`\`) {
			return tr("还没确认过搬走以后软件认不认，先不动它。可以看看这个软件自己的设置里能不能换存放位置")
		}
	}
	return ""
}

// 名字有多长：Linux 按字节算，别的按 UTF-16 算，都是 255 封顶
func nameSize(s string) int {
	if sysKind == onLinux {
		return len(s)
	}
	return wide(s)
}

// 整条路径太长，有的软件就打不开了。硬盘接在哪还要占一些，所以留出余地
func deepUnix(to string, t moveTree) bool {
	most := 4096 - 300
	if sysKind == onMac {
		most = 1024 - 150
	}
	long := make([]int, len(t))
	for i, e := range t {
		if i == 0 {
			long[i] = len(to)
		} else {
			long[i] = long[e.up] + 1 + len(e.name)
		}
		if long[i] > most {
			return true
		}
	}
	return false
}

// 同一个名字的统一写法。“Mac OS 扩展”格式会把 é 拆成 e 和一撇来存，看上去一样，比起来却不一样
var sameName = func(s string) string { return s }
