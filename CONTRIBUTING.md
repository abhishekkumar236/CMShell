# Contributing to cmshell

Thanks for taking the time to help. cmshell is a small project, so every bug report, idea and pull request makes a
visible difference.

## Reporting a bug

Open an [issue](https://github.com/abhishekkumar236/CMShell/issues/new/choose) and include:

- your operating system and terminal (for example "Windows 11, Windows Terminal" or "Ubuntu 24.04, kitty"),
- the output of `cmshell --version`,
- the steps that cause the problem, and what you expected to happen instead.

Keyboard problems often depend on the terminal, so the terminal name helps more than anything else. If a file
triggers the bug, a small sample of it helps too (remove anything private first).

## Suggesting a feature

Open an issue before you write code for anything bigger than a small fix. A short conversation first saves you from
building something that doesn't fit, and lets someone point you at the right part of the code.

## Setting up

You need [Go](https://go.dev/dl/) 1.27 or later and Git.

```bash
git clone https://github.com/abhishekkumar236/CMShell.git
cd CMShell
go build -o cmshell .
./cmshell README.md
```

## How the code is laid out

| Folder | What lives there |
| --- | --- |
| [main.go](main.go) | Command-line flags and start-up |
| [internal/editor](internal/editor) | The text engine: the line buffer, cursor moves, undo and redo, indentation, search and saving files. It knows nothing about the screen. |
| [internal/terminal](internal/terminal) | Everything you see: tabs, the text area, the file explorer, find, the command palette, the status bar and key handling. Built on Bubble Tea. |
| [internal/config](internal/config) | Reading and checking `settings.json` |

Keep that split. Code in `internal/editor` must not import Bubble Tea or Lip Gloss, so the engine can be tested on its
own and reused by a different front end later.

### Adding a command

Every action the editor can do is a command in [internal/terminal/commands.go](internal/terminal/commands.go):

1. Add an entry to `commandList` with an id, a palette title and the function that runs it. The id is what users put
   in the `keys` section of their settings, so pick a short camelCase name such as `"toggleWordWrap"`.
2. If it needs a default shortcut, add it to `defaultKeys`. Use VS Code's shortcut when a terminal can deliver it.
3. Add the shortcut to the table in [README.md](README.md).

The palette lists the new command on its own, and `TestEveryCommandRuns` runs it once on a real file.

## Before you open a pull request

Run these from the project folder. All three must pass:

```bash
gofmt -l .          # prints nothing when every file is formatted
go vet ./...
go test ./...
```

If you changed something that could make the editor slower (the buffer, drawing, colouring or search), run the
benchmarks before and after your change and put both numbers in the pull request:

```bash
go test -run xxx -bench . -benchmem ./internal/...
```

To run the tests on Linux from Windows or macOS, use Docker. The tests must run as a normal user, because root can
write to read-only files and one test checks that cmshell reports that error:

```bash
docker run --rm -u 1000 -e HOME=/tmp -v "$PWD:/src:ro" -w /src golang:1.27-alpine go test ./...
```

## What a good pull request looks like

- It does one thing. Two unrelated fixes are easier to review as two pull requests.
- It comes with tests. A bug fix includes a test that fails without the fix.
- The code is simple and direct, and comments explain why something is done, only where a reader would otherwise
  wonder.
- The description says what changed, why, and how you tested it. Mention your terminal if the change is about keys or
  drawing.

GitHub runs the same checks on Windows and Linux for every pull request. A maintainer will review it, may ask for
changes, and will merge it once the checks pass.

## Releasing (maintainers)

A release is made by pushing a version tag. The [Release workflow](.github/workflows/release.yml) then runs the
tests, builds cmshell for Windows, Linux and macOS with [GoReleaser](https://goreleaser.com), and publishes the files
and `checksums.txt` on the GitHub release page. The install scripts always fetch the latest release.

```bash
git tag v0.1.0
git push origin v0.1.0
```

To try the build without publishing anything (the files land in `dist/`):

```bash
goreleaser release --snapshot --clean
```

If you change the archive names in [.goreleaser.yaml](.goreleaser.yaml), change [install.ps1](install.ps1) and
[install.sh](install.sh) to match.

## Code of conduct

Everyone taking part in this project is expected to follow the [code of conduct](CODE_OF_CONDUCT.md).

## License

By contributing, you agree that your contributions will be licensed under the [MIT License](LICENSE) that covers the
project.
