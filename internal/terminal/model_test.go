package terminal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// openFile writes content to name in a temp folder (unless content is nil) and opens
// it like main.go does, in a window of the given size.
func openFile(t *testing.T, name string, content *string, width, height int) (Model, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if content != nil {
		if err := os.WriteFile(path, []byte(*content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := InitialModel(path)
	if err != nil {
		t.Fatal(err)
	}
	return send(m, tea.WindowSizeMsg{Width: width, Height: height}), path
}

func text(s string) *string { return &s }

func send(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

// keyNames are the keys tests can press by name; anything else is typed letter by letter.
var keyNames = map[string]tea.KeyPressMsg{
	"enter":     {Code: tea.KeyEnter},
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"backspace": {Code: tea.KeyBackspace},
	"delete":    {Code: tea.KeyDelete},
	"up":        {Code: tea.KeyUp},
	"down":      {Code: tea.KeyDown},
	"left":      {Code: tea.KeyLeft},
	"right":     {Code: tea.KeyRight},
	"home":      {Code: tea.KeyHome},
	"end":       {Code: tea.KeyEnd},
	"pgup":      {Code: tea.KeyPgUp},
	"pgdown":    {Code: tea.KeyPgDown},
	"esc":       {Code: tea.KeyEscape},
	"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
	"ctrl+q":    {Code: 'q', Mod: tea.ModCtrl},
}

// press sends keys: a name from keyNames is that key, anything else is typed.
func press(m Model, keys ...string) Model {
	for _, k := range keys {
		if msg, ok := keyNames[k]; ok {
			m = send(m, msg)
			continue
		}
		for _, r := range k {
			m = send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return m
}

func saved(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// statusBar returns the status bar text without colours.
func statusBar(m Model) string {
	rows := strings.Split(m.View().Content, "\n")
	return ansi.Strip(rows[len(rows)-2])
}

// When View returns more rows than the window has, Bubble Tea keeps the LAST rows,
// so one extra row pushes the top of the file off the screen.
func TestViewFitsWindow(t *testing.T) {
	long := strings.Repeat("x", 100)
	tabs := strings.Repeat("\t", 20)
	tests := []struct {
		name          string
		file          string
		content       string
		keys          []string
		width, height int
	}{
		{"short file", "a.txt", "one\ntwo\nthree\n", nil, 40, 10},
		{"long highlighted line", "a.txt", long + "\ntwo\n", nil, 40, 10},
		{"long other line", "a.txt", "one\n" + long + "\n", nil, 40, 10},
		{"cursor at the end of a long line", "a.txt", long + "\n", []string{"end"}, 40, 10},
		{"tabs", "a.txt", tabs + "x\n" + tabs + "y\n", nil, 40, 10},
		{"Hindi and emoji", "a.txt", strings.Repeat("नमस्ते 👋 ", 10) + "\n", nil, 40, 10},
		{"escape codes in a log file", "a.log", strings.Repeat("\x1b[31mred\x1b[0m\r", 10) + "\n", nil, 40, 10},
		{"long file name", strings.Repeat("n", 60) + ".txt", "one\n", nil, 40, 10},
		{"more lines than rows", "a.txt", strings.Repeat("line\n", 50), []string{"pgdown", "down"}, 40, 10},
		{"narrow window", "a.txt", "one\n", nil, 12, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := openFile(t, tt.file, text(tt.content), tt.width, tt.height)
			m = press(m, tt.keys...)
			view := m.View()
			rows := strings.Split(view.Content, "\n")

			if len(rows) != tt.height {
				t.Errorf("got %d rows, want %d", len(rows), tt.height)
			}
			for i, row := range rows {
				if w := lipgloss.Width(row); w > tt.width {
					t.Errorf("row %d is %d columns wide, the window is %d", i, w, tt.width)
				}
				if strings.ContainsAny(ansi.Strip(row), "\t\r\x1b") {
					t.Errorf("row %d sends a control character the terminal would act on: %q", i, ansi.Strip(row))
				}
			}
			if c := view.Cursor; c == nil || c.X < 0 || c.X >= tt.width || c.Y < 0 || c.Y >= tt.height-2 {
				t.Errorf("cursor off the text area: %+v", view.Cursor)
			}
		})
	}
}

// A new Go file, typed like a person would: Enter indents, } steps back, Tab is a tab.
func TestTypingGo(t *testing.T) {
	m, path := openFile(t, "main.go", nil, 80, 20)
	m = press(m, "func main() {", "enter", "if ok {", "enter", "println(1)", "enter", "}", "enter", "}", "ctrl+s")

	want := "func main() {\n\tif ok {\n\t\tprintln(1)\n\t}\n}"
	if got := saved(t, path); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
}

// Enter between {} (typed with the cursor moved back inside) opens the block.
func TestEnterBetweenBraces(t *testing.T) {
	m, path := openFile(t, "main.go", nil, 80, 20)
	m = press(m, "func f() {}", "left", "enter", "return", "ctrl+s")

	if got, want := saved(t, path), "func f() {\n\treturn\n}"; got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
}

// A new YAML file: 2 spaces, deeper after "key:" and "run: |", never a tab.
func TestTypingYAML(t *testing.T) {
	m, path := openFile(t, "ci.yml", nil, 200, 20)
	m = press(m, "jobs:", "enter", "build:", "enter", "steps:", "enter", "- run: |", "enter", "go test", "enter",
		"backspace", "backspace", "- tab:", "tab", "x", "ctrl+s")

	// After "go test" + Enter the new line has 8 spaces; two Backspaces go back two levels to 4.
	want := "jobs:\n  build:\n    steps:\n      - run: |\n        go test\n    - tab:  x"
	if got := saved(t, path); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(statusBar(m), "Spaces: 2") {
		t.Errorf("status bar: %q", statusBar(m))
	}
}

// A new JSON file: 2 spaces, and ] and } step back to line up with their opening line.
func TestTypingJSON(t *testing.T) {
	m, path := openFile(t, "a.json", nil, 80, 20)
	m = press(m, "{", "enter", `"a": [`, "enter", "1,", "enter", "2", "enter", "]", "enter", "}", "ctrl+s")

	want := "{\n  \"a\": [\n    1,\n    2\n  ]\n}"
	if got := saved(t, path); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
}

// An existing file keeps its own style: 4 spaces here, and CRLF line endings.
func TestEditingKeepsTheFilesStyle(t *testing.T) {
	m, path := openFile(t, "app.py", text("def f():\r\n    return 1\r\n"), 200, 20)
	m = press(m, "down", "end", "enter", "x = 2", "enter", "backspace", "y", "ctrl+s")

	want := "def f():\r\n    return 1\r\n    x = 2\r\ny\r\n"
	if got := saved(t, path); got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
	if bar := statusBar(m); !strings.Contains(bar, "Spaces: 4") || !strings.Contains(bar, "CRLF") {
		t.Errorf("status bar: %q", bar)
	}
}

// Up and Down keep the screen column you were at, through tabs and a short line.
func TestUpDownKeepTheColumn(t *testing.T) {
	// "\tabcdef": d is at screen column 7 (the tab takes 4). "    abcdef": d is at 7 too.
	m, _ := openFile(t, "a.txt", text("\tabcdef\nab\n    abcdef\n"), 80, 20)
	m = press(m, "right", "right", "right", "right") // just before d

	tests := []struct {
		key     string
		wantRow int
		wantCol int
	}{
		{"down", 1, 2}, // "ab" is short: end of the line
		{"down", 2, 7}, // back to screen column 7: d again (7 characters in, as spaces count 1 each)
		{"up", 1, 2},
		{"up", 0, 4},
	}
	for _, tt := range tests {
		m = press(m, tt.key)
		if m.cursor.Row != tt.wantRow || m.cursor.Col != tt.wantCol {
			t.Fatalf("after %s: cursor %+v, want row %d col %d", tt.key, m.cursor, tt.wantRow, tt.wantCol)
		}
	}
}

func TestHomeEnd(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("    foo\n"), 80, 20)
	for _, step := range []struct {
		key  string
		want int
	}{{"end", 7}, {"home", 4}, {"home", 0}, {"home", 4}} {
		m = press(m, step.key)
		if m.cursor.Col != step.want {
			t.Fatalf("after %s: col %d, want %d", step.key, m.cursor.Col, step.want)
		}
	}
}

// The real cursor sits exactly where the letter is drawn, for both ways a terminal
// can measure wide letters.
func TestCursorOnWideLetters(t *testing.T) {
	// 中 = 1 character, 2 columns. 👍🏽 = 2 characters, 4 columns by character or 2 by visible letter.
	content := "中👍🏽x\n"
	gutter := 3 + 1 // line numbers + a space

	m, _ := openFile(t, "a.txt", text(content), 80, 20)
	m = press(m, "end", "left") // on x: character column 3
	if got, want := m.View().Cursor.X, gutter+2+4; got != want {
		t.Errorf("measured by character: cursor x %d, want %d", got, want)
	}

	m = send(m, tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeSet})
	if got, want := m.View().Cursor.X, gutter+2+2; got != want {
		t.Errorf("measured by visible letter: cursor x %d, want %d", got, want)
	}
}

// Moving down past the bottom scrolls, and the line numbers and cursor follow.
func TestScrolling(t *testing.T) {
	var lines strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&lines, "line %d\n", i)
	}
	m, _ := openFile(t, "a.txt", text(lines.String()), 40, 10) // 8 rows of text

	for range 20 {
		m = press(m, "down")
	}
	view := m.View()
	rows := strings.Split(ansi.Strip(view.Content), "\n")
	if !strings.HasPrefix(rows[0], " 14 line 14") || !strings.HasPrefix(rows[7], " 21 line 21") {
		t.Errorf("visible lines: first %q, last %q", rows[0], rows[7])
	}
	if view.Cursor.Y != 7 {
		t.Errorf("cursor row on screen: %d, want 7 (the last text row)", view.Cursor.Y)
	}

	m = press(m, "pgup")
	if m.cursor.Row != 12 || m.top != 5 {
		t.Errorf("after Page Up: cursor row %d, top %d; want 12 and 5", m.cursor.Row, m.top)
	}
}

// A paste keeps its line breaks as new lines, whatever kind the paste used.
func TestPaste(t *testing.T) {
	m, path := openFile(t, "a.txt", text("[]\n"), 80, 20)
	m = press(m, "right")
	m = send(m, tea.PasteMsg{Content: "1,\r\n2"})
	m = press(m, "ctrl+s")

	if got, want := saved(t, path), "[1,\n2]\n"; got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
}

// A missing file opens empty and says "New file". Nothing is created until Ctrl+S.
func TestOpenMissingFile(t *testing.T) {
	m, path := openFile(t, "new.txt", nil, 200, 10)
	if !strings.Contains(statusBar(m), "New file") {
		t.Errorf("status bar: %q", statusBar(m))
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("opening created the file")
	}

	m = press(m, "ctrl+s")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Ctrl+S didn't create the file: %v", err)
	}
	if !strings.Contains(statusBar(m), "Saved") {
		t.Errorf("status bar: %q", statusBar(m))
	}
}

func TestOpenFolderFails(t *testing.T) {
	if _, err := InitialModel(t.TempDir()); err == nil {
		t.Fatal("got no error, want one for a folder")
	}
}

// Ctrl+S through the whole app: CRLF, tabs and no final newline come back exactly.
func TestCtrlSKeepsFileExact(t *testing.T) {
	content := "package main\r\n\r\nfunc main() {\r\n\tprintln(1)\r\n}"
	m, path := openFile(t, "main.go", text(content), 200, 10)
	m = press(m, "ctrl+s")

	if got := saved(t, path); got != content {
		t.Errorf("file changed:\n got  %q\n want %q", got, content)
	}
	if !strings.Contains(statusBar(m), "Saved") {
		t.Errorf("status bar: %q", statusBar(m))
	}
}

// A failed save must be shown, not swallowed.
func TestCtrlSOnReadOnlyFileShowsError(t *testing.T) {
	m, path := openFile(t, "locked.txt", text("original\n"), 200, 10)
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) }) // so the test folder can be deleted

	m = press(m, "ctrl+s")
	if !strings.Contains(statusBar(m), "Save failed") {
		t.Errorf("status bar: %q", statusBar(m))
	}
}

// ● shows unsaved changes; quitting with changes asks first.
func TestQuitAsksAboutUnsavedChanges(t *testing.T) {
	quits := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}

	m, path := openFile(t, "a.txt", text("hello\n"), 200, 10)
	if next, cmd := m.Update(keyNames["ctrl+q"]); !quits(cmd) {
		t.Fatal("no changes: Ctrl+Q should quit at once")
	} else {
		m = next.(Model)
	}

	m = press(m, "X")
	if !strings.Contains(statusBar(m), "●") {
		t.Errorf("no ● after typing: %q", statusBar(m))
	}

	next, cmd := m.Update(keyNames["ctrl+q"])
	m = next.(Model)
	if quits(cmd) || !strings.Contains(statusBar(m), "Save changes?") {
		t.Fatalf("Ctrl+Q with changes should ask first; status %q", statusBar(m))
	}

	m = press(m, "esc")
	if m.quitting || strings.Contains(statusBar(m), "Save changes?") {
		t.Fatal("Esc should cancel the question")
	}

	m = press(m, "ctrl+q")
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"}); !quits(cmd) {
		t.Error("n should quit without saving")
	}
	if got := saved(t, path); got != "hello\n" {
		t.Errorf("n saved the file anyway: %q", got)
	}

	next, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if !quits(cmd) || saved(t, path) != "Xhello\n" {
		t.Errorf("y should save and quit; file %q", saved(t, path))
	}
	if strings.Contains(statusBar(next.(Model)), "●") {
		t.Error("● still showing after saving")
	}
}
