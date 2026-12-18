package editor

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// DefaultTabSize is how many screen columns a tab takes when the config sets nothing.
const DefaultTabSize = 4

// Indent says how a file is indented.
type Indent struct {
	Unit    string // one level: "\t", or spaces such as "  "
	YAML    bool   // YAML: a line ending in ":" or "|" opens a block, and tabs are never used
	TabSize int    // screen columns of a tab (0 means DefaultTabSize)
}

// Label is what the status bar shows, like VS Code: "Tabs" or "Spaces: 2".
func (in Indent) Label() string {
	if in.Unit == "\t" {
		return "Tabs"
	}
	return fmt.Sprintf("Spaces: %d", len(in.Unit))
}

// size is the width of one level in columns.
func (in Indent) size() int {
	if in.Unit == "\t" {
		return in.tabSize()
	}
	return len(in.Unit)
}

func (in Indent) tabSize() int {
	if in.TabSize <= 0 {
		return DefaultTabSize
	}
	return in.TabSize
}

// DetectIndent works out how a file is indented from its lines, like VS Code. A file
// with no indentation yet gets the usual style for its type: Go and Makefiles use tabs,
// YAML and JSON 2 spaces, anything else 4 spaces. YAML never gets tabs: YAML does not
// allow them for indentation. tabSize is the config's tab width, also used as the
// number of spaces for files that are not YAML or JSON.
func DetectIndent(b *Buffer, filename string, tabSize int) Indent {
	if tabSize <= 0 {
		tabSize = DefaultTabSize
	}
	name := strings.ToLower(filepath.Base(filename))
	ext := filepath.Ext(name)
	yaml := ext == ".yml" || ext == ".yaml"

	tabLines, spaceLines := 0, 0
	steps := map[int]int{} // how often the indentation grows by n spaces from one line to the next
	prev := 0              // leading spaces of the previous non-blank line

	// The first 10,000 lines are enough, and keep big files fast.
	for i := range min(b.LineCount(), 10_000) {
		line := b.Line(i)
		if strings.TrimSpace(line) == "" {
			continue // blank lines say nothing
		}
		spaces := len(line) - len(strings.TrimLeft(line, " "))
		switch {
		case line[0] == '\t':
			tabLines++
		case spaces > 0:
			spaceLines++
		}
		if grow := spaces - prev; grow >= 2 && grow <= 8 {
			steps[grow]++
		}
		prev = spaces
	}

	if tabLines > spaceLines && !yaml {
		return Indent{Unit: "\t", TabSize: tabSize}
	}
	if step := mostCommon(steps); step > 0 {
		return Indent{Unit: strings.Repeat(" ", step), YAML: yaml, TabSize: tabSize}
	}

	switch {
	case ext == ".go" || ext == ".mk" || name == "makefile" || name == "gnumakefile":
		return Indent{Unit: "\t", TabSize: tabSize}
	case yaml || ext == ".json":
		return Indent{Unit: "  ", YAML: yaml, TabSize: tabSize}
	default:
		return Indent{Unit: strings.Repeat(" ", tabSize), TabSize: tabSize}
	}
}

// mostCommon returns the key with the highest count, or 0 for an empty map. A map is
// walked in random order, so a tie must be broken on purpose: the smaller key wins.
func mostCommon(counts map[int]int) int {
	best := 0
	for n, c := range counts {
		if c > counts[best] || (c == counts[best] && n < best) {
			best = n
		}
	}
	return best
}

// closers maps each opening bracket to its closing one.
var closers = map[byte]byte{'{': '}', '[': ']', '(': ')'}

// Newline is Enter with smart indentation, like VS Code. It returns where the cursor goes.
//
//	"f() {}", Newline(0, 5, tabs) → "f() {" / "\t" / "}", cursor (1, 1)
//
// The rules:
//   - the new line starts with the indentation of the line it was split from;
//   - after { [ ( it gets one level more (in YAML also after ":" and "|" or ">");
//   - Enter between a pair like {} also puts the closing bracket on its own line;
//   - if only indentation was before the cursor, that line is left empty, not full of spaces.
func (b *Buffer) Newline(row, col int, in Indent) (int, int) {
	line := b.lines[row]
	before, after := line[:byteOffset(line, col)], line[byteOffset(line, col):]
	indent := before[:indentLen(before)]
	code := strings.TrimRight(before, " \t")

	newIndent := indent
	if opensBlock(code, in.YAML) {
		newIndent += in.Unit
	}
	text := "\n" + newIndent

	from := Pos{row, col}
	if code == "" {
		from.Col = 0 // only indentation before the cursor: don't leave it behind
	} else if closer, ok := closers[code[len(code)-1]]; ok && strings.HasPrefix(after, string(closer)) {
		text += "\n" + indent // Enter between a pair like {|}: the closer gets its own line
	}
	b.Replace(from, Pos{row, col}, text)
	return row + 1, utf8.RuneCountInString(newIndent)
}

// opensBlock reports whether a line (without trailing spaces) starts a block whose
// lines go one level deeper.
func opensBlock(code string, yaml bool) bool {
	if code == "" {
		return false
	}
	if _, ok := closers[code[len(code)-1]]; ok {
		return true
	}
	if !yaml {
		return false
	}
	// YAML: "key:" opens a mapping; "key: |" and "key: >" (also with - or +) a block of text.
	if strings.HasSuffix(code, ":") {
		return true
	}
	end := strings.TrimRight(code, "+-")
	return strings.HasSuffix(end, "|") || strings.HasSuffix(end, ">")
}

// Type inserts typed text. Typing } ] or ) right after the indentation (nothing else
// before the cursor) first removes one level, so the bracket lines up with the line
// that opened the block.
//
//	"\t\t", Type(0, 2, "}", tabs) → "\t}", cursor (0, 2)
func (b *Buffer) Type(row, col int, text string, in Indent) (int, int) {
	isCloser := text == "}" || text == "]" || text == ")"
	// The cursor must be at the END of the indentation: inside it, Outdent could remove
	// more than what is before the cursor.
	if isCloser && col > 0 && col == indentLen(b.lines[row]) {
		col -= b.Outdent(row, in)
	}
	return b.Insert(row, col, text)
}

// InsertTab is the Tab key: a tab character in tab-indented files, otherwise spaces up
// to the next indent stop. Stops are counted in characters, which matches the screen
// inside space indentation, where Tab is used.
//
//	"ab", InsertTab(0, 2, 4 spaces) → "ab  ", cursor (0, 4)
func (b *Buffer) InsertTab(row, col int, in Indent) (int, int) {
	if in.Unit == "\t" {
		return b.Insert(row, col, "\t")
	}
	size := in.size()
	return b.Insert(row, col, strings.Repeat(" ", size-col%size))
}

// Backspace is the Backspace key. With space indentation and only spaces before the
// cursor, it goes back to the previous indent stop, like VS Code; otherwise it removes
// one character (DeleteBefore).
//
//	"        x", Backspace(0, 8, 4 spaces) → "    x", cursor (0, 4)
func (b *Buffer) Backspace(row, col int, in Indent) (int, int) {
	line := b.lines[row]
	before := line[:byteOffset(line, col)]
	if col > 0 && in.Unit != "\t" && strings.Trim(before, " ") == "" {
		n := col % in.size()
		if n == 0 {
			n = in.size()
		}
		b.Replace(Pos{row, col - n}, Pos{row, col}, "")
		return row, col - n
	}
	return b.DeleteBefore(row, col)
}

// Outdent removes one level of indentation from the start of line row, like Shift+Tab,
// and returns how many characters it removed (0 if the line had none). With spaces it
// goes back to the previous indent stop: 6 spaces at size 4 become 4.
func (b *Buffer) Outdent(row int, in Indent) int {
	line := b.lines[row]
	n := 0
	if strings.HasPrefix(line, "\t") {
		n = 1
	} else {
		spaces := len(line) - len(strings.TrimLeft(line, " "))
		n = spaces % in.size()
		if n == 0 {
			n = min(spaces, in.size())
		}
	}
	if n > 0 {
		b.Replace(Pos{row, 0}, Pos{row, n}, "")
	}
	return n
}
