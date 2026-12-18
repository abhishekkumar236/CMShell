package editor

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Every file whose line endings are all the same must come back byte for byte.
func TestRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty file", ""},
		{"only a newline", "\n"},
		{"unix endings", "a\nb\nc\n"},
		{"no final newline", "a\nb"},
		{"windows endings", "a\r\nb\r\n"},
		{"tabs stay tabs", "func main() {\n\tprintln(1)\n}\n"},
		{"lone CR at the very end", "a\r"},
		{"CR inside a line", "x\ry\n"},
		{"blank lines only", "\n\n\n"},
		{"UTF-8 BOM", "\xef\xbb\xbfhello\n"},
		{"invalid UTF-8 bytes", "\xff\xfe not utf-8\n"},
		{"Hindi and emoji", "नमस्ते 👋\n"},
		{"20,000 lines", strings.Repeat("line\n", 20_000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(NewBuffer([]byte(tt.input)).Bytes())
			if got != tt.input {
				t.Errorf("round trip changed the file:\n got  %q\n want %q", got, tt.input)
			}
		})
	}
}

func TestNewBuffer(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		lines  []string
		ending string
	}{
		{"empty file", "", []string{""}, "\n"},
		{"only a newline: two empty lines (Q2 B)", "\n", []string{"", ""}, "\n"},
		{"unix, no final newline", "a\nb", []string{"a", "b"}, "\n"},
		{"windows, final newline gives an empty last line", "a\r\nb\r\n", []string{"a", "b", ""}, "\r\n"},
		{"lone CR is text", "a\r", []string{"a\r"}, "\n"},
		{"mixed, CRLF majority", "a\r\nb\r\nc\n", []string{"a", "b", "c", ""}, "\r\n"},
		{"mixed tie goes to LF", "a\nb\r\n", []string{"a", "b", ""}, "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.input))
			var got []string
			for i := range b.LineCount() {
				got = append(got, b.Line(i))
			}
			if !slices.Equal(got, tt.lines) {
				t.Errorf("lines: got %q, want %q", got, tt.lines)
			}
			if b.LineEnding() != tt.ending {
				t.Errorf("ending: got %q, want %q", b.LineEnding(), tt.ending)
			}
		})
	}
}

// Mixed files are not in the round-trip table: saving gives every line the most common ending.
func TestMixedEndingsAreNormalized(t *testing.T) {
	got := string(NewBuffer([]byte("a\r\nb\r\nc\n")).Bytes())
	if want := "a\r\nb\r\nc\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// checkEdit compares the text and the returned cursor position with what we want.
func checkEdit(t *testing.T, b *Buffer, row, col int, want string, wantRow, wantCol int) {
	t.Helper()
	if got := string(b.Bytes()); got != want {
		t.Errorf("text: got %q, want %q", got, want)
	}
	if row != wantRow || col != wantCol {
		t.Errorf("cursor: got (%d, %d), want (%d, %d)", row, col, wantRow, wantCol)
	}
	if b.LineCount() < 1 {
		t.Error("the buffer has no lines; it must always keep at least one")
	}
}

func TestInsert(t *testing.T) {
	tests := []struct {
		name             string
		start            string
		row, col         int
		text             string
		want             string
		wantRow, wantCol int
	}{
		{"middle", "hllo", 0, 1, "e", "hello", 0, 2},
		{"start of line", "ello", 0, 0, "h", "hello", 0, 1},
		{"end of line", "hell", 0, 4, "o", "hello", 0, 5},
		{"empty file", "", 0, 0, "a", "a", 0, 1},
		{"second line", "ab\ncd", 1, 1, "X", "ab\ncXd", 1, 2},
		{"several characters", "ad", 0, 1, "bc", "abcd", 0, 3},
		{"after Hindi: 6 characters, 18 bytes", "नमस्ते", 0, 6, "!", "नमस्ते!", 0, 7},
		{"after an emoji: 1 character, 4 bytes", "a👋b", 0, 2, "c", "a👋cb", 0, 3},
		{"after an invalid byte", "a\xffb", 0, 2, "X", "a\xffXb", 0, 3},
		{"windows file keeps CRLF", "a\r\nb", 1, 0, "X", "a\r\nXb", 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.Insert(tt.row, tt.col, tt.text)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

// editCase is one row of the SplitLine, DeleteAt and DeleteBefore tables.
type editCase struct {
	name             string
	start            string
	row, col         int
	want             string
	wantRow, wantCol int
}

func TestSplitLine(t *testing.T) {
	tests := []editCase{
		{"middle", "hello", 0, 2, "he\nllo", 1, 0},
		{"start of line", "hello", 0, 0, "\nhello", 1, 0},
		{"end of line", "hello", 0, 5, "hello\n", 1, 0},
		{"empty file", "", 0, 0, "\n", 1, 0},
		{"after an emoji", "a👋b", 0, 2, "a👋\nb", 1, 0},
		{"windows file keeps CRLF", "ab\r\ncd", 1, 1, "ab\r\nc\r\nd", 2, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.SplitLine(tt.row, tt.col)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

func TestDeleteAt(t *testing.T) {
	tests := []editCase{
		{"middle", "hello", 0, 1, "hllo", 0, 1},
		{"a whole emoji", "a👋b", 0, 1, "ab", 0, 1},
		{"one Hindi character (the vowel sign)", "नमस्ते", 0, 5, "नमस्त", 0, 5},
		{"end of line pulls the next line up", "ab\ncd", 0, 2, "abcd", 0, 2},
		{"empty line in the middle", "ab\n\ncd", 1, 0, "ab\ncd", 1, 0},
		{"end of file: nothing to delete", "ab", 0, 2, "ab", 0, 2},
		{"empty file", "", 0, 0, "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.DeleteAt(tt.row, tt.col)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

func TestDeleteBefore(t *testing.T) {
	tests := []editCase{
		{"middle", "hello", 0, 2, "hllo", 0, 1},
		{"a whole emoji", "a👋b", 0, 2, "ab", 0, 1},
		{"start of line joins the line above", "ab\ncd", 1, 0, "abcd", 0, 2},
		{"join counts characters, not bytes", "नमस्ते\nx", 1, 0, "नमस्तेx", 0, 6},
		{"windows file", "ab\r\ncd", 1, 0, "abcd", 0, 2},
		{"start of file: nothing to delete", "ab", 0, 0, "ab", 0, 0},
		{"empty file", "", 0, 0, "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.DeleteBefore(tt.row, tt.col)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}

// Typing then Backspace, and Enter then Backspace, must give back the exact original at
// every position: this checks the character-to-byte conversion everywhere in a line.
func TestEditThenBackspaceRestoresText(t *testing.T) {
	original := "a👋न\tz\r\nsecond line"
	for row := range 2 {
		lineLen := utf8.RuneCountInString(NewBuffer([]byte(original)).Line(row))
		for col := range lineLen + 1 {
			b := NewBuffer([]byte(original))
			r, c := b.Insert(row, col, "X")
			b.DeleteBefore(r, c)
			if got := string(b.Bytes()); got != original {
				t.Errorf("type + Backspace at (%d, %d): got %q", row, col, got)
			}

			b = NewBuffer([]byte(original))
			r, c = b.SplitLine(row, col)
			b.DeleteBefore(r, c)
			if got := string(b.Bytes()); got != original {
				t.Errorf("Enter + Backspace at (%d, %d): got %q", row, col, got)
			}
		}
	}
}

func TestLineLen(t *testing.T) {
	b := NewBuffer([]byte("héllo\nनमस्ते 👋\n\n"))
	for row, want := range []int{5, 8, 0} {
		if got := b.LineLen(row); got != want {
			t.Errorf("line %d: got %d characters, want %d", row, got, want)
		}
	}
}

// A paste can bring any kind of line break; the file keeps its own.
func TestInsertText(t *testing.T) {
	tests := []struct {
		name             string
		start            string
		row, col         int
		text             string
		want             string
		wantRow, wantCol int
	}{
		{"no line break", "ad", 0, 1, "bc", "abcd", 0, 3},
		{"LF", "ad", 0, 1, "b\nc", "ab\ncd", 1, 1},
		{"CRLF does not double", "ad", 0, 1, "b\r\nc", "ab\ncd", 1, 1},
		{"lone CR", "ad", 0, 1, "b\rc", "ab\ncd", 1, 1},
		{"ends with a line break", "x", 0, 0, "a\n", "a\nx", 1, 0},
		{"into a CRLF file", "ad\r\n", 0, 1, "b\nc", "ab\r\ncd\r\n", 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuffer([]byte(tt.start))
			row, col := b.InsertText(tt.row, tt.col, tt.text)
			checkEdit(t, b, row, col, tt.want, tt.wantRow, tt.wantCol)
		})
	}
}
