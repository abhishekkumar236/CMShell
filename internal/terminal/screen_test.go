package terminal

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const (
	byChar   = ansi.WcWidth       // each character measured on its own: 👍🏽 = 2 + 2
	byLetter = ansi.GraphemeWidth // each visible letter measured as a whole: 👍🏽 = 2
)

func TestScreenX(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		col    int
		method ansi.Method
		want   int
	}{
		{"plain text", "abc", 2, byChar, 2},
		{"a tab goes to the next stop (4)", "\tx", 1, byChar, 4},
		{"a tab after 1 letter takes 3 columns", "a\tx", 2, byChar, 4},
		{"two tabs", "\t\tx", 2, byChar, 8},
		{"a wide letter takes 2 columns", "中x", 1, byChar, 2},
		{"skin-tone emoji by character", "👍🏽x", 2, byChar, 4},
		{"skin-tone emoji by visible letter", "👍🏽x", 2, byLetter, 2},
		{"inside a two-character letter: its start", "a👍🏽", 2, byLetter, 1},
		{"escape is shown as one symbol", "\x1b[1mx", 4, byChar, 4},
		{"a broken byte is one column", "\xffx", 1, byChar, 1},
		{"end of the line", "ab", 2, byChar, 2},
		{"empty line", "", 0, byChar, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (measure{tt.method, 4}).screenX(tt.line, tt.col); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestColAt(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		x      int
		method ansi.Method
		want   int
	}{
		{"plain text", "abc", 1, byChar, 1},
		{"inside a tab: the tab", "\tx", 2, byChar, 0},
		{"just after a tab", "\tx", 4, byChar, 1},
		{"second half of a wide letter: that letter", "中b", 1, byChar, 0},
		{"after a wide letter", "中b", 2, byChar, 1},
		{"after a skin-tone emoji by visible letter", "👍🏽x", 2, byLetter, 2},
		{"past the end: end of the line", "ab", 9, byChar, 2},
		{"empty line", "", 5, byChar, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (measure{tt.method, 4}).colAt(tt.line, tt.x); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// colAt must undo screenX for every character, or Up/Down would drift.
func TestColAtUndoesScreenX(t *testing.T) {
	line := "a\t中👍🏽नमस्ते\x1b\xffz"
	for _, method := range []ansi.Method{byChar, byLetter} {
		for col := range len([]rune(line)) + 1 {
			ms := measure{method, 4}
			x := ms.screenX(line, col)
			back := ms.colAt(line, x)
			// a column inside a multi-character letter comes back as that letter's start
			if ms.screenX(line, back) != x {
				t.Errorf("method %d, col %d: x %d, back to col %d at x %d", method, col, x, back, ms.screenX(line, back))
			}
		}
	}
}

func TestDrawLine(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		left, width int
		want        string
	}{
		{"short line is padded", "ab", 0, 5, "ab   "},
		{"long line is cut", "abcdef", 0, 3, "abc"},
		{"scrolled right", "abcdef", 2, 3, "cde"},
		{"tabs become spaces to the stop", "a\tb", 0, 6, "a   b "},
		{"wide letter cut by the right edge", "a中", 0, 2, "a "},
		{"wide letter cut by the left edge", "中b", 1, 2, " b"},
		{"control characters become symbols", "a\x1b\rb", 0, 4, "a␛␍b"},
		{"a broken byte becomes �", "a\xffb", 0, 3, "a�b"},
		{"no room", "abc", 0, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (measure{byChar, 4}).drawLine(tt.line, tt.left, tt.width); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSegmentsForWordWrap(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		width int
		want  []segment
	}{
		{"fits", "short", 10, []segment{{0, 5, 0}}},
		{"empty line is one empty row", "", 10, []segment{{0, 0, 0}}},
		{"breaks after the last space", "hello big world", 10, []segment{{0, 10, 0}, {10, 15, 10}}},
		{"a long word is cut", "abcdefghijkl", 5, []segment{{0, 5, 0}, {5, 10, 5}, {10, 12, 10}}},
		{"a wide letter never splits", "ab中", 3, []segment{{0, 2, 0}, {2, 3, 2}}},
		{"a tab is a place to break", "aaa\tbbb", 5, []segment{{0, 4, 0}, {4, 7, 4}}},
		{"a letter wider than the row still gets a row", "中中", 1, []segment{{0, 1, 0}, {1, 2, 2}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := measure{byChar, 4}.segments(tt.line, tt.width)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// Coloured drawing must show exactly the same text as plain drawing.
func TestDrawCellsSameTextAsDrawLine(t *testing.T) {
	ms := measure{byChar, 4}
	colourOf := func(col int) cell { return cell{fg: []string{"#ff0000", "#00ff00"}[col%2], bg: "#000000"} }
	for _, line := range []string{"", "abc", "\tx中👍🏽\x1b[0m", strings.Repeat("long ", 30)} {
		for _, left := range []int{0, 1, 3} {
			plain := ms.drawLine(line, left, 20)
			coloured := ms.drawCells(line, left, 20, math.MaxInt, colourOf, cell{bg: "#111111"})
			if got := ansi.Strip(coloured); got != plain {
				t.Errorf("%q from %d: coloured %q, plain %q", line, left, got, plain)
			}
		}
	}
	// endCol stops a wrapped row early; the rest is padding.
	if got := ms.drawCells("hello world", 6, 10, 9, nil, cell{}); got != "wor       " {
		t.Errorf("endCol: got %q", got)
	}
}
