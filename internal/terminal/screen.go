package terminal

import (
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/charmbracelet/x/ansi"
)

// piece is one thing the screen draws for a line: a tab, or one visible letter.
// A visible letter can be several characters: 👍🏽 is 👍 plus a skin tone.
type piece struct {
	text  string // what to draw; a tab is already turned into spaces
	col   int    // character column where it starts in the line
	chars int    // how many characters it covers
	x     int    // screen column where it starts
	width int    // how many screen columns it takes
}

// pieces walks a line left to right the way the screen draws it. method must be the
// one the renderer uses, so wide letters (中, 👋) take the same room here as on screen.
//
//	"a\tb" → "a" at x 0, a tab drawn as 3 spaces at x 1, "b" at x 4
func pieces(line string, method ansi.Method) iter.Seq[piece] {
	return func(yield func(piece) bool) {
		rest := printable(line)
		col, x := 0, 0
		var state byte
		for rest != "" {
			seq, width, n, next := method.DecodeSequenceInString(rest, state, nil)
			state = next
			rest = rest[n:]

			p := piece{text: seq, col: col, chars: utf8.RuneCountInString(seq), x: x, width: width}
			if seq == "\t" {
				p.width = editor.TabSize - x%editor.TabSize // up to the next tab stop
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
func screenX(line string, col int, method ansi.Method) int {
	end := 0
	for p := range pieces(line, method) {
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
func colAt(line string, x int, method ansi.Method) int {
	end := 0
	for p := range pieces(line, method) {
		if x < p.x+p.width {
			return p.col
		}
		end = p.col + p.chars
	}
	return end
}

// drawLine returns the part of line that is on screen when the view starts at screen
// column left and is width columns wide, padded with spaces to exactly width columns.
// A wide letter cut in half by an edge is drawn as spaces.
func drawLine(line string, left, width int, method ansi.Method) string {
	if width <= 0 {
		return ""
	}
	var b strings.Builder
	used := 0
	for p := range pieces(line, method) {
		if p.x >= left+width {
			break // past the right edge: stop, so a very long line costs only what is shown
		}
		if p.x+p.width <= left {
			continue // scrolled off to the left
		}
		shown := min(p.x+p.width, left+width) - max(p.x, left)
		if shown < p.width {
			b.WriteString(strings.Repeat(" ", shown))
		} else {
			b.WriteString(p.text)
		}
		used += shown
	}
	b.WriteString(strings.Repeat(" ", max(0, width-used)))
	return b.String()
}
