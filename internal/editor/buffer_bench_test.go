package editor

import (
	"path/filepath"
	"strings"
	"testing"
)

// Run with: go test ./internal/editor/ -run XXX -bench . -benchmem
// Targets (plan step 4): a keystroke under 16 ms up to 3M lines; 1M lines open under 0.5 s.

// logLines makes n lines that look like a log file (about 90 bytes each).
func logLines(n int) []byte {
	line := "2026-12-18T10:00:00Z INFO request handled path=/api/v1/users status=200 duration=12ms\n"
	return []byte(strings.Repeat(line, n))
}

func BenchmarkOpen1MLines(b *testing.B) {
	data := logLines(1_000_000)
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		NewDocument("app.log", data, 4)
	}
}

// Enter in the middle of 3M lines: every line after it moves down one place.
func BenchmarkEnterMiddleOf3MLines(b *testing.B) {
	d := NewDocument("app.log", logLines(3_000_000), 4)
	d.MoveTo(Pos{1_500_000, 10}, false)
	for b.Loop() {
		d.Enter()
		d.Undo() // keep the file the same size for the next round
	}
}

// Typing one letter in the middle of 3M lines: only that line changes.
func BenchmarkTypeMiddleOf3MLines(b *testing.B) {
	d := NewDocument("app.log", logLines(3_000_000), 4)
	d.MoveTo(Pos{1_500_000, 10}, false)
	for b.Loop() {
		d.Type("x")
	}
}

// One 20 MB line (minified JSON): each keystroke copies the whole line (limit L2).
func BenchmarkTypeIn20MBLine(b *testing.B) {
	d := NewDocument("min.json", []byte(strings.Repeat(`{"a":1},`, 20<<20/8)), 4)
	d.MoveTo(Pos{0, 10 << 20}, false)
	for b.Loop() {
		d.Type("x")
	}
}

// Saving a 300 MB file; -benchmem shows the extra memory per save (limit L1).
func BenchmarkSave300MB(b *testing.B) {
	buf := NewBuffer(logLines(3_400_000))
	path := filepath.Join(b.TempDir(), "big.log")
	b.SetBytes(int64(len(buf.Bytes())))
	for b.Loop() {
		if err := Save(path, buf); err != nil {
			b.Fatal(err)
		}
	}
}

// Find in a 3M-line file: the worst case is a word that isn't there.
func BenchmarkCountMatches3MLines(b *testing.B) {
	buf := NewBuffer(logLines(3_000_000))
	for b.Loop() {
		buf.CountMatches("nothere", false, 10_000)
	}
}
