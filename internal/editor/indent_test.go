package editor

import "testing"

var (
	tabs    = Indent{Unit: "\t"}
	spaces2 = Indent{Unit: "  "}
	spaces4 = Indent{Unit: "    "}
	yaml2   = Indent{Unit: "  ", YAML: true}
)

func TestDetectIndent(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		content  string
		want     Indent
	}{
		{"Go file with tabs", "main.go", "func f() {\n\treturn\n}\n", tabs},
		{"Python with 4 spaces", "a.py", "def f():\n    return 1\n", spaces4},
		{"YAML with 2 spaces", "ci.yml", "a:\n  b:\n    c: 1\n", yaml2},
		{"JSON with 4 spaces", "a.json", "{\n    \"a\": 1\n}\n", spaces4},
		{"tabs win when most lines use them", "a.txt", "x\n\ta\n\tb\n  c\n", tabs},
		{"the most common step wins", "a.js", "a\n  b\n    c\n  d\ne\n    f\n", spaces2},
		{"a tie goes to the smaller step", "a.js", "a\n  b\nc\n    d\n", spaces2},
		{"YAML with tabs still gets spaces", "a.yaml", "a:\n\tb: 1\n", yaml2},
		{"new Go file", "main.go", "", tabs},
		{"new Makefile", "Makefile", "", tabs},
		{"new YAML file", "ci.yml", "", yaml2},
		{"upper-case extension", "CI.YAML", "", yaml2},
		{"new JSON file", "a.json", "", spaces2},
		{"new text file", "notes.txt", "", spaces4},
		{"a file with no indentation yet", "notes.txt", "one\ntwo\n", spaces4},
	}
	// The config's tab size decides the spaces for files that are not YAML or JSON.
	if got := DetectIndent(NewBuffer(nil), "notes.txt", 2); got.Unit != "  " || got.TabSize != 2 {
		t.Errorf("tab size 2: got %+v", got)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			want.TabSize = DefaultTabSize
			if got := DetectIndent(NewBuffer([]byte(tt.content)), tt.filename, 0); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

// indentCase is one row of the Newline, Backspace and InsertTab tables.
type indentCase struct {
	name             string
	start            string
	row, col         int
	in               Indent
	want             string
	wantRow, wantCol int
}

func TestNewline(t *testing.T) {
	tests := []indentCase{
		{"keeps tab indentation", "\tfoo", 0, 4, tabs, "\tfoo\n\t", 1, 1},
		{"keeps space indentation", "    foo", 0, 7, spaces4, "    foo\n    ", 1, 4},
		{"one level more after {", "func f() {", 0, 10, tabs, "func f() {\n\t", 1, 1},
		{"one level more after [ in JSON", "  \"a\": [", 0, 8, spaces2, "  \"a\": [\n    ", 1, 4},
		{"one level more after (", "call(", 0, 5, spaces4, "call(\n    ", 1, 4},
		{"between {} the brace moves down", "f() {}", 0, 5, tabs, "f() {\n\t\n}", 1, 1},
		{"between [] keeps the outer indentation", "  x = []", 0, 7, spaces2, "  x = [\n    \n  ]", 1, 4},
		{"YAML key: opens a block", "a:", 0, 2, yaml2, "a:\n  ", 1, 2},
		{"YAML run: | opens a block of text", "  run: |", 0, 8, yaml2, "  run: |\n    ", 1, 4},
		{"YAML >- opens a block of text", "d: >-", 0, 5, yaml2, "d: >-\n  ", 1, 2},
		{"YAML list item keeps its indentation", "  - name: x", 0, 11, yaml2, "  - name: x\n  ", 1, 2},
		{"a colon outside YAML is plain text", "Steps:", 0, 6, spaces4, "Steps:\n", 1, 0},
		{"text after the cursor moves down", "\tab", 0, 2, tabs, "\ta\n\tb", 1, 1},
		{"a line with only indentation is left empty", "    ", 0, 4, spaces4, "\n    ", 1, 4},
		{"at the start of an indented line", "    foo", 0, 4, spaces4, "\n    foo", 1, 4},
		{"at column 0", "foo", 0, 0, spaces4, "\nfoo", 1, 0},
		{"a CRLF file keeps CRLF", "a {\r\n", 0, 3, tabs, "a {\r\n\t\r\n", 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.Newline(tt.row, tt.col, tt.in)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

func TestType(t *testing.T) {
	tests := []struct {
		name    string
		start   string
		col     int
		text    string
		in      Indent
		want    string
		wantCol int
	}{
		{"} on an indented empty line steps back", "\t\t", 2, "}", tabs, "\t}", 2},
		{"] with spaces steps back one level", "    ", 4, "]", spaces2, "  ]", 3},
		{"} inside the indentation is just typed", "    y", 1, "}", spaces4, " }   y", 2},
		{") steps back too", "        ", 8, ")", spaces4, "    )", 5},
		{"} after text is just typed", "\tx", 2, "}", tabs, "\tx}", 3},
		{"} at column 0", "", 0, "}", tabs, "}", 1},
		{"a letter never steps back", "\t\t", 2, "a", tabs, "\t\ta", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.Type(0, tt.col, tt.text, tt.in)
			checkEdit(t, b, row, col, tt.want, 0, tt.wantCol)
		})
	}
}

func TestBackspace(t *testing.T) {
	tests := []indentCase{
		{"back to the previous indent stop", "        x", 0, 8, spaces4, "    x", 0, 4},
		{"from between two stops", "      x", 0, 6, spaces4, "    x", 0, 4},
		{"2-space YAML", "    - a", 0, 4, yaml2, "  - a", 0, 2},
		{"text before the cursor: one character", "  ab", 0, 4, spaces2, "  a", 0, 3},
		{"tab-indented file: one character", "\t\tx", 0, 2, tabs, "\tx", 0, 1},
		{"start of a line joins it to the line above", "a\n  b", 1, 0, spaces2, "a  b", 0, 1},
		{"start of the file: nothing", "x", 0, 0, spaces4, "x", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.Backspace(tt.row, tt.col, tt.in)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

func TestInsertTab(t *testing.T) {
	tests := []indentCase{
		{"tab-indented file gets a tab", "x", 0, 0, tabs, "\tx", 0, 1},
		{"spaces from column 0", "", 0, 0, spaces4, "    ", 0, 4},
		{"spaces only up to the next stop", "ab", 0, 2, spaces4, "ab  ", 0, 4},
		{"YAML: 2 spaces, never a tab", "  ", 0, 2, yaml2, "    ", 0, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.InsertTab(tt.row, tt.col, tt.in)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

func TestOutdent(t *testing.T) {
	tests := []struct {
		name        string
		start       string
		in          Indent
		want        string
		wantRemoved int
	}{
		{"one tab", "\t\tx", tabs, "\tx", 1},
		{"one level of spaces", "        x", spaces4, "    x", 4},
		{"back to the previous stop", "      x", spaces4, "    x", 2},
		{"less than one level", "  x", spaces4, "x", 2},
		{"no indentation", "x", spaces4, "x", 0},
		{"empty line", "", tabs, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			removed := b.Outdent(0, tt.in)
			if got := b.Line(0); got != tt.want || removed != tt.wantRemoved {
				t.Errorf("got %q (removed %d), want %q (removed %d)", got, removed, tt.want, tt.wantRemoved)
			}
		})
	}
}

func TestIndentLabel(t *testing.T) {
	if got := tabs.Label(); got != "Tabs" {
		t.Errorf("tabs: got %q", got)
	}
	if got := yaml2.Label(); got != "Spaces: 2" {
		t.Errorf("2 spaces: got %q", got)
	}
}
