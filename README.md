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

### Currently implemented

- Terminal-based text editing.
- Text input and cursor navigation.
- Line numbers.
- Terminal resizing.
- `Ctrl+S` to save content.
- `Ctrl+C` to exit.

### Planned

- Open existing files directly from the command line.
- Create and save files.
- File-aware save operations.
- Unsaved changes indicator.
- Status bar with file information.
- Scrolling and improved navigation.
- Search and replace.
- Multiple open files and tabs.
- Syntax highlighting.
- Customizable themes and keybindings.

cmshell is actively under development. Features listed under Planned are not available yet.

## Getting Started

### Prerequisites

- Go 1.22 or later.
- A terminal that supports interactive applications.

### Clone the repository

```bash
git clone https://github.com/abhishekkumar236/cmshell.git
cd cmshell
```

### Install dependencies

```bash
go mod tidy
```

### Run cmshell

```bash
go run .
```

## Keyboard Shortcuts

| Shortcut   | Action          |
| ---------- | --------------- |
| `Ctrl + S` | Save            |
| `Ctrl + C` | Exit            |
| Arrow keys | Move the cursor |

More shortcuts will be added as the editor develops.

## Why cmshell?

There are already powerful terminal editors like Vim and Nano. They serve their purposes well.

cmshell isn't trying to replace advanced editors or compete with their extensive customization capabilities.

It targets a different experience: **quick, straightforward terminal editing for developers who don't want another editor-specific workflow to learn.**

Whether you're changing a config file, editing a script, or making a quick code correction, cmshell aims to make the process feel natural.

## Built With

- [Go](https://go.dev/) — Core language.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) — Terminal application framework.
- [Bubbles](https://github.com/charmbracelet/bubbles) — Reusable terminal UI components.
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) — Terminal styling (planned).

## Project Status

<em>Early development — not production-ready yet.</em>

cmshell is being built incrementally, with a focus on simplicity, speed, and a comfortable developer experience.

Contributions, ideas, and feedback are welcome.

## License

License details will be added before the first public release.
