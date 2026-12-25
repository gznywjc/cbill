#!/bin/bash
# 探路：量一量，不是正式的试跑
app=$1; cd "$(dirname "$0")"; w=$(mktemp -d)
t() { perl -e 'alarm shift; exec @ARGV' "$@"; }
exe="$app/Contents/MacOS/cbill"; d=~/Library/Application\ Support/CBill
mem() {
	echo "—— $1"
	for q in $(pgrep -x cbill); do
		ps -o pid,rss,args -p "$q"
		t 60 sudo footprint -p "$q" 2>&1 | head -45
		t 60 sudo vmmap -summary "$q" 2>&1 | sed -n '/^REGION/,$p' | head -70
	done
	ps -axo rss,comm | grep WebKit
}
echo "== 内存"
"$exe" -background & for _ in $(seq 300); do [ -s "$d/ledger.bin" ] && break; sleep 1; done; sleep 60
mem "第一次，后台，数完一分钟"
"$exe"; sleep 40; mem 开着窗口
t 20 osascript -e 'tell application "System Events" to keystroke "w" using command down'; sleep 20; mem 关掉窗口
pkill -TERM -x cbill; sleep 5; "$exe" -background & sleep 170; mem "再启动，后台"; q=$(pgrep -x cbill); t 90 sudo heap -s "$q" 2>&1 | head -40
pkill -TERM -x cbill; sleep 5; rm -rf "$d"
echo "== 自测"
t 1000 "$exe" -selftest
