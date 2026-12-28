<p align="center"><img src="docs/icon.png" width="128" alt="C Drive Ledger icon"></p>
<h1 align="center">C Drive Ledger</h1>
<p align="center">Drive C suddenly fuller than yesterday? This keeps a running record in the background and tells you <b>which program wrote it, what it is, and whether you should care</b>.<br>Then you can deal with it in the same window.</p>
<p align="center"><a href="README.md">中文</a>　|　<a href="https://github.com/gznywjc/cbill/releases">Download</a>　|　<a href="#how-deleting-stays-safe">Safety</a>　|　<a href="#contributing">Contributing</a>　|　Windows　|　<a href="#mac-and-linux">Mac　|　Linux</a>　|　MIT</p>

**C Drive Ledger** (C盘账本) is a free, open-source, ad-free tool that shows what is filling up drive C and lets you clean it up in the same place. If your C drive is full, or space keeps disappearing, it tells you which app wrote the data and whether it is safe to delete. Macs and Linux have no drive C, so there it is called **Disk Ledger** and works the same way.

**Download** from [GitHub Releases](https://github.com/gznywjc/cbill/releases), or in mainland China from [Lanzou cloud drive](https://wwath.lanzout.com/b01jtphd3e) (password `8tbi`)

| Your computer | File |
|---|---|
| Windows 10 / 11 | `cbill.exe`, just double-click it |
| Mac (macOS 12 or later) | `cbill-mac.dmg`, open it and drag the icon into Applications |
| Ubuntu, Debian and relatives | `cbill_version_amd64.deb` |
| Other Linux | `cbill-linux-x86_64.tar.gz`, unpack and run `cbill` |

![Overview: all of drive C as a map of colored blocks](docs/en/overview.png)

- **Records as it happens.** Normally it's just a tray icon using ten to twenty MB of memory. No repeated scans, no snapshots, and changes made while the PC was off are picked up too.
- **Plain language.** Instead of a list of paths, it says "Old versions may remain after updates". If it doesn't recognize something, it says so and doesn't guess.
- **Your own files are described too.** What an installer installs, which site it came from and whether you already installed it; whether an archive was already extracted; what a folder mostly contains.
- **Shows where apps really put it.** The Windows app list may add up to a dozen gigabytes while apps take hundreds. The rest is broken down into the apps themselves, their data, caches, and models and dev tools.
- **Fix it on the spot.** Clear caches, delete, undo and uninstall without digging through Windows Settings.
- **Move what you can't delete.** Video drafts, footage and AI models are copied to another drive and checked file by file before the originals are touched. You can move them back any time.
- **Ask your own AI about the rest.** Pick a provider, copy a key from its site, paste it. Any OpenAI-compatible API works, and so does Ollama on your own PC. Not convinced by the answer? Keep asking, or just ask what to clear first.
- **Speaks up only when it matters.** A sudden drop, a nearly full drive, or a week that adds up to a lot.
- **Offline by default.** It looks only at names, sizes, times, download sources and the product names built into programs and installers, never at what's inside your files.

| Every file explained | What apps really take up, and uninstalling them |
|---|---|
| ![Files page](docs/en/files.png) | ![Apps page](docs/en/apps.png) |
| **What's safe to clean, and what's worth a look** | **Ask AI about what it can't identify** |
| ![Clean up page](docs/en/clean.png) | ![Ask AI](docs/en/ai.png) |
| **Where the space goes that the app list doesn't show** | **Move it to another drive instead** |
| ![Where apps put it](docs/en/tally.png) | ![Moving to another drive](docs/en/move.png) |

<sub>All screenshots use made-up demo data.</sub>

## Using it

This part is about Windows; see [Mac and Linux](#mac-and-linux) below for the others.

Download `cbill.exe` from [Releases](https://github.com/gznywjc/cbill/releases) and double-click it. Administrator rights are needed to see which program is writing. The first run spends a few seconds to a minute getting to know your drive, then tells you what you can free up.

To keep it around, choose "Install and start with Windows": it goes into `C:\Program Files\CBill` with Start menu and desktop icons, and you can delete the downloaded file. It also runs fine without installing.

> The program isn't code-signed yet, so Windows may stop it the first time: choose "More info", then "Run anyway". If you'd rather not, build it yourself or download it from GitHub Releases and compare the SHA-256 shown there.

- The language follows Windows. Switch between English and Chinese under Settings
- Left-click the tray icon to open the window. Closing the window doesn't stop recording
- Right-click for Start with Windows and Quit
- Other drives in the PC are listed at the bottom left. Click one and the whole window switches to it. The first time, it asks whether to start tracking; you can stop in Settings
- To update, double-click the new version. It asks the old one to save and quit, replaces the installed copy if there is one, and carries on
- Requires 64-bit Windows 10 or 11 with an NTFS drive C
- To remove it, uninstall from its own Settings page or from Installed apps in Windows. If you never installed it, quit, then delete `cbill.exe` and `%LOCALAPPDATA%\CBill`

## Mac and Linux

Seeing what fills the disk, live recording, plain-language descriptions, clearing caches, deleting with undo, uninstalling and asking AI all work. What differs from Windows:

**Mac**

- macOS stops it the first time because it isn't signed with a paid Apple certificate ($99 a year). Click "Done", then open System Settings → Privacy & Security, scroll down and click "Open Anyway".
- To see the whole disk, turn it on under System Settings → Privacy & Security → Full Disk Access. It works without that, but can't see the size of places such as Mail, Messages, Photos and Downloads, and says so in the window. macOS may ask you to turn it on again after an update.
- It lives in the menu bar. Closing the window keeps recording; quit from the icon's menu.
- macOS doesn't tell ordinary apps which program wrote a file. When it can be seen, it is named; otherwise it goes by whose folder it is and says "Probably …".

**Linux**

- Installed from the `.deb`, it sees everything right away. From the `.tar.gz`, click "Allow access" once and enter your password: this installs a small helper that only listens for which folders change. Without it, only changes in your own folders are visible.
- The window uses WebKitGTK (`libwebkit2gtk-4.1` or `4.0`). Without it, a Chrome-like browser is used instead.
- There is no tray icon. Closing the window keeps recording, and opening it again from the app list brings it back. To stop, choose Quit in Settings.
- The app list covers deb, rpm, pacman, Flatpak, Snap and AppImage. If uninstalling something would remove other software too, it isn't uninstalled.
- The AI key is stored in a file only your account can read, not encrypted.

**Moving to another drive (under testing in the development build)**

You can move personal files, folders and data from supported apps to another drive and back. Back up important files, quit any apps using them, then choose a writable drive from the list.

- Mac supports APFS and Mac OS Extended (HFS+). The list excludes Time Machine backup drives and disk images.
- Linux supports ext2, ext3, ext4, XFS, Btrfs and F2FS. Drives mounted under `/media/` or `/run/media/` can hold personal files only. App data needs a drive that's available at startup.

When you move app data, a link stays at the original location. Connect the drive before opening the app. The records in `~/Library/Application Support/CBill` (Mac) or `~/.local/share/cbill` (Linux) include the information needed to move things back. Move anything you want to restore before clearing those records.

## Common questions

**My C drive is full. What should I clear first?**
Open the Clean up page. It lists the caches and temporary files that are safe to clear, how much each one frees and what happens afterwards. Tick what you want and click once.

**Free space suddenly dropped. Which app did it?**
Look at the Changes page. It records in the background and shows the day, the program, the place and the amount. Recording starts when you first run it, so earlier changes can't be recovered.

**Windows says apps use 200 GB, but the ones I can uninstall add up to far less. Where is the rest?**
Mostly in app data, caches, developer tools and AI models, which the Windows list leaves out. The Apps page lists them one by one.

**Can I delete a folder I don't recognize?**
Don't rush. Click it to see what it is and whether you should care. If the app can't tell, ask your own AI and keep asking until it's clear. System files and program files can't be deleted from here.

**How do I move CapCut (JianyingPro) drafts to another drive?**
Select the drafts and choose to move them to another drive. The app keeps working, new drafts go straight to that drive, and you can move everything back. Back up important drafts yourself before the first move.

## How it works

| What it needs to know | Where that comes from |
|---|---|
| Which files changed | The NTFS change journal (USN), including changes made while it wasn't running |
| Who wrote or deleted them | Event Tracing for Windows (ETW), no driver installed |
| Other drives | Each drive has a separate ledger keyed by its NTFS volume serial number. Write events trigger a journal check. On idle drives, the app checks the write counter once a minute and reads the journal after 5 MiB of accumulated writes. Small changes without a write event may take up to about 10 minutes to appear |
| How big each file is | One sequential read of the NTFS master file table (`$MFT`), a few seconds to a minute for a million files; after that, 2 bytes per file |
| Which apps are installed and when they were last opened | Windows' own records |

Macs and Linux have no such table or journal, so each folder remembers how much the files directly inside it take up. When the system says a folder changed (FSEvents on a Mac, fanotify on Linux, or inotify without permission), only that folder is looked at again and compared. Three hundred thousand folders take about ten MB.

The window is drawn with the web view that ships with the system: WebView2, WebKit or WebKitGTK. Closing it ends that process, leaving only the recorder.

On Windows, everything it records lives in `%LOCALAPPDATA%\CBill`. Delete that folder to erase it all.

## How deleting stays safe

**Clearing caches**

1. Only the rules written in `clean.go` can run. The window sends a rule's name, never a path.
2. Links are never followed. If a folder is redirected elsewhere, the whole item is left alone.
3. Each file is opened and its real location checked before it is deleted by handle.
4. Temporary files must be at least three days old, and if anything in a folder is in use, the whole folder is left alone.
5. Browser and app caches are skipped while the app is open. Passwords, bookmarks and sign-ins are never touched.
6. Windows' own leftovers and old versions are removed with Microsoft's tools, not by deleting files.

**Deleting what you select**

1. It goes to the Recycle Bin first and can be undone. If something can't go to the bin, it isn't touched, and never silently deleted for good.
2. System files, app program files, and the Desktop, Downloads and Documents folders themselves can't be deleted. See `GuardOf` in `describe.go`.
3. App data, chats, drafts and cloud-synced files can only go to the Recycle Bin, and you're told the consequences first.
4. Only your own files offer "Delete for good".

**Moving to another drive**

1. Everything is copied under a temporary name, read back from the disk and compared by SHA-256. Only when every file matches is the original touched.
2. Each step is written down before it happens. After a power cut, an error or a cancel, the next start cleans up accordingly; if it can't be sure, it keeps both copies and tells you where they are.
3. For app data, only the few locations listed in `move.go` can be moved. A link stays in the old place so the app keeps working. For apps that can change the location themselves, it points you to that setting.
4. Windows supports internal NTFS drives only. See [Mac and Linux](#mac-and-linux) for other platforms.

**Asking AI**

1. Without setup the app never goes online. With it, data is sent only when you ask.
2. It sends names, locations, sizes, times and which programs wrote there lately. File contents are never sent, and your user name is replaced with `~`. You see the exact text before it goes. When you keep asking, what you type and the earlier messages are sent too. Chats are stored only on your PC and can be cleared any time.
3. The key is stored on your PC with Windows' own encryption and never shown again. Changing the API address requires entering it again, and redirects aren't followed.
4. The AI can only explain. It can't touch any file, and the rules above still decide what may be deleted.

**Uninstalling apps**

Only the uninstall command registered in Windows is run; the window sends just an ID. Apps registered under your own account are uninstalled with normal rights.

## Contributing

The most useful help is **teaching it more locations**: add a line to [`appnames.go`](appnames.go) in the same format, with the Chinese and English names side by side, and everyone's ledger recognizes one more place. If you don't write code, [open an issue](https://github.com/gznywjc/cbill/issues/new/choose) saying which app a folder belongs to.

| To change | Look at |
|---|---|
| Which app a folder belongs to | `appnames.go`; bundle identifiers on a Mac are in `byID` in `words_mac.go` |
| What system and common locations are | `words.go`, `words_mac.go`, `words_linux_table.go` |
| Names of programs and Windows services | `programs.go` |
| How files and folders are described, and what can't be deleted | `describe.go`; `place_unix.go` for Mac and Linux |
| Caches that are safe to clear | `clean.go`; for Mac and Linux, the two dictionary files above |
| What can be moved to another drive | `linkable` in `move.go` |
| Which data belongs to which app | `dataOf` in `desk.go` |
| The window | `ui/index.html` |
| English wording | `english*.go`, `ui/en.json` |

Source text is Chinese, with the English kept in those files. `go test` lists anything that lacks a translation. Issues and pull requests in English are welcome.

You can see the Windows interface on a Mac or Linux, using made-up data:

```
go run . -demo
```

Build and test:

```
go test ./...
x86_64-w64-mingw32-windres app.rc -O coff -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o cbill.exe .
pack/mac.sh dist      # on a Mac
pack/linux.sh dist    # on Linux, after pip install ziglang
```

Rename the result to `cbill-test.exe` and it runs a self-test first, touching only files it creates, and writes the results next to itself. On a Mac or Linux, use `cbill -selftest`. It uses only the Go standard library.

## Not there yet

- On Windows, only NTFS drives inside the PC. USB drives and other formats can't be tracked
- On other drives, only the Recycle Bin can be cleared with one click; app caches are cleared on drive C only
- The Mac and Linux versions recognize fewer apps than the Windows version. Moving to another drive is still being tested.
- Most known locations are apps popular in China; it recognizes fewer others
- No code signing

## Thanks

The window code is based on how [go-webview2](https://github.com/wailsapp/go-webview2) uses the interfaces.

License: [MIT](LICENSE)
