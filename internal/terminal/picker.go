package terminal

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/editor"
)

// pickItem is one line in a picker list.
type pickItem struct {
	label, detail string
	run           func(m *Model) tea.Cmd
}

// picker is a list you filter by typing and choose from with Enter: the command
// palette (F1, Ctrl+Shift+P) and the results of Search in Folder.
type picker struct {
	title  string
	filter field
	all    []pickItem
	shown  []int // indexes into all that match the filter
	sel    int   // index into shown
	top    int   // first shown item on screen
}

func newPicker(title string, items []pickItem) *picker {
	p := &picker{title: title, all: items}
	p.refilter()
	return p
}

// refilter keeps the items whose label contains every word of the filter (any order,
// ignoring case): "sa as" finds "File: Save As…".
func (p *picker) refilter() {
	words := strings.Fields(strings.ToLower(p.filter.String()))
	p.shown = p.shown[:0]
	for i, it := range p.all {
		label := strings.ToLower(it.label)
		all := true
		for _, w := range words {
			all = all && strings.Contains(label, w)
		}
		if all {
			p.shown = append(p.shown, i)
		}
	}
	p.sel, p.top = 0, 0
}

func (m *Model) pickerKey(msg tea.KeyPressMsg) tea.Cmd {
	p := m.picker
	rows := m.pickerRows()
	switch msg.String() {
	case "esc", "ctrl+c":
		m.picker = nil
	case "enter":
		m.picker = nil
		if len(p.shown) > 0 {
			return p.all[p.shown[p.sel]].run(m)
		}
	case "up":
		p.sel = max(0, p.sel-1)
	case "down":
		p.sel = min(len(p.shown)-1, p.sel+1)
	case "pgup":
		p.sel = max(0, p.sel-rows)
	case "pgdown":
		p.sel = max(0, min(len(p.shown)-1, p.sel+rows))
	default:
		if p.filter.key(msg) {
			p.refilter()
		}
	}
	// Keep the selected item on screen.
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	return nil
}

// pickerRows is how many items fit under the picker's input row.
func (m *Model) pickerRows() int { return max(1, min(15, m.textRows()-1)) }

// openPalette lists every command that has a title, with its shortcuts.
func (m *Model) openPalette() tea.Cmd {
	var items []pickItem
	for _, c := range commandList {
		if c.title == "" {
			continue
		}
		items = append(items, pickItem{label: c.title, detail: m.keysFor(c.id), run: c.run})
	}
	m.picker = newPicker("Command", items)
	return nil
}

// --- Search in Folder ---

// searchResult is one matching line in a file.
type searchResult struct {
	path       string
	match      editor.Match
	lineText   string
	relativeTo string
}

// searchDoneMsg brings the results of a folder search back to Update.
type searchDoneMsg struct {
	id        int
	query     string
	results   []searchResult
	truncated bool
	err       error
}

const (
	maxSearchResults  = 1000
	maxSearchFileSize = 5 << 20 // bigger files are skipped: usually logs or data, not code
)

// askSearchFolder asks for the text, then searches every file in the explorer's folder
// (or the folder cmshell started in).
func (m *Model) askSearchFolder() tea.Cmd {
	root := m.startDir
	if m.explorer != nil {
		root = m.explorer.root.path
	}
	m.askText("Search in "+filepath.Base(root)+":", m.lastQuery, func(m *Model, query string) tea.Cmd {
		if query == "" {
			return nil
		}
		m.lastQuery = query
		m.searchID++
		m.setInfo("Searching for " + query + "…")
		return searchFolder(m.searchID, root, query)
	})
	return nil
}

// searchFolder walks root in the background (a tea.Cmd runs outside Update), so a big
// folder doesn't freeze the screen. Case is ignored. .git and node_modules are skipped,
// so are files over 5 MB and binary files (a zero byte near the start).
func searchFolder(id int, root, query string) tea.Cmd {
	return func() tea.Msg {
		done := searchDoneMsg{id: id, query: query}
		done.err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil // a folder we can't read: skip it, keep searching
			}
			if entry.IsDir() {
				if name := entry.Name(); path != root && (name == ".git" || name == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if info, err := entry.Info(); err != nil || !info.Mode().IsRegular() || info.Size() > maxSearchFileSize {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
				return nil
			}
			b := editor.NewBuffer(data)
			for row := range b.LineCount() {
				for _, match := range b.MatchesInLine(row, query, false) {
					if len(done.results) == maxSearchResults {
						done.truncated = true
						return filepath.SkipAll
					}
					done.results = append(done.results, searchResult{path: path, match: match, lineText: b.Line(row), relativeTo: root})
				}
			}
			return nil
		})
		return done
	}
}

// showSearchResults lists the results in a picker; choosing one opens the file there.
func (m *Model) showSearchResults(msg searchDoneMsg) {
	if msg.id != m.searchID {
		return // an older search finished after a newer one started
	}
	if msg.err != nil {
		m.setError("Search failed: " + msg.err.Error())
		return
	}
	if len(msg.results) == 0 {
		m.setInfo(fmt.Sprintf("No results for %q", msg.query))
		return
	}
	items := make([]pickItem, 0, len(msg.results))
	for _, r := range msg.results {
		rel, err := filepath.Rel(r.relativeTo, r.path)
		if err != nil {
			rel = r.path
		}
		r := r
		items = append(items, pickItem{
			label: fmt.Sprintf("%s:%d  %s", rel, r.match.Start.Row+1, strings.TrimSpace(r.lineText)),
			run: func(m *Model) tea.Cmd {
				if _, err := m.openPath(r.path); err != nil {
					m.setError(err.Error())
					return nil
				}
				m.focus = focusEditor
				d := m.doc()
				if r.match.End.Row < d.Buf().LineCount() && r.match.End.Col <= d.Buf().LineLen(r.match.End.Row) {
					d.Select(r.match.Start, r.match.End) // the file may have changed since the search
				}
				m.moved()
				return nil
			},
		})
	}
	title := fmt.Sprintf("%d results for %q", len(items), msg.query)
	if msg.truncated {
		title = fmt.Sprintf("First %d results for %q", len(items), msg.query)
	}
	m.status = ""
	m.picker = newPicker(title, items)
}
