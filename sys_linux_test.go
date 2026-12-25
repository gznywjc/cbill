package main

import (
	"strings"
	"testing"
)

// 各家安装程序分区的习惯不一样，数的时候不能漏，也不能把一处数两遍
func TestMounts(t *testing.T) {
	const sys = "22 1 0:20 / /proc rw - proc proc rw\n23 1 0:21 / /sys rw - sysfs sysfs rw\n24 1 0:22 / /run rw - tmpfs tmpfs rw\n"
	for _, x := range []struct{ name, table, count, skip, show string }{
		{"一个分区", `1 0 8:2 / / rw - ext4 /dev/sda2 rw
30 1 8:1 / /boot/efi rw - vfat /dev/sda1 rw
31 1 7:1 / /snap/core/1 ro - squashfs /dev/loop1 ro
32 1 8:2 /srv/a /mnt/a rw - ext4 /dev/sda2 rw`, "/", "/mnt/a", "/home/me/x=/home/me/x"},
		{"/home 单独一个分区", `1 0 8:2 / / rw - ext4 /dev/sda2 rw
30 1 8:3 / /home rw - xfs /dev/sda3 rw`, "/home /", "", ""},
		{"Fedora：btrfs 的两个子卷", `1 0 0:33 /root / rw - btrfs /dev/vda3 rw,subvolid=257,subvol=/root
30 1 0:33 /home /home rw - btrfs /dev/vda3 rw,subvolid=256,subvol=/home
31 1 0:33 /var /var rw - btrfs /dev/vda3 rw`, "/home / /var", "", "/home/me/x=/home/me/x /root/usr=/usr /root=/ /var/log=/var/log /old/x="},
		{"openSUSE：根是一个快照", `1 0 0:33 /@/.snapshots/1/snapshot / rw - btrfs /dev/vda3 rw
30 1 0:33 /@/.snapshots /.snapshots rw - btrfs /dev/vda3 rw
31 1 0:33 /@/home /home rw - btrfs /dev/vda3 rw
32 1 0:33 /@/opt /opt rw - btrfs /dev/vda3 rw`, "/home / /opt /.snapshots", "/.snapshots/1/snapshot", "/@/.snapshots/1/snapshot/usr=/usr /@/home/me=/home/me /@/.snapshots/5/snapshot/usr=/.snapshots/5/snapshot/usr"},
		{"Deepin、统信：/home 指到数据分区里", `1 0 8:3 / / rw - ext4 /dev/sda3 rw
30 1 8:5 / /data rw - ext4 /dev/sda5 rw
31 1 8:5 /opt /opt rw - ext4 /dev/sda5 rw
32 1 8:5 /home /home rw - ext4 /dev/sda5 rw`, "/home / /opt /data", "/data/home /data/opt", ""},
		{"Docker 里", `1 0 0:50 / / rw - overlay overlay rw,lowerdir=/x
30 1 8:1 /var/lib/docker/containers/a/hosts /etc/hosts rw - ext4 /dev/sda1 rw`, "/", "", ""},
	} {
		all := readMounts(sys+x.table, "/home/me")
		var count, skip []string
		for _, m := range all {
			if m.bind {
				skip = append(skip, m.at)
			} else {
				count = append(count, m.at)
			}
			skip = append(skip, m.hide...)
		}
		if g := strings.Join(count, " "); g != x.count {
			t.Errorf("%s：数了 %s", x.name, g)
		}
		if g := strings.Join(skip, " "); g != x.skip {
			t.Errorf("%s：跳过 %s", x.name, g)
		}
		v := volume{top: "/", at: all}
		for _, p := range strings.Fields(x.show) {
			if in, want, _ := strings.Cut(p, "="); v.show(in) != want {
				t.Errorf("%s：%s → %s", x.name, in, v.show(in))
			}
		}
	}
	v := volume{top: "/data", at: []mount{{root: "/", at: "/data"}, {root: "/home", at: "/home"}}}
	if v.show("/data/home/me") != "/home/me" || v.show("/data/x") != "/data/x" || v.show("/x") != "" {
		t.Error(v.show("/data/home/me"), v.show("/data/x"), v.show("/x"))
	}
}
