package terminal

import (
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// Syntax colours come from Chroma, which knows hundreds of languages. Only the lines
// on screen are coloured, plus some lines above them, so that a comment or string that
// starts above the screen is still known. That keeps a 2M-line file fast.

const (
	contextLines   = 200     // at most this many lines above the screen are read for context...
	contextBytes   = 16_000  // ...and at most this much text (long lines: fewer lines)
	maxColourBytes = 256_000 // more text than this on screen (a giant line): no colours

	// Colouring slower than slowColouring (Chroma's Markdown on long paragraphs takes
	// ~18 ms) is not redone at every key: the last colours stay while typing, and are
	// redone recolourDelay after a key (see recolourMsg).
	slowColouring = 4 * time.Millisecond
	recolourDelay = 150 * time.Millisecond
)

// span colours characters [from, to) of one line.
type span struct {
	from, to int
	fg       string
	bold     bool
}

// highlighter colours one document. It remembers its last answer, because the screen
// is drawn after every key and most keys don't change the text.
type highlighter struct {
	lexer   chroma.Lexer // nil: a language Chroma doesn't know, or colours are off
	style   *chroma.Style
	colours map[chroma.TokenType]cell

	version, first, last int // what the cache below is for
	cache                map[int][]span
	slow                 bool // the last colouring took longer than slowColouring
	recolour             bool // redo the colours at the next draw even if slow
}

// wrongLexer lists file names Chroma matches to the wrong language. They get no colours.
// go.mod: Chroma gives every *.mod file AMPL and has no lexer for Go module files.
var wrongLexer = map[string]bool{"go.mod": true}

func newHighlighter(path, styleName string, on bool) *highlighter {
	h := &highlighter{style: styles.Get(styleName), colours: map[chroma.TokenType]cell{}}
	if name := filepath.Base(path); on && path != "" && !wrongLexer[name] {
		h.lexer = lexers.Match(name)
	}
	return h
}

// language is the name of the file's language for the status bar ("" if unknown).
func (h *highlighter) language() string {
	if h.lexer == nil || h.lexer.Config().Name == "plaintext" {
		return "" // "plaintext" (for .txt) says nothing and takes room
	}
	return h.lexer.Config().Name
}

// spans returns the colours of lines first to last (inclusive), by line.
func (h *highlighter) spans(d *editor.Document, first, last int) map[int][]span {
	if h.lexer == nil {
		return nil
	}
	sameView := h.cache != nil && h.first == first && h.last == last
	if sameView && (h.version == d.Version() || (h.slow && !h.recolour)) {
		return h.cache // unchanged, or slow: keep the last colours until the pause after typing
	}
	began := time.Now()
	h.version, h.first, h.last = d.Version(), first, last
	h.cache = h.tokenise(d.Buf(), contextStart(d.Buf(), first), first, last)
	h.slow, h.recolour = time.Since(began) > slowColouring, false
	return h.cache
}

// contextStart is the first line read for context above line first.
func contextStart(b *editor.Buffer, first int) int {
	from, size := first, 0
	for from > 0 && first-from < contextLines && size < contextBytes {
		from--
		size += len(b.Line(from))
	}
	return from
}

func (h *highlighter) tokenise(b *editor.Buffer, from, first, last int) (result map[int][]span) {
	lines := make([]string, 0, last-from+1)
	size := 0
	for row := from; row <= last && row < b.LineCount(); row++ {
		lines = append(lines, b.Line(row))
		size += len(b.Line(row))
	}
	if size > maxColourBytes {
		return nil
	}

	defer func() {
		if recover() != nil { // Chroma reports some lexer errors by panicking: show no colours
			result = nil
		}
	}()
	it, err := h.lexer.Tokenise(nil, strings.Join(lines, "\n"))
	if err != nil {
		return nil
	}

	result = map[int][]span{}
	row, col := from, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		c := h.colour(tok.Type)
		parts := strings.Split(tok.Value, "\n")
		for i, part := range parts {
			if i > 0 {
				row, col = row+1, 0
			}
			n := utf8.RuneCountInString(part)
			if n > 0 && row >= first && c != (cell{}) {
				result[row] = append(result[row], span{from: col, to: col + n, fg: c.fg, bold: c.bold})
			}
			col += n
		}
	}
	return result
}

// colour is the cell style of a token type in the theme's Chroma style.
func (h *highlighter) colour(t chroma.TokenType) cell {
	if c, ok := h.colours[t]; ok {
		return c
	}
	entry := h.style.Get(t)
	c := cell{bold: entry.Bold == chroma.Yes}
	if entry.Colour.IsSet() {
		c.fg = entry.Colour.String()
	}
	h.colours[t] = c
	return c
}
