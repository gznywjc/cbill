#!/bin/bash
# 在 Mac 上打包：一个 .app，苹果芯片和 Intel 都能用，装进 dmg。用法：pack/mac.sh 输出文件夹
set -e
out=$(mkdir -p "$1" && cd "$1" && pwd)
cd "$(dirname "$0")/.."
ver=$(sed -n 's/^\tversion = "\(.*\)"$/\1/p' main_unix.go)
work=$(mktemp -d)
for a in arm64 amd64; do
	c=$([ $a = amd64 ] && echo x86_64 || echo arm64)
	CGO_ENABLED=1 GOOS=darwin GOARCH=$a CC="clang -arch $c" MACOSX_DEPLOYMENT_TARGET=12.0 go build -trimpath -ldflags "-s -w" -o "$work/$a" .
done
app="$work/stage/Disk Ledger.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources/zh-Hans.lproj" "$app/Resources/en.lproj"
lipo -create "$work/arm64" "$work/amd64" -output "$app/MacOS/cbill"
cp pack/mac.icns "$app/Resources/cbill.icns"
cp LICENSE "$app/Resources/LICENSE.txt"
sed "s/VERSION/$ver/g" pack/Info.plist > "$app/Info.plist"
printf 'CFBundleName = "硬盘账本";\nCFBundleDisplayName = "硬盘账本";\nNSAppleEventsUsageDescription = "用来清空废纸篓，和移走归系统管的软件。";\n' > "$app/Resources/zh-Hans.lproj/InfoPlist.strings"
printf 'CFBundleName = "Disk Ledger";\nCFBundleDisplayName = "Disk Ledger";\n' > "$app/Resources/en.lproj/InfoPlist.strings"
plutil -lint "$app/Info.plist" "$app/Resources/zh-Hans.lproj/InfoPlist.strings"
codesign --force --sign - --identifier io.github.gznywjc.cbill "$work/stage/Disk Ledger.app" # 没有苹果的开发者证书，只能自己签，第一次打开要手动放行
codesign --verify --strict "$work/stage/Disk Ledger.app"
ln -s /Applications "$work/stage/Applications"
rm -f "$out/cbill-mac.dmg"
hdiutil create -quiet -volname "Disk Ledger" -srcfolder "$work/stage" -format UDZO "$out/cbill-mac.dmg"
cp -R "$work/stage/Disk Ledger.app" "$out/"
rm -rf "$work"
