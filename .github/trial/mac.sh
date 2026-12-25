#!/bin/bash
# 在 GitHub 的真 Mac 上：自测，再真的打开窗口，一页一页点过去截图。用法：mac.sh 应用 输出文件夹
app=$1 out=$2; exe="$app/Contents/MacOS/cbill"
mkdir -p "$out"; sw_vers; uname -m; csrutil status; df -h / /System/Volumes/Data
"$exe" -version
"$exe" -selftest > "$out/selftest.txt" 2>&1; code=$?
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
open "$app"; sleep 45
shot() { screencapture -x -t png "$out/$1.png"; }
shot 1-首次
which cliclick >/dev/null || brew install -q cliclick >/dev/null 2>&1
osascript -e 'tell application "System Events" to get {name, position, size} of windows of (first process whose bundle identifier is "io.github.gznywjc.cbill")' | tee "$out/window.txt"
osascript -e 'tell application "System Events" to get name of every process whose visible is true'
read -r x y w h <<< "$(osascript -e 'tell application "System Events" to tell (first process whose bundle identifier is "io.github.gznywjc.cbill") to get {position, size} of window 1' | tr -d ',')"
echo "窗口 $x $y $w $h"
at() { cliclick c:$((x + $1)),$((y + $2)); sleep "${3:-3}"; }
click() { osascript -e "tell application \"System Events\" to tell (first process whose bundle identifier is \"io.github.gznywjc.cbill\") to click button \"$1\" of (first UI element of window 1 whose role is \"AXGroup\")" 2>&1 | head -1; }
python3 - "$x" "$y" "$w" "$h" > /dev/null 2>&1 <<< '' || true
for n in 440 470 500 530 555 580; do at 505 $n 1; done # 首次那一页的“先不装，直接用”，高度看列了几行
shot 2-总览
i=3
for p in 账单:92 文件:130 应用:168 清理:206 设置:244; do
	at 70 "${p#*:}" 5
	shot "$i-${p%:*}"; i=$((i + 1))
done
ps -axo rss,comm | grep -i "cbill\|WebKit" | tee "$out/mem.txt"
log show --last 3m --predicate 'process == "cbill"' --style compact 2>/dev/null | grep -v "WebKit\|CoreAnalytics" | tail -40 > "$out/log.txt"
osascript -e 'tell application "System Events" to keystroke "w" using command down'; sleep 5
shot 8-关掉窗口以后
ps -axo rss,comm | grep -i "cbill\|WebKit"
open "$app"; sleep 6; shot 9-再打开
pkill -TERM -x cbill; sleep 3; pgrep -lx cbill && echo "没退掉"
ls -la ~/Library/Application\ Support/CBill
exit $code
