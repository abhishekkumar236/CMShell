package editor

import "strings"

// Cursor is where typing happens. Row and Col count from 0; Col counts characters.
// Moving up and down needs screen columns (tabs, wide letters), so the screen code
// does that; the moves here only need the text.
type Cursor struct {
	Row, Col int
}

// Left moves one character left. At the start of a line it goes to the end of the
// line above; at the start of the file it stays.
func (c Cursor) Left(b *Buffer) Cursor {
	switch {
	case c.Col > 0:
		c.Col--
	case c.Row > 0:
		c.Row--
		c.Col = b.LineLen(c.Row)
	}
	return c
}

// Right moves one character right. At the end of a line it goes to the start of the
// line below; at the end of the file it stays.
func (c Cursor) Right(b *Buffer) Cursor {
	switch {
	case c.Col < b.LineLen(c.Row):
		c.Col++
	case c.Row < b.LineCount()-1:
		c.Row++
		c.Col = 0
	}
	return c
}

// Home works like VS Code: it goes to the first character that is not a space or a
// tab, and if the cursor is already there, to column 0.
//
//	"    foo", cursor at 7 → 4 → 0 → 4
func (c Cursor) Home(b *Buffer) Cursor {
	first := indentLen(b.Line(c.Row))
	if c.Col == first {
		c.Col = 0
	} else {
		c.Col = first
	}
	return c
}

// End goes to the end of the line.
func (c Cursor) End(b *Buffer) Cursor {
	c.Col = b.LineLen(c.Row)
	return c
}

// indentLen counts the spaces and tabs at the start of line. They are one byte each,
// so the byte count is also the character count.
func indentLen(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

