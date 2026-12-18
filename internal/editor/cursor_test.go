package editor

import "testing"

func TestCursorMoves(t *testing.T) {
	// line 0: "    foo" (4 spaces), line 1: "a👋b", lines 2 and 3: "" (the file ends with a line break: Q2 B)
	b := NewBuffer([]byte("    foo\na👋b\n\n"))
	tests := []struct {
		name string
		from Pos
		move func(Pos, *Buffer) Pos
		want Pos
	}{
		{"left in a line", Pos{1, 2}, Pos.Left, Pos{1, 1}},
		{"left over an emoji is one step", Pos{1, 2}, Pos.Left, Pos{1, 1}},
		{"left at line start goes to the end of the line above", Pos{1, 0}, Pos.Left, Pos{0, 7}},
		{"left at the start of the file stays", Pos{0, 0}, Pos.Left, Pos{0, 0}},
		{"right in a line", Pos{1, 1}, Pos.Right, Pos{1, 2}},
		{"right at line end goes to the next line", Pos{0, 7}, Pos.Right, Pos{1, 0}},
		{"right at the end of the file stays", Pos{3, 0}, Pos.Right, Pos{3, 0}},
		{"home goes to the first letter", Pos{0, 7}, Pos.Home, Pos{0, 4}},
		{"home again goes to column 0", Pos{0, 4}, Pos.Home, Pos{0, 0}},
		{"home from column 0 goes to the first letter", Pos{0, 0}, Pos.Home, Pos{0, 4}},
		{"home inside the indentation", Pos{0, 2}, Pos.Home, Pos{0, 4}},
		{"home on a line without indentation", Pos{1, 3}, Pos.Home, Pos{1, 0}},
		{"home on an empty line", Pos{2, 0}, Pos.Home, Pos{2, 0}},
		{"end counts characters, not bytes", Pos{1, 0}, Pos.End, Pos{1, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.move(tt.from, b); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
