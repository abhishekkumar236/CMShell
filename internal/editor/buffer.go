package editor

import (
	"strings"
)

type Buffer struct {
	lines        []string
	linesEnding  string
	finalNewLine bool
}

func NewBuffer(data []byte) *Buffer {
	lines := strings.Split(string(data), "\n")

	finalNewLine := len(data) > 0 && data[len(data)-1] == '\n'
	if finalNewLine {
		lines = lines[:len(lines)-1] // drop the empty text after the last "\n"
	}

	// Only lines that had a "\n" after them can end in "\r\n".
	// The last line of a file without a final newline had nothing after it.
	followed := len(lines)
	if !finalNewLine {
		followed--
	}

	crlf, lf := 0, 0
	for i := range followed {
		if strings.HasSuffix(lines[i], "\r") {
			lines[i] = strings.TrimSuffix(lines[i], "\r")
			crlf++
		} else {
			lf++
		}
	}

	// Mixed files get the most common ending; a tie or no line break at all gives "\n".
	ending := "\n"
	if crlf > lf {
		ending = "\r\n"
	}

	return &Buffer{lines: lines, linesEnding: ending, finalNewLine: finalNewLine}
}

// Bytes turns the lines back into file bytes.
func (b *Buffer) Bytes() []byte {
	text := strings.Join(b.lines, b.linesEnding)
	if b.finalNewLine {
		text += b.linesEnding
	}
	return []byte(text)
}

// LineCount is the number of lines. An empty file has one empty line.
func (b *Buffer) LineCount() int { return len(b.lines) }

// Line returns line i (counted from 0) without its line ending.
func (b *Buffer) Line(i int) string { return b.lines[i] }

// LineEnding returns "\n" or "\r\n".
func (b *Buffer) LineEnding() string { return b.linesEnding }
