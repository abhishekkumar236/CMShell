package editor

import (
	"strings"
	"unicode"
)

// Pos is a place in the text: the cursor, or one end of a selection. Row and Col count
// from 0; Col counts characters. Moving up and down needs screen columns (tabs, wide
// letters), so the screen code does that; the moves here only need the text.
type Pos struct {
	Row, Col int
}

// Before reports whether p comes before q in the text.
func (p Pos) Before(q Pos) bool {
	return p.Row < q.Row || (p.Row == q.Row && p.Col < q.Col)
}

// Left moves one character left. At the start of a line it goes to the end of the
// line above; at the start of the file it stays.
func (p Pos) Left(b *Buffer) Pos {
	switch {
	case p.Col > 0:
		p.Col--
	case p.Row > 0:
		p.Row--
		p.Col = b.LineLen(p.Row)
	}
	return p
}

// Right moves one character right. At the end of a line it goes to the start of the
// line below; at the end of the file it stays.
func (p Pos) Right(b *Buffer) Pos {
	switch {
	case p.Col < b.LineLen(p.Row):
		p.Col++
	case p.Row < b.LineCount()-1:
		p.Row++
		p.Col = 0
	}
	return p
}

// Home works like VS Code: it goes to the first character that is not a space or a
// tab, and if the cursor is already there, to column 0.
//
//	"    foo", cursor at 7 → 4 → 0 → 4
func (p Pos) Home(b *Buffer) Pos {
	first := indentLen(b.Line(p.Row))
	if p.Col == first {
		p.Col = 0
	} else {
		p.Col = first
	}
	return p
}

// End goes to the end of the line.
func (p Pos) End(b *Buffer) Pos {
	p.Col = b.LineLen(p.Row)
	return p
}

// WordRight is Ctrl+Right, like VS Code: skip spaces, then a run of word characters
// (letters, digits, _) or a run of other symbols. At the end of a line it goes to the
// start of the next one.
//
//	"foo.bar baz", col 0 → 3 → 4 → 7 → 11
func (p Pos) WordRight(b *Buffer) Pos {
	line := []rune(b.Line(p.Row))
	if p.Col >= len(line) {
		return p.Right(b)
	}
	i := p.Col
	for i < len(line) && charKind(line[i]) == space {
		i++
	}
	if i < len(line) {
		kind := charKind(line[i])
		for i < len(line) && charKind(line[i]) == kind {
			i++
		}
	}
	p.Col = i
	return p
}

// WordLeft is Ctrl+Left, the mirror of WordRight: back over spaces, then over one run
// of word characters or symbols. At the start of a line it goes to the end of the one above.
//
//	"foo.bar baz", col 11 → 8 → 4 → 3 → 0
func (p Pos) WordLeft(b *Buffer) Pos {
	if p.Col == 0 {
		return p.Left(b)
	}
	line := []rune(b.Line(p.Row))
	i := p.Col
	for i > 0 && charKind(line[i-1]) == space {
		i--
	}
	if i > 0 {
		kind := charKind(line[i-1])
		for i > 0 && charKind(line[i-1]) == kind {
			i--
		}
	}
	p.Col = i
	return p
}

// The three kinds of character word moves tell apart.
const (
	space = iota
	word
	symbol
)

func charKind(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return space
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return word // IsMark keeps Hindi vowel signs (ा, े) inside their word
	default:
		return symbol
	}
}

// indentLen counts the spaces and tabs at the start of line. They are one byte each,
// so the byte count is also the character count.
func indentLen(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}
