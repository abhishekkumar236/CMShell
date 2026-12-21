<div align="center">

<img src="assets/icon.svg" alt="lipik icon: a pen nib whose slit is a text cursor" width="112">

# lipik

A small terminal text editor that uses the shortcuts you already know from VS Code.

<sub>लिपिक (lipik) is Hindi for "scribe".</sub>

[![CI](https://github.com/abhishekkumar236/lipik/actions/workflows/ci.yml/badge.svg)](https://github.com/abhishekkumar236/lipik/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/abhishekkumar236/lipik)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

![lipik demo: opening a folder, editing Go with smart indentation, saving, finding text, searching the whole folder from the command palette and opening files from the explorer](assets/demo.gif)

</div>

## Why I built it

You are in a terminal and need to change one line in a config file. You type `vim`, and now you are thinking about
modes and how to quit. You type `nano`, and you are reading the shortcut bar at the bottom to find out how to save.

I wanted an editor where Ctrl+S saves, Ctrl+Z undoes, Ctrl+F finds and Ctrl+C copies, so I could open a file, fix it
and get back to work. lipik is that editor. It is one binary with no setup, and if you can use a text box in a
browser you can use it.

Vim and Nano are good editors with a lot of history behind them. lipik is for the people (me included) who never
wanted to learn an editor just to edit a file.

## What it does

- Opens a file, several files in tabs, or a whole folder with a file explorer on the side.
- Saves your file exactly as it was apart from your change: tabs, line endings (LF or CRLF), the final newline and
  file permissions are kept. It writes a temporary file and renames it, so a crash mid-save can't leave you with half a
  file.
- Handles files up to 1 GB. On a Windows 11 PC it opens a one-million-line file in about 50 ms and saves a
  300 MB file in under half a second.
- Undo and redo one word at a time, Shift+arrow selection, word jumps, and copy and paste through the system clipboard.
  Over SSH, copying also reaches your own clipboard if your terminal supports OSC 52.
- Follows the file's own indentation. A new file gets the usual style for its type (tabs for Go and Makefiles, two
  spaces for YAML and JSON), and Enter indents after `{`, `[`, `(` or a YAML `key:`.
- Find and replace as you type, with a case switch and Replace All as one undo step. You can also jump to a line
  number or search every file in a folder.
- Syntax colours for hundreds of languages (through [Chroma](https://github.com/alecthomas/chroma)), dark and light
  themes, bracket matching and word wrap.
- A command palette (F1) that lists every command with its shortcut, so you never have to remember one.
- Measures Hindi, emoji and other wide characters the way your terminal draws them, so the cursor stays where you see it.
- Warns you before it overwrites a file another program changed, and before you quit with unsaved work.

![The command palette open over a Go file, listing commands such as Save, Open File and Undo with their shortcuts](assets/command-palette.png)

## How it compares

[micro](https://github.com/micro-editor/micro) is the closest editor to lipik: also written in Go, also without
modes, and also using Ctrl+S, Ctrl+C and Ctrl+Z. It is mature and does a lot more than lipik today. The difference
is what you get out of the box.

| | lipik | micro |
| --- | --- | --- |
| Shortcuts | VS Code's, including `Ctrl+G` go to line, `Ctrl+PgDn` next tab, `Ctrl+Shift+F` search the folder, `F1` command palette | Common ones plus its own: `Ctrl+L` go to line, `Alt+.` next tab, `Ctrl+N` next match, `Ctrl+E` command prompt |
| File explorer | Built in (`Ctrl+B`) | Needs a plugin |
| Search every file in a folder | Built in (`Ctrl+Shift+F`) | No |
| Finding a command | A palette that lists every command and its shortcut | A prompt where you type the command name |
| Tabs | Yes | Yes |
| Split panes | No | Yes |
| Mouse | No | Yes |
| Multiple cursors | No | Yes |
| Plugins | No (custom keys and settings only) | Yes, in Lua |
| Syntax colours | Hundreds of languages ([Chroma](https://github.com/alecthomas/chroma)) | Over 130 languages |

If you want splits, mouse support or plugins, micro is the better choice today. If you live in VS Code and want the
same keys, a file explorer and folder search in your terminal without setting anything up, try lipik.

Microsoft's [Edit](https://github.com/microsoft/edit) also uses VS Code-like keys. It is modelled on the old MS-DOS
Editor and aims at people who rarely use a terminal.

The micro column comes from micro's own [README](https://github.com/micro-editor/micro#features),
[default keys](https://github.com/micro-editor/micro/blob/master/runtime/help/defaultkeys.md) and
[command list](https://github.com/micro-editor/micro/blob/master/runtime/help/commands.md) (version 2.0.15).

## Install

You don't need Go or anything else installed. Paste one line into a terminal.

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/abhishekkumar236/lipik/main/install.ps1 | iex
```

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/abhishekkumar236/lipik/main/install.sh | sh
```

The script downloads the latest release for your system, checks it against the release's checksums and puts
`lipik` on your PATH (`%LOCALAPPDATA%\Programs\lipik` on Windows, `~/.local/bin` on Linux and macOS). It needs
no administrator rights. Run the same line again to update. Then open any file:

```bash
lipik config.ts
```

### Download it yourself

Every [release](https://github.com/abhishekkumar236/lipik/releases/latest) has a file for each system:

| System | File |
| --- | --- |
| Windows (most PCs) | `lipik_windows_amd64.zip` |
| Windows on ARM | `lipik_windows_arm64.zip` |
| Linux | `lipik_linux_amd64.tar.gz` or `lipik_linux_arm64.tar.gz` |
| macOS, Apple Silicon (M1 and later) | `lipik_darwin_arm64.tar.gz` |
| macOS, Intel | `lipik_darwin_amd64.tar.gz` |

Unzip it and run `lipik` from that folder, or move it to a folder on your PATH. The binaries are not signed yet, so
Windows SmartScreen or macOS Gatekeeper may warn the first time you open a file downloaded with a browser. On macOS,
`xattr -d com.apple.quarantine lipik` clears that warning. The install scripts download without a browser, which
avoids that check.

### With Go

If you have [Go](https://go.dev/dl/) 1.27 or later:

```bash
go install github.com/abhishekkumar236/lipik@latest
```

Or build from source:

```bash
git clone https://github.com/abhishekkumar236/lipik.git
cd lipik
go build -o lipik .
```

### Uninstall

Delete `lipik.exe` from `%LOCALAPPDATA%\Programs\lipik` (Windows) or `lipik` from `~/.local/bin` (Linux and
macOS). On Windows, also remove that folder from your user PATH in "Edit environment variables for your account".

## Usage

```bash
lipik                       # start with an empty Untitled file
lipik notes.txt             # open a file (a name that doesn't exist yet opens empty)
lipik main.go config.yml    # open several files in tabs
lipik .                     # open the current folder in the file explorer
lipik --config my.json      # use a different settings file
lipik --version
```

Nothing is written to disk until you press Ctrl+S.

## Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+S` / `Ctrl+Shift+S` | Save / Save As |
| `Ctrl+O` / `Ctrl+N` / `Ctrl+W` | Open file / New file / Close tab |
| `Ctrl+PgDn` / `Ctrl+PgUp` | Next / previous tab |
| `Ctrl+Q` | Quit (asks about unsaved files) |
| `Ctrl+Z` / `Ctrl+Y` | Undo / Redo |
| `Ctrl+C` / `Ctrl+X` / `Ctrl+V` | Copy / Cut / Paste (with nothing selected: the whole line) |
| `Ctrl+A` | Select all |
| `Shift` + arrows, Home, End, PgUp, PgDn | Select |
| `Ctrl+Left` / `Ctrl+Right` | Word left / right (`Ctrl+Shift` to select) |
| `Ctrl+Backspace` / `Ctrl+Delete` | Delete a word |
| `Ctrl+Home` / `Ctrl+End` | Start / end of the file |
| `Tab` / `Shift+Tab` | Indent / outdent (every selected line) |
| `Ctrl+F` / `Ctrl+H` | Find / Replace (`Enter` next, `↑` previous, `Alt+C` case, `Alt+A` replace all) |
| `F3` / `Shift+F3` | Next / previous match |
| `Ctrl+G` | Go to line (`12` or `12:5`) |
| `Ctrl+Shift+F` | Search in the folder |
| `Ctrl+B` | File explorer: show, focus, hide (`n` new file, `N` new folder, `r` rename, `d` delete) |
| `F1` or `Ctrl+Shift+P` | Command palette |
| `Alt+Z` | Word wrap on or off |

Some terminals don't pass every key combination through. Ctrl+Shift shortcuts work on Windows and in terminals with
enhanced keyboard reporting (kitty, WezTerm, foot, recent Windows Terminal). On older Linux terminals Ctrl+Backspace
arrives as Ctrl+H, which opens Replace. Every command is in the palette either way.

## Settings

Press `F1` and choose "Open Settings". The file lives at:

| System | Path |
| --- | --- |
| Windows | `%AppData%\lipik\settings.json` |
| Linux | `~/.config/lipik/settings.json` |
| macOS | `~/Library/Application Support/lipik/settings.json` |

Every field is optional, and changes apply the next time lipik starts.

```json
{
  "tabSize": 4,
  "theme": "dark",
  "wordWrap": false,
  "maxFileSizeMB": 1024,
  "syntaxColors": true,
  "keys": { "f2": "save", "ctrl+d": "selectAll", "ctrl+h": "none" }
}
```

`keys` maps a key to a command id, and `"none"` switches a key off. The command ids are listed in
[internal/terminal/commands.go](internal/terminal/commands.go). If the file has a mistake, lipik starts with the
defaults and shows the problem in the status bar.

## Platforms

Each release has builds for Windows, Linux and macOS, on both x86-64 and ARM64. The tests run on Windows 11 and
Linux, and the Linux ARM64 build has been run under emulation. Nobody has tried the macOS builds yet. If you use a
Mac, please [open an issue](https://github.com/abhishekkumar236/lipik/issues) and say how it went.

## Project status

lipik is young, so expect rough edges. The editing engine has a test suite of more
than 350 tests that run on Windows and Linux, including checks that undo restores every edit exactly.

On the roadmap:

- Language server support (go to definition, errors as you type)
- Git integration
- AI help inside the editor

The long-term goal is a full editor you can shape to your own taste, the way people shape Neovim, while keeping the
shortcuts everyone already knows.

## Contributing

Bug reports, ideas and pull requests are all welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how the code is
laid out, how to run the tests and what a good pull request looks like.

If lipik is useful to you, a star on GitHub helps other people find it.

## Built with

- [Go](https://go.dev/)
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss)
  for the terminal screen
- [Chroma](https://github.com/alecthomas/chroma) for syntax colours
- [atotto/clipboard](https://github.com/atotto/clipboard) for the system clipboard

## License

lipik is released under the [MIT License](LICENSE).

---

<div align="center">

Made by [Abhishek Kumar](https://github.com/abhishekkumar236)

</div>
