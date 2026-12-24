package main

import "strings"

// “谁写的”说到具体软件。
//
// 有些程序只是个壳：svchost.exe 替几百个系统服务干活，msedgewebview2.exe 替别的软件画界面，
// python.exe、cmd.exe 运行的是别人的脚本。只写它们的名字，等于没说是谁。
//
// 记进账本的名字有三种：
//   WXWork.exe           普通程序；内嵌网页直接算到宿主软件头上，也是这种
//   svchost.exe:wuauserv 壳 + 它在替谁干活（服务名、认得的工具名）
//   cmd.exe:Code.exe     壳 + 是哪个软件启动它的
// 冒号后面只会是程序的文件名、服务名，或下面表里写死的工具名。命令行里可能有个人信息，看完就丢，不存。

const (
	hostSvc  = "svchost.exe"
	hostWeb  = "msedgewebview2.exe"
	hostCOM  = "dllhost.exe"
	hostDLL  = "rundll32.exe"
	maxExtra = 64
)

// 运行脚本用的壳：先看是不是认得的工具，不是就看谁启动的
var shells = map[string]bool{
	"cmd.exe": true, "powershell.exe": true, "pwsh.exe": true, "conhost.exe": true, "openconsole.exe": true, "wscript.exe": true, "cscript.exe": true, "mshta.exe": true,
	"bash.exe": true, "sh.exe": true, "python.exe": true, "pythonw.exe": true, "py.exe": true, "node.exe": true, "java.exe": true, "javaw.exe": true,
	hostDLL: true, "regsvr32.exe": true,
}

// 软件自带的浏览器部件，写的东西就是这个软件写的
var parts = map[string]bool{hostWeb: true, "qtwebengineprocess.exe": true, "cefsharp.browsersubprocess.exe": true}

func isHost(name string) bool {
	l := strings.ToLower(name)
	return l == hostSvc || l == hostCOM || shells[l] || parts[l]
}

// 由系统或你自己打开的，不算“哪个软件启动的”
var openers = map[string]bool{
	"explorer.exe": true, "windowsterminal.exe": true, "services.exe": true, "wininit.exe": true, "winlogon.exe": true, "userinit.exe": true, "sihost.exe": true,
	"runtimebroker.exe": true, "system": true, "smss.exe": true, "svchost.exe": true, "startmenuexperiencehost.exe": true, "searchhost.exe": true, "searchapp.exe": true, "taskmgr.exe": true, hostCOM: true,
}

// identify 弄清一个壳在替谁干活。line 是它的命令行；up 查是哪个软件启动的，查不到返回空
func identify(name, line string, up func() string) string {
	l := strings.ToLower(name)
	args := splitArgs(line)
	switch {
	case l == hostSvc:
		if s := serviceOf(args); s != "" {
			return hostSvc + ":" + s
		}
	case parts[l]:
		if l == hostWeb {
			if h := webHost(args); h != "" {
				return h
			}
		}
		if h := exeName(up()); h != "" {
			return h
		}
	case l == hostCOM:
		if s := surrogate[surrogateID(args)]; s != "" {
			return hostCOM + ":" + s
		}
	case shells[l]:
		if s := toolOf(l, args); s != "" {
			return l + ":" + s
		}
		if h := up(); h != "" {
			return l + ":" + h
		}
	}
	return name
}

// 按 Windows 的规矩拆命令行：空格分开，引号里的空格不算
func splitArgs(s string) []string {
	var out []string
	var b strings.Builder
	in, has := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] == '"' && len(out) > 0: // 程序自己的路径里没有转义
			b.WriteByte('"')
			i++
		case c == '"':
			in, has = !in, true
		case (c == ' ' || c == '\t') && !in:
			if b.Len() > 0 || has {
				out = append(out, b.String())
				b.Reset()
				has = false
			}
		default:
			b.WriteByte(c)
		}
	}
	if b.Len() > 0 || has {
		out = append(out, b.String())
	}
	return out
}

// 是不是一个能放心记下来的程序名
func exeName(s string) string {
	s = s[strings.LastIndexAny(s, `\/`)+1:]
	if len(s) < 5 || len(s) > maxExtra || !strings.EqualFold(s[len(s)-4:], ".exe") || strings.ContainsAny(s, "\":*?<>|\r\n\t") {
		return ""
	}
	return s
}

// WebView2 的每个进程，命令行里都写着是哪个软件在用它
func webHost(args []string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--webview-exe-name="); ok {
			return exeName(v)
		}
	}
	return ""
}

// svchost.exe -k netsvcs -p -s wuauserv
func serviceOf(args []string) string {
	for i := 1; i+1 < len(args); i++ {
		if args[i] == "-s" || args[i] == "/s" {
			return serviceName(args[i+1])
		}
	}
	return ""
}

// 服务名一律小写。每个用户各有一份的服务，名字后面带一串每次开机都变的编号，去掉
func serviceName(s string) string {
	s = strings.ToLower(s)
	if i := strings.LastIndexByte(s, '_'); i > 0 && len(s)-i >= 5 && len(s)-i <= 17 && strings.Trim(s[i+1:], "0123456789abcdef") == "" {
		s = s[:i]
	}
	if len(s) > maxExtra || strings.ContainsAny(s, " \\/:\"") {
		return ""
	}
	return s
}

// DllHost.exe /Processid:{...}
func surrogateID(args []string) string {
	for _, a := range args {
		if i := strings.IndexByte(a, '{'); i > 0 && strings.EqualFold(a[:i], "/processid:") {
			return strings.ToLower(strings.Trim(a[i:], "{}"))
		}
	}
	return ""
}

var surrogate = map[string]string{
	"3ad05575-8857-4850-9277-11b85bdb8e09": "files", // 需要管理员权限时，复制、移动、删除由它代做
	"ab8902b4-09ca-4bb6-b78d-a8f59079a8d5": "thumbs",
}

// 认得的工具。word 是要运行的那个文件的名字（不带扩展名）、模块名，或类名的开头。
// dir 为真时，在它的文件夹里运行别的文件也算
type tool struct {
	word, id string
	dir      bool
}

var pyTools = []tool{
	{"pip", "pip", false}, {"pip3", "pip", false}, {"conda", "conda", false}, {"jupyter", "jupyter", false}, {"jupyter-lab", "jupyter", false}, {"jupyterlab", "jupyter", false}, {"jupyter-notebook", "jupyter", false}, {"ipykernel_launcher", "jupyter", false},
	{"huggingface-cli", "huggingface", false}, {"hf", "huggingface", false}, {"modelscope", "modelscope", false}, {"comfyui", "comfyui", true}, {"stable-diffusion-webui", "sdwebui", true}, {"playwright", "playwright", false}, {"poetry", "poetry", false}, {"yt-dlp", "yt-dlp", false},
}

var nodeTools = []tool{ // 装在 node_modules 里的，看它的文件夹
	{"npm-cli", "npm", false}, {"npx-cli", "npm", false}, {"yarn", "yarn", false}, {"pnpm", "pnpm", false}, {"claude-code", "claude-code", true}, {"codex", "codex", true}, {"gemini-cli", "gemini-cli", true}, {"vite", "vite", true}, {"webpack", "webpack", true}, {"next", "next", true}, {"playwright", "playwright", true},
}

var javaTools = []tool{
	{"org.gradle", "gradle", false}, {"gradle-wrapper", "gradle", false}, {"org.codehaus.plexus.classworlds.launcher", "maven", false}, {"net.minecraft", "minecraft", false}, {"cpw.mods", "minecraft", false}, {"net.fabricmc", "minecraft", false},
}

// 只看“要运行的是什么”那一项，不看后面的参数：参数里出现 pip 不等于它就是 pip
func toolOf(host string, args []string) string {
	if len(args) < 2 {
		return ""
	}
	var list []tool
	switch host {
	case "python.exe", "pythonw.exe", "py.exe":
		list = pyTools
	case "node.exe":
		list = nodeTools
	case "java.exe", "javaw.exe":
		list = javaTools
	default:
		return ""
	}
	what := ""
	for i := 1; i < len(args) && what == ""; i++ {
		a := args[i]
		switch {
		case host == "java.exe" || host == "javaw.exe":
			switch {
			case a == "-jar" && i+1 < len(args):
				what = args[i+1]
			case a == "-cp" || a == "-classpath" || a == "--class-path" || a == "-p" || a == "--module-path" || a == "--add-opens" || a == "--add-exports" || a == "--add-modules":
				i++ // 后面跟着的是路径，不是要运行的东西
			case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "@"):
				what = a
			}
		case a == "-m" && i+1 < len(args) && host != "node.exe":
			what = args[i+1]
		case a == "-c" || a == "-e" || a == "-": // 直接写在命令行里的代码
			return ""
		case a == "-X" || a == "-W" || a == "-r" || a == "--require" || a == "--import" || a == "--loader":
			i++
		case !strings.HasPrefix(a, "-"):
			what = a
		}
	}
	if what == "" {
		return ""
	}
	segs := strings.Split(strings.ToLower(strings.ReplaceAll(what, "/", `\`)), `\`)
	last := len(segs) - 1
	for _, e := range []string{".exe", ".py", ".pyw", ".js", ".cjs", ".mjs", ".jar"} {
		segs[last] = strings.TrimSuffix(segs[last], e)
	}
	segs[last] = strings.TrimSuffix(segs[last], "-script")
	for _, t := range list {
		if s := segs[last]; s == t.word || strings.HasPrefix(s, t.word+".") {
			return t.id
		}
		for i := 0; t.dir && i < last; i++ {
			if segs[i] == t.word && (host != "node.exe" || i > 0 && (segs[i-1] == "node_modules" || segs[i-1][:min(1, len(segs[i-1]))] == "@")) {
				return t.id
			}
		}
	}
	return ""
}

// launcher 顺着“谁启动了谁”往上找，跳过中间的壳，找到真正的软件，或认得的工具。
// 系统和你自己打开的不算；计划任务算，因为那不是你点的
func launcher(parent uint32, get func(uint32) (name, key string, up uint32)) string {
	for i := 0; i < 12 && parent > 4; i++ {
		name, key, up := get(parent)
		l := strings.ToLower(name)
		_, id, _ := strings.Cut(key, ":")
		switch {
		case name == "":
			return ""
		case parts[l] && exeName(key) != "" && !strings.EqualFold(key, name): // 软件的内嵌网页启动的，也算这个软件
			return key
		case shells[l] || parts[l]:
			if id != "" {
				return id
			}
			parent = up
		case l == hostSvc && id == "schedule":
			return id
		case openers[l]:
			return ""
		default:
			return exeName(name)
		}
	}
	return ""
}
