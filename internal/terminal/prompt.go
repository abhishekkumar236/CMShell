package terminal

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/charmbracelet/x/ansi"
)

// field is a one-line text box: the Find text, a file name, the palette filter.
type field struct {
	text []rune
	col  int // cursor position in text
}

func (f *field) String() string { return string(f.text) }

// set replaces the text and puts the cursor at its end.
func (f *field) set(s string) {
	f.text = []rune(s)
	f.col = len(f.text)
}

// insert types s at the cursor. Only the first line of a paste is used: a field has one line.
func (f *field) insert(s string) {
	s = editor.NormalizeBreaks(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	r := []rune(s)
	f.text = append(f.text[:f.col], append(r, f.text[f.col:]...)...)
	f.col += len(r)
}

// key handles the editing keys of a text box and reports whether it used the key.
func (f *field) key(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "left":
		f.col = max(0, f.col-1)
	case "right":
		f.col = min(len(f.text), f.col+1)
	case "home":
		f.col = 0
	case "end":
		f.col = len(f.text)
	case "backspace":
		if f.col > 0 {
			f.text = append(f.text[:f.col-1], f.text[f.col:]...)
			f.col--
		}
	case "delete":
		if f.col < len(f.text) {
			f.text = append(f.text[:f.col], f.text[f.col+1:]...)
		}
	case "ctrl+backspace":
		f.text, f.col = f.text[f.col:], 0
	default:
		if msg.Text == "" {
			return false
		}
		f.insert(msg.Text)
	}
	return true
}

// view draws the box in width columns, scrolled so the cursor shows, and returns the
// cursor's screen column inside it.
func (f *field) view(width int) (string, int) {
	if width <= 0 {
		return "", 0
	}
	before := string(f.text[:f.col])
	x := ansi.StringWidth(before)
	left := max(0, x-width+1) // scroll when the cursor would be past the right edge
	plain := measure{method: ansi.WcWidth, tabSize: 1}
	return plain.drawLine(string(f.text), left, width), x - left
}

// prompt asks for one line of text in the bottom row: Go to line, Save As, a new
// file's name. Enter calls submit; Esc cancels.
type prompt struct {
	label  string
	input  field
	submit func(m *Model, value string) tea.Cmd
}

// confirm asks a question answered with one key: y, n, or Esc to cancel.
type confirm struct {
	question string
	yes, no  func(m *Model) tea.Cmd // no == nil: n works like Esc
}

// finder is the Find (and Replace) bar.
type finder struct {
	query, with   field
	replacing     bool // the Replace box is shown (Ctrl+H)
	inReplace     bool // typing goes to the Replace box
	caseSensitive bool // Alt+C
	count         int  // matches in the file, up to maxCount
	origin        editor.Pos
}

// maxCount is where counting matches stops, so a huge file stays quick: "9999+".
const maxCount = 9999

// input is the box typing goes to.
func (f *finder) input() *field {
	if f.inReplace {
		return &f.with
	}
	return &f.query
}
