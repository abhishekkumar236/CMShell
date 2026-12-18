package terminal

import (
	"strconv"

	"github.com/abhishekkumar236/cmshell/internal/editor"
)

// The screen, top to bottom: the tab bar, the text rows, the status bar, and the bottom
// row (shortcut hints, or the Find bar, a question, a prompt). With the file explorer
// open, it takes the left side of the tab bar and text rows.

// textRows is how many rows of text fit.
func (m *Model) textRows() int { return max(1, m.height-3) }

// sidebarWidth is the explorer's width, or 0 when it is hidden or the window is too narrow.
func (m *Model) sidebarWidth() int {
	if !m.sidebar || m.explorer == nil || m.width < 50 {
		return 0
	}
	return min(32, max(20, m.width/4))
}

// editorLeft is the first screen column of the editor: after the explorer and its border.
func (m *Model) editorLeft() int {
	if w := m.sidebarWidth(); w > 0 {
		return w + 1
	}
	return 0
}

func (m *Model) editorWidth() int { return m.width - m.editorLeft() }

// gutter is the width of the line-number column: enough digits for the last line.
func (m *Model) gutter() int { return max(3, len(strconv.Itoa(m.buf().LineCount()))) }

// textWidth is how many columns are left for text after the line numbers and a space.
func (m *Model) textWidth() int { return m.editorWidth() - m.gutter() - 1 }

// segs is how line row is cut into screen rows: with word wrap, as many as it needs;
// without, one.
func (m *Model) segs(row int) []segment {
	w := m.textWidth()
	if !m.wrap || w <= 0 {
		return noWrap
	}
	// One key press asks for the same lines many times (scrolling, the cursor, drawing),
	// and cutting a long line walks all of it: remember the answers until the text, the
	// width or the way of measuring changes.
	key := wrapKey{m.doc(), m.doc().Version(), w, m.ms}
	if m.wrapCache.key != key {
		m.wrapCache = wrapCache{key: key, rows: map[int][]segment{}}
	}
	if segs, ok := m.wrapCache.rows[row]; ok {
		return segs
	}
	segs := m.ms.segments(m.line(row), w)
	m.wrapCache.rows[row] = segs
	return segs
}

// wrapCache holds the wrapped rows of lines for one version of one document.
type wrapCache struct {
	key  wrapKey
	rows map[int][]segment
}

type wrapKey struct {
	doc     *editor.Document
	version int
	width   int
	ms      measure
}

// segOf finds the screen row of line row that shows column col. A column where one
// row ends and the next starts belongs to the next one; the end of the line to the last.
func (m *Model) segOf(row, col int) (int, segment) {
	segs := m.segs(row)
	for i, s := range segs {
		if col < s.endCol || i == len(segs)-1 {
			return i, s
		}
	}
	return 0, segs[0] // not reached: the loop always returns on the last segment
}

// vpos is a screen row of text: line row, and which of its wrapped rows.
type vpos struct{ row, seg int }

func (a vpos) before(b vpos) bool { return a.row < b.row || (a.row == b.row && a.seg < b.seg) }

// cursorVpos is the screen row the cursor is on.
func (m *Model) cursorVpos() vpos {
	c := m.doc().Cursor
	i, _ := m.segOf(c.Row, c.Col)
	return vpos{c.Row, i}
}

// stepBy moves n screen rows down (n < 0: up), stopping at the first and last rows.
func (m *Model) stepBy(v vpos, n int) vpos {
	last := m.buf().LineCount() - 1
	if !m.wrap {
		return vpos{max(0, min(last, v.row+n)), 0} // one row per line: plain arithmetic, even for 3M lines
	}
	for ; n > 0; n-- {
		switch {
		case v.seg+1 < len(m.segs(v.row)):
			v.seg++
		case v.row < last:
			v = vpos{v.row + 1, 0}
		default:
			return v
		}
	}
	for ; n < 0; n++ {
		switch {
		case v.seg > 0:
			v.seg--
		case v.row > 0:
			v = vpos{v.row - 1, len(m.segs(v.row-1)) - 1}
		default:
			return v
		}
	}
	return v
}

// distance counts screen rows from a down to b, stopping at limit.
func (m *Model) distance(a, b vpos, limit int) int {
	if !m.wrap || b.row-a.row > limit {
		return min(limit, b.row-a.row) // each line takes at least one row
	}
	n := 0
	for a.before(b) && n < limit {
		a = m.stepBy(a, 1)
		n++
	}
	return n
}

// posAt is the text position on screen row v closest to screen column x (counted from
// the start of that row).
func (m *Model) posAt(v vpos, x int) editor.Pos {
	segs := m.segs(v.row)
	seg := segs[v.seg]
	col := m.ms.colAt(m.line(v.row), seg.startX+x)
	if v.seg < len(segs)-1 && col >= seg.endCol {
		col = seg.endCol - 1 // stay on this row: its end is the next row's start
	}
	return editor.Pos{Row: v.row, Col: max(col, seg.startCol)}
}

// vertical is Up (delta -1) and Down (+1): one screen row, keeping the column the
// cursor had, like VS Code. Up on the first row goes to the start of the file and Down
// on the last row to its end.
func (m *Model) vertical(delta int, extend bool) {
	d := m.doc()
	from := m.cursorVpos()
	to := m.stepBy(from, delta)
	if to == from {
		if delta < 0 {
			d.MoveTo(editor.Pos{}, extend)
		} else {
			d.MoveTo(d.Buf().End(), extend)
		}
		m.moved()
		return
	}
	d.MoveTo(m.posAt(to, m.cur().wantX), extend)
	m.scrollToCursor()
}

// page is Page Up (dir -1) and Page Down (+1): the view and the cursor move together
// by one screen of rows.
func (m *Model) page(dir int, extend bool) {
	t := m.cur()
	top := m.stepBy(vpos{t.top, t.topSeg}, dir*m.textRows())
	t.top, t.topSeg = top.row, top.seg
	from := m.cursorVpos()
	to := m.stepBy(from, dir*m.textRows())
	if to == from {
		m.vertical(dir, extend) // already on the first or last page
		return
	}
	m.doc().MoveTo(m.posAt(to, t.wantX), extend)
	m.scrollToCursor()
}

// scrollToCursor scrolls just enough to keep the cursor on screen.
func (m *Model) scrollToCursor() {
	t, d := m.cur(), m.doc()
	rows := m.textRows()
	lines := m.buf().LineCount()

	// The text may have changed since the last scroll: keep the top row valid.
	top := vpos{max(0, min(t.top, lines-1)), t.topSeg}
	top.seg = max(0, min(top.seg, len(m.segs(top.row))-1))
	if !m.wrap {
		top = vpos{max(0, min(top.row, lines-rows)), 0} // no empty rows below the last line
	}

	cur := m.cursorVpos()
	if cur.before(top) {
		top = cur
	} else if m.distance(top, cur, rows) >= rows {
		top = m.stepBy(cur, -(rows - 1))
	}
	t.top, t.topSeg = top.row, top.seg

	// Sideways, only without word wrap.
	left := 0
	if w := m.textWidth(); !m.wrap && w > 0 {
		left = m.leftFor(t, m.ms.screenX(m.line(d.Cursor.Row), d.Cursor.Col), w)
	}
	t.left = left
}

// leftFor keeps the view's first column, or moves it just enough to show column x.
func (m *Model) leftFor(t *tab, x, width int) int {
	left := t.left
	if x < left {
		left = x
	}
	if x >= left+width {
		left = x - width + 1
	}
	return left
}
