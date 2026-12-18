# cmshell

**Edit files in your terminal. Without the Vim learning curve.**

cmshell is a lightweight, fast, and beginner-friendly terminal text editor built for developers who want to edit files quickly without getting caught up in learning complex editor commands.

## The Problem

You are working in your terminal. You need to make a quick change to a configuration file, fix a line of code, or update a script.

You open `vim` and suddenly you're thinking about modes, commands, key combinations, and how to save and exit.

You open `nano` and still need to remember its shortcuts and key combinations.

You didn't open the terminal to learn another editor. You just wanted to edit a file and get back to work.

**That is the problem cmshell aims to solve.**

## The Solution

cmshell provides a simple, familiar editing experience directly in your terminal.

No complicated modes. No extensive command memorization. No unnecessary learning curve.

If you know the basic keyboard commands for editing text, you can get started.

Open a file, make your changes, save it, and continue working.

The goal is simple:

> Spend your time writing code, not learning how to operate your editor.

## Features

- **Open anything from the command line:** one file, several files (tabs), or a folder (file explorer).
  A missing file opens empty; nothing is written until you save.
- **Never damages a file:** tabs, line endings (LF/CRLF), the final newline and permissions stay exactly
  as they were; saving is crash-safe (a temporary file, then one rename). Files up to 1 GB.
- **VS Code editing:** undo/redo (one word per step), selection with Shift, copy/cut/paste with the system
  clipboard (also over SSH), word moves, smart Home.
- **Smart indentation:** detected from the file, or the usual style for its type (Go and Makefiles: tabs;
  YAML and JSON: 2 spaces). Enter indents after `{ [ (` and YAML `key:`; `}` steps back. Tab/Shift+Tab
  indent selected lines.
- **Find and replace** (as you type, case option, replace all in one undo step), **go to line**,
  **search in a whole folder**.
- **Syntax colours** for hundreds of languages, dark and light themes, bracket matching, word wrap.
- **Command palette** (F1) with every command, and custom shortcuts in a settings file.
- Any language: Hindi, emoji and wide letters are measured the way your terminal draws them.
- Warns before overwriting a file another program changed, and before quitting with unsaved files.

## Getting Started

### Install

```bash
go install github.com/abhishekkumar236/cmshell@latest
```

Or from a clone: `go build -o cmshell .` (needs Go 1.27 or later).

### Run

```bash
cmshell                  # an empty Untitled file
cmshell main.go ci.yml   # open files in tabs
cmshell .                # open a folder in the file explorer
cmshell --version
cmshell --config my-settings.json
```

## Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+S` / `Ctrl+Shift+S` | Save / Save As |
| `Ctrl+O` / `Ctrl+N` / `Ctrl+W` | Open file / New file / Close tab |
| `Ctrl+PgDn` / `Ctrl+PgUp` | Next / previous tab |
| `Ctrl+Q` | Quit (asks about unsaved files) |
| `Ctrl+Z` / `Ctrl+Y` | Undo / Redo |
| `Ctrl+C` / `Ctrl+X` / `Ctrl+V` | Copy / Cut / Paste (nothing selected: the whole line) |
| `Ctrl+A` | Select all |
| `Shift` + arrows, Home, End, PgUp, PgDn | Select |
| `Ctrl+Left` / `Ctrl+Right` | Word left / right (`Ctrl+Shift` to select) |
| `Ctrl+Backspace` / `Ctrl+Delete` | Delete a word |
| `Ctrl+Home` / `Ctrl+End` | Start / end of the file |
| `Tab` / `Shift+Tab` | Indent / outdent (all selected lines) |
| `Ctrl+F` / `Ctrl+H` | Find / Replace (`Enter` next, `↑` previous, `Alt+C` case, `Alt+A` replace all) |
| `F3` / `Shift+F3` | Next / previous match |
| `Ctrl+G` | Go to line (`12` or `12:5`) |
| `Ctrl+Shift+F` | Search in the folder |
| `Ctrl+B` | File explorer: show, focus, hide (`n` new file, `N` new folder, `r` rename, `d` delete) |
| `F1` or `Ctrl+Shift+P` | Command palette |
| `Alt+Z` | Word wrap on/off |

Some terminals don't send every combination: Ctrl+Shift keys need Windows or a terminal with enhanced
keyboard reporting (kitty, WezTerm, foot, recent Windows Terminal); every command is also in the palette.
On older Linux terminals Ctrl+Backspace arrives as Ctrl+H (Replace).

## Settings

`F1` → "Open Settings" opens the file (`%AppData%\cmshell\settings.json` on Windows,
`~/.config/cmshell/settings.json` on Linux, `~/Library/Application Support/cmshell/settings.json` on macOS).
Every field is optional; changes apply the next time cmshell starts.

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

`keys` maps a key to a command id (the ids are in `internal/terminal/commands.go`); `"none"` switches a key off.

## Why cmshell?

There are already powerful terminal editors like Vim and Nano. They serve their purposes well.

cmshell isn't trying to replace advanced editors or compete with their extensive customization capabilities.

It targets a different experience: **quick, straightforward terminal editing for developers who don't want another editor-specific workflow to learn.**

Whether you're changing a config file, editing a script, or making a quick code correction, cmshell aims to make the process feel natural.

## Built With

- [Go](https://go.dev/) — Core language.
- [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) — Terminal application framework.
- [Lip Gloss v2](https://github.com/charmbracelet/lipgloss) — Colours.
- [Chroma](https://github.com/alecthomas/chroma) — Syntax colours.
- [atotto/clipboard](https://github.com/atotto/clipboard) — System clipboard.

## Project Status

<em>Early development — not production-ready yet.</em>

cmshell is being built incrementally, with a focus on simplicity, speed, and a comfortable developer experience.

Contributions, ideas, and feedback are welcome.

## License

License details will be added before the first public release.
