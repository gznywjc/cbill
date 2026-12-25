#!/bin/bash
# 打包 Linux 版：.deb（Ubuntu、Debian、Deepin、统信、麒麟）和 .tar.gz（别的发行版），x86 和 ARM 各一份。
# 用 zig 当 C 编译器，是为了在 2018 年以后的系统上都能跑（glibc 2.28）。用法：pack/linux.sh 输出文件夹
set -e
out=$(mkdir -p "$1" && cd "$1" && pwd)
cd "$(dirname "$0")/.."
ver=$(sed -n 's/^\tversion = "\(.*\)"$/\1/p' main_unix.go)
zig=${ZIG:-python3 -m ziglang}
for a in amd64 arm64; do
	c=$([ $a = amd64 ] && echo x86_64 || echo aarch64)
	d=$(mktemp -d)
	printf '#!/bin/sh\nexec %s cc -target %s-linux-gnu.2.28 "$@"\n' "$zig" $c > "$d/cc" && chmod +x "$d/cc"
	CGO_ENABLED=1 GOOS=linux GOARCH=$a CC="$d/cc" go build -trimpath -ldflags "-s -w" -o "$d/cbill" .

	mkdir -p "$d/t/cbill" && cp "$d/cbill" LICENSE "$d/t/cbill/"
	tar -C "$d/t" --owner=0 --group=0 -czf "$out/cbill-linux-$c.tar.gz" cbill

	r=$d/deb
	install -Dm755 "$d/cbill" $r/usr/lib/cbill/cbill
	mkdir -p $r/usr/bin && ln -s ../lib/cbill/cbill $r/usr/bin/cbill
	install -Dm644 ui/icon.png $r/usr/share/icons/hicolor/256x256/apps/cbill.png
	install -Dm644 LICENSE $r/usr/share/doc/cbill/copyright
	mkdir -p $r/usr/share/applications $r/usr/share/polkit-1/actions $r/DEBIAN
	go run . -print menu > $r/usr/share/applications/cbill.desktop
	go run . -print policy > $r/usr/share/polkit-1/actions/io.github.gznywjc.cbill.policy
	chmod 644 $r/usr/share/applications/* $r/usr/share/polkit-1/actions/*
	cat > $r/DEBIAN/control <<-X
		Package: cbill
		Version: $ver
		Architecture: $a
		Maintainer: gznywjc <177289409+gznywjc@users.noreply.github.com>
		Installed-Size: $(du -sk $r | cut -f1)
		Depends: libc6 (>= 2.28)
		Recommends: libwebkit2gtk-4.1-0 | libwebkit2gtk-4.0-37, pkexec | policykit-1, libnotify-bin
		Section: utils
		Priority: optional
		Homepage: https://github.com/gznywjc/cbill
		Description: See what is filling your disk, as it happens
		 Records disk space changes in real time, explains in plain words what each
		 folder is and which program wrote it, and lets you clean up, delete and
		 uninstall from the same window.
	X
	dpkg-deb --root-owner-group -Zxz --build $r "$out/cbill_${ver}_$a.deb" >/dev/null
	rm -rf "$d"
done
