package terminal

import (
	"image/color"
	"iter"
	"math"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// measure knows how wide things are on screen: how the terminal measures wide letters
// (method, see ModeReportMsg) and how many columns a tab takes.
type measure struct {
	method  ansi.Method
	tabSize int
}

// piece is one thing the screen draws for a line: a tab, or one visible letter.
// A visible letter can be several characters: 👍🏽 is 👍 plus a skin tone.
type piece struct {
	text  string // what to draw; a tab is already turned into spaces
	col   int    // character column where it starts in the line
	chars int    // how many characters it covers
	x     int    // screen column where it starts
	width int    // how many screen columns it takes
}

// pieces walks a line left to right the way the screen draws it. ms.method must be
// the one the renderer uses, so wide letters (中, 👋) take the same room here as on screen.
//
//	"a\tb" → "a" at x 0, a tab drawn as 3 spaces at x 1, "b" at x 4
func (ms measure) pieces(line string) iter.Seq[piece] {
	return func(yield func(piece) bool) {
		rest := printable(line)
		col, x := 0, 0
		var state byte
		for rest != "" {
			seq, width, n, next := ms.method.DecodeSequenceInString(rest, state, nil)
			state = next
			rest = rest[n:]

			p := piece{text: seq, col: col, chars: utf8.RuneCountInString(seq), x: x, width: width}
			if seq == "\t" {
				p.width = ms.tabSize - x%ms.tabSize // up to the next tab stop
				p.text = strings.Repeat(" ", p.width)
			}
			if !yield(p) {
				return // the caller stopped early (break)
			}
			col += p.chars
			x += p.width
		}
	}
}

// printable replaces what a terminal would act on instead of showing: control
// characters become visible symbols (escape → ␛, carriage return → ␍) and broken bytes
// become �. Each character stays one character, so columns don't shift. Tabs stay;
// pieces handles them. Only the screen sees this; the file is not changed.
func printable(line string) string {
	if utf8.ValidString(line) && strings.IndexFunc(line, isControl) < 0 {
		return line // the usual case: nothing to replace
	}
	var b strings.Builder
	for _, r := range line {
		switch {
		case r < 0x20 && r != '\t':
			r += 0x2400 // Unicode's "control pictures": 0x1b (escape) + 0x2400 = ␛
		case r == 0x7f:
			r = '␡'
		case r >= 0x80 && r < 0xa0:
			r = utf8.RuneError // rare control codes some terminals act on
		}
		b.WriteRune(r) // a broken byte arrives here as utf8.RuneError and is written as �
	}
	return b.String()
}

func isControl(r rune) bool {
	return (r < 0x20 && r != '\t') || r == 0x7f || (r >= 0x80 && r < 0xa0)
}

// screenX returns the screen column where character col of line is drawn. A column
// inside a letter made of several characters (👍🏽) gives that letter's start.
//
//	"\tab", col 2 → 5 (the tab takes 4 columns, then "a")
func (ms measure) screenX(line string, col int) int {
	end := 0
	for p := range ms.pieces(line) {
		if col < p.col+p.chars {
			return p.x
		}
		end = p.x + p.width
	}
	return end
}

// colAt is the opposite of screenX: the character column drawn at screen column x.
// That is the start of the letter covering x, or the end of the line if x is past it.
//
//	"中b", x 1 → 0 (the second half of 中); x 2 → 1 ("b"); x 9 → 2 (end of line)
func (ms measure) colAt(line string, x int) int {
	end := 0
	for p := range ms.pieces(line) {
		if x < p.x+p.width {
			return p.col
		}
		end = p.col + p.chars
	}
	return end
}

// segment is the part of a line shown on one screen row. Without word wrap a line is
// one segment; with it, a long line is several.
type segment struct {
	startCol, endCol int // characters [startCol, endCol)
	startX           int // screen column (in the whole line) where it starts
}

// noWrap is the one segment of a line when word wrap is off.
var noWrap = []segment{{startCol: 0, endCol: math.MaxInt, startX: 0}}

// segments cuts line into rows of at most width columns for word wrap, breaking after
// a space when there is one, like VS Code; a word longer than a row is cut anywhere.
// An empty line is one empty segment.
//
//	"hello big world", width 10 → "hello big " / "world"
func (ms measure) segments(line string, width int) []segment {
	segs := []segment{{}}
	cur := &segs[0]
	breakCol, breakX := -1, 0 // the place after the last space in the current row
	for p := range ms.pieces(line) {
		if p.x+p.width-cur.startX > width && p.col > cur.startCol {
			if breakCol > cur.startCol {
				cur.endCol = breakCol // wrap after the last space
				segs = append(segs, segment{startCol: breakCol, startX: breakX})
			} else {
				cur.endCol = p.col // no space in this row: cut here
				segs = append(segs, segment{startCol: p.col, startX: p.x})
			}
			cur = &segs[len(segs)-1]
			breakCol = -1
		}
		if strings.Trim(p.text, " ") == "" { // a space, or a tab (drawn as spaces)
			breakCol, breakX = p.col+p.chars, p.x+p.width
		}
		cur.endCol = p.col + p.chars
	}
	return segs
}

// cell is how one character is coloured. "" keeps the default colour.
type cell struct {
	fg, bg string
	bold   bool
}

// sgrCache holds the escape code that starts each cell style, so it is built once.
var sgrCache = map[cell]string{}

func (c cell) sgr() string {
	if s, ok := sgrCache[c]; ok {
		return s
	}
	st := ansi.Style{}
	if c.fg != "" {
		st = st.ForegroundColor(colorOf(c.fg))
	}
	if c.bg != "" {
		st = st.BackgroundColor(colorOf(c.bg))
	}
	if c.bold {
		st = st.Bold()
	}
	s := st.String()
	sgrCache[c] = s
	return s
}

func colorOf(s string) color.Color { return lipgloss.Color(s) }

// drawLine returns the part of line on screen when the view starts at screen column
// left and is width columns wide, padded with spaces to exactly width columns. A wide
// letter cut in half by an edge is drawn as spaces. No colours.
func (ms measure) drawLine(line string, left, width int) string {
	return ms.drawCells(line, left, width, math.MaxInt, nil, cell{})
}

// drawCells draws like drawLine, but stops before character endCol (the end of a
// wrapped segment) and colours each character with cellAt(col) (nil: no colours).
// The padding after the text gets the pad cell, so a highlighted line reaches the edge.
func (ms measure) drawCells(line string, left, width, endCol int, cellAt func(col int) cell, pad cell) string {
	if width <= 0 {
		return ""
	}
	var b strings.Builder
	used := 0
	current, open := cell{}, false
	setCell := func(c cell) {
		if open && c == current {
			return
		}
		if open {
			b.WriteString(ansi.ResetStyle)
		}
		open = c != (cell{})
		current = c
		if open {
			b.WriteString(c.sgr())
		}
	}
	for p := range ms.pieces(line) {
		if p.x >= left+width || p.col >= endCol {
			break // past the right edge: stop, so a very long line costs only what is shown
		}
		if p.x+p.width <= left {
			continue // scrolled off to the left
		}
		if cellAt != nil {
			setCell(cellAt(p.col))
		}
		shown := min(p.x+p.width, left+width) - max(p.x, left)
		if shown < p.width {
			b.WriteString(strings.Repeat(" ", shown))
		} else {
			b.WriteString(p.text)
		}
		used += shown
	}
	if used < width {
		setCell(pad)
		b.WriteString(strings.Repeat(" ", width-used))
	}
	if open {
		b.WriteString(ansi.ResetStyle)
	}
	return b.String()
}
