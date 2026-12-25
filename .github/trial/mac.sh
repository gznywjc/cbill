#!/bin/bash
# 在 GitHub 的真 Mac 上：自测，再真的打开窗口，一页一页点过去截图。用法：mac.sh 应用 输出文件夹
app=$1 out=$2; exe="$app/Contents/MacOS/cbill"
t() { perl -e 'alarm shift; exec @ARGV' "$@"; } # 最多等这么多秒
mkdir -p "$out"; sw_vers; uname -m; csrutil status; df -h / /System/Volumes/Data
"$exe" -version
t 600 "$exe" -selftest > "$out/selftest.txt" 2>&1; code=$?
cat "$out/selftest.txt"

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

defaults write -g AppleLanguages -array "$3"
open "$app"; sleep 100
shot() { # 截图缩小了写进日志，方便远程看
	t 20 screencapture -x -t png "$out/$1.png" || return
	sips -s format jpeg -s formatOptions 78 -Z 1920 "$out/$1.png" --out "$out/$1.jpg" >/dev/null
	echo "<<<$1"; base64 -b 4000 -i "$out/$1.jpg"; echo ">>>"
}
shot 1-首次
which cliclick >/dev/null || t 240 brew install -q cliclick >/dev/null 2>&1
t 25 osascript -e 'tell application "System Events" to get {name, position, size} of windows of (first process whose bundle identifier is "io.github.gznywjc.cbill")' | tee "$out/window.txt"
t 25 osascript -e 'tell application "System Events" to get name of every process whose visible is true'
read -r x y w h <<< "$(t 25 osascript -e 'tell application "System Events" to tell (first process whose bundle identifier is "io.github.gznywjc.cbill") to get {position, size} of window 1' | tr -d ',')"
echo "窗口 $x $y $w $h"
at() { t 10 cliclick c:$((x + $1)),$((y + $2)); sleep "${3:-3}"; }
look() { # 装在哪、正在跑的是哪一份、开机启动登记了没有
	echo "【$1】$(ls -d /Applications/Disk\ Ledger.app ~/Library/LaunchAgents/io.github.gznywjc.cbill.plist 2>/dev/null | tr '\n' ' ')；正在跑：$(ps -axo comm | grep "MacOS/cbill$")"
}
# 首次那一页点“装好，开机自动记”，高度看列了几行
for n in 440 470 500 530 555 580; do at $(((w - 620) / 2 + 70)) $n 1; done
sleep 20; look 装好以后; plutil -lint ~/Library/LaunchAgents/io.github.gznywjc.cbill.plist
app="/Applications/Disk Ledger.app"
shot 2-总览
i=3
for p in 账单:92 文件:130 应用:168 清理:206 设置:244; do
	at 70 "${p#*:}" 5
	shot "$i-${p%:*}"; i=$((i + 1))
done
ps -axo rss,comm | grep -i "cbill\|WebKit" | tee "$out/mem.txt"
t 60 log show --last 3m --predicate 'process == "cbill"' --style compact 2>/dev/null | grep -v "WebKit\|CoreAnalytics" | tail -40 > "$out/log.txt"
key() { t 25 osascript -e "tell application \"System Events\" to $1"; }
key 'keystroke "w" using command down'; sleep 5
shot 8-关掉窗口以后
ps -axo rss,comm | grep -i "MacOS/cbill\|WebKit"
for n in $(seq 1 15); do open "$app"; sleep 2; key 'keystroke "w" using command down'; sleep 1; done # 反复开关，看会不会崩
pgrep -lx cbill || echo "坏  反复开关窗口以后没了"
open "$app"; sleep 6; shot 9-再打开
ls -la ~/Library/Application\ Support/CBill
# 在设置里卸载自己
at 70 244 3; at $((w - 68 < 1007 ? w - 68 : 1007)) 129 2; shot 10-问要不要卸载; key 'key code 36'; sleep 12
look 卸载以后; [ -e "$app" ] && { echo "坏  没卸掉"; code=1; }
pgrep -lx cbill && { echo "坏  没退掉"; code=1; }
ls ~/Library/Logs/DiagnosticReports 2>/dev/null | grep -i cbill && { echo "坏  崩过"; code=1; head -c 6000 ~/Library/Logs/DiagnosticReports/cbill*; }
exit $code
