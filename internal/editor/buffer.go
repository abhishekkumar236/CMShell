package editor

import (
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Buffer holds the text of one file as a list of lines, without their line endings.
//
// The end of a file works like VS Code (Q2 B): a file that ends with a line break has
// an empty last line. "a\nb\n" is the lines "a", "b", "", and joining them with "\n"
// gives the file back. Nothing extra needs remembering.
type Buffer struct {
	lines       []string
	linesEnding string
	changes     []Change // every edit since the Document last took them (for undo)
}

// Change is one edit: at At, the text Removed was replaced by Inserted. Lines in both
// are joined with "\n". Undo puts Removed back in place of Inserted.
type Change struct {
	At       Pos
	Removed  string
	Inserted string
}

func NewBuffer(data []byte) *Buffer {
	lines := strings.Split(string(data), "\n")

	// Every line except the last had a "\n" after it, so only those can end in "\r\n".
	// A "\r" anywhere else (also at the very end of the file) is ordinary text.
	crlf, lf := 0, 0
	for i := range len(lines) - 1 {
		if strings.HasSuffix(lines[i], "\r") {
			lines[i] = strings.TrimSuffix(lines[i], "\r")
			crlf++
		} else {
			lf++
		}
	}

	// Mixed files get the most common ending; a tie or no line break at all gives "\n".
	ending := "\n"
	if crlf > lf {
		ending = "\r\n"
	}

	return &Buffer{lines: lines, linesEnding: ending}
}

// Bytes turns the lines back into file bytes.
func (b *Buffer) Bytes() []byte {
	return []byte(strings.Join(b.lines, b.linesEnding))
}

// WriteTo writes the file bytes to w line by line, so saving a big file needs no
// second copy of it in memory (limit L1). Give it a buffered writer.
func (b *Buffer) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for i, line := range b.lines {
		if i > 0 {
			n, err := io.WriteString(w, b.linesEnding)
			total += int64(n)
			if err != nil {
				return total, err
			}
		}
		n, err := io.WriteString(w, line)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// LineCount is the number of lines. An empty file has one empty line.
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i (counted from 0) without its line ending.
func (b *Buffer) Line(i int) string { return b.lines[i] }

// LineEnding returns "\n" or "\r\n".
func (b *Buffer) LineEnding() string { return b.linesEnding }

// LineLen is the number of characters (not bytes) in line i.
func (b *Buffer) LineLen(i int) int { return utf8.RuneCountInString(b.lines[i]) }

// End is the position after the last character of the file.
func (b *Buffer) End() Pos {
	last := len(b.lines) - 1
	return Pos{last, b.LineLen(last)}
}

// Positions are (row, col), both from 0. col counts characters, not bytes: in "héllo"
// the "l" after é is col 2, although é takes 2 bytes.

// Text returns the text from `from` up to (not including) `to`, lines joined with "\n".
//
//	"ab" / "cd", Text((0,1), (1,1)) → "b\nc"
func (b *Buffer) Text(from, to Pos) string {
	first := b.lines[from.Row]
	if from.Row == to.Row {
		return first[byteOffset(first, from.Col):byteOffset(first, to.Col)]
	}
	last := b.lines[to.Row]
	parts := make([]string, 0, to.Row-from.Row+1)
	parts = append(parts, first[byteOffset(first, from.Col):])
	parts = append(parts, b.lines[from.Row+1:to.Row]...)
	parts = append(parts, last[:byteOffset(last, to.Col)])
	return strings.Join(parts, "\n")
}

// Replace is the one edit all other edits are made of: it replaces the text from
// `from` to `to` with text ("\n" in text starts a new line) and returns the position
// just after the new text. Each call is recorded as a Change, which is how undo works.
//
//	"hello", Replace((0,1), (0,4), "EY") → "hEYo", returns (0, 3)
//	"ab", Replace((0,1), (0,1), "x\ny") → "ax" / "yb", returns (1, 1)
func (b *Buffer) Replace(from, to Pos, text string) Pos {
	first, last := b.lines[from.Row], b.lines[to.Row]
	// Each offset is found once: in a 20 MB line every walk costs milliseconds.
	fromOff, toOff := byteOffset(first, from.Col), byteOffset(last, to.Col)
	head, tail := first[:fromOff], last[toOff:]

	removed := ""
	if from.Row == to.Row {
		removed = first[fromOff:toOff]
	} else {
		removed = b.Text(from, to)
	}

	parts := strings.Split(text, "\n")
	parts[0] = head + parts[0]
	parts[len(parts)-1] += tail
	b.lines = slices.Replace(b.lines, from.Row, to.Row+1, parts...)

	b.changes = append(b.changes, Change{At: from, Removed: removed, Inserted: text})
	return endOf(from, text)
}

// takeChanges returns the changes recorded since the last call and starts a new list.
func (b *Buffer) takeChanges() []Change {
	c := b.changes
	b.changes = nil
	return c
}

// endOf is where text ends if it is inserted at `at`.
//
//	endOf((2,3), "ab") → (2,5);  endOf((2,3), "ab\ncde") → (3,3)
func endOf(at Pos, text string) Pos {
	breaks := strings.Count(text, "\n")
	if breaks == 0 {
		return Pos{at.Row, at.Col + utf8.RuneCountInString(text)}
	}
	return Pos{at.Row + breaks, utf8.RuneCountInString(text[strings.LastIndex(text, "\n")+1:])}
}

// Insert puts text at (row, col) and returns the position just after it.
// text must not contain line breaks: Enter is SplitLine, a paste is InsertText.
//
//	"hllo", Insert(0, 1, "e") → "hello", cursor (0, 2)
func (b *Buffer) Insert(row, col int, text string) (int, int) {
	p := b.Replace(Pos{row, col}, Pos{row, col}, text)
	return p.Row, p.Col
}

// SplitLine breaks the line at (row, col), like a plain Enter, and returns the start of the new line.
//
//	"hello", SplitLine(0, 2) → "he" / "llo", cursor (1, 0)
func (b *Buffer) SplitLine(row, col int) (int, int) {
	p := b.Replace(Pos{row, col}, Pos{row, col}, "\n")
	return p.Row, p.Col
}

// InsertText inserts text that may contain line breaks ("\n", "\r\n" or a lone "\r",
// as pastes do) and returns the position just after it. Each break becomes a new line,
// so the file keeps its own line ending.
//
//	"ad", InsertText(0, 1, "b\r\nc") → "ab" / "cd", cursor (1, 1)
func (b *Buffer) InsertText(row, col int, text string) (int, int) {
	p := b.Replace(Pos{row, col}, Pos{row, col}, NormalizeBreaks(text))
	return p.Row, p.Col
}

// NormalizeBreaks turns "\r\n" and a lone "\r" into "\n", the way pasted text is read.
func NormalizeBreaks(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// DeleteAt removes the character at (row, col), like the Delete key. At the end of a
// line it pulls the next line up. The cursor stays where it is.
//
//	"hello", DeleteAt(0, 1) → "hllo"
//	"ab" / "cd", DeleteAt(0, 2) → "abcd"
func (b *Buffer) DeleteAt(row, col int) (int, int) {
	switch {
	case col < b.LineLen(row):
		b.Replace(Pos{row, col}, Pos{row, col + 1}, "")
	case row < len(b.lines)-1:
		b.Replace(Pos{row, col}, Pos{row + 1, 0}, "")
	}
	// otherwise the cursor is at the end of the file: nothing to delete
	return row, col
}

// DeleteBefore removes the character before (row, col), like a plain Backspace: it
// steps one character back and deletes there. At the start of a line that is the
// line break of the line above, so the two lines join.
//
//	"hello", DeleteBefore(0, 2) → "hllo", cursor (0, 1)
//	"ab" / "cd", DeleteBefore(1, 0) → "abcd", cursor (0, 2)
func (b *Buffer) DeleteBefore(row, col int) (int, int) {
	switch {
	case col > 0:
		col--
	case row > 0:
		row--
		col = b.LineLen(row)
	default:
		return row, col // start of the file: nothing to delete
	}
	return b.DeleteAt(row, col)
}

// byteOffset turns a character column into a byte position in line. Characters are
// counted the way `range` walks a string: one per letter, emoji or invalid byte.
//
//	byteOffset("héllo", 2) → 3
func byteOffset(line string, col int) int {
	n := 0
	for i := range line {
		if n == col {
			return i
		}
		n++
	}
	return len(line)
}
