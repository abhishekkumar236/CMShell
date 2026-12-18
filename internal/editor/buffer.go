package editor

import (
	"slices"
	"strings"
	"unicode/utf8"
)

type Buffer struct {
	lines        []string
	linesEnding  string
	finalNewLine bool
}

func NewBuffer(data []byte) *Buffer {
	lines := strings.Split(string(data), "\n")

	finalNewLine := len(data) > 0 && data[len(data)-1] == '\n'
	if finalNewLine {
		lines = lines[:len(lines)-1] // drop the empty text after the last "\n"
	}

	// Only lines that had a "\n" after them can end in "\r\n".
	// The last line of a file without a final newline had nothing after it.
	followed := len(lines)
	if !finalNewLine {
		followed--
	}

	crlf, lf := 0, 0
	for i := range followed {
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

	return &Buffer{lines: lines, linesEnding: ending, finalNewLine: finalNewLine}
}

// Bytes turns the lines back into file bytes.
func (b *Buffer) Bytes() []byte {
	text := strings.Join(b.lines, b.linesEnding)
	if b.finalNewLine {
		text += b.linesEnding
	}
	return []byte(text)
}

// LineCount is the number of lines. An empty file has one empty line.
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i (counted from 0) without its line ending.
func (b *Buffer) Line(i int) string { return b.lines[i] }

// LineEnding returns "\n" or "\r\n".
func (b *Buffer) LineEnding() string { return b.linesEnding }

// LineLen is the number of characters (not bytes) in line i.
func (b *Buffer) LineLen(i int) int { return utf8.RuneCountInString(b.lines[i]) }

// Positions below are (row, col), both from 0. col counts characters, not bytes:
// in "héllo" the "l" after é is col 2, although é takes 2 bytes.

// Insert puts text at (row, col) and returns the position just after it.
// text must not contain line breaks: Enter is SplitLine, a paste is InsertText.
//
//	"hllo", Insert(0, 1, "e") → "hello", cursor (0, 2)
func (b *Buffer) Insert(row, col int, text string) (int, int) {
	line := b.lines[row]
	i := byteOffset(line, col)
	b.lines[row] = line[:i] + text + line[i:]
	return row, col + utf8.RuneCountInString(text)
}

// SplitLine breaks the line at (row, col), like a plain Enter, and returns the start of the new line.
//
//	"hello", SplitLine(0, 2) → "he" / "llo", cursor (1, 0)
func (b *Buffer) SplitLine(row, col int) (int, int) {
	line := b.lines[row]
	i := byteOffset(line, col)
	b.lines[row] = line[:i]
	b.lines = slices.Insert(b.lines, row+1, line[i:])
	return row + 1, 0
}

// InsertText inserts text that may contain line breaks ("\n", "\r\n" or a lone "\r",
// as pastes do) and returns the position just after it. Each break becomes a new line,
// so the file keeps its own line ending.
//
//	"ad", InsertText(0, 1, "b\r\nc") → "ab" / "cd", cursor (1, 1)
func (b *Buffer) InsertText(row, col int, text string) (int, int) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for i, part := range strings.Split(text, "\n") {
		if i > 0 {
			row, col = b.SplitLine(row, col)
		}
		row, col = b.Insert(row, col, part)
	}
	return row, col
}

// DeleteAt removes the character at (row, col), like the Delete key. At the end of a
// line it pulls the next line up. The cursor stays where it is.
//
//	"hello", DeleteAt(0, 1) → "hllo"
//	"ab" / "cd", DeleteAt(0, 2) → "abcd"
func (b *Buffer) DeleteAt(row, col int) (int, int) {
	line := b.lines[row]
	i := byteOffset(line, col)
	switch {
	case i < len(line):
		_, size := utf8.DecodeRuneInString(line[i:])
		b.lines[row] = line[:i] + line[i+size:]
	case row < len(b.lines)-1:
		b.lines[row] = line + b.lines[row+1]
		b.lines = slices.Delete(b.lines, row+1, row+2)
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
