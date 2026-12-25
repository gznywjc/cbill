package main

import (
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"path/filepath"
	"regexp"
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
		},
		onLinux: {
			{"/home/me/.cache/google-chrome/Default/x", `~\.cache\google-chrome\`, "Chrome 的网页缓存"},
			{"/home/me/.config/Slack/Cache/x", `~\.config\Slack\`, "Slack 的数据"},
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
			l.Size += n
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
					n += x
				}
			}
		}
	}
	return
}

func TestTreeFollowsChanges(t *testing.T) {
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
					f[p][fmt.Sprint("f", r.Intn(4))] = int64(r.Intn(1000))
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
	})
}

// 没权限看的，记着的照旧，不能当成删掉了
func TestTreeKeepsWhatItCannotSee(t *testing.T) {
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
	if n, _ := tr.Sum("/"); n != 30 {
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
			17: {"WebKitNetworkProcess", nil, 18}, 18: {"epiphany", nil, 1}, 19: {"tar", nil, 14}, 20: {"steam", nil, 1}}
		get := func(p int) (unixProc, bool) { x, ok := ps[p]; return x, ok }
		for pid, want := range map[int]string{12: "cp", 15: "node.exe:code.exe", 16: "python.exe:pip", 17: "epiphany", 19: "code", 20: "steam", 99: ""} {
			if g := whoIs(pid, get); g != want {
				t.Errorf("%d → %q，想要 %q", pid, g, want)
			}
		}
		for in, want := range map[string]string{"dockerd": "Docker", "@com.tinyspeck.slackmacgap": "多半是 Slack", "nautilus": "文件管理器", "some-tool": "some-tool", whoUnknown: whoUnknown} {
			if g := Program(in); g != want {
				t.Errorf("%s → %q，想要 %q", in, g, want)
			}
		}
	})
}
