<p align="center"><img src="docs/icon.png" width="128" alt="C Drive Ledger icon"></p>
<h1 align="center">C Drive Ledger</h1>
<p align="center">Drive C suddenly fuller than yesterday? This keeps a running record in the background and tells you <b>which program wrote it, what it is, and whether you should care</b>.<br>Then you can deal with it in the same window.</p>
<p align="center"><a href="README.md">中文</a>　|　<a href="https://github.com/gznywjc/cbill/releases">Download</a>　|　<a href="#how-deleting-stays-safe">Safety</a>　|　<a href="#contributing">Contributing</a>　|　Windows 10 / 11　|　MIT</p>

![Overview: all of drive C as a map of colored blocks](docs/en/overview.png)

- **Records as it happens.** Normally it's just a tray icon. No repeated scans, no snapshots, and changes made while the PC was off are picked up too.
- **Plain language.** Instead of a list of paths, it says "Old versions may remain after updates". If it doesn't recognize something, it says so and doesn't guess.
- **Your own files are described too.** What an installer installs, which site it came from and whether you already installed it; whether an archive was already extracted; what a folder mostly contains.
- **Fix it on the spot.** Open the folder, delete, undo, clear caches and uninstall apps without digging through Windows Settings.
- **Ask your own AI about the rest.** Connect any OpenAI-compatible API, or Ollama on your own PC, and ask follow-up questions.
- **Offline by default.** It looks only at names, sizes, times, download sources and the product names built into programs and installers, never at what's inside your files.

| Every file explained | What apps really take up, and uninstalling them |
|---|---|
| ![Files page](docs/en/files.png) | ![Apps page](docs/en/apps.png) |
| **What's safe to clean, and what's worth a look** | **Ask AI about what it can't identify** |
| ![Clean up page](docs/en/clean.png) | ![Ask AI](docs/en/ai.png) |

<sub>All screenshots use made-up demo data.</sub>

## Using it

Download `cbill.exe` from [Releases](https://github.com/gznywjc/cbill/releases) and double-click it; there is nothing to install. Administrator rights are needed to see which program is writing. The first run spends between ten seconds and a minute getting to know your drive.

> The program isn't code-signed yet, so Windows may stop it the first time: choose "More info", then "Run anyway". If you'd rather not, build it yourself or compare the SHA-256 on the release page.

- The language follows Windows. Switch between English and Chinese under Settings
- Left-click the tray icon to open the window. Closing the window doesn't stop recording
- Right-click for Start with Windows and Quit
- To update, double-click the new version. It asks the old one to save and quit, then carries on
- Requires 64-bit Windows 10 or 11 with an NTFS drive C
- To remove it, turn off Start with Windows, quit, then delete `cbill.exe` and `%LOCALAPPDATA%\CBill`

## How it works

| What it needs to know | Where that comes from |
|---|---|
| Which files changed | The NTFS change journal (USN), including changes made while it wasn't running |
| Who wrote or deleted them | Event Tracing for Windows (ETW), no driver installed |
| How big each file is | After the first scan, 4 bytes per file |
| Which apps are installed and when they were last opened | Windows' own records |

The window is a separate process drawn with the WebView2 that ships with Windows. Closing it ends that process, leaving only the recorder.

Everything it records lives in `%LOCALAPPDATA%\CBill`. Delete that folder to erase it all.

## How deleting stays safe

**Clearing caches**

1. Only the rules written in `clean.go` can run. The window sends a rule's name, never a path.
2. Links are never followed. If a folder is redirected elsewhere, the whole item is left alone.
3. Each file is opened and its real location checked before it is deleted by handle.
4. Temporary files must be at least three days old, and if anything in a folder is in use, the whole folder is left alone.

**Deleting what you select**

1. It goes to the Recycle Bin first and can be undone. If something can't go to the bin, it isn't touched, and never silently deleted for good.
2. System files, app program files, and the Desktop, Downloads and Documents folders themselves can't be deleted. See `GuardOf` in `describe.go`.
3. App data, chats, drafts and cloud-synced files can only go to the Recycle Bin, and you're told the consequences first.
4. Only your own files offer "Delete for good".

**Asking AI**

1. Without setup the app never goes online. With it, data is sent only when you click "Ask AI".
2. It sends names, locations, sizes, times and which programs wrote there lately. File contents are never sent, and your user name is replaced with `~`. You see the exact text before it goes.
3. The key is stored on your PC with Windows' own encryption and never shown again. Changing the API address requires entering it again, and redirects aren't followed.
4. The AI can only explain. It can't touch any file, and the rules above still decide what may be deleted.

**Uninstalling apps**

Only the uninstall command registered in Windows is run; the window sends just an ID. Apps registered under your own account are uninstalled with normal rights.

## Contributing

The most useful help is **teaching it more locations**: add a line to [`words.go`](words.go) in the same format, plus its English in [`english.go`](english.go), and everyone's ledger recognizes one more place. If you don't write code, [open an issue](https://github.com/gznywjc/cbill/issues/new/choose) saying which app a folder belongs to.

| To change | Look at |
|---|---|
| What a location is | `words.go` |
| How files and folders are described, and what can't be deleted | `describe.go` |
| Caches that are safe to clear | `clean.go` |
| Which data belongs to which app | `dataOf` in `desk.go` |
| The window | `ui/index.html` |
| English wording | `english.go`, `ui/en.json` |

Source text is Chinese, with the English kept in those two files. `go test` lists anything that lacks a translation. Issues and pull requests in English are welcome.

You can see the interface without Windows, using made-up data:

```
go run .
```

Build and test:

```
go test ./...
x86_64-w64-mingw32-windres app.rc -O coff -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o cbill.exe .
```

Rename the result to `cbill-test.exe` and it runs a self-test first, touching only files it creates, and writes the results next to itself. It uses only the Go standard library.

## Not there yet

- About 110 MB of memory while the window is open, which should come down
- Drive C only, NTFS only
- Most known locations are apps popular in China; it recognizes fewer others
- No code signing

## Thanks

The window code is based on how [go-webview2](https://github.com/wailsapp/go-webview2) uses the interfaces.

License: [MIT](LICENSE)
