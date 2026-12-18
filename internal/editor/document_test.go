package editor

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// doc makes a document of a .txt file (4-space indentation) holding text.
func doc(text string) *Document { return NewDocument("a.txt", []byte(text), 4) }

func textOf(d *Document) string { return string(d.Buf().Bytes()) }

func wantText(t *testing.T, d *Document, want string) {
	t.Helper()
	if got := textOf(d); got != want {
		t.Errorf("text: got %q, want %q", got, want)
	}
}

func wantCursor(t *testing.T, d *Document, want Pos) {
	t.Helper()
	if d.Cursor != want {
		t.Errorf("cursor: got %+v, want %+v", d.Cursor, want)
	}
}

// typeText types each character separately, as key presses arrive.
func typeText(d *Document, s string) {
	for _, r := range s {
		d.Type(string(r))
	}
}

// Replace, then putting the removed text back, must restore the file exactly, for every
// pair of positions. This is the promise undo is built on.
func TestReplaceThenRestoreAtEveryRange(t *testing.T) {
	start := "ab\nनम👋\n\n\tx\r"
	b := NewBuffer([]byte(start))
	var all []Pos
	for row := range b.LineCount() {
		for col := range b.LineLen(row) + 1 {
			all = append(all, Pos{row, col})
		}
	}
	for i, from := range all {
		for _, to := range all[i:] {
			for _, text := range []string{"", "Z", "1\n2", "\n"} {
				removed := b.Text(from, to)
				end := b.Replace(from, to, text)
				if got := b.Text(from, end); got != text {
					t.Fatalf("Replace(%v, %v, %q): text at the result is %q", from, to, text, got)
				}
				b.Replace(from, end, removed)
				if got := string(b.Bytes()); got != start {
					t.Fatalf("Replace(%v, %v, %q) then restore: got %q", from, to, text, got)
				}
			}
		}
	}
}

func TestText(t *testing.T) {
	b := NewBuffer([]byte("ab\ncd\nef"))
	tests := []struct {
		from, to Pos
		want     string
	}{
		{Pos{0, 1}, Pos{0, 2}, "b"},
		{Pos{0, 1}, Pos{1, 1}, "b\nc"},
		{Pos{0, 0}, Pos{2, 2}, "ab\ncd\nef"},
		{Pos{1, 2}, Pos{2, 0}, "\n"},
		{Pos{1, 1}, Pos{1, 1}, ""},
	}
	for _, tt := range tests {
		if got := b.Text(tt.from, tt.to); got != tt.want {
			t.Errorf("Text(%v, %v) = %q, want %q", tt.from, tt.to, got, tt.want)
		}
	}
}

// Undo takes back one word at a time, like VS Code, and restores the cursor.
func TestUndoTypingWordByWord(t *testing.T) {
	d := doc("")
	typeText(d, "foo bar")
	d.Undo()
	wantText(t, d, "foo ")
	wantCursor(t, d, Pos{0, 4})
	d.Undo()
	wantText(t, d, "")
	wantCursor(t, d, Pos{0, 0})
	if d.Undo() {
		t.Error("Undo with nothing left returned true")
	}
	d.Redo()
	wantText(t, d, "foo ")
	d.Redo()
	wantText(t, d, "foo bar")
	wantCursor(t, d, Pos{0, 7})
	if d.Redo() {
		t.Error("Redo with nothing left returned true")
	}
}

func TestUndoStepBoundaries(t *testing.T) {
	d := doc("")
	typeText(d, "ab")
	d.MoveTo(Pos{0, 1}, false) // moving starts a new step
	typeText(d, "X")
	d.Undo()
	wantText(t, d, "ab")
	d.Undo()
	wantText(t, d, "")

	d = doc("abc")
	d.MoveTo(Pos{0, 3}, false)
	d.Backspace()
	d.Backspace() // backspaces in a row are one step
	d.Undo()
	wantText(t, d, "abc")

	d = doc("")
	typeText(d, "a")
	d.Enter() // Enter is its own step
	typeText(d, "b")
	d.Undo()
	wantText(t, d, "a\n")
	d.Undo()
	wantText(t, d, "a")
}

// A new edit after Undo throws away the redo steps, as in every editor.
func TestEditAfterUndoClearsRedo(t *testing.T) {
	d := doc("")
	typeText(d, "a")
	d.Undo()
	typeText(d, "b")
	if d.Redo() {
		t.Error("Redo after a new edit should do nothing")
	}
	wantText(t, d, "b")
}

// Every command, at every position, must be undone exactly.
func TestEveryCommandUndoesExactly(t *testing.T) {
	start := "if x {\n\tnamaste नम👋\n}\n    y"
	commands := map[string]func(*Document){
		"type":             func(d *Document) { d.Type("q") },
		"type closer":      func(d *Document) { d.Type("}") },
		"enter":            (*Document).Enter,
		"backspace":        (*Document).Backspace,
		"delete":           (*Document).Delete,
		"tab":              (*Document).Tab,
		"shift+tab":        (*Document).Outdent,
		"word delete left": (*Document).DeleteWordLeft,
		"word delete right": func(d *Document) {
			d.DeleteWordRight()
		},
		"paste": func(d *Document) { d.Paste("1\r\n2") },
		"cut":   func(d *Document) { d.Cut() },
	}
	b := NewBuffer([]byte(start))
	for name, command := range commands {
		for row := range b.LineCount() {
			for col := range b.LineLen(row) + 1 {
				d := doc(start)
				d.MoveTo(Pos{row, col}, false)
				command(d)
				d.Undo()
				if got := textOf(d); got != start {
					t.Fatalf("%s at (%d,%d), then undo: got %q", name, row, col, got)
				}
				if d.Dirty() {
					t.Fatalf("%s at (%d,%d), then undo: still dirty", name, row, col)
				}
			}
		}
	}
}

func TestDirtyFollowsSavedText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	d := NewDocument(path, nil, 4)
	if d.Dirty() {
		t.Fatal("a fresh document is dirty")
	}
	typeText(d, "ab")
	if !d.Dirty() {
		t.Fatal("typing did not make it dirty")
	}
	if err := d.Save(false); err != nil {
		t.Fatal(err)
	}
	if d.Dirty() {
		t.Fatal("dirty after saving")
	}
	typeText(d, "c") // joins the "ab" undo step, but must still count as a change
	if !d.Dirty() {
		t.Fatal("typing after a save did not make it dirty")
	}
	d.Undo() // takes back "abc": not the saved text
	if !d.Dirty() {
		t.Fatal("undo past the save point should be dirty")
	}
	d.Redo() // "abc" again: still not the saved "ab"
	if !d.Dirty() {
		t.Fatal("redo to a text that was never saved should be dirty")
	}
}

// Undo then Redo back to the saved text is clean again (the undo step for "ab" must
// carry the id of its last letter, which is what was saved).
func TestRedoBackToSavedTextIsClean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	d := NewDocument(path, nil, 4)
	typeText(d, "ab")
	if err := d.Save(false); err != nil {
		t.Fatal(err)
	}
	d.Undo()
	d.Redo()
	if d.Dirty() {
		t.Error("redo back to the saved text should be clean")
	}
}

func TestUndoBackToSavedTextIsClean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	d := NewDocument(path, nil, 4)
	typeText(d, "a")
	d.Enter()
	if err := d.Save(false); err != nil {
		t.Fatal(err)
	}
	typeText(d, "b")
	d.Undo()
	if d.Dirty() {
		t.Error("undo back to the saved text should be clean")
	}
}

func TestSelection(t *testing.T) {
	d := doc("hello world")
	d.MoveTo(Pos{0, 6}, false)
	d.MoveTo(Pos{0, 11}, true) // Shift+End
	if got := d.SelectedText(); got != "world" {
		t.Fatalf("selected %q", got)
	}
	typeText(d, "you") // typing replaces the selection
	wantText(t, d, "hello you")
	d.Undo()
	wantText(t, d, "hello world")
	if got := d.SelectedText(); got != "world" {
		t.Errorf("undo should restore the selection, got %q", got)
	}

	// Left without Shift goes to the selection's start; Right to its end.
	d.Left(false)
	wantCursor(t, d, Pos{0, 6})
	d.MoveTo(Pos{0, 0}, false)
	d.MoveTo(Pos{0, 5}, true)
	d.Right(false)
	wantCursor(t, d, Pos{0, 5})

	d.SelectAll()
	d.Backspace()
	wantText(t, d, "")
}

func TestSelectionBackwards(t *testing.T) {
	d := doc("abc\ndef")
	d.MoveTo(Pos{1, 2}, false)
	d.MoveTo(Pos{0, 1}, true) // selecting upwards: the cursor is before the anchor
	start, end := d.Selection()
	if start != (Pos{0, 1}) || end != (Pos{1, 2}) {
		t.Errorf("selection %v–%v", start, end)
	}
	d.Delete()
	wantText(t, d, "af")
}

func TestTabIndentsSelectedLines(t *testing.T) {
	d := doc("a\n\nb\nc")
	d.MoveTo(Pos{0, 1}, false)
	d.MoveTo(Pos{2, 1}, true)
	d.Tab()
	wantText(t, d, "    a\n\n    b\nc")              // empty lines stay empty; "c" is not selected
	if got := d.SelectedText(); got != "\n\n    b" { // from after "a" to after "b", both moved by the indent
		t.Errorf("selection after Tab: %q", got)
	}
	d.Outdent()
	wantText(t, d, "a\n\nb\nc")
	d.Undo()
	d.Undo()
	wantText(t, d, "a\n\nb\nc")
}

// A selection ending at column 0 doesn't include that line, as in VS Code.
func TestTabSelectionEndingAtLineStart(t *testing.T) {
	d := doc("a\nb\nc")
	d.MoveTo(Pos{0, 0}, false)
	d.MoveTo(Pos{2, 0}, true)
	d.Tab()
	wantText(t, d, "    a\n    b\nc")
}

func TestTabInsideOneLineReplacesSelection(t *testing.T) {
	d := doc("abcd")
	d.Select(Pos{0, 1}, Pos{0, 3})
	d.Tab()
	wantText(t, d, "a   d") // the selection goes, then spaces up to the next stop at column 4
}

func TestCopyCutPaste(t *testing.T) {
	d := doc("one\ntwo\nthree")
	d.MoveTo(Pos{1, 1}, false)

	text, whole := d.Copy() // nothing selected: the whole line
	if text != "two\n" || !whole {
		t.Fatalf("copy: %q, %v", text, whole)
	}
	text, whole = d.Cut()
	if text != "two\n" || !whole {
		t.Fatalf("cut: %q, %v", text, whole)
	}
	wantText(t, d, "one\nthree")
	wantCursor(t, d, Pos{1, 1})

	d.PasteLine(text) // a whole line goes above the cursor's line
	wantText(t, d, "one\ntwo\nthree")
	wantCursor(t, d, Pos{2, 1})

	d.Select(Pos{0, 1}, Pos{1, 1})
	text, whole = d.Cut()
	if text != "ne\nt" || whole {
		t.Fatalf("cut selection: %q, %v", text, whole)
	}
	wantText(t, d, "owo\nthree")
	d.Paste(text)
	wantText(t, d, "one\ntwo\nthree")
}

func TestCutLastAndOnlyLine(t *testing.T) {
	d := doc("a\nb")
	d.MoveTo(Pos{1, 1}, false)
	d.Cut()
	wantText(t, d, "a")
	wantCursor(t, d, Pos{0, 1})
	d.Cut()
	wantText(t, d, "")
}

func TestWordDelete(t *testing.T) {
	d := doc("foo.bar baz")
	d.MoveTo(Pos{0, 11}, false)
	d.DeleteWordLeft()
	wantText(t, d, "foo.bar ")
	d.MoveTo(Pos{0, 0}, false)
	d.DeleteWordRight()
	wantText(t, d, ".bar ")
}

func TestReplaceAllIsOneUndoStep(t *testing.T) {
	d := doc("a-A-a\nxa")
	if n := d.ReplaceAll("a", "bb", false); n != 4 {
		t.Errorf("replaced %d, want 4", n)
	}
	wantText(t, d, "bb-bb-bb\nxbb")
	d.Undo()
	wantText(t, d, "a-A-a\nxa")
	if n := d.ReplaceAll("A", "", true); n != 1 {
		t.Errorf("case-sensitive: replaced %d, want 1", n)
	}
	wantText(t, d, "a--a\nxa")
}

func TestOpenDocument(t *testing.T) {
	dir := t.TempDir()
	d, isNew, err := OpenDocument(filepath.Join(dir, "new.go"), MaxFileSize, 4)
	if err != nil || !isNew || d.Indent.Unit != "\t" {
		t.Fatalf("missing file: %v, isNew %v, indent %q", err, isNew, d.Indent.Unit)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.go")); !errors.Is(err, os.ErrNotExist) {
		t.Error("opening created the file")
	}
	if _, _, err := OpenDocument(dir, MaxFileSize, 4); err == nil {
		t.Error("opening a folder should fail")
	}
}

// Saving over a file another program changed must ask first (plan step 2.9).
func TestSaveNoticesChangesOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(path, []byte("one"), 0o644)
	d, _, err := OpenDocument(path, MaxFileSize, 4)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("changed by someone else"), 0o644)
	typeText(d, "x")
	if err := d.Save(false); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("got %v, want ErrChangedOnDisk", err)
	}
	if err := d.Save(true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "xone" {
		t.Errorf("saved %q", got)
	}
	if err := d.Save(false); err != nil { // our own save is not "someone else"
		t.Errorf("second save: %v", err)
	}
}

func TestSaveAs(t *testing.T) {
	dir := t.TempDir()
	d := NewDocument("", []byte("hi"), 4)
	if d.Name() != "Untitled" {
		t.Errorf("name %q", d.Name())
	}
	if err := d.Save(false); err == nil {
		t.Error("an untitled document saved without a name")
	}
	existing := filepath.Join(dir, "taken.txt")
	os.WriteFile(existing, []byte("keep me"), 0o644)
	if err := d.SaveAs(existing, false); !errors.Is(err, os.ErrExist) {
		t.Errorf("got %v, want os.ErrExist", err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "keep me" {
		t.Error("Save As replaced a file without asking")
	}
	if d.Path != "" {
		t.Error("a refused Save As changed the path")
	}
	if err := d.SaveAs(existing, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(existing); string(got) != "hi" || d.Name() != "taken.txt" || d.Dirty() {
		t.Errorf("after Save As: %q, name %q, dirty %v", got, d.Name(), d.Dirty())
	}
}
