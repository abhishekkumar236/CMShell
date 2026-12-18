package editor

import (
	"slices"
	"strings"
	"testing"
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
		{"only a newline", "\n", []string{""}, "\n"},
		{"unix, no final newline", "a\nb", []string{"a", "b"}, "\n"},
		{"windows", "a\r\nb\r\n", []string{"a", "b"}, "\r\n"},
		{"lone CR is text", "a\r", []string{"a\r"}, "\n"},
		{"mixed, CRLF majority", "a\r\nb\r\nc\n", []string{"a", "b", "c"}, "\r\n"},
		{"mixed tie goes to LF", "a\nb\r\n", []string{"a", "b"}, "\n"},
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
