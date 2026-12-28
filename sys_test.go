package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// 临时换成 Mac 或 Linux，做完换回来
func as(t *testing.T, kind string, f func()) {
	t.Helper()
	a, b, c, d, e, g, h, i, j, k, l := sysKind, words, fixedDirs, cleanRules, maps.Clone(exts), say, cut, dirSpots, fileSpots, deepSpots, ownHome
	defer func() {
		sysKind, words, fixedDirs, cleanRules, exts, say, cut, dirSpots, fileSpots, deepSpots, ownHome = a, b, c, d, e, g, h, i, j, k, l
	}()
	useSystem(kind)
	home := map[string]string{onMac: "/Users/me", onLinux: "/home/me"}[kind]
	ownHome = strings.Split(inner(home), `\`)
	f()
}

func TestPathsBothWays(t *testing.T) {
	for p, want := range map[string]string{"/": `C:\`, "/Users/me/a b": `C:\Users\me\a b`, `/tmp/odd\name`: "C:\\tmp\\odd\uf05cname"} {
		if g := inner(p); g != want || outer(g) != p {
			t.Errorf("%s → %q → %s", p, g, outer(g))
		}
	}
	as(t, onMac, func() {
		if g := showPath(`在 C:\Users\me\Library\x 里`); g != "在 /Users/me/Library/x 里" {
			t.Error(g)
		}
		if !validPath(`C:\Users\me\a:b?*|"<>.txt`) || validPath(`C:\Users\..\x`) || validPath(`D:\x`) || validPath("C:\\a/b") {
			t.Error("路径检查不对")
		}
	})
}

func TestPlacesOnMacAndLinux(t *testing.T) {
	for kind, l := range map[string][][3]string{
		onMac: {
			{"/Users/me/Library/Caches/Google/Chrome/Default/Cache/x", `~\Library\Caches\Google\Chrome\`, "Chrome 的网页缓存"},
			{"/Users/me/Library/Caches/com.tinyspeck.slackmacgap/x", `~\Library\Caches\com.tinyspeck.slackmacgap\`, "Slack 的缓存"},
			{"/Users/me/Library/Containers/com.tencent.xinWeChat/Data/Documents/a", `~\Library\Containers\com.tencent.xinWeChat\`, "微信的数据"},
			{"/Users/me/Library/Group Containers/ABCDE12345.com.company.Thing/a", `~\Library\Group Containers\ABCDE12345.com.company.Thing\`, "Thing 的数据"},
			{"/Users/me/Library/Application Support/MobileSync/Backup/x/y", `~\Library\Application Support\MobileSync\`, "iPhone 和 iPad 的备份"},
			{"/Users/me/Library/Developer/Xcode/DerivedData/App/x", `~\Library\Developer\Xcode\DerivedData\`, "Xcode 编译时的中间文件"},
			{"/Users/me/Pictures/Photos Library.photoslibrary/originals/0/x.heic", `~\Pictures\Photos Library.photoslibrary\`, "“照片”里的照片和视频"},
			{"/Users/me/Downloads/a/b/c", `~\Downloads\`, "你下载的文件"},
			{"/Users/me/.Trash/x", `~\.Trash\`, "废纸篓"},
			{"/Applications/Google Chrome.app/Contents/x", `C:\Applications\Google Chrome.app\`, "Chrome 浏览器的程序"},
			{"/System/Library/x", `C:\System\`, "macOS 系统本体"},
			{"/private/var/vm/swapfile0", `C:\private\var\vm\`, "macOS 的虚拟内存和休眠文件"},
			{"/opt/homebrew/Cellar/x/y", `C:\opt\homebrew\`, "Homebrew 装的软件"},
			{"/Users/me/.npm/_cacache/x/y", `~\.npm\_cacache\`, "npm 留下的安装包"},
			{"/Users/me/.ollama/models/blobs/x", `~\.ollama\models\`, "Ollama 的本地模型"},
			{"/System/Library/AssetsV2/com_apple_MobileAsset_iOSSimulatorRuntime/a.asset/x", `C:\System\Library\AssetsV2\com_apple_MobileAsset_iOSSimulatorRuntime\`, "Xcode 下载的模拟器系统"},
			{"/System/Library/AssetsV2/com_apple_MobileAsset_UAF_FM_GenerativeModels/a.asset/x", `C:\System\Library\AssetsV2\com_apple_MobileAsset_UAF_FM_GenerativeModels\`, "Apple 智能的模型"},
			{"/System/Library/AssetsV2/com_apple_MobileAsset_UAF_Siri_Understanding/a.asset/x", `C:\System\Library\AssetsV2\com_apple_MobileAsset_UAF_Siri_Understanding\`, "Siri 和听写用的模型"},
			{"/System/Library/AssetsV2/com_apple_MobileAsset_SomethingNew/a.asset/x", `C:\System\Library\AssetsV2\com_apple_MobileAsset_SomethingNew\`, "macOS 另外下载的内容"},
			{"/System/Library/AssetsV2/persisted/a/x", `C:\System\Library\AssetsV2\`, "macOS 另外下载的内容，比如模拟器系统、语音、翻译和 Apple 智能的模型"},
			{"/Library/Developer/CoreSimulator/Caches/dyld/x", `C:\Library\Developer\CoreSimulator\Caches\`, "模拟器的缓存"},
			{"/Library/Developer/CoreSimulator/Volumes/iOS_23A343/x", `C:\Library\Developer\CoreSimulator\Volumes\`, "iOS 模拟器用的系统"},
			{"/Applications/Xcode_16.4.app/Contents/x", `C:\Applications\Xcode_16.4.app\`, "Xcode 16.4 的程序"},
			{"/private/var/db/oah/a/b", `C:\private\var\db\oah\`, "让老软件能在苹果芯片上打开的转换文件（Rosetta）"},
			{"/private/var/db/dslocal/a/b", `C:\private\var\db\`, "macOS 自己用的数据"},
			{"/usr/local/texlive/2026/x", `C:\usr\local\texlive\`, "LaTeX 排版软件"},
			{"/Library/Caches/com.company.Thing/x", `C:\Library\Caches\com.company.Thing\`, "Thing 的缓存"},
			{"/Users/me/Library/WebKit/com.company.Thing/x", `~\Library\WebKit\com.company.Thing\`, "Thing 的数据"},
			{"/Users/me/Library/Containers/3F3A6B5E-1111-2222-3333-444455556666/Data/x", `~\Library\Containers\3F3A6B5E-1111-2222-3333-444455556666\`, "iPhone 或 iPad 软件的数据"},
			{"/Users/me/Library/Containers/com.apple.Something/Data/x", `~\Library\Containers\com.apple.Something\`, "macOS 自己用的数据"},
			{"/Users/me/Library/Group Containers/5A4RE8SF68.com.tencent.xinWeChat/x", `~\Library\Group Containers\5A4RE8SF68.com.tencent.xinWeChat\`, "微信的数据"},
			{"/Users/me/Library/Application Support/JetBrains/PyCharm2026.1/x", `~\Library\Application Support\JetBrains\PyCharm2026.1\`, "PyCharm 2026.1 的设置和缓存"},
			{"/Users/me/Library/Application Support/Adobe/Common/Media Cache Files/x", `~\Library\Application Support\Adobe\Common\`, "Adobe 剪辑软件的预览缓存"},
			{"/Users/me/Library/Application Support/Adobe/OOBE/x", `~\Library\Application Support\Adobe\OOBE\`, "Adobe OOBE 的数据"},
			{"/Users/me/Library/Application Support/Steam/steamapps/common/x", `~\Library\Application Support\Steam\`, "Steam 和它的游戏"},
			{"/Users/me/Library/Caches/JetBrains/GoLand2026.1/x", `~\Library\Caches\JetBrains\GoLand2026.1\`, "GoLand 2026.1 的缓存"},
			{"/Users/me/Library/Rime/x", `~\Library\Rime\`, "Rime 输入法的数据"},
			{"/Users/me/Library/Whatever/x", `~\Library\Whatever\`, "Whatever 存的数据"},
			{"/Users/me/.local/share/claude/versions/x", `~\.local\share\claude\`, "Claude Code 的程序"},
			{"/Users/me/.config/gh/x", `~\.config\gh\`, "gh 的数据"},
			{"/Users/me/Movies/JianyingPro/User Data/Cache/audioWave/x", `~\Movies\JianyingPro\User Data\Cache\audioWave\`, "剪映自动生成的预览图和波形"},
			{"/Users/me/Movies/JianyingPro/User Data/Projects/x", `~\Movies\JianyingPro\`, "剪映的草稿和缓存"},
			{"/Users/me/VirtualBox VMs/win/x", `~\VirtualBox VMs\win\`, "VirtualBox 的虚拟机"},
		},
		onLinux: {
			{"/home/me/.cache/google-chrome/Default/x", `~\.cache\google-chrome\`, "Chrome 的网页缓存"},
			{"/home/me/.config/Slack/Cache/x", `~\.config\Slack\Cache\`, "Slack 的界面缓存"},
			{"/home/me/.config/Slack/storage/x", `~\.config\Slack\`, "Slack 的数据"},
			{"/home/me/.config/google-chrome/Default/x", `~\.config\google-chrome\`, "Chrome 浏览器的数据"},
			{"/home/me/.local/share/Steam/steamapps/x", `~\.local\share\Steam\`, "Steam 和它的游戏"},
			{"/home/me/.local/share/Trash/files/x", `~\.local\share\Trash\`, "回收站"},
			{"/home/me/.var/app/com.spotify.Client/data/x", `~\.var\app\com.spotify.Client\`, "Spotify 的数据"},
			{"/home/me/下载/x.iso", `~\下载\`, "你下载的文件"},
			{"/var/lib/docker/overlay2/x/y", `C:\var\lib\docker\`, "Docker 的镜像和容器"},
			{"/var/cache/apt/archives/x.deb", `C:\var\cache\apt\`, "系统更新和装软件时下载的安装包"},
			{"/usr/lib/x/y.so", `C:\usr\lib\`, "系统和软件的程序部件"},
			{"/swapfile", `C:\swapfile`, "虚拟内存"},
			{"/home/me/.ssh/id_ed25519", `~\.ssh\`, "SSH 登录密钥"},
			{"/opt/apps/com.qq.weixin.deepin/files/x", `C:\opt\apps\com.qq.weixin.deepin\`, "微信的程序"},
			{"/opt/apps/cn.wps.wps-office/files/x", `C:\opt\apps\cn.wps.wps-office\`, "WPS 的程序"},
			{"/opt/google/chrome/x", `C:\opt\google\chrome\`, "Chrome 浏览器的程序"},
			{"/opt/Thing/bin/x", `C:\opt\Thing\`, "Thing 的程序"},
			{"/home/me/文档/xwechat_files/wxid/x", `~\文档\xwechat_files\`, "微信的数据"},
			{"/home/me/Documents/WeChat Files/wxid/x", `~\Documents\WeChat Files\`, "微信的数据"},
			{"/home/me/文档/论文/x", `~\文档\`, "你的文档"},
			{"/home/me/.local/share/Kingsoft/office6/data/x", `~\.local\share\Kingsoft\office6\`, "WPS 的数据"},
			{"/home/me/snap/firefox/common/.cache/mozilla/firefox/p/cache2/x", `~\snap\firefox\common\.cache\mozilla\firefox\`, "Firefox 的网页缓存"},
			{"/home/me/snap/firefox/common/.mozilla/x", `~\snap\firefox\`, "Firefox 浏览器的数据"},
			{"/home/me/.mozilla/firefox/p/x", `~\.mozilla\firefox\`, "Firefox 浏览器的数据"},
			{"/home/me/.cache/spotify/Storage/x", `~\.cache\spotify\`, "Spotify 的缓存"},
			{"/usr/share/ollama/.ollama/models/x", `C:\usr\share\ollama\`, "Ollama 的本地模型"},
			{"/var/lib/linglong/layers/x", `C:\var\lib\linglong\`, "玲珑装的软件"},
			{"/var/lib/mysql/x", `C:\var\lib\mysql\`, "MySQL 数据库"},
		},
	} {
		as(t, kind, func() {
			for _, x := range l {
				b := Bucket(inner(x[0]))
				if w := Explain(b); b != x[1] || w.what != x[2] {
					t.Errorf("%s %s → %s %q，想要 %s %q", kind, x[0], b, w.what, x[1], x[2])
				}
			}
			english.Store(true)
			defer english.Store(false)
			for _, x := range l {
				if w := Explain(Bucket(inner(x[0]))); hasHan.MatchString(strings.ReplaceAll(w.what, "下载", "") + w.advice) {
					t.Errorf("%s 的英文里有中文：%+v", x[0], w)
				}
			}
		})
	}
}

// Mac 和 Linux 的清理规则，底线和 Windows 的一样：位置写得具体，账单里单独记，说明对得上
func TestCleanRulesOnMacAndLinux(t *testing.T) {
	for _, kind := range []string{onMac, onLinux} {
		as(t, kind, func() {
			ids, names, where := map[string]bool{}, map[string]bool{}, map[string]string{}
			for _, r := range cleanRules {
				if ids[r.ID] || names[r.Name] || r.Note == "" {
					t.Error("编号或名字重复，或没写后果：", r.ID)
				}
				ids[r.ID], names[r.Name] = true, true
				if (r.App == "") != (len(r.Procs) == 0) || len(r.Dirs) == 0 && r.Tool == "" {
					t.Error("软件名、程序名、位置没写全：", r.ID)
				}
				for _, p := range r.Procs {
					if p != strings.ToLower(p) {
						t.Error("程序名要小写：", p)
					}
				}
				for _, d := range r.Dirs {
					seg := strings.Split(d, `\`)
					if seg[0] != "%HOME%" || len(seg) < 3 || strings.Contains(d, "/") || strings.Contains(d, "..") {
						t.Error("位置写得不对：", d)
					}
					if k := strings.ToLower(d); where[k] != "" {
						t.Errorf("%s 和 %s 管着同一个位置：%s", r.ID, where[k], d)
					} else {
						where[k] = r.ID
					}
					if r.Unit { // “软件的缓存”是一整类
						continue
					}
					x := shortVars.Replace(d)
					b := Bucket(`C:\` + strings.Join(ownHome[1:], `\`) + x[1:] + `\a\f`)
					if !strings.EqualFold(b, x+`\`) && !strings.HasPrefix(strings.ToLower(b), strings.ToLower(x)+`\`) {
						t.Errorf("%s 账单里没有单独记：%s → %s", kind, d, b)
					}
					if w := Explain(b); w.clean != r.ID || r.Say == "" && (w.what != r.Name || w.verdict != "clean") {
						t.Errorf("%s 账单上的说明和规则对不上：%s → %+v", kind, d, w)
					}
				}
			}
			for _, w := range words { // 说能清的，得真有规则管
				if w.clean != "" && ruleByID(w.clean) == nil && w.match[0] != '\\' {
					t.Errorf("%s 没有这条规则：%+v", kind, w)
				}
			}
		})
	}
}

// 叫缓存、其实删了会心疼的，既不能清，说明里也不能说能清
func TestCachesThatAreNotJustCaches(t *testing.T) {
	as(t, onMac, func() {
		for _, d := range []string{"com.apple.Safari", "com.spotify.client", "Adobe InDesign", `Adobe\After Effects`, "JetBrains", `JetBrains\IntelliJIdea2026.1`, `Google\AndroidStudio2025.1`, `Huawei\DevEcoStudio6.0`, "org.R-project.R", "llama.cpp", "rclone", "deno", "helm", "ms-playwright-mcp", "Cypress", "com.tencent.xinWeChat", "com.sogou.inputmethod.sogou", "com.tencent.inputmethod.wetype"} {
			top, sub, _ := strings.Cut(d, `\`)
			if !cacheKeep(top) && !cacheKeep(sub) {
				t.Error("会被清掉：", d)
			}
			if w := Explain(`~\Library\Caches\` + d + `\`); w.clean != "" || w.verdict == "clean" {
				t.Errorf("%s 说成了能清：%+v", d, w)
			}
		}
		for _, d := range []string{"com.tinyspeck.slackmacgap", "com.company.Thing", "com.microsoft.VSCode", "typescript", "Sublime Text"} {
			if w := Explain(`~\Library\Caches\` + d + `\`); cacheKeep(d) || w.clean != "appcache" {
				t.Errorf("%s 该能清：%+v", d, w)
			}
		}
		for _, d := range []string{`C:\Library\Caches\com.company.Thing\`, `C:\Library\Logs\Thing\`, `~\Library\WebKit\com.company.Thing\`, `~\Library\HTTPStorages\com.company.Thing\`, `~\.cache\thing\`} {
			if w := Explain(d); w.clean != "" {
				t.Errorf("%s 没有规则管，不能说一键能清：%+v", d, w)
			}
		}
	})
}

func TestNamesByID(t *testing.T) {
	for k, x := range byID {
		if k != strings.ToLower(k) || x.zh == "" || x.en == "" || hasHan.MatchString(x.en) || sayOf(x.say).id != x.say {
			t.Errorf("%s 写得不对：%+v", k, x)
		}
	}
	as(t, onMac, func() {
		for in, want := range map[string]string{"Xcode_16.4": "Xcode 16.4", "Adobe Photoshop 2026": "Photoshop 2026", "com.jetbrains.pycharm": "PyCharm", "com.sublimetext.4": "Sublime Text 4", "UBF8T346G9.Office": "Office", "group.net.whatsapp.WhatsApp.shared": "WhatsApp", "cursor-updater": "Cursor"} {
			if s, ok := whose(in); !ok || s.zh != want {
				t.Errorf("%s → %q，想要 %q", in, s.zh, want)
			}
		}
		for _, in := range []string{"Thing 3", "com.company.thing2", "v2", "2026"} {
			if s, ok := whose(in); ok {
				t.Errorf("%s 被认成了 %s", in, s.zh)
			}
		}
	})
}

func TestGuardOnMacAndLinux(t *testing.T) {
	for kind, home := range map[string]string{onMac: "/Users/me", onLinux: "/home/me"} {
		l := map[string][]string{}
		if kind == onMac {
			l[noDelete] = []string{"/", "/System", "/System/Library/x", "/usr/bin/env", "/bin/ls", "/private/var/db/x", "/etc", "/Library", "/Library/Keychains/x", "/Library/Apple/x", "/Users", "/Users/other", "/Applications", "/Volumes/x", "/random", home, home + "/Desktop", home + "/Library", home + "/Library/Keychains/login.keychain-db", home + "/.ssh", home + "/.ssh/id_rsa", home + "/.gnupg/x",
				home + "/Library/Mail/V10/x", home + "/Library/Messages/chat.db", home + "/Library/Preferences/x.plist", home + "/Library/Containers/com.apple.Notes/Data", home + "/Library/Group Containers/group.com.apple.notes/x", home + "/Library/Application Support/AddressBook/x", home + "/Library/Mobile Documents/com~apple~CloudDocs", home + "/Library/Application Support/CBill/ledger.bin", home + "/Pictures/Photos Library.photoslibrary/originals/x", home + "/.Trash/x", home + "/Library/Caches", home + "/Library/Application Support/MobileSync/Backup"}
			l[isAppDir] = []string{"/Applications/Slack.app/Contents/x"}
			l[mindful] = []string{home + "/Library/Application Support/Slack", home + "/Library/Caches/com.tinyspeck.slackmacgap", home + "/Library/Containers/com.tencent.xinWeChat", home + "/Library/Mobile Documents/com~apple~CloudDocs/照片", home + "/Library/Application Support/MobileSync/Backup/0001", home + "/Pictures/Photos Library.photoslibrary", home + "/.npm", home + "/.cargo", "/Users/other/x", "/opt/homebrew/Cellar", "/usr/local/Cellar/x", home + "/Library/Developer/Xcode/DerivedData"}
			l[canDelete] = []string{home + "/Downloads/x.dmg", home + "/Desktop/a/b", home + "/Movies/录屏.mov", home + "/project/x", home + "/Documents/a.txt"}
		} else {
			l[noDelete] = []string{"/", "/usr", "/usr/lib/x", "/etc/passwd", "/boot/vmlinuz", "/var/lib/docker", "/var/log", "/home", "/home/other", "/opt", "/bin", "/lib64/x", "/random", home, home + "/Downloads", home + "/下载", home + "/.config", home + "/.local/share", home + "/.ssh", home + "/.ssh/id_rsa", home + "/.gnupg", home + "/.local/share/keyrings/login.keyring", home + "/.local/share/Trash", home + "/.local/share/Trash/files/x", home + "/.local/share/cbill/ledger.bin", home + "/snap"}
			l[mindful] = []string{home + "/.config/Slack", home + "/.cache/google-chrome", home + "/.local/share/Steam", home + "/.var/app/com.x.y", home + "/.bashrc", "/opt/google", "/tmp/x", "/home/other/x"}
			l[canDelete] = []string{home + "/Downloads/x.deb", home + "/下载/x", home + "/work/a", home + "/Videos/x.mp4"}
		}
		as(t, kind, func() {
			for level, ps := range l {
				for _, p := range ps {
					if g := GuardOf(inner(p), inner(home), func(string) bool { return false }); g.Level != level || g.Level != canDelete && g.Why == "" {
						t.Errorf("%s：%s → %s %q，想要 %s", kind, p, g.Level, g.Why, level)
					}
				}
			}
		})
	}
}

// 换了系统以后，界面上不能再冒出 C 盘、Windows、开始菜单
func TestNoWindowsWords(t *testing.T) {
	for _, kind := range []string{onMac, onLinux} {
		as(t, kind, func() {
			bad := regexp.MustCompile(`C ?盘|Windows|开始菜单|右下角|注册表|资源管理器|Program Files`)
			if kind == onMac {
				bad = regexp.MustCompile(bad.String() + `|回收站`)
			}
			zh, _ := say.page(page, "", false)
			for _, m := range regexp.MustCompile(`T\('((?:[^'\\]|\\.)*)'`).FindAllStringSubmatch(zh, -1) {
				if bad.MatchString(m[1]) {
					t.Errorf("%s：%s", kind, m[1])
				}
			}
			badEn := regexp.MustCompile(`drive C|C Drive|C:|Windows|Start menu|taskbar|Registry|registry|Explorer`)
			if kind == onMac {
				badEn = regexp.MustCompile(badEn.String() + `|Recycle`)
			}
			_, en := say.page("", pageEnglish, true)
			for _, l := range strings.Split(en, `","`) {
				if _, v, _ := strings.Cut(l, `":"`); badEn.MatchString(v) {
					t.Errorf("%s：%s", kind, v)
				}
			}
			for _, s := range []string{tr(aiRole), tr(aiTalkRole), whoSelfIn()} {
				if bad.MatchString(s) {
					t.Errorf("%s：%s", kind, s)
				}
			}
			for _, s := range []string{sayEnglish(aiRoleEnglish), sayEnglish(aiTalkRoleEnglish)} {
				if badEn.MatchString(s) {
					t.Errorf("%s：%s", kind, s)
				}
			}
			for _, w := range words {
				if bad.MatchString(tr(w.what) + tr(w.advice)) {
					t.Errorf("%s 词典：%+v", kind, w)
				}
			}
			for _, r := range cleanRules {
				if bad.MatchString(tr(r.Name) + tr(r.Note)) {
					t.Errorf("%s 清理：%s %s", kind, r.Name, r.Note)
				}
			}
		})
	}
}

var hasHan = regexp.MustCompile(`[\x{4e00}-\x{9fff}]`)

func whoSelfIn() string { return Program(whoSelf) }

// ---------- 按文件夹记的总账 ----------

type fakeFS map[string]map[string]int64 // 文件夹 → 文件 → 大小；叫 "#" 的是它的编号

func (f fakeFS) read(dir string) (l Look, err error) {
	files, ok := f[dir]
	if !ok {
		return l, errGone
	}
	for k, n := range files {
		if k != "#" {
			l.Size += n * sector
			l.Files++
		}
	}
	for p := range f {
		if p != "/" && filepath.Dir(p) == dir {
			l.Dirs = append(l.Dirs, Sub{filepath.Base(p), uint32(f[p]["#"])})
		}
	}
	slices.SortFunc(l.Dirs, func(a, b Sub) int { return strings.Compare(a.Name, b.Name) })
	return
}

func (f fakeFS) sum(dir string) (n int64) {
	for p, l := range f {
		if dir == "/" || p == dir || strings.HasPrefix(p, dir+"/") {
			for k, x := range l {
				if k != "#" {
					n += x * sector
				}
			}
		}
	}
	return
}

func TestTreeFollowsChanges(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 上用的是另一套记法")
	}
	as(t, onLinux, func() {
		r := rand.New(rand.NewSource(7))
		f := fakeFS{"/": {"a": 5}, "/home": {}, "/home/me": {"x": 100}}
		booked := map[string]int64{}
		tr := NewTree(f.read)
		tr.book = func(b string, d int64, dir string) { booked[dir] += d }
		tr.Count("/", 3, nil, nil)
		var changed map[string]bool
		id := int64(10)
		pick := func() string { l := slices.Sorted(maps.Keys(f)); return l[r.Intn(len(l))] }
		for round := range 300 {
			changed = map[string]bool{}
			for range 1 + r.Intn(6) {
				p := pick()
				switch r.Intn(5) {
				case 0, 1: // 写文件
					f[p][fmt.Sprint("f", r.Intn(4))] = int64(r.Intn(1000)) << (r.Intn(5) * 8) // 有的特别大，一格写不下
					changed[p] = true
				case 2: // 建一串文件夹：系统只来得及说最外面那个
					q := under(p, fmt.Sprint("d", r.Intn(5)))
					if f[q] == nil {
						id += 2
						f[q] = map[string]int64{"new": int64(r.Intn(50)), "#": id}
						f[q+"/deep"] = map[string]int64{"y": 7, "#": id + 1}
						changed[p] = true
					}
				case 3: // 整个删掉
					if p != "/" && p != "/home" && p != "/home/me" {
						for q := range f {
							if q == p || strings.HasPrefix(q, p+"/") {
								delete(f, q)
							}
						}
						changed[filepath.Dir(p)] = true
						if r.Intn(2) == 0 { // 有时也会说它自己
							changed[p] = true
						}
					}
				case 4: // 改名
					to := under("/home/me", fmt.Sprint("m", r.Intn(6)))
					if p != "/" && p != "/home" && p != "/home/me" && f[to] == nil && !strings.HasPrefix(to, p) {
						for q, l := range maps.Clone(map[string]map[string]int64(f)) {
							if q == p || strings.HasPrefix(q, p+"/") {
								f[to+q[len(p):]] = l
								delete(f, q)
							}
						}
						changed[filepath.Dir(p)], changed["/home/me"] = true, true
					}
				}
			}
			for _, p := range slices.Sorted(maps.Keys(changed)) {
				tr.Check(p)
			}
			if r.Intn(20) == 0 {
				tr.Tidy(true)
			}
			var all int64
			for _, n := range booked {
				all += n
			}
			if got, _ := tr.Sum("/"); got != f.sum("/") || got != all || tr.Dirs() != len(f) {
				t.Fatalf("第 %d 轮：记着 %d（%d 个文件夹），流水加起来 %d，实际 %d（%d 个）", round, got, tr.Dirs(), all, f.sum("/"), len(f))
			}
			for p := range f {
				if got, ok := tr.Sum(p); !ok || got != f.sum(p) {
					t.Fatalf("第 %d 轮：%s 记着 %d，实际 %d", round, p, got, f.sum(p))
				}
			}
		}
		f["/home/me/特别大"] = map[string]int64{"x": 1 << 33, "#": 5}
		tr.Check("/home/me")
		// 存盘、读回来，关着的时候又变了一些
		p := filepath.Join(t.TempDir(), "l.bin")
		b := NewBill()
		if err := SaveTree(p, tr, map[string]int64{"x": 3}, b, "42"); err != nil {
			t.Fatal(err)
		}
		f["/home/me/while-off"] = map[string]int64{"z": 999}
		delete(f["/home/me"], "x")
		t2, totals, _, mark, err := LoadTree(p, f.read)
		if err != nil || totals["x"] != 3 || mark != "42" {
			t.Fatal(err, totals, mark)
		}
		var d int64
		t2.book = func(_ string, n int64, _ string) { d += n }
		was, _ := t2.Sum("/")
		t2.Count("/", 2, nil, nil)
		if now, _ := t2.Sum("/"); now != f.sum("/") || was+d != now {
			t.Fatal(was, d, now, f.sum("/"))
		}
		// 0.12 存的也读得出来，账不能丢
		if err := saveOld(p, tr, b); err != nil {
			t.Fatal(err)
		}
		t3, _, b3, _, err := LoadTree(p, f.read)
		if err != nil || b3 == nil || t3.Dirs() != tr.Dirs() {
			t.Fatal(err)
		}
		for _, p := range []string{"/", "/home", "/home/me", "/home/me/特别大"} {
			if x, _ := tr.Sum(p); x == 0 {
				t.Error(p)
			} else if y, _ := t3.Sum(p); x != y {
				t.Error(p, x, y)
			}
		}
		t3.book = func(string, int64, string) {}
		if t3.Count("/", 2, nil, nil); t3.Dirs() != len(f) {
			t.Error(t3.Dirs(), len(f))
		}
	})
}

// 照 0.12 的样子存一份
func saveOld(path string, t *Tree, b *Bill) error {
	meta, _ := json.Marshal(treeSaved{Days: b.saved(), Cut: cut})
	var w bytes.Buffer
	le := binary.LittleEndian
	w.WriteString(treeOld)
	for _, p := range [][]byte{meta, t.names} {
		binary.Write(&w, le, uint32(len(p)))
		w.Write(p)
	}
	binary.Write(&w, le, uint32(len(t.n)))
	for i, c := range t.n {
		binary.Write(&w, le, []int32{t.up(int32(i)), c.kid, max(c.next, -1)})
		binary.Write(&w, le, c.name)
		binary.Write(&w, le, t.size(int32(i)))
		binary.Write(&w, le, c.id)
	}
	sum := crc32.ChecksumIEEE(w.Bytes())
	var z bytes.Buffer
	f, _ := flate.NewWriter(&z, 1)
	f.Write(w.Bytes())
	binary.Write(f, le, sum)
	f.Close()
	return os.WriteFile(path, z.Bytes(), 0o600)
}

// 没权限看的，记着的照旧，不能当成删掉了
func TestTreeKeepsWhatItCannotSee(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 上用的是另一套记法")
	}
	f := fakeFS{"/": {}, "/a": {"x": 10}, "/a/b": {"y": 20}}
	shut := false
	tr := NewTree(func(d string) (Look, error) {
		if shut && d == "/a" {
			return Look{}, errors.New("没权限")
		}
		return f.read(d)
	})
	tr.book = func(string, int64, string) {}
	tr.Count("/", 1, nil, nil)
	shut = true
	tr.Check("/a")
	tr.Count("/", 1, nil, nil)
	if n, _ := tr.Sum("/"); n != 30*sector {
		t.Fatal(n)
	}
}

func TestDirtyWaitsForQuiet(t *testing.T) {
	var d Dirty
	t0 := time.Unix(1000, 0)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	d.Add("/a", "dd", at(0))
	if l, _ := d.Due(at(1500), false); len(l) != 0 {
		t.Error("还没消停就看了")
	}
	if l, who := d.Due(at(2100), false); len(l) != 1 || who["/a"] != "dd" {
		t.Error(l, who)
	}
	for i := 0; i < 100; i++ { // 一直在变的，最多等十秒
		d.Add("/b", "", at(3000+i*100))
	}
	if l, _ := d.Due(at(12000), false); len(l) != 0 {
		t.Error("早了")
	}
	if l, _ := d.Due(at(13100), false); len(l) != 1 {
		t.Error("该看了")
	}
	d.Took("/c", time.Second, at(20000)) // 看一次要一秒的，隔五十秒再看
	d.Add("/c", "", at(20000))
	if l, _ := d.Due(at(40000), false); len(l) != 0 {
		t.Error("太勤了")
	}
	if l, _ := d.Due(at(71000), false); len(l) != 1 {
		t.Error("该看了")
	}
}

func TestWhoIsOnUnix(t *testing.T) {
	as(t, onLinux, func() {
		ps := map[int]unixProc{1: {exe: "systemd"}, 10: {"gnome-terminal-server", nil, 1}, 11: {"bash", []string{"bash"}, 10}, 12: {"cp", nil, 11}, 13: {"code", nil, 1}, 14: {"bash", nil, 13}, 15: {"node", []string{"node", "x.js"}, 14}, 16: {"python3.12", []string{"python3", "-m", "pip", "install", "x"}, 11},
			17: {"WebKitNetworkProcess", nil, 18}, 18: {"epiphany", nil, 1}, 19: {"tar", nil, 14}, 20: {"steam", nil, 1},
			21: {"cbill", nil, 1}, 22: {"dash", nil, 21}, 23: {"curl", nil, 22}, 24: {"dd", nil, 21},
			25: {"Disk Ledger", nil, 1}, 26: {"cp", nil, 25}, 27: {"python3", nil, 22}}
		get := func(p int) (unixProc, bool) { x, ok := ps[p]; return x, ok }
		for pid, want := range map[int]string{12: "cp", 15: "node.exe:code.exe", 16: "python.exe:pip", 17: "epiphany", 19: "code", 20: "steam", 21: "cbill", 23: "curl", 24: "dd", 26: "cp", 27: "python.exe", 99: ""} {
			if g := whoIs(pid, get); g != want {
				t.Errorf("%d → %q，想要 %q", pid, g, want)
			}
		}
		for in, want := range map[string]string{"dockerd": "Docker", "@com.tinyspeck.slackmacgap": "多半是 Slack", "nautilus": "文件管理器", "some-tool": "some-tool", whoUnknown: "说不准是谁", "?cp": "多半是命令行里的复制", "?Safari": "多半是 Safari 浏览器", "+Slack": "装或更新 Slack 的程序", "-微信": "卸载微信的程序"} {
			if g := Program(in); g != want {
				t.Errorf("%s → %q，想要 %q", in, g, want)
			}
		}
	})
}

// 什么样的位置都不许把程序弄崩：账本整个循环就靠它，崩一次就停止记账
func TestNoOddPathCrashes(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	bits := []string{"", "~", "C:", ".", "..", ".ssh", ".config", ".local", "share", "Library", "Caches", "Containers", "Group Containers", "Application Support", "Developer", "Xcode", "System", "AssetsV2", "com_apple_MobileAsset_x", "Applications", "x.app", "Users", "home", "me", "var", "lib", "opt", "apps", "google", "com.", "group.", "ABCDE12345.", "com.apple.", " ", "微信", "*", "\uf05c", "Documents", "Pictures", "a.photoslibrary", "snap", ".var", "app", "Trash", "usr", "private", "folders", "VM", "Adobe", "tencent", "QQ", "log", "journal"}
	for _, kind := range []string{onWindows, onMac, onLinux} {
		as(t, kind, func() {
			for _, en := range []bool{false, true} {
				english.Store(en)
				for range 6000 {
					var p []string
					for range r.Intn(7) {
						p = append(p, bits[r.Intn(len(bits))])
					}
					s := strings.Join(p, `\`)
					for _, q := range []string{s, s + `\`, `C:\` + s, `~\` + s, `~\` + s + `\`, `C:\Users\me\` + s, `C:\home\me\` + s} {
						Explain(q)
						if len(q) > 2 {
							Explain(Bucket(q))
							GuardOf(q, `C:\Users\me`, func(string) bool { return false })
						}
						Program(q)
						Program("@" + q)
						showPath(q)
					}
				}
			}
			english.Store(false)
			for _, b := range []string{`~\`, `C:\`, `C:\x`, `~`} { // 直接放在最外层的
				if w := Explain(b); w.what == "" {
					t.Errorf("%s：%s 没有说明", kind, b)
				}
			}
		})
	}
}
