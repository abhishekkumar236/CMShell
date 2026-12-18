package terminal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/config"
	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/charmbracelet/x/ansi"
)

// fakeClipboard stands in for the system clipboard, so tests never touch yours.
type fakeClipboard struct{ text string }

func (f *fakeClipboard) Read() (string, error)   { return f.text, nil }
func (f *fakeClipboard) Write(text string) error { f.text = text; return nil }

// start opens the app like main.go does, in a window of the given size.
func start(t *testing.T, cfg config.Config, files []string, folder string, width, height int) *Model {
	t.Helper()
	m, err := New(cfg, files, folder)
	if err != nil {
		t.Fatal(err)
	}
	m.clip = &fakeClipboard{}
	return send(m, tea.WindowSizeMsg{Width: width, Height: height})
}

// openFile writes content to name in a temp folder (unless content is nil) and opens it.
func openFile(t *testing.T, name string, content *string, width, height int) (*Model, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if content != nil {
		if err := os.WriteFile(path, []byte(*content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return start(t, config.Default(), []string{path}, "", width, height), path
}

func text(s string) *string { return &s }

func send(m *Model, msg tea.Msg) *Model {
	next, _ := m.Update(msg)
	return next.(*Model)
}

// namedKeys are the keys that are not typed letters.
var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	"esc": tea.KeyEscape, "space": tea.KeySpace,
	"f1": tea.KeyF1, "f2": tea.KeyF2, "f3": tea.KeyF3, "f5": tea.KeyF5,
}

// key turns a name like "ctrl+shift+s" or "down" into the key message Bubble Tea sends.
// ok is false for text to type.
func key(name string) (tea.KeyPressMsg, bool) {
	parts := strings.Split(name, "+")
	var mod tea.KeyMod
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "ctrl":
			mod |= tea.ModCtrl
		case "alt":
			mod |= tea.ModAlt
		case "shift":
			mod |= tea.ModShift
		default:
			return tea.KeyPressMsg{}, false
		}
	}
	last := parts[len(parts)-1]
	if code, ok := namedKeys[last]; ok {
		return tea.KeyPressMsg{Code: code, Mod: mod}, true
	}
	if mod != 0 && len([]rune(last)) == 1 {
		return tea.KeyPressMsg{Code: []rune(last)[0], Mod: mod}, true
	}
	return tea.KeyPressMsg{}, false
}

// press sends keys: a key name ("enter", "ctrl+s") is that key, anything else is typed.
func press(m *Model, keys ...string) *Model {
	for _, k := range keys {
		if msg, ok := key(k); ok {
			m = send(m, msg)
			continue
		}
		for _, r := range k {
			m = send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return m
}

// pressCmd presses one key and returns the command Update gave back.
func pressCmd(m *Model, name string) tea.Cmd {
	msg, ok := key(name)
	if !ok {
		msg = tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func saved(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func screenRows(m *Model) []string { return strings.Split(ansi.Strip(m.View().Content), "\n") }

// statusBar returns the status bar text without colours.
func statusBar(m *Model) string { r := screenRows(m); return r[len(r)-2] }

// bottomBar is the last row: hints, a question, a prompt or the Find bar.
func bottomBar(m *Model) string { r := screenRows(m); return r[len(r)-1] }

func cursorOf(m *Model) editor.Pos { return m.doc().Cursor }

func docText(m *Model) string { return string(m.buf().Bytes()) }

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
		{"word wrap", "a.txt", long + "\n" + long, []string{"alt+z", "down", "end"}, 40, 10},
		{"Go code in colour", "main.go", "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n", []string{"down", "down"}, 40, 10},
		{"Find bar open", "a.txt", "one\n", []string{"ctrl+h", "on"}, 40, 10},
		{"command palette open", "a.txt", "one\n", []string{"f1"}, 40, 10},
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
				// Measured the way the model measures (the terminal's way, see ModeReportMsg).
				if w := m.ms.method.StringWidth(row); w != tt.width {
					t.Errorf("row %d is %d columns wide, the window is %d", i, w, tt.width)
				}
				if strings.ContainsAny(ansi.Strip(row), "\t\r\x1b") {
					t.Errorf("row %d sends a control character the terminal would act on: %q", i, ansi.Strip(row))
				}
			}
			if c := view.Cursor; c == nil || c.X < 0 || c.X >= tt.width || c.Y < 0 || c.Y >= tt.height {
				t.Errorf("cursor off the screen: %+v", view.Cursor)
			}
		})
	}
}

// A new Go file, typed like a person would: Enter indents, } steps back, Tab is a tab.
func TestTypingGo(t *testing.T) {
	m, path := openFile(t, "main.go", nil, 80, 20)
	press(m, "func main() {", "enter", "if ok {", "enter", "println(1)", "enter", "}", "enter", "}", "ctrl+s")

	want := "func main() {\n\tif ok {\n\t\tprintln(1)\n\t}\n}"
	if got := saved(t, path); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
}

// Enter between {} (typed with the cursor moved back inside) opens the block.
func TestEnterBetweenBraces(t *testing.T) {
	m, path := openFile(t, "main.go", nil, 80, 20)
	press(m, "func f() {}", "left", "enter", "return", "ctrl+s")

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
	if !strings.Contains(statusBar(m), "Spaces: 2") || !strings.Contains(statusBar(m), "YAML") {
		t.Errorf("status bar: %q", statusBar(m))
	}
}

// A new JSON file: 2 spaces, and ] and } step back to line up with their opening line.
func TestTypingJSON(t *testing.T) {
	m, path := openFile(t, "a.json", nil, 80, 20)
	press(m, "{", "enter", `"a": [`, "enter", "1,", "enter", "2", "enter", "]", "enter", "}", "ctrl+s")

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
		if c := cursorOf(m); c.Row != tt.wantRow || c.Col != tt.wantCol {
			t.Fatalf("after %s: cursor %+v, want row %d col %d", tt.key, c, tt.wantRow, tt.wantCol)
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
		if cursorOf(m).Col != step.want {
			t.Fatalf("after %s: col %d, want %d", step.key, cursorOf(m).Col, step.want)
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
	m, _ := openFile(t, "a.txt", text(lines.String()), 40, 10) // tab bar + 7 rows of text + 2 bars

	for range 20 {
		m = press(m, "down")
	}
	view := m.View()
	rows := screenRows(m)
	if !strings.HasPrefix(rows[1], " 15 line 15") || !strings.HasPrefix(rows[7], " 21 line 21") {
		t.Errorf("visible lines: first %q, last %q", rows[1], rows[7])
	}
	if view.Cursor.Y != 7 {
		t.Errorf("cursor row on screen: %d, want 7 (the last text row)", view.Cursor.Y)
	}

	m = press(m, "pgup")
	if cursorOf(m).Row != 13 || m.cur().top != 7 {
		t.Errorf("after Page Up: cursor row %d, top %d; want 13 and 7", cursorOf(m).Row, m.cur().top)
	}
}

// A paste keeps its line breaks as new lines, whatever kind the paste used.
func TestPaste(t *testing.T) {
	m, path := openFile(t, "a.txt", text("[]\n"), 80, 20)
	m = press(m, "right")
	m = send(m, tea.PasteMsg{Content: "1,\r\n2"})
	press(m, "ctrl+s")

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

func TestOpenFolderAsFileFails(t *testing.T) {
	if _, err := New(config.Default(), []string{t.TempDir()}, ""); err == nil {
		t.Fatal("got no error, want one for a folder given as a file")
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
	m, path := openFile(t, "a.txt", text("hello\n"), 200, 10)
	if !quits(pressCmd(m, "ctrl+q")) {
		t.Fatal("no changes: Ctrl+Q should quit at once")
	}

	m = press(m, "X")
	if !strings.Contains(screenRows(m)[0], "●") {
		t.Errorf("no ● on the tab after typing: %q", screenRows(m)[0])
	}

	if quits(pressCmd(m, "ctrl+q")) || !strings.Contains(bottomBar(m), "Save changes to a.txt?") {
		t.Fatalf("Ctrl+Q with changes should ask first; bottom row %q", bottomBar(m))
	}

	m = press(m, "esc")
	if m.confirm != nil || strings.Contains(bottomBar(m), "Save changes?") {
		t.Fatal("Esc should cancel the question")
	}

	m = press(m, "ctrl+q")
	if !quits(pressCmd(m, "n")) {
		t.Error("n should quit without saving")
	}
	if got := saved(t, path); got != "hello\n" {
		t.Errorf("n saved the file anyway: %q", got)
	}

	m = press(m, "ctrl+q")
	if cmd := pressCmd(m, "y"); !quits(cmd) || saved(t, path) != "Xhello\n" {
		t.Errorf("y should save and quit; file %q", saved(t, path))
	}
	if strings.Contains(screenRows(m)[0], "●") {
		t.Error("● still showing after saving")
	}
}

// --- Milestone 2 ---

func TestUndoRedoAndCleanAgain(t *testing.T) {
	m, path := openFile(t, "a.txt", text("hello\n"), 80, 10)
	m = press(m, "end", " world", "ctrl+z")
	if got := docText(m); got != "hello \n" {
		t.Errorf("after one undo: %q (one word per step)", got)
	}
	m = press(m, "ctrl+z")
	if got := docText(m); got != "hello\n" || strings.Contains(screenRows(m)[0], "●") {
		t.Errorf("back to the saved text: %q, tab %q", got, screenRows(m)[0])
	}
	m = press(m, "ctrl+y", "ctrl+shift+z", "ctrl+s")
	if got := saved(t, path); got != "hello world\n" {
		t.Errorf("after redo twice: %q", got)
	}
	m = press(m, "ctrl+y")
	if !strings.Contains(statusBar(m), "Nothing to redo") {
		t.Errorf("status: %q", statusBar(m))
	}
}

func TestSelectWithShiftAndType(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("hello world\nnext\n"), 80, 10)
	m = press(m, "ctrl+right", "right", "shift+end")
	if !strings.Contains(statusBar(m), "(5 selected)") {
		t.Errorf("status: %q", statusBar(m))
	}
	m = press(m, "you")
	if got := docText(m); got != "hello you\nnext\n" {
		t.Errorf("typing over a selection: %q", got)
	}
	m = press(m, "home", "shift+down", "shift+down")
	if !strings.Contains(statusBar(m), "(3 lines selected)") {
		t.Errorf("status: %q", statusBar(m))
	}
	m = press(m, "ctrl+a", "backspace")
	if got := docText(m); got != "" {
		t.Errorf("select all + backspace: %q", got)
	}
}

func TestCopyCutPasteKeys(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("one\r\ntwo\r\n"), 80, 10)
	clip := m.clip.(*fakeClipboard)

	m = press(m, "ctrl+c") // nothing selected: the whole line
	if clip.text != "one\r\n" {
		t.Errorf("system clipboard got %q (the file's own line ending expected)", clip.text)
	}
	m = press(m, "down", "right", "ctrl+v") // a whole line goes above the cursor's line, wherever the cursor is
	if got := docText(m); got != "one\r\none\r\ntwo\r\n" {
		t.Errorf("after pasting a line: %q", got)
	}
	if got := cursorOf(m); got != (editor.Pos{Row: 2, Col: 1}) {
		t.Errorf("the cursor stays in its column: %v", got)
	}
	m = press(m, "ctrl+home", "shift+right", "shift+right", "ctrl+x")
	if got := docText(m); got != "e\r\none\r\ntwo\r\n" || clip.text != "on" {
		t.Errorf("after cut: %q, clipboard %q", got, clip.text)
	}
	clip.text = "from another program"
	m = press(m, "ctrl+v")
	if got := docText(m); !strings.HasPrefix(got, "from another programe") {
		t.Errorf("paste from the system clipboard: %q", got)
	}
}

func TestFindAndReplace(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("cat dog\nCat\ncat\n"), 80, 10)
	m = press(m, "ctrl+f", "cat")
	if got := cursorOf(m); got != (editor.Pos{Row: 0, Col: 3}) || m.doc().SelectedText() != "cat" {
		t.Errorf("find as you type: cursor %v, selected %q", got, m.doc().SelectedText())
	}
	if !strings.Contains(statusBar(m), "3 matches") {
		t.Errorf("status: %q", statusBar(m))
	}
	m = press(m, "enter")
	if got := cursorOf(m); got.Row != 1 {
		t.Errorf("Enter goes to the next match: %v", got)
	}
	m = press(m, "alt+c") // case-sensitive: "Cat" no longer counts
	if !strings.Contains(statusBar(m), "2 matches") {
		t.Errorf("status after Alt+C: %q", statusBar(m))
	}
	m = press(m, "esc", "f3")
	if m.find != nil || cursorOf(m).Row == 1 {
		t.Errorf("F3 after closing: find bar %v, cursor %v", m.find, cursorOf(m))
	}

	m = press(m, "ctrl+h", "tab", "bird", "alt+a")
	if got := docText(m); got != "bird dog\nbird\nbird\n" {
		t.Errorf("replace all: %q", got)
	}
	m = press(m, "esc", "ctrl+z")
	if got := docText(m); got != "cat dog\nCat\ncat\n" {
		t.Errorf("one undo takes back Replace All: %q", got)
	}
}

func TestReplaceOneAtATime(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("a a a"), 80, 10)
	m = press(m, "ctrl+h", "a", "tab", "b", "enter")
	if got := docText(m); got != "b a a" {
		t.Errorf("first replace: %q", got)
	}
	m = press(m, "enter")
	if got := docText(m); got != "b b a" {
		t.Errorf("second replace: %q", got)
	}
}

func TestGoToLine(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("1\n2\n3\nabcdef\n5\n"), 80, 10)
	m = press(m, "ctrl+g", "4:3", "enter")
	if got := cursorOf(m); got != (editor.Pos{Row: 3, Col: 2}) {
		t.Errorf("cursor %v", got)
	}
	m = press(m, "ctrl+g", "99", "enter") // past the end: the last line
	if got := cursorOf(m); got.Row != 5 {
		t.Errorf("cursor %v", got)
	}
	m = press(m, "ctrl+g", "x", "enter")
	if !strings.Contains(statusBar(m), "not a line number") {
		t.Errorf("status: %q", statusBar(m))
	}
}

func TestTabsOpenSwitchClose(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	os.WriteFile(a, []byte("A"), 0o644)
	os.WriteFile(b, []byte("B"), 0o644)
	m := start(t, config.Default(), []string{a}, "", 80, 10)

	m = press(m, "ctrl+o", "ctrl+backspace", b, "enter")
	if len(m.tabs) != 2 || m.doc().Name() != "b.txt" {
		t.Fatalf("after Ctrl+O: %d tabs, active %q", len(m.tabs), m.doc().Name())
	}
	if tabs := screenRows(m)[0]; !strings.Contains(tabs, "a.txt") || !strings.Contains(tabs, "b.txt") {
		t.Errorf("tab bar: %q", tabs)
	}
	m = press(m, "ctrl+pgdown")
	if m.doc().Name() != "a.txt" {
		t.Errorf("Ctrl+PgDn should go around to a.txt, got %q", m.doc().Name())
	}
	m = press(m, "ctrl+o", "ctrl+backspace", b, "enter") // already open: no second tab
	if len(m.tabs) != 2 {
		t.Errorf("opening an open file made %d tabs", len(m.tabs))
	}

	m = press(m, "X", "ctrl+w")
	if !strings.Contains(bottomBar(m), "Save changes to b.txt?") {
		t.Fatalf("closing a changed tab should ask: %q", bottomBar(m))
	}
	m = press(m, "n")
	if len(m.tabs) != 1 || saved(t, b) != "B" {
		t.Errorf("n closes without saving: %d tabs, b.txt %q", len(m.tabs), saved(t, b))
	}
	m = press(m, "ctrl+w", "ctrl+w")
	if len(m.tabs) != 1 || m.doc().Name() != "Untitled" {
		t.Errorf("closing the last tab leaves an Untitled one, got %q", m.doc().Name())
	}
}

func TestQuitSavesAllFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	m := start(t, config.Default(), []string{a, b}, "", 80, 10)
	m = press(m, "A", "ctrl+pgdown", "B", "ctrl+q") // the first tab is a.txt
	if !strings.Contains(bottomBar(m), "2 files have unsaved changes") {
		t.Fatalf("bottom row: %q", bottomBar(m))
	}
	if !quits(pressCmd(m, "y")) {
		t.Fatal("y should save both and quit")
	}
	if saved(t, a) != "A" || saved(t, b) != "B" {
		t.Errorf("a.txt %q, b.txt %q", saved(t, a), saved(t, b))
	}
}

// Without a file name, Ctrl+S asks for one; an existing file is only replaced after a yes.
func TestUntitledAndSaveAs(t *testing.T) {
	dir := t.TempDir()
	m := start(t, config.Default(), nil, "", 80, 10)
	if m.doc().Name() != "Untitled" {
		t.Fatalf("name %q", m.doc().Name())
	}
	target := filepath.Join(dir, "notes.md")
	m = press(m, "# hi", "ctrl+s")
	if !strings.Contains(bottomBar(m), "Save as:") {
		t.Fatalf("Ctrl+S on Untitled should ask for a name: %q", bottomBar(m))
	}
	m = press(m, "ctrl+backspace", target, "enter")
	if got := saved(t, target); got != "# hi" || m.doc().Name() != "notes.md" {
		t.Errorf("saved %q as %q", got, m.doc().Name())
	}
	if !strings.Contains(statusBar(m), "markdown") { // Chroma's name for it
		t.Errorf("the language should follow the new name: %q", statusBar(m))
	}

	other := filepath.Join(dir, "other.md")
	os.WriteFile(other, []byte("keep"), 0o644)
	m = press(m, "ctrl+shift+s", "ctrl+backspace", other, "enter")
	if !strings.Contains(bottomBar(m), "already exists") {
		t.Fatalf("bottom row: %q", bottomBar(m))
	}
	m = press(m, "n")
	if saved(t, other) != "keep" {
		t.Error("n replaced the file")
	}
	press(m, "ctrl+shift+s", "ctrl+backspace", other, "enter", "y")
	if saved(t, other) != "# hi" {
		t.Error("y didn't replace the file")
	}
}

func TestSaveAsksWhenFileChangedOnDisk(t *testing.T) {
	m, path := openFile(t, "a.txt", text("mine"), 80, 10)
	os.WriteFile(path, []byte("someone else's longer text"), 0o644)
	m = press(m, "X", "ctrl+s")
	if !strings.Contains(bottomBar(m), "changed by another program") {
		t.Fatalf("bottom row: %q", bottomBar(m))
	}
	m = press(m, "esc")
	if saved(t, path) != "someone else's longer text" {
		t.Fatal("Esc still saved")
	}
	press(m, "ctrl+s", "y")
	if saved(t, path) != "Xmine" {
		t.Errorf("y should overwrite: %q", saved(t, path))
	}
}

func TestWordMovesAndDeletes(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("foo.bar baz"), 80, 10)
	m = press(m, "ctrl+right", "ctrl+right", "ctrl+shift+right")
	if got := m.doc().SelectedText(); got != "bar" {
		t.Errorf("selected %q", got)
	}
	m = press(m, "end", "ctrl+backspace")
	if got := docText(m); got != "foo.bar " {
		t.Errorf("Ctrl+Backspace: %q", got)
	}
}

func TestTabIndentsSelectedLinesThroughKeys(t *testing.T) {
	m, _ := openFile(t, "a.py", text("a\nb\nc\n"), 80, 10)
	m = press(m, "shift+down", "shift+down", "tab")
	if got := docText(m); got != "    a\n    b\nc\n" {
		t.Errorf("Tab: %q", got)
	}
	m = press(m, "shift+tab")
	if got := docText(m); got != "a\nb\nc\n" {
		t.Errorf("Shift+Tab: %q", got)
	}
}

// --- Milestone 3 ---

func TestWordWrap(t *testing.T) {
	// 40 columns - 3 line numbers - 1 space = 36 for text.
	long := strings.Repeat("word ", 20) // 100 columns: 3 rows when wrapped
	m, _ := openFile(t, "a.txt", text(long+"\nnext"), 40, 10)
	m = press(m, "alt+z")
	rows := screenRows(m)
	if !strings.HasPrefix(rows[1], "  1 word") || !strings.HasPrefix(rows[2], "    word") || !strings.HasPrefix(rows[4], "  2 next") {
		t.Fatalf("wrapped rows:\n%s", strings.Join(rows[1:5], "\n"))
	}
	if !strings.Contains(statusBar(m), "Wrap") {
		t.Errorf("status: %q", statusBar(m))
	}
	m = press(m, "right", "right", "down") // Down moves one screen row, inside the same line
	if c := cursorOf(m); c.Row != 0 || c.Col != 37 {
		t.Errorf("Down inside a wrapped line: %v", c)
	}
	if y := m.View().Cursor.Y; y != 2 {
		t.Errorf("cursor screen row %d, want 2", y)
	}
	m = press(m, "down", "down")
	if c := cursorOf(m); c.Row != 1 {
		t.Errorf("third Down reaches the next line: %v", c)
	}
}

func TestSyntaxColoursAndBrackets(t *testing.T) {
	m, _ := openFile(t, "main.go", text("package main\n\nfunc f(a int) {}\n"), 80, 10)
	if !strings.Contains(statusBar(m), "Go") {
		t.Errorf("status: %q", statusBar(m))
	}
	plainRow := cell{fg: m.theme.Text, bg: m.theme.ActiveLineBg}.sgr() + "package"
	if strings.Contains(m.View().Content, plainRow) {
		t.Error("the keyword 'package' is drawn in the plain text colour")
	}

	if strings.Contains(m.View().Content, colourCode(m.theme.BracketBg)) {
		t.Error("a bracket is highlighted while the cursor is not at one")
	}
	m = press(m, "down", "down", "ctrl+right", "ctrl+right") // just before "("
	if n := strings.Count(m.View().Content, colourCode(m.theme.BracketBg)); n != 2 {
		t.Errorf("%d brackets highlighted, want ( and its partner )", n)
	}

	off := config.Default()
	off.SyntaxColors = false
	m2 := start(t, off, []string{filepath.Join(t.TempDir(), "x.go")}, "", 80, 10)
	if m2.cur().hl.language() != "" {
		t.Error("syntaxColors false should switch colours off")
	}
}

// colourCode is the part of an escape code that sets a background colour.
func colourCode(hex string) string {
	c := cell{bg: hex}.sgr()
	return c[strings.Index(c, "48"):strings.LastIndex(c, "m")]
}

// The status bar names the file's language; "" shows nothing.
func TestLanguageName(t *testing.T) {
	tests := []struct{ file, want string }{
		{"main.go", "Go"},
		{"go.mod", ""}, // Chroma calls every *.mod file AMPL; go.mod is a Go module file
		{"go.sum", ""},
		{"model.mod", "AMPL"}, // other .mod files really can be AMPL: left to Chroma
		{"notes.txt", ""},
	}
	for _, tt := range tests {
		if got := newHighlighter(tt.file, "catppuccin-mocha", true).language(); got != tt.want {
			t.Errorf("%s: language %q, want %q", tt.file, got, tt.want)
		}
	}
}

func TestCommandPalette(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("x"), 80, 12)
	m = press(m, "f1")
	if rows := screenRows(m); !strings.Contains(rows[1], "Command:") || !strings.Contains(strings.Join(rows, "\n"), "File: Save") {
		t.Fatalf("palette:\n%s", strings.Join(rows, "\n"))
	}
	m = press(m, "word wr", "enter")
	if !m.wrap || m.picker != nil {
		t.Errorf("choosing Toggle Word Wrap: wrap %v, palette open %v", m.wrap, m.picker != nil)
	}
	m = press(m, "ctrl+shift+p", "zzzz")
	if !strings.Contains(strings.Join(screenRows(m), "\n"), "No matches") {
		t.Error("an unknown filter should say No matches")
	}
	m = press(m, "esc")
	if m.picker != nil {
		t.Error("Esc should close the palette")
	}
}

func TestSettingsKeysAndProblems(t *testing.T) {
	cfg := config.Default()
	cfg.Keys = map[string]string{"f5": "save", "ctrl+s": "none", "f6": "noSuchCommand"}
	path := filepath.Join(t.TempDir(), "a.txt")
	m := start(t, cfg, []string{path}, "", 120, 10)
	if !strings.Contains(statusBar(m), `unknown command "noSuchCommand" for f6`) {
		t.Errorf("status: %q", statusBar(m))
	}
	m = press(m, "x", "ctrl+s")
	if _, err := os.Stat(path); err == nil {
		t.Error(`"ctrl+s": "none" should switch Ctrl+S off`)
	}
	press(m, "f5")
	if saved(t, path) != "x" {
		t.Error("F5 should save")
	}
}

func TestThemeFromConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Theme = "light"
	m := start(t, cfg, nil, "", 40, 6)
	want := cell{fg: m.theme.Text, bg: themes["light"].Bg}.sgr()
	if !strings.Contains(m.View().Content, want) {
		t.Error("light theme colours not used")
	}
}

func TestExplorer(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "src"), 0o755)
	os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# hi\n"), 0o644)
	os.Mkdir(filepath.Join(dir, ".git"), 0o755)

	m := start(t, config.Default(), nil, dir, 100, 12)
	rows := screenRows(m)
	if !strings.Contains(rows[1], "▸ src") || !strings.Contains(rows[2], "README.md") || strings.Contains(strings.Join(rows, ""), ".git") {
		t.Fatalf("tree (folders first, .git hidden):\n%s", strings.Join(rows[:4], "\n"))
	}
	if m.View().Cursor != nil {
		t.Error("no text cursor while the explorer has the focus")
	}

	m = press(m, "enter", "down", "enter") // open src, then main.go
	if m.doc().Name() != "main.go" || m.focus != focusEditor {
		t.Fatalf("opened %q, focus %v", m.doc().Name(), m.focus)
	}

	m = press(m, "ctrl+b", "n", "util.go", "enter") // new file inside src
	if _, err := os.Stat(filepath.Join(dir, "src", "util.go")); err != nil || m.doc().Name() != "util.go" {
		t.Fatalf("new file: %v, tab %q", err, m.doc().Name())
	}

	m = press(m, "ctrl+b", "up", "r", "ctrl+backspace", "app.go", "enter") // rename main.go
	if _, err := os.Stat(filepath.Join(dir, "src", "app.go")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	found := false
	for _, tb := range m.tabs {
		found = found || tb.doc.Name() == "app.go"
	}
	if !found {
		t.Error("the open tab should follow the renamed file")
	}

	m = press(m, "home", "d")
	if !strings.Contains(bottomBar(m), "Delete src?") {
		t.Fatalf("bottom row: %q", bottomBar(m))
	}
	m = press(m, "y")
	if _, err := os.Stat(filepath.Join(dir, "src")); err != nil || !strings.Contains(statusBar(m), "not empty") {
		t.Errorf("a folder with files must not be deleted: %v, status %q", err, statusBar(m))
	}
	m = press(m, "end", "d", "y") // README.md
	if _, err := os.Stat(filepath.Join(dir, "README.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("README.md should be gone: %v", err)
	}
	m = press(m, "ctrl+b")
	if m.sidebar {
		t.Error("Ctrl+B with the explorer focused should hide it")
	}
}

func TestSearchInFolder(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("nothing\nthe Needle here\n"), 0o644)
	os.Mkdir(filepath.Join(dir, "node_modules"), 0o755)
	os.WriteFile(filepath.Join(dir, "node_modules", "x.js"), []byte("needle"), 0o644)
	os.WriteFile(filepath.Join(dir, "bin.dat"), []byte("needle\x00"), 0o644)

	m := start(t, config.Default(), nil, dir, 100, 12)
	m = press(m, "esc", "ctrl+shift+f", "needle")
	cmd := pressCmd(m, "enter")
	if cmd == nil {
		t.Fatal("no search started")
	}
	m = send(m, cmd()) // run the background search here and hand its result to Update
	if m.picker == nil || len(m.picker.all) != 1 {
		t.Fatalf("results: %+v (node_modules and binary files are skipped)", m.picker)
	}
	if !strings.Contains(m.picker.all[0].label, "a.txt:2") {
		t.Errorf("result %q", m.picker.all[0].label)
	}
	m = press(m, "enter")
	if m.doc().Name() != "a.txt" || m.doc().SelectedText() != "Needle" {
		t.Errorf("opened %q, selected %q", m.doc().Name(), m.doc().SelectedText())
	}
}

func TestOpenSettingsStartsWithDefaults(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())         // Windows
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // Linux
	m := start(t, config.Default(), nil, "", 100, 12)
	m = press(m, "f1", "settings", "enter")
	if m.doc().Name() != "settings.json" || !strings.Contains(docText(m), `"tabSize": 4`) {
		t.Fatalf("tab %q:\n%s", m.doc().Name(), docText(m))
	}
	path := m.doc().Path
	press(m, "ctrl+s")
	c, err := config.Load(path)
	if err != nil || c.TabSize != 4 {
		t.Errorf("the prefilled settings must load: %+v, %v", c, err)
	}
}

// Every command, run from the palette's table on a real file, must leave a screen that
// fits the window (and must not crash).
func TestEveryCommandRuns(t *testing.T) {
	for _, c := range commandList {
		if c.id == "quit" {
			continue // returns tea.Quit; tested above
		}
		t.Run(c.id, func(t *testing.T) {
			t.Setenv("APPDATA", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			m, _ := openFile(t, "main.go", text("package main\n\nfunc f() {\n\treturn\n}\n"), 60, 12)
			m = press(m, "down", "down", "end", "shift+up")
			c.run(m)
			rows := strings.Split(m.View().Content, "\n")
			if len(rows) != 12 {
				t.Errorf("%d rows after %s", len(rows), c.id)
			}
		})
	}
}

func TestUpDownAtTheEdges(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("abc\ndef"), 80, 10)
	m = press(m, "right", "up")
	if c := cursorOf(m); c != (editor.Pos{}) {
		t.Errorf("Up on the first line goes to its start: %v", c)
	}
	m = press(m, "down", "down")
	if c := cursorOf(m); c != (editor.Pos{Row: 1, Col: 3}) {
		t.Errorf("Down on the last line goes to its end: %v", c)
	}
	m = press(m, "shift+up")
	if got := m.doc().SelectedText(); got != "\ndef" {
		t.Errorf("Shift+Up selects back: %q", got)
	}
}

// The one-line boxes (prompts, Find, palette) edit like small text fields.
func TestTextBoxesEditAndPaste(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n"), 80, 10)
	m = press(m, "ctrl+g", "1x2", "left", "backspace", "home", "delete", "end", "1") // "1x2" → "12" → "2" → "21"
	if got := m.prompt.input.String(); got != "21" {
		t.Fatalf("box text %q", got)
	}
	m = press(m, "esc")
	if m.prompt != nil || cursorOf(m).Row != 0 {
		t.Error("Esc should close the prompt without moving")
	}

	m = press(m, "ctrl+g")
	m = send(m, tea.PasteMsg{Content: "11\nignored second line"})
	m = press(m, "enter")
	if got := cursorOf(m).Row; got != 10 {
		t.Errorf("pasted line number: row %d", got)
	}

	m = press(m, "ctrl+f")
	m = send(m, tea.PasteMsg{Content: "12"})
	if got := m.doc().SelectedText(); got != "12" {
		t.Errorf("a paste into Find searches: selected %q", got)
	}
	m = press(m, "esc", "f1")
	m = send(m, tea.PasteMsg{Content: "undo"})
	if len(m.picker.shown) != 1 {
		t.Errorf("a paste into the palette filters: %d shown", len(m.picker.shown))
	}
}

func TestFindPreviousGoesAround(t *testing.T) {
	m, _ := openFile(t, "a.txt", text("x\nx\nx"), 80, 10)
	m = press(m, "ctrl+f", "x", "up")
	if got := cursorOf(m).Row; got != 2 {
		t.Errorf("Up from the first match goes around to the last: row %d", got)
	}
	m = press(m, "ctrl+a", "esc", "ctrl+f", "nothing here")
	if !strings.Contains(statusBar(m), "No results") {
		t.Errorf("status: %q", statusBar(m))
	}
}

func TestCtrlBWithoutAFolderOpensTheStartFolder(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x"), 0o644)
	m, _ := openFile(t, "a.txt", text("a"), 100, 10)
	m.startDir = dir
	m = press(m, "ctrl+b")
	if !m.sidebar || m.focus != focusExplorer || !strings.Contains(screenRows(m)[1], "x.txt") {
		t.Fatalf("explorer: shown %v, focus %v", m.sidebar, m.focus)
	}
	m = press(m, "esc")
	if m.focus != focusEditor || m.View().Cursor == nil {
		t.Error("Esc should give the focus back to the text")
	}
	m = press(m, "ctrl+b") // shown but not focused: focus it
	if m.focus != focusExplorer {
		t.Error("Ctrl+B should focus the explorer")
	}
	m = press(m, "ctrl+b") // focused: hide it
	if m.sidebar {
		t.Error("Ctrl+B again should hide it")
	}
}

// Slow colouring is kept while typing and redone once after a pause.
func TestSlowColoursWaitForAPause(t *testing.T) {
	m, _ := openFile(t, "main.go", text("package main\n"), 80, 10)
	hl := m.cur().hl
	_ = m.View()
	if hl.cache == nil {
		t.Fatal("no colours")
	}
	hl.slow = true // as if colouring took 18 ms

	if cmd := pressCmd(m, "x"); cmd == nil {
		t.Fatal("a key with slow colours should start the recolour timer")
	}
	if cmd := pressCmd(m, "y"); cmd != nil {
		t.Error("only one timer at a time")
	}
	before := hl.version
	_ = m.View()
	if hl.version != before {
		t.Error("slow colours were redone at a key; they should wait for the pause")
	}

	m = send(m, recolourMsg{})
	_ = m.View()
	if hl.version != m.doc().Version() {
		t.Error("the pause should redo the colours for the current text")
	}
	if m.recolourPending {
		t.Error("the timer should be free again")
	}
}

// Renaming onto a name that is taken must be refused: os.Rename would replace that
// file on Linux and macOS without asking.
func TestRenameNeverReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("A"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("B"), 0o644)
	m := start(t, config.Default(), nil, dir, 100, 10)
	m = press(m, "r", "ctrl+backspace", "b.txt", "enter")
	if saved(t, filepath.Join(dir, "b.txt")) != "B" || !strings.Contains(statusBar(m), "already exists") {
		t.Errorf("b.txt %q, status %q", saved(t, filepath.Join(dir, "b.txt")), statusBar(m))
	}
}
