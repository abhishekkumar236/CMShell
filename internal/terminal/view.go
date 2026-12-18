package terminal

import (
	"fmt"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/charmbracelet/x/ansi"
)

func (m *Model) View() tea.View {
	content, cursor := m.draw()
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = m.doc().Name() + " - cmshell"
	if cursor != nil {
		v.Cursor = tea.NewCursor(cursor.x, cursor.y)
		v.Cursor.Shape = tea.CursorBar
	}
	return v
}

type point struct{ x, y int }

// draw builds the screen: exactly one string per terminal row, each exactly as wide as
// the window, so nothing wraps or scrolls away. It also says where the cursor goes
// (nil: hidden).
func (m *Model) draw() (string, *point) {
	// Nothing to draw until the first WindowSizeMsg tells us the window size.
	if m.width <= 0 || m.height <= 0 {
		return "", nil
	}
	var cursor *point

	editorRows := append([]string{m.tabBar()}, m.textArea()...)
	if c := m.editorCursor(); c != nil && m.focus == focusEditor {
		cursor = &point{m.editorLeft() + c.x, 1 + c.y}
	}
	if m.picker != nil {
		var x int
		x = m.drawPicker(editorRows[1:])
		cursor = &point{m.editorLeft() + x, 1}
	}

	rows := make([]string, 0, m.height)
	if w := m.sidebarWidth(); w > 0 {
		side := m.sidebarRows(w, len(editorRows))
		border := cell{fg: m.theme.LineNumber, bg: m.theme.Bg}.sgr() + "│" + ansi.ResetStyle
		for i, r := range editorRows {
			rows = append(rows, side[i]+border+r)
		}
	} else {
		rows = append(rows, editorRows...)
	}

	rows = append(rows, m.statusBar())
	bottom, x := m.bottomRow()
	rows = append(rows, bottom)
	if x >= 0 {
		cursor = &point{x, m.height - 1}
	}

	// A window too small for even one text row: keep the bottom rows, like the terminal would.
	if len(rows) > m.height {
		cut := len(rows) - m.height
		rows = rows[cut:]
		if cursor != nil {
			cursor.y -= cut
		}
	}
	if cursor != nil && (cursor.y < 0 || cursor.x >= m.width) {
		cursor = nil
	}
	return strings.Join(rows, "\n"), cursor
}

// --- the text area ---

// visibleRows lists the screen rows of text from the top of the view; ok is false
// below the end of the file.
func (m *Model) visibleRows() []vpos {
	t := m.cur()
	rows := make([]vpos, 0, m.textRows())
	v := vpos{t.top, t.topSeg}
	pastEnd := vpos{row: math.MaxInt}
	for range m.textRows() {
		rows = append(rows, v)
		if v == pastEnd {
			continue
		}
		if next := m.stepBy(v, 1); next != v {
			v = next
		} else {
			v = pastEnd // the rows below the last line are empty
		}
	}
	return rows
}

func (m *Model) textArea() []string {
	t, d, th := m.cur(), m.doc(), m.theme
	g, w := m.gutter(), m.textWidth()
	rows := m.visibleRows()
	b := d.Buf()

	lastRow := t.top
	for _, v := range rows {
		if v.row < b.LineCount() {
			lastRow = v.row
		}
	}
	colours := t.hl.spans(d, t.top, lastRow)

	selStart, selEnd := d.Selection()
	hasSel := d.HasSelection()
	bracketAt, bracketPartner, hasBracket := editor.Pos{}, editor.Pos{}, false
	if !hasSel {
		bracketAt, bracketPartner, hasBracket = b.MatchBracket(d.Cursor)
	}
	var query string
	caseSensitive := false
	if m.find != nil {
		query, caseSensitive = m.find.query.String(), m.find.caseSensitive
	}

	plain := cell{fg: th.Text, bg: th.Bg}
	out := make([]string, 0, len(rows))
	matchesOf := map[int][]editor.Match{}
	for _, v := range rows {
		if v.row >= b.LineCount() {
			out = append(out, plain.sgr()+strings.Repeat(" ", max(0, m.editorWidth()))+ansi.ResetStyle)
			continue
		}
		row := v.row
		segs := m.segs(row)
		seg := segs[v.seg]
		active := row == d.Cursor.Row

		// The line-number column: the number on a line's first row only.
		number := strings.Repeat(" ", g)
		if v.seg == 0 {
			number = fmt.Sprintf("%*d", g, row+1)
		}
		numCell := cell{fg: th.LineNumber, bg: th.Bg}
		if active {
			numCell.fg = th.ActiveLineNumber
		}
		gutter := numCell.sgr() + number + " " + ansi.ResetStyle
		if w <= 0 {
			out = append(out, gutter[:0]+ansi.Truncate(gutter, m.editorWidth(), ""))
			continue
		}

		base := plain
		if active {
			base.bg = th.ActiveLineBg
		}
		if _, ok := matchesOf[row]; !ok && query != "" {
			matchesOf[row] = b.MatchesInLine(row, query, caseSensitive)
		}
		lineSpans := colours[row]
		next := 0 // drawCells asks for columns left to right, so the spans are walked once
		cellAt := func(col int) cell {
			c := base
			for next < len(lineSpans) && lineSpans[next].to <= col {
				next++
			}
			if next < len(lineSpans) && lineSpans[next].from <= col {
				c.fg, c.bold = lineSpans[next].fg, lineSpans[next].bold
			}
			for _, mt := range matchesOf[row] {
				if col >= mt.Start.Col && col < mt.End.Col {
					c.bg = th.MatchBg
				}
			}
			if hasSel && inSelection(row, col, selStart, selEnd) {
				c.bg = th.SelectionBg
			}
			if hasBracket && ((row == bracketAt.Row && col == bracketAt.Col) || (row == bracketPartner.Row && col == bracketPartner.Col)) {
				c.bg = th.BracketBg
			}
			return c
		}
		left := t.left
		if m.wrap {
			left = seg.startX
		}
		out = append(out, gutter+m.ms.drawCells(m.line(row), left, w, seg.endCol, cellAt, base))
	}
	return out
}

func inSelection(row, col int, start, end editor.Pos) bool {
	p := editor.Pos{Row: row, Col: col}
	return !p.Before(start) && p.Before(end)
}

// editorCursor is where the cursor is inside the text area (nil if off screen).
func (m *Model) editorCursor() *point {
	t, d := m.cur(), m.doc()
	if m.textWidth() <= 0 {
		return nil
	}
	cur := m.cursorVpos()
	top := vpos{t.top, t.topSeg}
	if cur.before(top) {
		return nil
	}
	y := m.distance(top, cur, m.textRows())
	if y >= m.textRows() {
		return nil
	}
	_, seg := m.segOf(d.Cursor.Row, d.Cursor.Col)
	x := m.ms.screenX(m.line(d.Cursor.Row), d.Cursor.Col) - seg.startX
	if !m.wrap {
		x -= t.left
	}
	return &point{m.gutter() + 1 + x, y}
}

// --- bars ---

// tabBar shows the open files; ● marks unsaved changes. If they don't all fit, tabs
// on the left are dropped until the active one shows.
func (m *Model) tabBar() string {
	th := m.theme
	var parts []string
	var widths []int
	for _, t := range m.tabs {
		name := " " + t.doc.Name()
		if t.doc.Dirty() {
			name += " ●"
		}
		name += " "
		parts = append(parts, name)
		widths = append(widths, ansi.StringWidth(name))
	}
	first, total := 0, 0
	for i := 0; i <= m.active; i++ {
		total += widths[i]
	}
	for total > m.editorWidth() && first < m.active {
		total -= widths[first]
		first++
	}
	var b strings.Builder
	used := 0
	for i := first; i < len(parts) && used < m.editorWidth(); i++ {
		c := cell{fg: th.TabFg, bg: th.TabBg}
		if i == m.active {
			c = cell{fg: th.ActiveTabFg, bg: th.ActiveTabBg, bold: true}
		}
		text := ansi.Truncate(parts[i], m.editorWidth()-used, "")
		b.WriteString(c.sgr() + text + ansi.ResetStyle)
		used += ansi.StringWidth(text)
	}
	b.WriteString(cell{bg: th.TabBg}.sgr() + strings.Repeat(" ", max(0, m.editorWidth()-used)) + ansi.ResetStyle)
	return b.String()
}

// statusBar: a message (or the file's path) on the left; position, indentation, line
// ending and language on the right. The right side always shows; the left is cut.
func (m *Model) statusBar() string {
	th, d := m.theme, m.doc()
	right := fmt.Sprintf("Ln %d, Col %d", d.Cursor.Row+1, d.Cursor.Col+1)
	if start, end := d.Selection(); d.HasSelection() {
		if start.Row == end.Row {
			right += fmt.Sprintf(" (%d selected)", end.Col-start.Col)
		} else {
			right += fmt.Sprintf(" (%d lines selected)", end.Row-start.Row+1)
		}
	}
	right += "  " + d.Indent.Label() + "  " + endingName(d.Buf().LineEnding())
	if lang := m.cur().hl.language(); lang != "" {
		right += "  " + lang
	}
	if m.wrap {
		right += "  Wrap"
	}
	right = " " + right + " "

	left, leftCell := m.status, cell{fg: th.StatusFg, bg: th.StatusBg, bold: true}
	if m.statusErr && m.status != "" {
		leftCell.fg = th.Error
	}
	if left == "" {
		left = d.Path
		if left == "" {
			left = "Untitled"
		}
		leftCell.bold = false
	}
	if m.find != nil && m.status == "" {
		left = findCount(m.find)
	}
	rightWidth := min(ansi.StringWidth(right), m.width)
	plain := measure{method: m.ms.method, tabSize: 1}
	leftText := plain.drawLine(" "+left, 0, m.width-rightWidth)
	return leftCell.sgr() + leftText + ansi.ResetStyle +
		cell{fg: th.StatusFg, bg: th.StatusBg}.sgr() + ansi.Truncate(right, rightWidth, "") + ansi.ResetStyle
}

func findCount(f *finder) string {
	switch {
	case f.query.String() == "":
		return "Type to find"
	case f.count == 0:
		return "No results"
	case f.count >= maxCount:
		return fmt.Sprintf("%d+ matches", maxCount)
	case f.count == 1:
		return "1 match"
	default:
		return fmt.Sprintf("%d matches", f.count)
	}
}

// bottomRow is the question, prompt or Find bar when one is open, otherwise the
// shortcut hints. x is the cursor's column in it (-1: no cursor there).
func (m *Model) bottomRow() (string, int) {
	th := m.theme
	bar := cell{fg: th.FooterFg, bg: th.FooterBg, bold: true}
	input := cell{fg: th.Text, bg: th.PanelSelectedBg}
	plain := measure{method: m.ms.method, tabSize: 1}
	full := func(text string) string {
		return bar.sgr() + plain.drawLine(" "+text, 0, m.width) + ansi.ResetStyle
	}

	switch {
	case m.confirm != nil:
		return full(m.confirm.question), -1
	case m.prompt != nil:
		label := " " + m.prompt.label + " "
		lw := min(ansi.StringWidth(label), m.width)
		text, x := m.prompt.input.view(m.width - lw)
		return bar.sgr() + ansi.Truncate(label, lw, "") + ansi.ResetStyle + input.sgr() + text + ansi.ResetStyle, lw + x
	case m.find != nil:
		return m.findBar(bar, input)
	}

	hints := "^S Save  ^Q Quit  ^Z Undo  ^F Find  ^H Replace  ^G Line  ^B Files  F1 Commands"
	if m.sidebar && m.focus == focusExplorer {
		hints = "Enter Open  n New file  N New folder  r Rename  d Delete  F5 Refresh  Esc Editor  ^B Hide"
	}
	return full(hints), -1
}

// findBar: "Find [text] Replace [text]  Aa  Enter next ↑ previous Esc close".
func (m *Model) findBar(bar, input cell) (string, int) {
	f := m.find
	var b strings.Builder
	x, cursorX := 0, -1
	add := func(c cell, s string) {
		w := ansi.StringWidth(s)
		if x+w > m.width {
			s = ansi.Truncate(s, m.width-x, "")
			w = ansi.StringWidth(s)
		}
		b.WriteString(c.sgr() + s + ansi.ResetStyle)
		x += w
	}
	boxWidth := max(8, m.width/4)
	box := func(fl *field, focused bool) {
		text, cx := fl.view(boxWidth)
		if focused {
			cursorX = x + cx
		}
		add(input, text)
	}

	add(bar, " Find ")
	box(&f.query, !f.inReplace)
	if f.replacing {
		add(bar, " Replace ")
		box(&f.with, f.inReplace)
	}
	caseMark := " aa "
	if f.caseSensitive {
		caseMark = " Aa "
	}
	hints := caseMark + " Enter Next  ↑ Prev  Alt+C Case  Esc Close"
	if f.replacing {
		hints = caseMark + " Tab Switch  Enter Replace  Alt+A All  Esc"
	}
	add(bar, hints)
	add(bar, strings.Repeat(" ", max(0, m.width-x)))
	if cursorX >= m.width {
		cursorX = -1
	}
	return b.String(), cursorX
}

// --- panels ---

// sidebarRows draws the explorer: a header, then the tree.
func (m *Model) sidebarRows(width, height int) []string {
	e, th := m.explorer, m.theme
	rows := make([]string, 0, height)
	header := cell{fg: th.PanelFg, bg: th.PanelBg, bold: true}
	plain := measure{method: m.ms.method, tabSize: 1}
	rows = append(rows, header.sgr()+plain.drawLine(" "+strings.ToUpper(e.root.name), 0, width)+ansi.ResetStyle)

	list := height - 1
	if e.sel < e.top {
		e.top = e.sel
	}
	if e.sel >= e.top+list {
		e.top = e.sel - list + 1
	}
	for i := e.top; i < e.top+list; i++ {
		c := cell{fg: th.PanelFg, bg: th.PanelBg}
		if i >= len(e.rows) {
			rows = append(rows, c.sgr()+strings.Repeat(" ", width)+ansi.ResetStyle)
			continue
		}
		n := e.rows[i]
		icon := "  "
		if n.dir {
			icon = "▸ "
			if n.open {
				icon = "▾ "
			}
		}
		if i == e.sel {
			c.bg = th.PanelSelectedBg
			c.bold = m.focus == focusExplorer
		}
		text := strings.Repeat("  ", n.depth) + icon + n.name
		rows = append(rows, c.sgr()+plain.drawLine(" "+text, 0, width)+ansi.ResetStyle)
	}
	return rows
}

// drawPicker draws the palette or search results over the top text rows and returns
// the cursor's column in its input row.
func (m *Model) drawPicker(rows []string) int {
	p, th := m.picker, m.theme
	w := m.editorWidth()
	plain := measure{method: m.ms.method, tabSize: 1}
	head := cell{fg: th.PanelFg, bg: th.PanelSelectedBg, bold: true}
	label := " " + p.title + ": "
	lw := min(ansi.StringWidth(label), w)
	text, x := p.filter.view(w - lw)
	rows[0] = head.sgr() + ansi.Truncate(label, lw, "") + text + ansi.ResetStyle

	for i := range min(m.pickerRows(), len(rows)-1) {
		c := cell{fg: th.PanelFg, bg: th.PanelBg}
		k := p.top + i
		line := ""
		if k < len(p.shown) {
			it := p.all[p.shown[k]]
			line = " " + it.label
			if it.detail != "" {
				pad := w - ansi.StringWidth(line) - ansi.StringWidth(it.detail) - 1
				line += strings.Repeat(" ", max(1, pad)) + it.detail
			}
			if k == p.sel {
				c.bg, c.bold = th.PanelSelectedBg, true
			}
		} else if k == 0 {
			line = " No matches"
		}
		rows[i+1] = c.sgr() + plain.drawLine(line, 0, w) + ansi.ResetStyle
	}
	return lw + x
}

// endingName is how the status bar names a line ending, like VS Code.
func endingName(ending string) string {
	if ending == "\r\n" {
		return "CRLF"
	}
	return "LF"
}
