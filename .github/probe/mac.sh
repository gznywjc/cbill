#!/bin/bash
# 探路：量一量，不是正式的试跑
app=$1; cd "$(dirname "$0")"; here=$PWD; w=$(mktemp -d); ps -ax | wc -l
clang -O2 io.c -o "$w/io" && clang -fobjc-arc tray.m -framework Cocoa -o "$w/tray" && clang -fobjc-arc tray.m -framework Cocoa -framework WebKit -o "$w/trayweb" && clang -fobjc-arc tray.m -framework Cocoa -Wl,-needed_framework,WebKit -o "$w/trayweb2"
for x in tray trayweb trayweb2; do "$w/$x"; "$w/$x" 1; done
echo "== 写文件"
mkdir -p ~/cbill_test; cd ~/cbill_test || exit
head -c 300000000 /dev/urandom > /tmp/big.bin
"$w/io" 60 200 > "$w/io.txt" 2>&1 & 
sleep 2; m() { echo "== $(perl -MTime::HiRes=time -e 'printf "%.2f", time') $1"; }
st() { stat -f '%N %z %b' "$@"; }
( m "cp 300MB"; cp /tmp/big.bin a.bin; m 完; st a.bin; sleep 3
m "dd 200MB"; dd if=/dev/urandom of=b.bin bs=1m count=200 2>/dev/null; m 完; st b.bin; sleep 3; st b.bin
python3 -m http.server 8123 --directory /tmp --bind 127.0.0.1 >/dev/null 2>&1 & srv=$!; sleep 1.5
m "curl 限速 40MB/s"; curl -s --limit-rate 40M -o c.bin http://127.0.0.1:8123/big.bin; m 完; sleep 2
m "zip"; zip -q -0 d.zip a.bin; m 完; sleep 2
m "unzip"; unzip -q -d x d.zip; m 完; sleep 2
m "归档实用工具"; open -a "Archive Utility" d.zip; sleep 6; ls -la; xattr -l a*
m "访达复制"; osascript -e 'tell application "Finder" to duplicate (POSIX file "'$PWD'/b.bin" as alias)' >/dev/null; m 完; sleep 3
kill $srv ) 
wait %1; cat "$w/io.txt"
echo "== 浏览器下载"
python3 -m http.server 8123 --directory /tmp --bind 127.0.0.1 >/dev/null 2>&1 & srv=$!
"$w/io" 50 500 > "$w/io2.txt" 2>&1 & p=$!
open -a "Google Chrome" --args --no-first-run --no-default-browser-check http://127.0.0.1:8123/big.bin; sleep 18
mv /tmp/big.bin /tmp/big2.bin; open -a Safari http://127.0.0.1:8123/big2.bin; sleep 20
screencapture -x "$w/s.png" && sips -s format jpeg -s formatOptions 60 -Z 1400 "$w/s.png" --out "$w/s.jpg" >/dev/null && { echo "<<<浏览器"; base64 -b 4000 -i "$w/s.jpg"; echo ">>>"; }
ls -la ~/Downloads; for f in ~/Downloads/*; do xattr "$f"; xattr -p com.apple.quarantine "$f"; stat -f '生 %SB 改 %Sm' "$f"; done; date
wait $p; cat "$w/io2.txt"; kill $srv; pkill -x Safari; pkill -x "Google Chrome"; rm -rf ~/cbill_test ~/Downloads/big*
echo "== 内存"
exe="$app/Contents/MacOS/cbill"
mem() { echo "—— $1"; p=$(pgrep -x cbill | tr '\n' ' '); for q in $p; do ps -o pid,rss,args -p "$q"; footprint -p "$q" 2>/dev/null | head -60; vmmap -summary "$q" 2>/dev/null | sed -n '/ReadOnly/,$p' | head -90; heap -s "$q" 2>/dev/null | head -45; done; }
"$exe" -background & sleep 5; for _ in $(seq 240); do [ -s ~/Library/Application\ Support/CBill/ledger.bin ] && break; sleep 1; done; sleep 70
mem "第一次，后台，数完"
"$exe"; sleep 40; mem 开着窗口
osascript -e 'tell application "System Events" to keystroke "w" using command down'; sleep 20; mem 关掉窗口
pkill -TERM -x cbill; sleep 4; "$exe" -background & sleep 150; mem "再启动，后台"
pkill -TERM -x cbill
