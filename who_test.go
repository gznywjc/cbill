package main

import (
	"strings"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string]string{
		`"C:\Program Files\a b\x.exe" -s  "a b" --k="c d"`: `C:\Program Files\a b\x.exe|-s|a b|--k=c d`,
		`x.exe`:             `x.exe`,
		``:                  ``,
		`x "" y`:            `x||y`,
		`x "say \"hi\"" z`:  `x|say "hi"|z`,
		`"C:\dir\" -s next`: `C:\dir\|-s|next`,
	} {
		if g := strings.Join(splitArgs(in), "|"); g != want {
			t.Errorf("%s => %s", in, g)
		}
	}
}

func TestIdentify(t *testing.T) {
	const web = `"C:\Program Files (x86)\Microsoft\EdgeWebView\Application\143.0\msedgewebview2.exe" `
	const py, node = `"C:\Python312\python.exe" `, `"C:\Program Files\nodejs\node.exe" `
	for _, c := range []struct{ name, line, up, want, show string }{
		// 内嵌网页：主进程、子进程都写着宿主；崩溃上报那个没写，看是谁启动的
		{"msedgewebview2.exe", web + `--embedded-browser-webview=1 --webview-exe-name=WXWork.exe --webview-exe-version=5.0 --user-data-dir="C:\Users\x\EBWebView"`, "", "WXWork.exe", "企业微信"},
		{"msedgewebview2.exe", web + `--type=renderer --noerrdialogs --user-data-dir="C:\Users\x y\EBWebView" --webview-exe-name="My App.exe"`, "", "My App.exe", "My App"},
		{"msedgewebview2.exe", web + `--type=crashpad-handler`, "cbill.exe", "cbill.exe", "C 盘账本"},
		{"msedgewebview2.exe", web + `--type=renderer --webview-exe-name=..\..\x`, "", "msedgewebview2.exe", "软件内嵌的浏览器"},
		{"QtWebEngineProcess.exe", `x --type=renderer`, "DingTalk.exe", "DingTalk.exe", "钉钉"},
		// 系统服务
		{"svchost.exe", `C:\Windows\system32\svchost.exe -k netsvcs -p -s wuauserv`, "", "svchost.exe:wuauserv", "Windows 更新"},
		{"svchost.exe", `C:\Windows\system32\svchost.exe -k UnistackSvcGroup -s CDPUserSvc_4f3a21`, "", "svchost.exe:cdpusersvc", "Windows 跨设备同步"},
		{"svchost.exe", `C:\Windows\system32\svchost.exe -k LocalService -s SomeNewSvc`, "", "svchost.exe:somenewsvc", "Windows 系统服务（somenewsvc）"},
		{"svchost.exe", `C:\Windows\system32\svchost.exe -k DcomLaunch -p`, "services.exe", "svchost.exe", "Windows 系统服务"},
		// 认得的工具
		{"python.exe", py + `C:\Python312\Scripts\pip.exe install torch`, "Code.exe", "python.exe:pip", "Python（pip）"},
		{"python.exe", py + `-m pip install torch`, "", "python.exe:pip", "Python（pip）"},
		{"python.exe", py + `-s ComfyUI\main.py --windows-standalone-build`, "", "python.exe:comfyui", "Python（ComfyUI）"},
		{"python.exe", py + `-c "import pip"`, "pycharm64.exe", "python.exe:pycharm64.exe", "Python（由 PyCharm 启动）"},
		{"python.exe", py + `C:\私人\工资.py --tool pip`, "", "python.exe", "Python"},
		{"node.exe", node + `"C:\Program Files\nodejs\node_modules\npm\bin\npm-cli.js" install`, "", "node.exe:npm", "Node.js（npm）"},
		{"node.exe", node + `C:/p/node_modules/vite/bin/vite.js`, "", "node.exe:vite", "Node.js（Vite）"},
		{"node.exe", node + `C:\Users\x\AppData\Roaming\npm\node_modules\@anthropic-ai\claude-code\cli.js`, "", "node.exe:claude-code", "Node.js（Claude Code）"},
		{"node.exe", node + `C:\work\next\server.js`, "", "node.exe", "Node.js"},
		{"java.exe", `java.exe -Xmx2g -cp C:\a\gradle.jar org.gradle.launcher.daemon.bootstrap.GradleDaemon 8.5`, "", "java.exe:gradle", "Java（Gradle）"},
		{"javaw.exe", `javaw.exe -Xmx4G -Djava.library.path=x -cp a.jar;b.jar net.minecraft.client.main.Main --username 某某`, "", "javaw.exe:minecraft", "Java（我的世界）"},
		{"java.exe", `java.exe -jar C:\某公司\内部.jar`, "idea64.exe", "java.exe:idea64.exe", "Java（由 IntelliJ IDEA 启动）"},
		// 命令行：是哪个软件启动的
		{"cmd.exe", `cmd.exe /c del /q C:\私人\*`, "", "cmd.exe", "命令行"},
		{"cmd.exe", `cmd.exe /c x`, "WeChatDevTools.exe", "cmd.exe:WeChatDevTools.exe", "命令行（由微信开发者工具启动）"},
		{"cmd.exe", `cmd.exe /c x`, "npm", "cmd.exe:npm", "命令行（npm）"},
		{"powershell.exe", `powershell -File C:\x.ps1`, "schedule", "powershell.exe:schedule", "PowerShell（计划任务）"},
		{"rundll32.exe", `rundll32.exe C:\x.dll,Go`, "nvcontainer.exe", "rundll32.exe:nvcontainer.exe", "Windows 组件（由 NVIDIA 显卡软件启动）"},
		{"dllhost.exe", `C:\Windows\system32\DllHost.exe /Processid:{3AD05575-8857-4850-9277-11B85BDB8E09}`, "", "dllhost.exe:files", "Windows 组件（复制、移动、删除文件）"},
		{"dllhost.exe", `C:\Windows\system32\DllHost.exe /Processid:{00000000-8857-4850-9277-11B85BDB8E09}`, "", "dllhost.exe", "Windows 组件"},
	} {
		g := identify(c.name, c.line, func() string { return c.up })
		if g != c.want || Program(g) != c.show {
			t.Errorf("%s\n  => %s [%s]\n应为 %s [%s]", c.line, g, Program(g), c.want, c.show)
		}
		// 账本是公开给人看的：路径、参数、脚本名一个字都不能进去
		for _, leak := range []string{`\`, "私人", "工资", "某", " -"} {
			if strings.Contains(g, leak) {
				t.Error("把命令行存进去了：", g)
			}
		}
	}
	// 旧账本里的名字照样认得；没认出来的壳，和以前显示得一样
	for in, want := range map[string]string{"msedgewebview2.exe": "软件内嵌的浏览器", "svchost.exe": "Windows 系统服务", "进程 12": "进程 12", whoUnknown: whoUnknown, whoSelf: whoSelf, "Foo.exe": "Foo", "cmd.exe:认不出": "命令行"} {
		if g := Program(in); g != want {
			t.Error(in, g)
		}
	}
}

func TestLauncher(t *testing.T) {
	type p struct {
		name, key string
		up        uint32
	}
	all := map[uint32]p{
		10: {"explorer.exe", "explorer.exe", 9}, 11: {"Code.exe", "Code.exe", 10}, 12: {"powershell.exe", "", 11}, 13: {"node.exe", "node.exe:npm", 12}, 14: {"cmd.exe", "", 13},
		20: {"cmd.exe", "", 10}, 30: {"svchost.exe", "svchost.exe:schedule", 5}, 31: {"svchost.exe", "svchost.exe:bits", 5},
		40: {"msedgewebview2.exe", "ms-teams.exe", 41}, 50: {"cmd.exe", "", 51}, 51: {"cmd.exe", "", 50}, 60: {"python.exe", "", 99}, 70: {"cmd.exe", "cmd.exe:Code.exe", 71},
	}
	get := func(id uint32) (string, string, uint32) { x := all[id]; return x.name, x.key, x.up }
	for up, want := range map[uint32]string{12: "Code.exe", 13: "npm", 14: "npm", 20: "", 10: "", 30: "schedule", 31: "", 40: "ms-teams.exe", 50: "", 60: "", 70: "Code.exe", 0: "", 4: "", 11: "Code.exe"} {
		if g := launcher(up, get); g != want {
			t.Errorf("%d => %q，应为 %q", up, g, want)
		}
	}
}

// 程序名词典自检：键是小写，壳都有名字，工具都有说法
func TestProgramTables(t *testing.T) {
	for _, m := range []map[string]string{programs, services} {
		for k, v := range m {
			if k != strings.ToLower(k) || v == "" || strings.Contains(k, ":") {
				t.Error("写错：", k)
			}
		}
	}
	for _, m := range []map[string]bool{shells, parts, {hostSvc: true, hostCOM: true}} {
		for k := range m {
			if programs[k] == "" && k != "qtwebengineprocess.exe" && k != "cefsharp.browsersubprocess.exe" {
				t.Error("没有名字：", k)
			}
		}
	}
	for _, l := range [][]tool{pyTools, nodeTools, javaTools} {
		for _, x := range l {
			if tools[x.id] == "" || x.word != strings.ToLower(x.word) || exeName(x.id) != "" {
				t.Error("写错：", x)
			}
		}
	}
	for _, id := range surrogate {
		if tools[id] == "" {
			t.Error("写错：", id)
		}
	}
}
