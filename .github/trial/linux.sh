#!/bin/bash
# 在真的 Linux 上：装上，自测，再真的打开窗口，一页一页点过去截图。只给 GitHub 上用完就扔的机器用。
#   linux.sh all 安装包文件夹 输出文件夹 语言   整套跑一遍。装了 .deb 就测 .deb，不然测 .tar.gz
#   linux.sh vm fedora|suse|arch 安装包文件夹 输出文件夹   开一台虚拟机（官方的云镜像，btrfs），在里面跑整套
#   linux.sh docker 镜像 安装包文件夹 输出文件夹            在容器里跑自测（没有桌面，也没有 polkit）
#   linux.sh box 安装包文件夹 输出文件夹        容器里的准备，由 docker 来叫
#   linux.sh window 程序 输出文件夹             在登录会话里开窗口、点、截图，由 all 来叫
exec 2>&1
here=$(readlink -f "$0") me=tester home=/home/tester
t() { timeout -k 10 "$@"; }
mk() { mkdir -p "$(dirname "$1")"; head -c "$2M" /dev/urandom > "$1"; }
mark() { grep -E '^坏' "$1" || echo "全好"; }

# ---------- 开窗口（普通用户，在登录会话里） ----------
if [ "$1" = window ]; then
	exe=$2 out=$3; mkdir -p "$out"
	export DISPLAY=:77 HOME=$home XDG_CURRENT_DESKTOP=openbox
	[ -S "$XDG_RUNTIME_DIR/bus" ] && export DBUS_SESSION_BUS_ADDRESS=unix:path=$XDG_RUNTIME_DIR/bus || eval "$(dbus-launch --sh-syntax)"
	Xvfb :77 -screen 0 1400x900x24 > /dev/null 2>&1 & sleep 2
	openbox > /dev/null 2>&1 & sleep 1
	i=0
	shot() { # 截图缩小了写进日志，方便远程看
		local f; f=$(printf %02d $i)-$1; i=$((i + 1))
		if [ -n "$DISPLAY" ]; then t 20 import -window root "$out/$f.png"; else t 20 grim "$out/$f.png"; fi || return
		$(command -v magick || echo convert) "$out/$f.png" -quality 72 "$out/$f.jpg"; echo "<<<$f"; base64 -w 4000 "$out/$f.jpg"; echo ">>>"; rm -f "$out/$f.jpg"
	}
	win() { for _ in $(seq "$1"); do w=$(xdotool search --onlyvisible --class cbill 2>/dev/null | tail -1); [ -n "$w" ] && return; sleep 1; done; echo "坏  窗口没有出来"; return 1; }
	press() { xdotool windowactivate --sync "$w"; xdotool key "$@"; } # 要当成真的按键送进去，直接塞给窗口的它不认
	where() { # 窗口进程卡住了：它在等谁
		for p in $(pgrep -u $me -f 'cbill -window$'); do
			ps -o pid,ppid,stat,wchan:32,args --ppid "$p" -p "$p"; ls -l /proc/"$p"/fd | awk '{print $9, $10, $11}'
			command -v gdb > /dev/null && t 60 gdb -p "$p" -batch -ex 'thread apply all bt 25' 2>/dev/null | grep -E '^(Thread|#)' | cut -c1-170
		done
	}
	same() { cmp -s "$out/$(printf %02d $((i - 1)))-"*.png "$out/$(printf %02d $((i - 2)))-"*.png && echo "坏  点了没反应：$1"; }
	at() { xdotool mousemove --window "$w" "$1" "$2" click 1; sleep "${3:-2}"; }
	mem() { ps -u $me -o rss,args | grep -E 'cbill|WebKit' | grep -v 'grep\|linux.sh' | cut -c1-110; }

	http_proxy=http://127.0.0.1:9 all_proxy=http://127.0.0.1:9 "$exe" > "$out/app.log" 2>&1 & # 设一个连不上的代理，页面照样要能出来
	win 60 || { shot 没有窗口; cat "$out/app.log"; exit 1; }
	sleep 3; shot 正在数
	for _ in $(seq 300); do [ -s $home/.local/share/cbill/ledger.bin ] && break; sleep 1; done
	sleep 12; shot 第一次打开
	if [[ $exe = /usr/* ]]; then
		press Tab Return # “开始用”
	else # “装好，开机自动记”：放到自己的用户文件夹，窗口会重新打开一次
		press Tab Return; sleep 1; shot 正在装
		exe=$home/.local/share/cbill/app/cbill
		for _ in $(seq 60); do sleep 1; pgrep -u $me -f "^$exe -window" > /dev/null && break; done; sleep 8; win 20
		for f in "$exe" $home/.local/share/applications/cbill.desktop $home/.local/share/icons/hicolor/256x256/apps/cbill.png $home/.config/autostart/cbill.desktop; do
			[ -s "$f" ] && echo "好  装好以后有 $f" || echo "坏  装好以后没有 $f"
		done
		grep Exec $home/.config/autostart/cbill.desktop
		pgrep -u $me -af "^$exe" | cut -c1-110
	fi
	sleep 3; [ -s $home/.local/share/cbill/notice.json ] || echo "坏  第一页的按钮没点动"
	# 一个叫 firefox 的程序写了 90 MB，看说不说得出是谁
	mkdir -p /tmp/try && cp "$(readlink -f "$(command -v head)")" /tmp/try/firefox && /tmp/try/firefox -c 90M /dev/urandom > $home/Videos/录屏2.mp4
	/tmp/try/firefox -c 40M /dev/urandom > /var/tmp/某个下载 # 不在你自己的文件夹里，要有帮手才看得到
	sleep 14; shot 总览
	for p in 账单:64 文件:102 应用:140 清理:178 设置:216; do at 60 "${p#*:}" 4; shot "${p%:*}"; same "${p%:*}"; done
	xdotool mousemove --window "$w" 700 600; for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do xdotool click 5; done; sleep 1; shot 设置下面
	at 60 102 3; at 500 145 1; xdotool click --repeat 2 --delay 120 1; sleep 3; shot 点进文件夹; same 点进文件夹
	echo "—— 开着窗口时的内存（KB）"; mem
	if command -v dunst > /dev/null; then # 没装 notify-send 时走的那条路，和 sys_linux.go 里写的一样
		dunst > /dev/null 2>&1 & sleep 2
		gdbus call --session --dest org.freedesktop.Notifications --object-path /org/freedesktop/Notifications --method org.freedesktop.Notifications.Notify 硬盘账本 0 cbill "硬盘快满了" "只剩 3.2 GB。今天少了 12 GB，多半是 Chrome 写的。" "[]" "{}" 8000 && echo "好  通知弹得出来" || echo "坏  通知弹不出来"
		sleep 1; shot 通知; pkill -u $me dunst
	fi
	press alt+F4; sleep 12; shot 关掉窗口以后
	echo "—— 关掉窗口以后"; mem
	pgrep -u $me -f WebKit > /dev/null && echo "坏  窗口关了，WebKit 还在" || echo "好  窗口关了，WebKit 也没了"
	for k in 1 2 3; do
		"$exe" & sleep 6; win 20 && echo "好  再打开，窗口又来了（第 $k 次）" || { where; pkill -u $me -QUIT -f "^$exe\$"; sleep 1; break; }
		[ $k = 1 ] && shot 再打开; [ $k = 3 ] || { press alt+F4; sleep $((k * 9)); }
	done
	pkill -u $me -TERM -f "^$exe\$"; for _ in $(seq 20); do sleep 1; pgrep -u $me -x cbill > /dev/null || break; done
	pgrep -u $me -x cbill && echo "坏  没退掉" || echo "好  退干净了"
	if command -v sway > /dev/null && command -v grim > /dev/null; then # 换成 Wayland 桌面再开一次
		echo "output HEADLESS-1 resolution 1400x900" > /tmp/try/sway.conf
		env -u DISPLAY WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway -c /tmp/try/sway.conf > "$out/sway.log" 2>&1 & sleep 5
		export WAYLAND_DISPLAY; WAYLAND_DISPLAY=$(cd "$XDG_RUNTIME_DIR" && ls -d wayland-? | tail -1); unset DISPLAY
		"$exe" >> "$out/app.log" 2>&1 & sleep 15
		shot Wayland
		pgrep -u $me -f "cbill -window\$" > /dev/null && echo "好  Wayland 里窗口也开着" || echo "坏  Wayland 里窗口没开"
		pkill -u $me -TERM -f "^$exe\$"; pkill -u $me sway
	fi
	cat "$out/app.log"; ls -la $home/.local/share/cbill
	exit
fi

# ---------- 容器 ----------
if [ "$1" = docker ]; then
	mkdir -p "$4"; out=$(readlink -f "$4"); chmod 777 "$out"
	docker run -d --name box --network host -v "$(readlink -f "$3"):/dist:ro" -v "$(dirname "$here"):/trial:ro" -v "$out:/out" "$2" sleep infinity > /dev/null || exit 1
	docker exec box bash /trial/linux.sh box /dist /out || exit 1
	u="docker exec -u $me -w $home -e HOME=$home -e LANG=zh_CN.UTF-8"; exe=/opt/try/cbill/cbill
	t 900 $u box $exe -selftest > "$out/selftest.txt" 2>&1; cat "$out/selftest.txt"
	echo; echo "== 没有 GTK 和 WebKit 时，用平时的浏览器打开"
	$u -d -e DISPLAY=:99 box $exe; sleep 45
	url=$(docker exec box cat /tmp/opened); echo "请浏览器打开：${url%%\?*}"
	curl -sL -c /tmp/jar -b /tmp/jar "$url" | grep -o '<title>[^<]*' || echo "坏  页面打不开"
	docker top box | grep -q 'try/cbill/cbill$' && echo "好  后台还在记" || echo "坏  程序没了"
	# 容器里“已用”是外面那整块盘的，和数出来的本来就对不上，这一项不算
	grep '^坏' "$out/selftest.txt" | grep -v '清点整块硬盘' && exit 1
	grep -q '^一共' "$out/selftest.txt"; exit
fi

# ---------- 虚拟机 ----------
if [ "$1" = vm ]; then
	mkdir -p "$4"; out=$(readlink -f "$4"); w=$(mktemp -d); cd "$w" || exit 1
	case $2 in
	fedora)
		r=https://dl.fedoraproject.org/pub/fedora/linux/releases
		for v in $(curl -sL $r/ | grep -oE 'href="[0-9]+/"' | tr -dc '0-9\n' | sort -rn); do
			f=$(curl -sL $r/$v/Cloud/x86_64/images/ | grep -oE 'Fedora-Cloud-Base-Generic[^"<>]*\.qcow2' | head -1); [ -n "$f" ] && break
		done
		url=$r/$v/Cloud/x86_64/images/$f ;;
	suse) url=https://download.opensuse.org/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.x86_64-Cloud.qcow2 ;;
	arch) url=https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2 ;;
	esac
	echo "$url"; curl -sfL --retry 3 -o disk.qcow2 "$url" && qemu-img resize -q disk.qcow2 30G || exit 1
	ssh-keygen -q -t ed25519 -N '' -f key
	printf '#cloud-config\nusers:\n  - name: ci\n    sudo: "ALL=(ALL) NOPASSWD:ALL"\n    shell: /bin/bash\n    ssh_authorized_keys: ["%s"]\n' "$(cat key.pub)" > user-data
	cloud-localds seed.img user-data
	sudo qemu-system-x86_64 -enable-kvm -cpu host -smp 4 -m 6G -drive file=disk.qcow2,if=virtio -drive file=seed.img,if=virtio,format=raw -nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22 -display none -vga std -serial "file:$out/serial.txt" -daemonize || exit 1
	r="ssh -i $w/key -p 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 -o ServerAliveInterval=20 ci@127.0.0.1"
	for _ in $(seq 60); do $r true 2>/dev/null && ok=1 && break; sleep 4; done
	[ -n "$ok" ] || { tail -30 "$out/serial.txt"; exit 1; }
	$r 'cloud-init status --wait > /dev/null 2>&1; sudo mkdir -p /tmp/try /tmp/out && sudo chmod 777 /tmp/try /tmp/out; command -v tar > /dev/null || sudo zypper -nq install tar'
	tar -C "$3" -cf - . | $r 'mkdir -p /tmp/try/dist && tar -C /tmp/try/dist -xf -'
	$r 'cat > /tmp/try/linux.sh' < "$here"
	$r "bash /tmp/try/linux.sh all /tmp/try/dist /tmp/out ${5:-zh_CN}"; code=$?
	$r 'tar -C /tmp/out -cf - .' | tar -C "$out" -xf -; sudo chmod a+r "$out/serial.txt"
	exit $code
fi

dist=$(readlink -f "$2") out=$3 lang=${4:-zh_CN}.UTF-8; mkdir -p "$out"; out=$(readlink -f "$out"); chmod 777 "$out" 2>/dev/null
. /etc/os-release; echo "== $PRETTY_NAME，内核 $(uname -r)，$(uname -m)，$(ldd --version 2>&1 | head -1)"
for d in / /home /var; do findmnt -no TARGET,SOURCE,FSTYPE,OPTIONS "$d" 2>/dev/null | cut -c1-150; done

# 写入归属自测要真跑这些程序。缺了工具就报准备失败，不把它算作认错程序。
check_writers() {
	for tool in bash cp cat dd tar curl python3; do
		command -v "$tool" >/dev/null || { echo "自测缺少 $tool"; return 1; }
	done
}

# ---------- 容器里（root 准备，自测用普通用户，由 docker exec 分开叫） ----------
if [ "$1" = box ]; then
	useradd -m $me 2>/dev/null
	mkdir -p /opt/try && tar -C /opt/try -xzf "$dist/cbill-linux-$(uname -m).tar.gz"
	if [ "$ID" = debian ] && [ "$VERSION_ID" = 10 ]; then
		# Buster 已移入归档。这只改一次性测试容器，仍由 apt 校验签名。
		printf '%s\n' 'deb http://archive.debian.org/debian buster main' \
			'deb http://archive.debian.org/debian-security buster/updates main' > /etc/apt/sources.list
	fi
	case "$ID $ID_LIKE" in
	*fedora*) dnf install -y -q htop vim-X11 python3 ;;
	*suse*) zypper -nq install htop gvim curl python3 ;;
	*arch*) pacman -Syu --noconfirm --needed htop gvim curl python ;;
	*) export DEBIAN_FRONTEND=noninteractive
		   apt-get update -qq && timeout 600 apt-get install -y --no-install-recommends curl python3 &&
		   timeout 600 apt-get install -y -qq --no-install-recommends htop vim-gtk3 ;;
	esac > "$out/install.txt" 2>&1 < /dev/null || { tail -20 "$out/install.txt"; echo "软件没装上，接着测"; }
	check_writers || exit 1
	# 一个哪个包都不认的图标，看会不会把后面的软件认错
	mkdir -p /usr/share/applications; printf '[Desktop Entry]\nType=Application\nName=没有主的\nExec=/bin/true\n' > /usr/share/applications/aaa.desktop
	printf '#!/bin/sh\necho "$1" > /tmp/opened\n' > /usr/local/bin/xdg-open; chmod +x /usr/local/bin/xdg-open
	exit
fi

# ---------- 真机、虚拟机：装上 ----------
sudo useradd -m -s /bin/bash $me
fam=apt; for x in dnf zypper pacman; do command -v $x > /dev/null && fam=$x; done
case $fam in
apt)
	export DEBIAN_FRONTEND=noninteractive; sudo apt-get update -qq
	sudo apt-get install -y "$dist"/cbill_*_"$(dpkg --print-architecture)".deb > "$out/install.txt" 2>&1 || { tail -20 "$out/install.txt"; exit 1; }
	dpkg -s libwebkit2gtk-4.1-0 2>/dev/null | grep -E '^(Status|Version)' || echo "没有连带装上 WebKit（这台机器关了“推荐的包”）"
	sudo apt-get install -y -qq xvfb openbox xdotool imagemagick fonts-noto-cjk dbus-x11 dbus-user-session libnotify-bin desktop-file-utils locales sway grim dunst gdb libwebkit2gtk-4.1-0 pkexec > "$out/tools.txt" 2>&1 ||
		sudo apt-get install -y -qq xvfb openbox xdotool imagemagick fonts-noto-cjk dbus-x11 dbus-user-session libnotify-bin desktop-file-utils locales sway grim dunst gdb libwebkit2gtk-4.1-0 policykit-1 >> "$out/tools.txt" 2>&1
	sudo sed -i 's/^# *\(zh_CN\|en_US\).UTF-8/\1.UTF-8/' /etc/locale.gen; sudo locale-gen zh_CN.UTF-8 en_US.UTF-8 > /dev/null
	exe=/usr/bin/cbill helper=/usr/lib/cbill/cbill
	dpkg -c "$dist"/cbill_*_"$(dpkg --print-architecture)".deb | awk '{print $1, $2, $3, $6, $7, $8}'
	desktop-file-validate /usr/share/applications/cbill.desktop && echo "好  图标文件没写错" ;;
dnf) add="sudo dnf install -y -q" pk="xorg-x11-server-Xvfb openbox xdotool ImageMagick google-noto-sans-cjk-vf-fonts webkit2gtk4.1 polkit glibc-langpack-zh glibc-langpack-en sway grim dunst" ;;
zypper) add="sudo zypper -nq install" pk="xorg-x11-server-Xvfb openbox xdotool ImageMagick google-noto-sans-sc-fonts libwebkit2gtk-4_1-0 polkit pkexec glibc-locale sway grim dunst" ;;
pacman) sudo pacman -Syu --noconfirm --needed python curl xorg-server-xvfb openbox xdotool imagemagick noto-fonts-cjk webkit2gtk-4.1 polkit sway grim dunst > "$out/tools.txt" 2>&1 || tail -5 "$out/tools.txt"
	sudo sed -i 's/^#\(zh_CN\|en_US\).UTF-8/\1.UTF-8/' /etc/locale.gen; sudo locale-gen > /dev/null ;;
esac
for x in $pk; do t 600 $add "$x" >> "$out/tools.txt" 2>&1 || echo "没装上 $x：$(tail -1 "$out/tools.txt")"; done # 各家包名常改，少一个不耽误别的
if ! command -v python3 >/dev/null || ! command -v curl >/dev/null; then
	case $fam in
	apt) sudo apt-get install -y -qq python3 curl ;;
	dnf|zypper) $add python3; command -v curl >/dev/null || $add curl ;;
	esac
fi
check_writers || exit 1
if [ $fam != apt ]; then
	sudo -u $me mkdir -p $home/Downloads; sudo -u $me tar -C $home/Downloads -xzf "$dist/cbill-linux-$(uname -m).tar.gz"
	exe=$home/Downloads/cbill/cbill helper=/usr/local/lib/cbill/cbill
fi
as() { sudo -u $me -H env LANG="$lang" "$@"; }
as "$exe" -version || exit 1

# 在一个真的登录会话里跑：占一个虚拟控制台，切过去，登录管理器就当有人坐在电脑前。这样不用另加放行的规矩
seat() {
	(for _ in 1 2 3 4 5 6 7 8; do sudo chvt 7; sleep 1; done) 2>/dev/null &
	printf '#!/bin/bash\nexec > %q 2>&1\ncd %s; export HOME=%s LANG=%s; unset LC_ALL\nfor _ in 1 2 3 4 5 6 7 8 9; do loginctl show-session $XDG_SESSION_ID -p Active | grep -q yes && break; sleep 1; done\n%s\n' "$1" $home $home "$lang" "$2" | sudo tee /usr/local/bin/trial-seat > /dev/null
	sudo chmod 755 /usr/local/bin/trial-seat; sudo touch "$1"; sudo chmod 666 "$1"
	t 1500 sudo systemd-run --wait --collect -q -p User=$me -p PAMName=login -p TTYPath=/dev/tty7 -p StandardInput=tty -p StandardOutput=null -p StandardError=null /usr/local/bin/trial-seat
	echo "（会话里的程序退出码 $?）"; cat "$1"
}
ask_helper() { echo "(sleep 4) | pkexec --disable-internal-agent $helper -watch | tr '\\0' ' ' & sleep 2; head -c 3M /dev/urandom > /var/tmp/看得到吗; rm -f /var/tmp/看得到吗; wait; echo"; }

if [ $fam = apt ]; then
	echo; echo "== 权限：策略文件"; pkaction --version; pkaction --action-id io.github.gznywjc.cbill.watch --verbose | grep implicit || echo "坏  polkit 不认这个策略文件"
	echo; echo "== 没有人坐在电脑前时，不该直接放行"
	(sleep 3) | as pkexec --disable-internal-agent $helper -watch; c=${PIPESTATUS[1]}
	[ "$c" = 0 ] && echo "坏  不该放行" || echo "好  没放行（$c）"
fi

# 给“搬到别的盘”准备两块硬盘：映像文件挂上来的，只有自测认它
disks=
for f in ext4 btrfs; do
	command -v mkfs.$f > /dev/null || continue
	sudo truncate -s 6G /var/tmp/cbill_$f.img && sudo mkfs.$f -q $([ $f = ext4 ] && echo -F) /var/tmp/cbill_$f.img && sudo mkdir -p /mnt/cbill_$f && sudo mount -o loop /var/tmp/cbill_$f.img /mnt/cbill_$f && sudo chmod 777 /mnt/cbill_$f && disks="$disks /mnt/cbill_$f"
done
echo "自测用的硬盘：$disks"; sudo udevadm settle 2>/dev/null; ls /dev/disk/by-uuid | wc -l

echo; echo "== 自测（没有帮手，退路 inotify）"
as CBILL_TEST_DISKS="$disks" bash -c "cd; timeout 1500 $exe -selftest" > "$out/selftest-没有帮手.txt" 2>&1; bad=$?
cat "$out/selftest-没有帮手.txt"

sudo sysctl -q kernel.yama.ptrace_scope=0 2>/dev/null # 窗口万一卡住，好看它卡在哪

# 摆几样常见的东西，图上好看出来认没认对
cat > /tmp/things.sh <<X
$(declare -f mk)
cd $home; mk .cache/google-chrome/Default/Cache/x 260; mk .cache/thumbnails/large/x 60; mk .cache/pip/http/x 120; mk .cache/mozilla/firefox/a.default/cache2/x 90
mk .config/Slack/Cache/x 150; mk Videos/录屏.mov 1100; mk Downloads/Slack-4.45.69.deb 80; mk Downloads/课程.zip 130; mk Documents/xwechat_files/a/b 230; mk Pictures/照片.jpg 9
X
as bash /tmp/things.sh
mountpoint -q /mnt && sudo chmod 777 /mnt; findmnt -no SOURCE,FSTYPE /mnt # GitHub 的机器上这里多半是另一块硬盘，“清理”页会问要不要搬过去
sudo mkdir -p /opt/google/chrome && sudo head -c 240M /dev/urandom | sudo tee /opt/google/chrome/chrome > /dev/null

echo; echo "== 开窗口"
seat "$out/window.txt" "loginctl show-session \$XDG_SESSION_ID -p Active -p Seat -p Type; bash $here window $exe $out"
grep -q '^坏' "$out/window.txt" && bad=1

if [ $fam != apt ]; then
	exe=$home/.local/share/cbill/app/cbill
	echo; echo "== 点了“去允许”、输过密码以后做的事"
	sudo PKEXEC_UID=$(id -u $me) "$exe" -allow && echo "好  帮手放好了"; ls -la /usr/local/lib/cbill /usr/share/polkit-1/actions/io.github.gznywjc.cbill.policy; ls -Z $helper 2>/dev/null
	pkaction --action-id io.github.gznywjc.cbill.watch --verbose | grep implicit || { echo "坏  polkit 不认这个策略文件"; bad=1; }
fi
echo; echo "== 帮手：不加任何规矩，坐在电脑前的人能不能直接启动它"
seat "$out/helper.txt" "loginctl show-session \$XDG_SESSION_ID -p Active -p Seat; $(ask_helper)
pkexec --disable-internal-agent $helper -version && echo '坏  拿管理员身份跑了别的' || echo '好  管理员身份只能当帮手（'\$?'）'"
if ! grep -q 'cbill-watch 1' "$out/helper.txt"; then # 这台机器弄不出登录会话：临时放行一次，只在这台试跑的机器上
	echo "没启动起来，临时加一条放行的规矩再试"
	sudo mkdir -p /etc/polkit-1/rules.d /etc/polkit-1/localauthority/50-local.d
	echo "polkit.addRule(function(a, s) { if (a.id == 'io.github.gznywjc.cbill.watch' && s.user == '$me') return polkit.Result.YES; });" | sudo tee /etc/polkit-1/rules.d/00-trial.rules > /dev/null
	printf '[t]\nIdentity=unix-user:%s\nAction=io.github.gznywjc.cbill.watch\nResultAny=yes\nResultInactive=yes\nResultActive=yes\n' $me | sudo tee /etc/polkit-1/localauthority/50-local.d/trial.pkla > /dev/null
	sudo systemctl restart polkit; sleep 2; as bash -c "$(ask_helper)" | tee "$out/helper-rule.txt"
fi

echo; echo "== 自测（有帮手）"
seat "$out/selftest-有帮手.txt" "CBILL_TEST_DISKS='$disks' timeout 1400 $exe -selftest; echo 退出码 \$?"
grep -q '只看得到一部分的原因：""' "$out/selftest-有帮手.txt" && echo "好  帮手起作用了" || { echo "坏  帮手没起作用"; bad=1; }
grep -q '^退出码 0' "$out/selftest-有帮手.txt" || bad=1

if [ $fam = apt ]; then
	echo; echo "== 卸载 .deb"; sudo apt-get remove -y cbill > /dev/null 2>&1
	ls -d /usr/bin/cbill /usr/lib/cbill /usr/share/applications/cbill.desktop /usr/share/polkit-1/actions/io.github.gznywjc.cbill.policy 2>/dev/null && echo "坏  没卸干净" || echo "好  卸干净了"
fi
sudo chmod -R a+rX "$out"
echo; echo "== 小结"; for f in "$out"/*.txt; do echo "$(basename "$f")：$(mark "$f")"; done
exit $bad
