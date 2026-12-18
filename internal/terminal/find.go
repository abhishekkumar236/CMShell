package terminal

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/editor"
)

// openFind opens the Find bar (Ctrl+F), or Find and Replace (Ctrl+H). Selected text on
// one line becomes the search text, like VS Code.
func (m *Model) openFind(replacing bool) {
	d := m.doc()
	if m.find == nil {
		m.find = &finder{}
		m.find.query.set(m.lastQuery)
	}
	f := m.find
	f.replacing = f.replacing || replacing
	f.inReplace = false
	if start, end := d.Selection(); d.HasSelection() && start.Row == end.Row {
		f.query.set(d.SelectedText())
	}
	f.origin, _ = d.Selection()
	m.focus = focusEditor
	m.findFromOrigin()
}

// findKey handles keys while the Find bar is open. Keys it doesn't use (Ctrl+S, …)
// work as usual.
func (m *Model) findKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	f := m.find
	switch msg.String() {
	case "esc":
		m.find = nil // the match stays selected
		return nil, true
	case "enter":
		if f.inReplace {
			m.replaceOne()
		} else {
			m.findNext(1)
		}
		return nil, true
	case "down", "f3":
		m.findNext(1)
		return nil, true
	case "shift+enter", "up", "shift+f3":
		m.findNext(-1)
		return nil, true
	case "alt+c":
		f.caseSensitive = !f.caseSensitive
		m.findFromOrigin()
		return nil, true
	case "tab", "shift+tab":
		f.inReplace = f.replacing && !f.inReplace
		return nil, true
	case "alt+a":
		if f.replacing {
			m.replaceAll()
		}
		return nil, true
	case "ctrl+f":
		f.inReplace = false
		return nil, true
	case "ctrl+h":
		f.replacing, f.inReplace = true, true
		return nil, true
	}
	if f.input().key(msg) {
		if !f.inReplace {
			m.findFromOrigin()
		}
		return nil, true
	}
	return nil, false
}

// findFromOrigin is find-as-you-type: select the first match at or after where the
// search started.
func (m *Model) findFromOrigin() {
	f, d := m.find, m.doc()
	q := f.query.String()
	m.lastQuery = q
	m.countMatches()
	if q == "" {
		return
	}
	if match, ok := d.Buf().FindNext(q, f.origin, f.caseSensitive); ok {
		d.Select(match.Start, match.End)
		m.moved()
	}
}

func (m *Model) countMatches() {
	f := m.find
	f.count = 0
	if q := f.query.String(); q != "" {
		f.count = m.buf().CountMatches(q, f.caseSensitive, maxCount)
	}
}

// findNext selects the next match (dir 1) or the previous one (dir -1), going around
// the file. It is F3 and Shift+F3 too, with the last search text.
func (m *Model) findNext(dir int) {
	q, caseSensitive := m.lastQuery, false
	if m.find != nil {
		q, caseSensitive = m.find.query.String(), m.find.caseSensitive
	}
	if q == "" {
		m.openFind(false)
		return
	}
	d := m.doc()
	start, _ := d.Selection()
	var match editor.Match
	var ok bool
	if dir > 0 {
		from := d.Cursor
		if d.HasSelection() {
			from = editor.Pos{Row: start.Row, Col: start.Col + 1} // past the match that is selected now
		}
		match, ok = d.Buf().FindNext(q, from, caseSensitive)
	} else {
		match, ok = d.Buf().FindPrev(q, start, caseSensitive)
	}
	if !ok {
		m.setInfo(fmt.Sprintf("No results for %q", q))
		return
	}
	d.Select(match.Start, match.End)
	if m.find != nil {
		m.find.origin = match.Start
	}
	m.moved()
}

// replaceOne replaces the selected match and selects the next one.
func (m *Model) replaceOne() {
	f, d := m.find, m.doc()
	q := f.query.String()
	if q == "" {
		return
	}
	selected := d.SelectedText()
	isMatch := selected == q || (!f.caseSensitive && strings.EqualFold(selected, q))
	if d.HasSelection() && isMatch {
		start, end := d.Selection()
		d.ReplaceRange(start, end, f.with.String())
		f.origin = d.Cursor
		m.edited()
		if match, ok := d.Buf().FindNext(q, d.Cursor, f.caseSensitive); ok {
			d.Select(match.Start, match.End)
			m.moved()
		}
		return
	}
	m.findNext(1)
}

func (m *Model) replaceAll() {
	f := m.find
	n := m.doc().ReplaceAll(f.query.String(), f.with.String(), f.caseSensitive)
	m.edited()
	m.setInfo(fmt.Sprintf("Replaced %d", n))
}
