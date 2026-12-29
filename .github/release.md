## v0.13.0 更新

- **Windows** 可以单独开启 D 盘、E 盘等内置 NTFS 盘的记账，在窗口左下角切换。空闲时减少读盘。没有收到写入事件的小变化，最多可能晚约 10 分钟显示。
- **Mac 和 Linux** 新增跨盘迁移试用功能。个人文件、文件夹和部分软件数据可以搬到其他硬盘，也能搬回来。搬迁前请备份重要文件，退出正在使用这些文件的软件。搬走软件数据后，请保留原位置的入口，打开软件前先接好目标盘。
- 改进了 Mac 和 Linux 的写入来源识别，修复 Mac 窗口重开时的焦点问题。

| 你的电脑 | 下载哪个 |
|---|---|
| Windows 10 / 11（64 位） | `cbill.exe`，双击就行 |
| Mac（macOS 12 以上，苹果芯片和 Intel 都行） | `cbill-mac.dmg`，打开后把图标拖进“应用程序” |
| Ubuntu、Debian、Deepin、统信、麒麟 | `cbill_版本_amd64.deb`（ARM 的电脑选 `arm64`），双击安装 |
| 别的 Linux | `cbill-linux-x86_64.tar.gz`（ARM 选 `aarch64`），解压后运行 `cbill` |

GitHub 下载慢时可以查看[蓝奏云网盘](https://wwath.lanzout.com/b01jtphd3e)，密码 `8tbi`。镜像可能延后更新，请核对版本号和本页的 SHA-256。

**第一次打开会被系统拦一下**，因为还没有花钱买签名：

- Windows：点“更多信息 → 仍要运行”。
- Mac：先点“完成”，再到“系统设置 → 隐私与安全性”，拉到下面点“仍要打开”。

---

## What's new in v0.13.0

- **Windows** can track additional internal NTFS drives individually. Switch drives in the lower left. Idle drives see fewer reads. Small changes without a write event may take up to about 10 minutes to appear.
- **Mac and Linux** can now move personal files, folders and supported app data to another drive and back in this preview. Back up important files and close apps using them first. For app data, keep the link at the original location and connect the drive before opening the app.
- Improved write attribution on Mac and Linux and fixed window focus when reopening the Mac app.

| Your computer | File |
|---|---|
| Windows 10 / 11 (64-bit) | `cbill.exe`, just double-click it |
| Mac (macOS 12 or later, Apple silicon or Intel) | `cbill-mac.dmg`, open it and drag the icon into Applications |
| Ubuntu, Debian and relatives | `cbill_version_amd64.deb` (`arm64` for ARM) |
| Other Linux | `cbill-linux-x86_64.tar.gz` (`aarch64` for ARM), unpack and run `cbill` |

It isn't code-signed yet, so your system will stop it the first time. On Windows choose "More info", then "Run anyway". On a Mac click "Done", then open System Settings → Privacy & Security, scroll down and click "Open Anyway". The language follows your system and can be changed in Settings.

### SHA-256
