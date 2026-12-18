package editor

import "testing"

func TestCursorMoves(t *testing.T) {
	// line 0: "    foo" (4 spaces), line 1: "a👋b", line 2: "" (empty)
	b := NewBuffer([]byte("    foo\na👋b\n\n"))
	tests := []struct {
		name string
		from Cursor
		move func(Cursor, *Buffer) Cursor
		want Cursor
	}{
		{"left in a line", Cursor{1, 2}, Cursor.Left, Cursor{1, 1}},
		{"left over an emoji is one step", Cursor{1, 2}, Cursor.Left, Cursor{1, 1}},
		{"left at line start goes to the end of the line above", Cursor{1, 0}, Cursor.Left, Cursor{0, 7}},
		{"left at the start of the file stays", Cursor{0, 0}, Cursor.Left, Cursor{0, 0}},
		{"right in a line", Cursor{1, 1}, Cursor.Right, Cursor{1, 2}},
		{"right at line end goes to the next line", Cursor{0, 7}, Cursor.Right, Cursor{1, 0}},
		{"right at the end of the file stays", Cursor{2, 0}, Cursor.Right, Cursor{2, 0}},
		{"home goes to the first letter", Cursor{0, 7}, Cursor.Home, Cursor{0, 4}},
		{"home again goes to column 0", Cursor{0, 4}, Cursor.Home, Cursor{0, 0}},
		{"home from column 0 goes to the first letter", Cursor{0, 0}, Cursor.Home, Cursor{0, 4}},
		{"home inside the indentation", Cursor{0, 2}, Cursor.Home, Cursor{0, 4}},
		{"home on a line without indentation", Cursor{1, 3}, Cursor.Home, Cursor{1, 0}},
		{"home on an empty line", Cursor{2, 0}, Cursor.Home, Cursor{2, 0}},
		{"end counts characters, not bytes", Cursor{1, 0}, Cursor.End, Cursor{1, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.move(tt.from, b); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
