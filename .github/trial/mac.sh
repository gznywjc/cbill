#!/bin/bash
# 在 GitHub 的真 Mac 上：自测，再真的打开窗口，一页一页点过去截图。用法：mac.sh 应用 输出文件夹
app=$1 out=$2 window_only=$4; exe="$app/Contents/MacOS/cbill"
t() { perl -e 'alarm shift; exec @ARGV' "$@"; } # 最多等这么多秒
mkdir -p "$out"; sw_vers; uname -m; csrutil status; df -h / /System/Volumes/Data
"$exe" -version
where() { # 后台和窗口是两个进程，找有窗口的那个
	t 25 osascript -e 'tell application "System Events"' -e 'repeat with p in (every process whose bundle identifier is "io.github.gznywjc.cbill")' -e 'if (count of windows of p) > 0 then return {position, size} of window 1 of p' -e 'end repeat' -e 'end tell' | tr -d ','
}
check_front() {
	# 两个进程的名字和 bundle id 一样。直接向 AppKit 问接收键盘事件的进程。
	local fg pid until_s=$((SECONDS + 60))
	# 冷启动时先有进程，WebKit 和菜单可能还要等一会儿。
	while [ "$SECONDS" -lt "$until_s" ]; do
		fg=$(t 25 osascript -l JavaScript -e 'ObjC.import("AppKit"); $.NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier') || return 1
		pid=$(pgrep -f 'cbill -window')
		echo "front=$fg window=$pid"
		if [ -n "$pid" ] && [ "$fg" = "$pid" ]; then return 0; fi
		sleep 2
	done
	ps -axo pid,ppid,comm | grep -E "(^ *$fg |/cbill$)"
	return 1
}
recover_window() {
	local old parent new bounds until_s
	old=$(pgrep -f 'cbill -window') || return 1
	[[ "$old" =~ ^[0-9]+$ ]] || return 1
	parent=$(ps -o ppid= -p "$old" | tr -d ' ')
	[ -n "$parent" ] && [ "$parent" != 1 ] || return 1
	kill -9 "$old" || return 1
	sleep 3
	open "$app" || return 1
	check_front || return 1
	new=$(pgrep -f 'cbill -window') || return 1
	[ "$new" != "$old" ] && [ "$(ps -o ppid= -p "$new" | tr -d ' ')" = "$parent" ] || return 1
	until_s=$((SECONDS + 60))
	while [ "$SECONDS" -lt "$until_s" ]; do
		bounds=$(where)
		read -r x y w h <<< "$bounds"
		if [ -n "$w" ] && [ -n "$h" ]; then
			echo "background=$parent old=$old new=$new bounds=$bounds"
			return 0
		fi
		sleep 2
	done
	return 1
}
key() { t 25 osascript -e "tell application \"System Events\" to $1"; }
if [ "$window_only" = true ]; then
	defaults write -g AppleLanguages -array "$3"
	open "$app" || exit 1
	t 30 osascript -e 'tell application "System Events" to get name of every process whose visible is true'
	check_front || exit 1
	key 'keystroke "w" using command down'; sleep 5
	if pgrep -f 'cbill -window' || ! pgrep -x cbill; then echo "坏  Cmd+W 没有只关窗口"; exit 1; fi
	open "$app"; sleep 6; open "$app"; sleep 2
	check_front || exit 1
	recover_window || exit 1
	key 'keystroke "q" using command down'; sleep 8
	if pgrep -x cbill; then echo "坏  Cmd+Q 没退干净"; exit 1; fi
	exit 0
fi
t 2700 "$exe" -selftest 2>&1 | tee "$out/selftest.txt"
code=${PIPESTATUS[0]}

# 摆几样常见的东西，图上好看出来认没认对
mk() { mkdir -p "$(dirname "$1")"; mkfile -n "$2" "$1" 2>/dev/null; dd if=/dev/urandom of="$1" bs=1m count="$2" 2>/dev/null; }
mk ~/Library/Caches/Google/Chrome/Default/Cache/x 260
mk ~/Library/Caches/com.tinyspeck.slackmacgap/x 90
mk ~/Library/Caches/pip/http/x 120
mk ~/Library/Developer/Xcode/DerivedData/Demo-abc/x 340
mk "$HOME/Library/Application Support/Slack/Cache/x" 150
mk ~/Library/Containers/com.tencent.xinWeChat/Data/x 230
mk ~/Movies/JianyingPro/draft/x 310
mk ~/Downloads/Slack-4.45.69-macOS.dmg 130
mk ~/Movies/录屏.mov 520

mem() { # 真正占着的（活动监视器里那个数），和借给它用的系统部件
	echo "—— $1"
	for p in $(pgrep -x cbill); do echo "$(t 30 sudo footprint -p "$p" 2>/dev/null | grep -m1 -o 'Footprint: [^(]*')  $(ps -o args= -p "$p")"; done
	ps -axo rss,comm | grep "com.apple.WebKit" | awk '{print $1/1024 " MB（常驻）", $2}' | sed 's|/System.*/||'
}
# 只在后台待着，从没开过窗口
"$exe" -background & for _ in $(seq 300); do [ -s ~/Library/Application\ Support/CBill/ledger.bin ] && break; sleep 1; done; sleep 30
mem "第一次数完，只在后台"
pkill -TERM -x cbill; sleep 6; "$exe" -background & sleep 150; mem "再启动（相当于重新开机），只在后台"
pkill -TERM -x cbill; sleep 5; rm -rf ~/Library/Application\ Support/CBill

defaults write -g AppleLanguages -array "$3"
open "$app"; sleep 100
shot() { # 截图缩小了写进日志，方便远程看
	t 20 screencapture -x -t png "$out/$1.png" || return
	sips -s format jpeg -s formatOptions 78 -Z 1920 "$out/$1.png" --out "$out/$1.jpg" >/dev/null
	echo "<<<$1"; base64 -b 4000 -i "$out/$1.jpg"; echo ">>>"
}
shot 1-首次
which cliclick >/dev/null || t 240 brew install -q cliclick >/dev/null 2>&1
t 25 osascript -e 'tell application "System Events" to get name of every process whose visible is true'
read -r x y w h <<< "$(where)"
echo "窗口 $x $y $w $h"
[ -n "$w" ] || { echo "坏  找不到窗口"; code=1; }
check_front || { echo "坏  窗口没有来到最前面"; code=1; }
at() { t 10 cliclick c:$((x + $1)),$((y + $2)); sleep "${3:-3}"; }
look() { # 装在哪、正在跑的是哪一份、开机启动登记了没有
	echo "【$1】$(ls -d /Applications/Disk\ Ledger.app ~/Library/LaunchAgents/io.github.gznywjc.cbill.plist 2>/dev/null | tr '\n' ' ')；正在跑：$(ps -axo comm | grep "MacOS/cbill$")"
}
# 首次那一页点“装好，开机自动记”，高度看列了几行
for n in 440 470 500 530 555 580; do at $(((w - 620) / 2 + 70)) $n 1; done
sleep 25; look 装好以后; plutil -lint ~/Library/LaunchAgents/io.github.gznywjc.cbill.plist
app="/Applications/Disk Ledger.app"
shot 2-总览
i=3
for p in 账单:92 文件:130 应用:168 清理:206 设置:244; do
	at 70 "${p#*:}" 5
	shot "$i-${p%:*}"; i=$((i + 1))
done
mem 开着窗口 | tee "$out/mem.txt"
t 60 log show --last 3m --predicate 'process == "cbill"' --style compact 2>/dev/null | grep -v "WebKit\|CoreAnalytics" | tail -40 > "$out/log.txt"
key 'keystroke "w" using command down'; sleep 8
shot 8-关掉窗口以后
mem 关掉窗口以后 | tee "$out/mem2.txt"
pgrep -f 'cbill -window' && { echo "坏  窗口关了，那个进程还在"; code=1; }
for n in $(seq 1 15); do open "$app"; sleep 2; key 'keystroke "w" using command down'; sleep 1; done # 反复开关，看会不会崩
sleep 3; [ "$(pgrep -x cbill | wc -l)" -eq 1 ] || { echo "坏  反复开关窗口以后，进程有 $(pgrep -x cbill | wc -l) 个"; code=1; }
open "$app"; sleep 6; open "$app"; sleep 2 # 开着的时候再点图标，还是那一个
[ "$(pgrep -f 'cbill -window' | wc -l)" -eq 1 ] || { echo "坏  再点图标以后窗口有 $(pgrep -f 'cbill -window' | wc -l) 个"; code=1; }
check_front || { echo "坏  再点图标没有来到最前面"; code=1; }
key 'keystroke "q" using command down'; sleep 8 # Cmd+Q：整个退出
pgrep -lx cbill && { echo "坏  按 Cmd+Q 没退干净"; code=1; } || echo "好  按 Cmd+Q 整个退出了"
open "$app"; sleep 12
t 25 osascript -e 'tell application "System Events" to tell process "Dock" to get name of every UI element of list 1' | tr ',' '\n' | grep -i "ledger\|账本" || { echo "坏  程序坞里没有图标"; code=1; }
recover_window && echo "好  窗口被杀掉以后还能再打开" || { echo "坏  窗口被杀掉以后打不开了"; exit 1; }
# 窗口拿到焦点时 WebKit 还在加载，等侧栏画好再截图、点设置。
sleep 8
shot 9-再打开
ls -la ~/Library/Application\ Support/CBill
# 在设置里卸载自己
at 70 244 3; at $((w - 68 < 1007 ? w - 68 : 1007)) 129 2; shot 10-问要不要卸载; key 'key code 36'; sleep 12
look 卸载以后; [ -e "$app" ] && { echo "坏  没卸掉"; code=1; }
pgrep -lx cbill && { echo "坏  没退掉"; code=1; }
ls ~/Library/Logs/DiagnosticReports 2>/dev/null | grep -i cbill && { echo "坏  崩过"; code=1; head -c 6000 ~/Library/Logs/DiagnosticReports/cbill*; }
exit $code
