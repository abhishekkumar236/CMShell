package terminal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// node is a file or folder in the explorer tree.
type node struct {
	name, path string
	dir, open  bool
	depth      int
	parent     *node
	children   []*node // read when the folder is opened
}

// explorer is the file tree in the sidebar (Ctrl+B).
type explorer struct {
	root *node
	rows []*node // the visible tree, top to bottom (the root itself isn't shown)
	sel  int     // the selected row
	top  int     // first row on screen
}

func newExplorer(dir string) (*explorer, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root := &node{name: filepath.Base(abs), path: abs, dir: true, open: true, depth: -1}
	e := &explorer{root: root}
	if err := e.load(root); err != nil {
		return nil, err
	}
	e.flatten()
	return e, nil
}

// load reads a folder's entries: folders first, then files, each by name ignoring case.
// .git is left out; other hidden files are shown.
func (e *explorer) load(n *node) error {
	entries, err := os.ReadDir(n.path)
	if err != nil {
		return err
	}
	old := map[string]*node{} // keep the open/closed state of folders we already knew
	for _, c := range n.children {
		old[c.name] = c
	}
	n.children = nil
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		c := &node{name: entry.Name(), path: filepath.Join(n.path, entry.Name()), dir: entry.IsDir(), depth: n.depth + 1, parent: n}
		if prev, ok := old[c.name]; ok && prev.dir && c.dir && prev.open {
			c.open = true
			if err := e.load(c); err != nil {
				c.open = false
			}
		}
		n.children = append(n.children, c)
	}
	slices.SortFunc(n.children, func(a, b *node) int {
		if a.dir != b.dir {
			if a.dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	return nil
}

// flatten rebuilds the visible rows from the open folders.
func (e *explorer) flatten() {
	e.rows = e.rows[:0]
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			e.rows = append(e.rows, c)
			if c.dir && c.open {
				walk(c)
			}
		}
	}
	walk(e.root)
	e.sel = max(0, min(e.sel, len(e.rows)-1))
}

// selected is the selected node, or nil in an empty folder.
func (e *explorer) selected() *node {
	if len(e.rows) == 0 {
		return nil
	}
	return e.rows[e.sel]
}

// selectPath selects the row with this path, if it is visible.
func (e *explorer) selectPath(path string) {
	for i, n := range e.rows {
		if samePath(n.path, path) {
			e.sel = i
		}
	}
}

// targetFolder is where a new file goes: the selected folder, or the selected file's folder.
func (e *explorer) targetFolder() *node {
	n := e.selected()
	switch {
	case n == nil:
		return e.root
	case n.dir && n.open:
		return n
	default:
		return n.parent
	}
}

// refreshExplorer reads the folders again after something changed on disk.
func (m *Model) refreshExplorer() {
	if m.explorer == nil {
		return
	}
	e := m.explorer
	var selPath string
	if n := e.selected(); n != nil {
		selPath = n.path
	}
	if err := e.load(e.root); err != nil {
		m.setError(err.Error())
	}
	e.flatten()
	e.selectPath(selPath)
}

// toggleSidebar is Ctrl+B: show and focus the explorer; again, hide it. Without a
// folder yet, it opens the folder cmshell started in.
func (m *Model) toggleSidebar() tea.Cmd {
	switch {
	case m.explorer == nil:
		e, err := newExplorer(m.startDir)
		if err != nil {
			m.setError(err.Error())
			return nil
		}
		m.explorer, m.sidebar, m.focus = e, true, focusExplorer
	case !m.sidebar:
		m.sidebar, m.focus = true, focusExplorer
	case m.focus == focusEditor:
		m.focus = focusExplorer
	default:
		m.sidebar, m.focus = false, focusEditor
	}
	m.scrollToCursor() // the text area changed width
	return nil
}

// explorerKey handles keys while the explorer has the focus. Keys it doesn't use
// (Ctrl+S, Ctrl+Q, …) work as usual.
func (m *Model) explorerKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	e := m.explorer
	n := e.selected()
	page := max(1, m.textRows()-1)
	switch msg.String() {
	case "up":
		e.sel = max(0, e.sel-1)
	case "down":
		e.sel = min(len(e.rows)-1, e.sel+1)
	case "pgup":
		e.sel = max(0, e.sel-page)
	case "pgdown":
		e.sel = max(0, min(len(e.rows)-1, e.sel+page))
	case "home":
		e.sel = 0
	case "end":
		e.sel = max(0, len(e.rows)-1)
	case "enter", "right", "space":
		switch {
		case n == nil:
		case n.dir && msg.String() == "right" && n.open:
			e.sel++ // already open: step into it
		case n.dir:
			m.setFolderOpen(n, !n.open || msg.String() == "right")
		default:
			m.openAndShow(n.path)
		}
	case "left":
		switch {
		case n == nil:
		case n.dir && n.open:
			m.setFolderOpen(n, false)
		case n.parent != e.root:
			e.selectPath(n.parent.path)
		}
	case "esc":
		m.focus = focusEditor
	case "n":
		m.askNewEntry(false)
	case "N", "shift+n":
		m.askNewEntry(true)
	case "r", "f2":
		m.askRename(n)
	case "d", "delete":
		m.askDelete(n)
	case "f5":
		m.refreshExplorer()
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) setFolderOpen(n *node, open bool) {
	if open {
		if err := m.explorer.load(n); err != nil {
			m.setError(err.Error())
			return
		}
	}
	n.open = open
	m.explorer.flatten()
}

// askNewEntry asks for the name of a new file (or folder) in the target folder and
// creates it. A new file opens in a tab.
func (m *Model) askNewEntry(folder bool) {
	parent := m.explorer.targetFolder()
	label := "New file in " + parent.name + ":"
	if folder {
		label = "New folder in " + parent.name + ":"
	}
	m.askText(label, "", func(m *Model, name string) tea.Cmd {
		if name == "" {
			return nil
		}
		path := filepath.Join(parent.path, name)
		var err error
		if folder {
			err = os.MkdirAll(path, 0o755)
		} else {
			err = createFile(path)
		}
		if err != nil {
			m.setError(err.Error())
			return nil
		}
		parent.open = true
		m.refreshExplorer()
		m.explorer.selectPath(path)
		if !folder {
			m.openAndShow(path)
		}
		return nil
	})
}

// createFile makes an empty file (and missing folders in name, like "src/a.go"). It
// never replaces an existing file.
func createFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// askRename renames the selected file or folder. Tabs showing it follow the new name.
func (m *Model) askRename(n *node) {
	if n == nil {
		return
	}
	m.askText("Rename "+n.name+" to:", n.name, func(m *Model, name string) tea.Cmd {
		if name == "" || name == n.name {
			return nil
		}
		to := filepath.Join(filepath.Dir(n.path), name)
		// os.Rename replaces an existing file on Linux and macOS without asking: check first.
		if _, err := os.Lstat(to); err == nil && !strings.EqualFold(to, n.path) {
			m.setError(name + " already exists")
			return nil
		}
		if err := os.Rename(n.path, to); err != nil {
			m.setError(err.Error())
			return nil
		}
		for _, t := range m.tabs {
			if p := t.doc.Path; p != "" && (samePath(p, n.path) || strings.HasPrefix(p, n.path+string(filepath.Separator))) {
				t.doc.Path = to + p[len(n.path):]
				t.hl = newHighlighter(t.doc.Path, m.theme.Chroma, m.highlightOn(t.doc.Path))
			}
		}
		m.refreshExplorer()
		m.explorer.selectPath(to)
		m.setInfo("Renamed to " + name)
		return nil
	})
}

// askDelete deletes the selected file or empty folder after a yes. Folders that still
// have files are refused: deleting many files at once is too easy to regret.
func (m *Model) askDelete(n *node) {
	if n == nil {
		return
	}
	m.ask(fmt.Sprintf("Delete %s? It does not go to the recycle bin. y = delete, n/Esc = cancel", n.name),
		func(m *Model) tea.Cmd {
			if err := os.Remove(n.path); err != nil {
				if n.dir && !errors.Is(err, os.ErrNotExist) {
					m.setError(n.name + " is not empty (or can't be deleted): only empty folders are deleted here")
				} else {
					m.setError(err.Error())
				}
				return nil
			}
			m.refreshExplorer()
			m.setInfo("Deleted " + n.name)
			return nil
		}, nil)
}
