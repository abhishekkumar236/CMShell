package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode"
	"unicode/utf8"
)

// Document is one open file: its text, cursor, selection, undo history and where it is
// saved. Every editing command the app has lives here, so all of them are tested
// without a terminal. The screen only turns keys into these calls.
type Document struct {
	buf    *Buffer
	Path   string // "" for a new "Untitled" file that has never been saved
	Indent Indent

	// The selection runs from Anchor to Cursor (either can come first). When they are
	// equal, nothing is selected. Typing moves the cursor; Shift+arrows keep the anchor.
	Cursor Pos
	Anchor Pos

	done, undone     []step // undo and redo stacks
	lastID           int    // id given to the newest step
	stateID, savedID int    // which step the text is at now and when it was saved; differ = unsaved
	lastKind         string // kind of the last edit, for grouping typing into one undo step

	disk diskStamp // the file on disk when we last read or wrote it
}

// step is one undo step: the changes one command made (or several typed characters),
// with the selection before and after.
type step struct {
	id            int
	kind          string
	changes       []Change
	before, after [2]Pos // anchor and cursor
	lastWasSpace  bool   // for "type": the last typed character was a space
}

// diskStamp is a file's size and modification time: if either changed, another
// program wrote to the file.
type diskStamp struct {
	exists bool
	size   int64
	mod    time.Time
}

// OpenDocument loads path. A missing file opens empty with isNew set: nothing is
// created until the first save. Any error means the file was not opened.
func OpenDocument(path string, maxSize int64, tabSize int) (d *Document, isNew bool, err error) {
	data, err := LoadFile(path, maxSize)
	isNew = errors.Is(err, os.ErrNotExist)
	if err != nil && !isNew {
		return nil, false, err
	}
	d = NewDocument(path, data, tabSize)
	d.disk = stampOf(path)
	return d, isNew, nil
}

// NewDocument makes a document from bytes; path "" means Untitled.
func NewDocument(path string, data []byte, tabSize int) *Document {
	b := NewBuffer(data)
	return &Document{buf: b, Path: path, Indent: DetectIndent(b, path, tabSize)}
}

// Buf gives read access to the text, for drawing and searching. Edits go through the
// Document, so they can be undone.
func (d *Document) Buf() *Buffer { return d.buf }

// Dirty reports unsaved changes. Undoing back to the saved text makes it clean again.
func (d *Document) Dirty() bool { return d.stateID != d.savedID }

// Version names the current text: it changes with every edit, and undo goes back to an
// earlier version. Equal versions mean equal text, so the screen can cache colours.
func (d *Document) Version() int { return d.stateID }

// --- selection ---

// HasSelection reports whether some text is selected.
func (d *Document) HasSelection() bool { return d.Anchor != d.Cursor }

// Selection returns the selected range in text order (start before end).
func (d *Document) Selection() (start, end Pos) {
	if d.Cursor.Before(d.Anchor) {
		return d.Cursor, d.Anchor
	}
	return d.Anchor, d.Cursor
}

// SelectedText returns the selected text, lines joined with "\n".
func (d *Document) SelectedText() string {
	start, end := d.Selection()
	return d.buf.Text(start, end)
}

// MoveTo puts the cursor at p. With extend (Shift held) the anchor stays, so the
// selection grows or shrinks; without it the selection goes away.
func (d *Document) MoveTo(p Pos, extend bool) {
	d.Cursor = p
	if !extend {
		d.Anchor = p
	}
	d.lastKind = "" // moving ends a run of typing: the next letter is a new undo step
}

// Select selects from `from` to `to`, with the cursor at `to`.
func (d *Document) Select(from, to Pos) {
	d.Anchor, d.Cursor = from, to
	d.lastKind = ""
}

// SelectAll selects the whole file (Ctrl+A).
func (d *Document) SelectAll() { d.Select(Pos{}, d.buf.End()) }

// Left is the Left arrow: with a selection and no Shift, it goes to the selection's
// start, like VS Code; otherwise one character left.
func (d *Document) Left(extend bool) {
	if d.HasSelection() && !extend {
		start, _ := d.Selection()
		d.MoveTo(start, false)
		return
	}
	d.MoveTo(d.Cursor.Left(d.buf), extend)
}

// Right is the Right arrow, the mirror of Left.
func (d *Document) Right(extend bool) {
	if d.HasSelection() && !extend {
		_, end := d.Selection()
		d.MoveTo(end, false)
		return
	}
	d.MoveTo(d.Cursor.Right(d.buf), extend)
}

// --- editing ---

// edit runs one command as one undo step. f makes its changes through the buffer and
// returns the new cursor position. kind groups steps: consecutive "type" steps join
// into one (a word), so do consecutive "delete" steps; every other kind stands alone.
func (d *Document) edit(kind string, f func() Pos) {
	d.editSelection(kind, func() [2]Pos {
		p := f()
		return [2]Pos{p, p}
	})
}

// editSelection is edit for commands that leave text selected (indenting lines):
// f returns the new anchor and cursor.
func (d *Document) editSelection(kind string, f func() [2]Pos) {
	before := [2]Pos{d.Anchor, d.Cursor}
	after := f()
	changes := d.buf.takeChanges()
	if len(changes) == 0 {
		d.Anchor, d.Cursor = before[0], before[1]
		return // nothing changed (Backspace at the start of the file): no step
	}
	d.Anchor, d.Cursor = after[0], after[1]
	d.undone = nil // a new edit after undo: the redo steps are gone, as in every editor

	d.lastID++
	d.stateID = d.lastID
	if last := d.lastStep(); last != nil && d.joins(kind, last, before, changes) {
		last.changes = append(last.changes, changes...)
		last.after = after
		last.id = d.lastID // a new id, so a save made between the two still shows as dirty
		last.lastWasSpace = typedSpace(changes)
		return
	}
	d.done = append(d.done, step{
		id: d.lastID, kind: kind, changes: changes,
		before: before, after: after,
		lastWasSpace: typedSpace(changes),
	})
	d.lastKind = kind
}

// joins decides whether a new edit belongs to the last undo step: typing (or deleting)
// that continues right where the last one stopped. Typing a word after a space starts a
// new step, so undo takes back one word at a time.
func (d *Document) joins(kind string, last *step, before [2]Pos, changes []Change) bool {
	if kind != d.lastKind || last.kind != kind || (kind != "type" && kind != "delete") {
		return false
	}
	if before[0] != before[1] || before[1] != last.after[1] {
		return false // there was a selection, or the cursor moved
	}
	return !(kind == "type" && last.lastWasSpace && !typedSpace(changes))
}

// typedSpace reports whether the last character inserted by changes is a space.
func typedSpace(changes []Change) bool {
	if len(changes) == 0 {
		return false
	}
	ins := changes[len(changes)-1].Inserted
	r, _ := utf8.DecodeLastRuneInString(ins)
	return ins != "" && unicode.IsSpace(r)
}

func (d *Document) lastStep() *step {
	if len(d.done) == 0 {
		return nil
	}
	return &d.done[len(d.done)-1]
}

// deleteSelection removes the selected text and returns where the cursor goes (the
// selection's start). Without a selection it returns the cursor.
func (d *Document) deleteSelection() Pos {
	if !d.HasSelection() {
		return d.Cursor
	}
	start, end := d.Selection()
	d.buf.Replace(start, end, "")
	d.Anchor, d.Cursor = start, start
	return start
}

// Type inserts typed text, replacing the selection. Closing brackets step back one
// indent level when only indentation is before the cursor (see Buffer.Type).
func (d *Document) Type(text string) {
	d.edit("type", func() Pos {
		p := d.deleteSelection()
		row, col := d.buf.Type(p.Row, p.Col, text, d.Indent)
		return Pos{row, col}
	})
}

// Enter splits the line with smart indentation (see Buffer.Newline).
func (d *Document) Enter() {
	d.edit("enter", func() Pos {
		p := d.deleteSelection()
		row, col := d.buf.Newline(p.Row, p.Col, d.Indent)
		return Pos{row, col}
	})
}

// Paste inserts text from the clipboard, replacing the selection. Its line breaks
// take the file's own line ending when saved.
func (d *Document) Paste(text string) {
	d.edit("paste", func() Pos {
		p := d.deleteSelection()
		row, col := d.buf.InsertText(p.Row, p.Col, text)
		return Pos{row, col}
	})
}

// Backspace deletes the selection, or the character (or indent level) before the cursor.
func (d *Document) Backspace() {
	if d.HasSelection() {
		d.edit("cut", d.deleteSelection)
		return
	}
	d.edit("delete", func() Pos {
		row, col := d.buf.Backspace(d.Cursor.Row, d.Cursor.Col, d.Indent)
		return Pos{row, col}
	})
}

// Delete deletes the selection, or the character after the cursor.
func (d *Document) Delete() {
	if d.HasSelection() {
		d.edit("cut", d.deleteSelection)
		return
	}
	d.edit("forward-delete", func() Pos {
		row, col := d.buf.DeleteAt(d.Cursor.Row, d.Cursor.Col)
		return Pos{row, col}
	})
}

// DeleteWordLeft is Ctrl+Backspace: deletes back to where Ctrl+Left would go.
func (d *Document) DeleteWordLeft() {
	if d.HasSelection() {
		d.edit("cut", d.deleteSelection)
		return
	}
	d.edit("word-delete", func() Pos {
		from := d.Cursor.WordLeft(d.buf)
		d.buf.Replace(from, d.Cursor, "")
		return from
	})
}

// DeleteWordRight is Ctrl+Delete: deletes up to where Ctrl+Right would go.
func (d *Document) DeleteWordRight() {
	if d.HasSelection() {
		d.edit("cut", d.deleteSelection)
		return
	}
	d.edit("word-delete", func() Pos {
		d.buf.Replace(d.Cursor, d.Cursor.WordRight(d.buf), "")
		return d.Cursor
	})
}

// Tab is the Tab key. A selection over several lines indents all of them by one level
// (like VS Code); otherwise it inserts one level at the cursor (see Buffer.InsertTab).
func (d *Document) Tab() {
	start, end := d.Selection()
	if start.Row == end.Row {
		d.edit("type", func() Pos {
			p := d.deleteSelection()
			row, col := d.buf.InsertTab(p.Row, p.Col, d.Indent)
			return Pos{row, col}
		})
		return
	}
	d.indentLines(start, end)
}

// indentLines adds one level to every non-empty line of the selection and keeps the
// same text selected.
func (d *Document) indentLines(start, end Pos) {
	unit := utf8.RuneCountInString(d.Indent.Unit)
	d.editSelection("indent", func() [2]Pos {
		anchor, cursor := d.Anchor, d.Cursor
		for row := start.Row; row <= lastRow(start, end); row++ {
			if d.buf.Line(row) != "" {
				d.buf.Replace(Pos{row, 0}, Pos{row, 0}, d.Indent.Unit)
				anchor, cursor = shiftCol(anchor, row, unit), shiftCol(cursor, row, unit)
			}
		}
		return [2]Pos{anchor, cursor}
	})
}

// Outdent is Shift+Tab: removes one level from the cursor's line, or from every line
// of the selection.
func (d *Document) Outdent() {
	start, end := d.Selection()
	d.editSelection("indent", func() [2]Pos {
		anchor, cursor := d.Anchor, d.Cursor
		for row := start.Row; row <= lastRow(start, end); row++ {
			removed := d.buf.Outdent(row, d.Indent)
			anchor, cursor = shiftCol(anchor, row, -removed), shiftCol(cursor, row, -removed)
		}
		return [2]Pos{anchor, cursor}
	})
}

// lastRow is the last line a line command (Tab, Shift+Tab) works on. A selection that
// ends at column 0 doesn't include that line, as in VS Code.
func lastRow(start, end Pos) int {
	if end.Row > start.Row && end.Col == 0 {
		return end.Row - 1
	}
	return end.Row
}

// shiftCol moves p by n columns if it is on row (never before column 0).
func shiftCol(p Pos, row, n int) Pos {
	if p.Row == row {
		p.Col = max(0, p.Col+n)
	}
	return p
}

// Copy returns the selected text, or the whole line with its line break when nothing is
// selected (VS Code does the same). wholeLine tells Paste to put it above the cursor's line.
func (d *Document) Copy() (text string, wholeLine bool) {
	if d.HasSelection() {
		return d.SelectedText(), false
	}
	return d.buf.Line(d.Cursor.Row) + "\n", true
}

// Cut is Copy, then deleting what was copied.
func (d *Document) Cut() (text string, wholeLine bool) {
	text, wholeLine = d.Copy()
	if !wholeLine {
		d.edit("cut", d.deleteSelection)
		return text, false
	}
	d.edit("cut", func() Pos {
		row := d.Cursor.Row
		switch {
		case row < d.buf.LineCount()-1:
			d.buf.Replace(Pos{row, 0}, Pos{row + 1, 0}, "")
		case row > 0: // the last line: remove the line break before it instead
			d.buf.Replace(Pos{row - 1, d.buf.LineLen(row - 1)}, Pos{row, d.buf.LineLen(row)}, "")
			row--
		default: // the only line: empty it
			d.buf.Replace(Pos{0, 0}, Pos{0, d.buf.LineLen(0)}, "")
		}
		return Pos{row, min(d.Cursor.Col, d.buf.LineLen(row))}
	})
	return text, true
}

// PasteLine pastes a whole line copied without a selection: it goes above the cursor's
// line and the cursor stays in its column, like VS Code.
func (d *Document) PasteLine(text string) {
	if d.HasSelection() {
		d.Paste(text)
		return
	}
	d.edit("paste", func() Pos {
		row, _ := d.buf.InsertText(d.Cursor.Row, 0, text)
		return Pos{row, d.Cursor.Col}
	})
}

// ReplaceRange replaces from–to with text as one undo step and selects nothing; the
// cursor goes after the new text. Find's Replace uses it.
func (d *Document) ReplaceRange(from, to Pos, text string) {
	d.edit("replace", func() Pos { return d.buf.Replace(from, to, text) })
}

// ReplaceAll replaces every match of query with text as one undo step and returns how
// many were replaced.
func (d *Document) ReplaceAll(query, text string, caseSensitive bool) int {
	count := 0
	d.edit("replace", func() Pos {
		for row := d.buf.LineCount() - 1; row >= 0; row-- {
			matches := d.buf.MatchesInLine(row, query, caseSensitive)
			// From the right, so earlier matches in the line keep their columns.
			for i := len(matches) - 1; i >= 0; i-- {
				d.buf.Replace(matches[i].Start, matches[i].End, text)
				count++
			}
		}
		return d.clamp(d.Cursor)
	})
	return count
}

// clamp moves p inside the text if an edit made its line shorter or removed it.
func (d *Document) clamp(p Pos) Pos {
	p.Row = min(p.Row, d.buf.LineCount()-1)
	p.Col = min(p.Col, d.buf.LineLen(p.Row))
	return p
}

// --- undo ---

// Undo takes back the last step and restores the selection from before it. It returns
// false when there is nothing to undo.
func (d *Document) Undo() bool {
	if len(d.done) == 0 {
		return false
	}
	s := d.done[len(d.done)-1]
	d.done = d.done[:len(d.done)-1]
	for i := len(s.changes) - 1; i >= 0; i-- { // newest first
		c := s.changes[i]
		d.buf.Replace(c.At, endOf(c.At, c.Inserted), c.Removed)
	}
	d.buf.takeChanges() // undoing is not itself a step
	d.Anchor, d.Cursor = s.before[0], s.before[1]
	d.undone = append(d.undone, s)
	d.stateID = 0
	if last := d.lastStep(); last != nil {
		d.stateID = last.id
	}
	d.lastKind = ""
	return true
}

// Redo puts back the last undone step.
func (d *Document) Redo() bool {
	if len(d.undone) == 0 {
		return false
	}
	s := d.undone[len(d.undone)-1]
	d.undone = d.undone[:len(d.undone)-1]
	for _, c := range s.changes {
		d.buf.Replace(c.At, endOf(c.At, c.Removed), c.Inserted)
	}
	d.buf.takeChanges()
	d.Anchor, d.Cursor = s.after[0], s.after[1]
	d.done = append(d.done, s)
	d.stateID = s.id
	d.lastKind = ""
	return true
}

// --- saving ---

// ErrChangedOnDisk means another program changed the file since we read or saved it.
var ErrChangedOnDisk = errors.New("the file was changed on disk by another program")

// ChangedOnDisk reports whether the file on disk differs (size, time, or it appeared or
// disappeared) from when we last read or wrote it.
func (d *Document) ChangedOnDisk() bool {
	return d.Path != "" && stampOf(d.Path) != d.disk
}

// Save writes the document to its path. It refuses with ErrChangedOnDisk if another
// program changed the file in the meantime, unless force is set.
func (d *Document) Save(force bool) error {
	if d.Path == "" {
		return errors.New("no file name yet: use Save As")
	}
	if !force && d.ChangedOnDisk() {
		return ErrChangedOnDisk
	}
	if err := Save(d.Path, d.buf); err != nil {
		return err
	}
	d.savedID = d.stateID
	d.disk = stampOf(d.Path)
	return nil
}

// SaveAs saves to a new path, which becomes the document's path. An existing file
// there is only replaced with overwrite set.
func (d *Document) SaveAs(path string, overwrite bool) error {
	if _, err := os.Stat(path); err == nil && !overwrite {
		return fmt.Errorf("%s: %w", path, os.ErrExist)
	}
	oldPath, oldDisk := d.Path, d.disk
	d.Path = path
	if err := d.Save(true); err != nil {
		d.Path, d.disk = oldPath, oldDisk
		return err
	}
	return nil
}

// Name is the file name for tabs and the status bar.
func (d *Document) Name() string {
	if d.Path == "" {
		return "Untitled"
	}
	return filepath.Base(d.Path)
}

func stampOf(path string) diskStamp {
	info, err := os.Stat(path)
	if err != nil {
		return diskStamp{}
	}
	return diskStamp{exists: true, size: info.Size(), mod: info.ModTime()}
}
