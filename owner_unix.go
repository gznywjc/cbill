package main

import (
	"regexp"
	"strings"
)

// 看不到是哪个程序在写的时候，先看这是谁的地方。
//
// 记进账本的名字，除了 who.go 里那几种，Mac 和 Linux 上还有四种推出来的，界面上都写成“多半是……”：
//   @com.tencent.xinWeChat  这是它放数据的文件夹
//   ?cp                     那段时间里写了差不多这么多的程序，见 glance_unix.go
//   +Slack、-Slack          它自己的程序文件变了：是在装、在更新，或者卸载了
// 只有系统自己才写得进去的地方，直接就是系统，不用猜。推不出来的照实说不知道，不猜

const whoMac = "macOS"

// 位置 → 是谁的。写法和词典一样，先写的先算；who 空着是“这里谁都可能写，别猜”
var macOwners = []struct{ at, who string }{
	{`c:\private\var\tmp`, ""}, {`c:\private\var\vm`, whoMac}, {`c:\private\tmp`, ""}, {`c:\private\var\folders\zz`, whoMac}, {`c:\private\var\folders`, ""}, {`c:\private`, whoMac},
	{`c:\usr\local\homebrew`, "?homebrew"}, {`c:\usr\local\cellar`, "?homebrew"}, {`c:\usr\local\caskroom`, "?homebrew"}, {`c:\usr\local\var\homebrew`, "?homebrew"}, {`c:\usr\local\opt`, "?homebrew"},
	{`c:\usr\local\lib\node_modules`, "?npm"}, {`c:\usr\local`, ""}, {`c:\usr`, whoMac}, {`c:\bin`, whoMac}, {`c:\sbin`, whoMac}, {`c:\cores`, whoMac},
	{`c:\opt\homebrew\var\homebrew`, "?homebrew"}, {`c:\opt\homebrew\var`, ""}, {`c:\opt\homebrew\lib\node_modules`, "?npm"}, {`c:\opt\homebrew`, "?homebrew"},
	{`c:\.documentrevisions-v100`, whoMac}, {`c:\.temporaryitems`, whoMac},
	{`c:\library\apple`, whoMac}, {`c:\library\updates`, whoMac}, {`c:\library\receipts`, whoMac}, {`c:\library\installersandboxes`, whoMac}, {`c:\library\bluetooth`, whoMac}, {`c:\library\keychains`, whoMac}, {`c:\library\os analytics`, whoMac}, {`c:\library\logs\diagnosticreports`, whoMac}, {`c:\library\printers`, whoMac}, {`c:\library\preferences`, whoMac},
	{`c:\library\developer\commandlinetools`, "+Xcode"}, {`c:\library\developer\coresimulator`, "@xcode"},

	{`~\.trash`, "?finder"}, // 扔进去、倒掉，几乎都是在访达里做的
	{`~\pictures\photo booth library`, "?photo booth"},
	{`~\movies\jianyingpro`, "@com.lemon.lvpro"}, {`~\movies\capcut`, "@com.lemon.lvoverseas"}, {`~\movies\cacheclip`, "@davinciresolve"}, {`~\music\music`, "?amplibraryagent"}, {`~\music\itunes`, "?amplibraryagent"},
	{`~\documents\zoom`, "@us.zoom.xos"}, {`~\parallels`, "@parallels"}, {`~\virtual machines.localized`, "@com.vmware.fusion"},
	{`~\library\developer`, "@xcode"}, {`~\library\android`, "@androidstudio"}, {`~\go\pkg`, "?go"}, {`~\library\pnpm`, "?pnpm"},
	{`~\library\messages`, "?imagent"}, {`~\library\mail`, "?maild"}, {`~\library\photos`, "?photolibraryd"}, {`~\library\calendars`, "?calaccessd"}, {`~\library\reminders`, "?remindd"}, {`~\library\safari`, "@com.apple.safari"},
	{`~\library\application support\mobilesync`, "?applemobilebackup"}, {`~\library\application support\addressbook`, "?contactsd"}, {`~\library\application support\clouddocs`, "?bird"}, {`~\library\application support\fileprovider`, "?fileproviderd"},
	{`~\library\application support\knowledge`, whoMac}, {`~\library\application support\callhistorydb`, whoMac}, {`~\library\application support\crashreporter`, whoMac}, {`~\library\application support\caches`, ""}, {`~\library\logs\diagnosticreports`, whoMac},
	{`~\library\metadata`, "?mds"}, {`~\library\assistant`, "?assistantd"}, {`~\library\biome`, whoMac}, {`~\library\intelligenceplatform`, whoMac}, {`~\library\suggestions`, whoMac}, {`~\library\trial`, whoMac}, {`~\library\daemon containers`, whoMac}, {`~\library\keychains`, whoMac}, {`~\library\identityservices`, whoMac},
	{`~\library\accounts`, whoMac}, {`~\library\homekit`, whoMac}, {`~\library\duetexpertcenter`, whoMac}, {`~\library\personalizationportrait`, whoMac}, {`~\library\unifiedassetframework`, whoMac}, {`~\library\languagemodeling`, whoMac}, {`~\library\responsekit`, whoMac}, {`~\library\containermanager`, whoMac}, {`~\library\statuskit`, whoMac},
	{`~\library\syncedpreferences`, whoMac}, {`~\library\preferences`, whoMac}, {`~\library\cookies`, whoMac}, {`~\library\weather`, whoMac}, {`~\library\news`, whoMac}, {`~\library\passes`, whoMac}, {`~\library\sharing`, whoMac}, {`~\library\spelling`, whoMac}, {`~\library\staging`, whoMac}, {`~\library\dodb`, whoMac}, {`~\library\frontboard`, whoMac},
}

// 一整个是一样东西的：看扩展名就知道是谁的
var packOwners = map[string]string{".photoslibrary": "?photolibraryd", ".fcpbundle": "@com.apple.finalcut", ".imovielibrary": "?imovie", ".band": "?garageband", ".logicx": "?logic pro", ".musiclibrary": "?amplibraryagent", ".pvm": "@parallels", ".utm": "@com.utmapp.utm", ".vmwarevm": "@com.vmware.fusion", ".lrlibrary": "@lightroom", ".cocatalog": "?capture one"}

// 带公司、软件两段以上的编号：com.公司.软件
var idLike = regexp.MustCompile(`^(?i)([a-z0-9]{10}\.)?(group\.)?(com|org|net|io|cn|app|me|dev|us|co|ru|de|md|im|ai|cc|tv|jp|uk|fr|ch|pro|company)\.[^.]+\.[^.]`)

// 这些文件夹名说不出是哪个软件
const vague = " app apps cache caches data default logs log temp tmp config user users share shared common local crash crashes update updates updater test files download downloads backup backups state store settings mime icons fonts applications thumbnails fontconfig keyrings recent sounds mesa_shader_cache "

// homely 把系统的写法换成词典的写法，拆成一层一层，你的用户文件夹换成 ~
func homely(dir string) []string {
	p := strings.Split(strings.TrimSuffix(inner(dir), `\`), `\`)
	if n := len(ownHome); n > 0 && len(p) >= n && strings.EqualFold(strings.Join(p[:n], `\`), strings.Join(ownHome, `\`)) {
		p = append([]string{"~"}, p[n:]...)
	}
	return p
}

// placeOwner 这个文件夹是谁的。说不出来就是空的
func placeOwner(dir string) string {
	p := homely(dir)
	b := strings.ToLower(strings.Join(p, `\`)) + `\`
	if len(p) < 2 {
		return ""
	}
	if sysKind == onLinux && matchEnd(b, `~\.local\share\trash`) > 0 {
		return "?nautilus" // 文件管理器都用这一个
	}
	if sysKind == onMac {
		if strings.HasPrefix(b, `c:\private\var\folders\`) && len(p) > 7 { // 每个软件自己的临时文件夹
			return ownerName(p[7])
		}
		if strings.HasPrefix(b, `c:\system\`) {
			return whoMac
		}
		if b[0] == 'c' && strings.HasPrefix(b, `c:\library\`) && len(p) > 2 {
			for _, x := range p[2:min(len(p), 5)] {
				if x = strings.ToLower(x); strings.HasPrefix(x, "com.apple.") || strings.HasPrefix(x, "apple") {
					return whoMac
				}
			}
		}
		for _, x := range macOwners {
			if matchEnd(b, x.at) > 0 {
				return x.who
			}
		}
		if b[0] == '~' && len(p) > 3 && (strings.HasPrefix(b, `~\library\saved application state\`) || strings.HasPrefix(b, `~\library\application scripts\`)) {
			return ownerName(p[3])
		}
	}
	if p[0] == "~" && !strings.HasPrefix(b, `~\library\`) {
		for _, x := range p[1:] {
			if w := packOwners[ext(x)]; w != "" {
				return w
			}
		}
	}
	if n, _, at := ownerOf(p); at == 'p' {
		return "+" + cutName(n)
	} else if at != 0 {
		return ownerName(n)
	}
	if d := strings.ToLower(p[1]); p[0] == "~" && len(d) > 2 && d[0] == '.' && !has(".local .config .cache .var .ssh .gnupg .pki .trash .tmp .temp", d) { // .npm、.docker 这些
		return "@" + cutName(d)
	}
	return ""
}

// 文件夹名 → 是谁。名字太笼统的不算
func ownerName(n string) string {
	if n = cutName(n); n == "" || longID.MatchString(n) {
		return ""
	}
	if _, known := whose(n); known {
		return "@" + n
	}
	l := strings.ToLower(n)
	if x := strings.TrimPrefix(teamID.ReplaceAllString(l, ""), "group."); strings.HasPrefix(x, "com.apple.") || strings.HasPrefix(x, "systemgroup.com.apple.") {
		return whoMac
	}
	if idLike.MatchString(n) || !strings.ContainsAny(l, ".") && len(l) > 2 && !strings.Contains(vague, " "+l+" ") && strings.Trim(l, "0123456789abcdef-_") != "" {
		return "@" + n
	}
	return ""
}

// 软件的程序放在哪个文件夹：看它还在不在，就知道是更新还是卸载
func appRoot(dir string) string {
	p := homely(dir)
	if _, n, at := ownerOf(p); at == 'p' {
		for ; n < len(p); n++ {
			dir = dir[:strings.LastIndexByte(dir, '/')]
		}
		return dir
	}
	return "/Library/Developer/CommandLineTools"
}

// 推出来的，写成人话
func likely(who string) string {
	kind, n := who[0], who[1:]
	name := ""
	switch {
	case kind == '?' || unixPrograms[strings.ToLower(strings.TrimPrefix(n, "."))] != "":
		name = Program(strings.TrimPrefix(n, "."))
	case strings.HasPrefix(n, ".") && len(n) > 1:
		if x, _, _ := nameOf(`~\` + strings.ToLower(n) + `\`); x != nil && !sayOf(x.say).many {
			name = soft{x.zh, strings.TrimSpace(x.en), ""}.name()
		} else {
			s, _ := whose(n[1:])
			name = s.name()
		}
	default:
		s, _ := whose(n)
		name = s.name()
	}
	form := map[byte]string{'+': "装或更新 %s 的程序", '-': "卸载 %s 的程序"}[kind]
	if form == "" {
		form = "多半是 %s"
	}
	s := trf(form, name)
	if !english.Load() && name != "" { // 中文和中文之间不空格
		if name[0] >= 0x80 {
			s = strings.Replace(s, " "+name, name, 1)
		}
		if name[len(name)-1] >= 0x80 {
			s = strings.Replace(s, name+" ", name, 1)
		}
	}
	return s
}
