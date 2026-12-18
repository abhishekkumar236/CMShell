package terminal

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/config"
	"github.com/abhishekkumar236/cmshell/internal/editor"
)

// command is one thing the editor can do. Every shortcut points to a command by id, so
// the settings file can move any of them to another key (see keymap), and the command
// palette lists them by title.
type command struct {
	id, title string
	run       func(m *Model) tea.Cmd
}

// commandByID is filled from commandList in init (a plain variable would refer to
// itself through the palette command, which Go doesn't allow).
var commandByID map[string]command

// commandList in the order the palette shows them. Titles of "" are cursor moves and
// keys like Enter: they have shortcuts but are not listed in the palette.
var commandList []command

func init() {
	commandList = []command{
		// Files
		{"save", "File: Save", func(m *Model) tea.Cmd { return m.saveTab(m.cur(), nil) }},
		{"saveAs", "File: Save As…", func(m *Model) tea.Cmd { m.askSaveAs(m.cur(), nil); return nil }},
		{"saveAll", "File: Save All", func(m *Model) tea.Cmd { return m.saveAll(m.dirtyTabs(), nil) }},
		{"open", "File: Open File…", (*Model).askOpen},
		{"newFile", "File: New File", func(m *Model) tea.Cmd {
			m.newTab(editor.NewDocument("", nil, m.cfg.TabSize))
			m.focus = focusEditor
			return nil
		}},
		{"closeTab", "File: Close Tab", func(m *Model) tea.Cmd { return m.closeTab(m.cur()) }},
		{"nextTab", "View: Next Tab", func(m *Model) tea.Cmd { return m.switchTab(1) }},
		{"prevTab", "View: Previous Tab", func(m *Model) tea.Cmd { return m.switchTab(-1) }},
		{"quit", "File: Quit", (*Model).quit},

		// Editing
		{"undo", "Edit: Undo", func(m *Model) tea.Cmd { return m.undoRedo(m.doc().Undo, "Nothing to undo") }},
		{"redo", "Edit: Redo", func(m *Model) tea.Cmd { return m.undoRedo(m.doc().Redo, "Nothing to redo") }},
		{"copy", "Edit: Copy", func(m *Model) tea.Cmd { return m.copyToClipboard(m.doc().Copy()) }},
		{"cut", "Edit: Cut", func(m *Model) tea.Cmd {
			cmd := m.copyToClipboard(m.doc().Cut())
			m.edited()
			return cmd
		}},
		{"paste", "Edit: Paste", (*Model).pasteFromClipboard},
		{"selectAll", "Edit: Select All", selecting(func(d *editor.Document) { d.SelectAll() })},
		{"indent", "Edit: Indent Line", edit(func(d *editor.Document) { d.Tab() })},
		{"outdent", "Edit: Outdent Line", edit(func(d *editor.Document) { d.Outdent() })},
		{"deleteWordLeft", "Edit: Delete Word Left", edit(func(d *editor.Document) { d.DeleteWordLeft() })},
		{"deleteWordRight", "Edit: Delete Word Right", edit(func(d *editor.Document) { d.DeleteWordRight() })},

		// Find
		{"find", "Find: Find", func(m *Model) tea.Cmd { m.openFind(false); return nil }},
		{"replace", "Find: Replace", func(m *Model) tea.Cmd { m.openFind(true); return nil }},
		{"findNext", "Find: Find Next", func(m *Model) tea.Cmd { m.findNext(1); return nil }},
		{"findPrev", "Find: Find Previous", func(m *Model) tea.Cmd { m.findNext(-1); return nil }},
		{"gotoLine", "Go to Line…", (*Model).askGotoLine},
		{"searchFolder", "Find: Search in Folder…", (*Model).askSearchFolder},

		// View
		{"palette", "View: Command Palette", (*Model).openPalette},
		{"toggleSidebar", "View: Toggle File Explorer", (*Model).toggleSidebar},
		{"toggleWordWrap", "View: Toggle Word Wrap", func(m *Model) tea.Cmd {
			m.wrap = !m.wrap
			for _, t := range m.tabs {
				t.left, t.topSeg = 0, 0
			}
			m.moved()
			return nil
		}},
		{"toggleTheme", "View: Toggle Light/Dark Theme", func(m *Model) tea.Cmd {
			m.cfg.Theme = map[string]string{"dark": "light", "light": "dark"}[m.cfg.Theme]
			m.theme = themes[m.cfg.Theme]
			for _, t := range m.tabs {
				t.hl = newHighlighter(t.doc.Path, m.theme.Chroma, m.highlightOn(t.doc.Path))
			}
			return nil
		}},
		{"openSettings", "Preferences: Open Settings (JSON)", (*Model).openSettings},

		// Keys without a palette entry.
		{"enter", "", edit(func(d *editor.Document) { d.Enter() })},
		{"tab", "", edit(func(d *editor.Document) { d.Tab() })},
		{"backspace", "", edit(func(d *editor.Document) { d.Backspace() })},
		{"delete", "", edit(func(d *editor.Document) { d.Delete() })},
		{"cancelSelection", "", selecting(func(d *editor.Document) { d.MoveTo(d.Cursor, false) })},
		{"cursorLeft", "", move(func(d *editor.Document, ext bool) { d.Left(ext) }, false)},
		{"selectLeft", "", move(func(d *editor.Document, ext bool) { d.Left(ext) }, true)},
		{"cursorRight", "", move(func(d *editor.Document, ext bool) { d.Right(ext) }, false)},
		{"selectRight", "", move(func(d *editor.Document, ext bool) { d.Right(ext) }, true)},
		{"cursorHome", "", move(posMove(editor.Pos.Home), false)},
		{"selectHome", "", move(posMove(editor.Pos.Home), true)},
		{"cursorEnd", "", move(posMove(editor.Pos.End), false)},
		{"selectEnd", "", move(posMove(editor.Pos.End), true)},
		{"wordLeft", "", move(posMove(editor.Pos.WordLeft), false)},
		{"selectWordLeft", "", move(posMove(editor.Pos.WordLeft), true)},
		{"wordRight", "", move(posMove(editor.Pos.WordRight), false)},
		{"selectWordRight", "", move(posMove(editor.Pos.WordRight), true)},
		{"fileStart", "", move(func(d *editor.Document, ext bool) { d.MoveTo(editor.Pos{}, ext) }, false)},
		{"selectFileStart", "", move(func(d *editor.Document, ext bool) { d.MoveTo(editor.Pos{}, ext) }, true)},
		{"fileEnd", "", move(func(d *editor.Document, ext bool) { d.MoveTo(d.Buf().End(), ext) }, false)},
		{"selectFileEnd", "", move(func(d *editor.Document, ext bool) { d.MoveTo(d.Buf().End(), ext) }, true)},
		{"cursorUp", "", func(m *Model) tea.Cmd { m.vertical(-1, false); return nil }},
		{"selectUp", "", func(m *Model) tea.Cmd { m.vertical(-1, true); return nil }},
		{"cursorDown", "", func(m *Model) tea.Cmd { m.vertical(1, false); return nil }},
		{"selectDown", "", func(m *Model) tea.Cmd { m.vertical(1, true); return nil }},
		{"pageUp", "", func(m *Model) tea.Cmd { m.page(-1, false); return nil }},
		{"selectPageUp", "", func(m *Model) tea.Cmd { m.page(-1, true); return nil }},
		{"pageDown", "", func(m *Model) tea.Cmd { m.page(1, false); return nil }},
		{"selectPageDown", "", func(m *Model) tea.Cmd { m.page(1, true); return nil }},
	}
	commandByID = map[string]command{}
	for _, c := range commandList {
		commandByID[c.id] = c
	}
}

// defaultKeys are VS Code's shortcuts where a terminal can deliver them.
var defaultKeys = map[string]string{
	"ctrl+s": "save", "ctrl+shift+s": "saveAs", "ctrl+o": "open", "ctrl+n": "newFile",
	"ctrl+w": "closeTab", "ctrl+q": "quit",
	"ctrl+pgdown": "nextTab", "ctrl+tab": "nextTab", "ctrl+pgup": "prevTab", "ctrl+shift+tab": "prevTab",

	"ctrl+z": "undo", "ctrl+y": "redo", "ctrl+shift+z": "redo",
	"ctrl+c": "copy", "ctrl+x": "cut", "ctrl+v": "paste", "ctrl+a": "selectAll",
	"ctrl+]": "indent", "ctrl+[": "outdent",
	"ctrl+backspace": "deleteWordLeft", "ctrl+delete": "deleteWordRight",

	"ctrl+f": "find", "ctrl+h": "replace", "f3": "findNext", "shift+f3": "findPrev",
	"ctrl+g": "gotoLine", "ctrl+shift+f": "searchFolder",

	"ctrl+shift+p": "palette", "f1": "palette", "ctrl+b": "toggleSidebar", "alt+z": "toggleWordWrap",

	"enter": "enter", "shift+enter": "enter", "tab": "tab", "shift+tab": "outdent",
	"backspace": "backspace", "shift+backspace": "backspace", "delete": "delete", "esc": "cancelSelection",
	"left": "cursorLeft", "shift+left": "selectLeft", "right": "cursorRight", "shift+right": "selectRight",
	"home": "cursorHome", "shift+home": "selectHome", "end": "cursorEnd", "shift+end": "selectEnd",
	"ctrl+left": "wordLeft", "ctrl+shift+left": "selectWordLeft",
	"ctrl+right": "wordRight", "ctrl+shift+right": "selectWordRight",
	"ctrl+home": "fileStart", "ctrl+shift+home": "selectFileStart",
	"ctrl+end": "fileEnd", "ctrl+shift+end": "selectFileEnd",
	"up": "cursorUp", "shift+up": "selectUp", "down": "cursorDown", "shift+down": "selectDown",
	"pgup": "pageUp", "shift+pgup": "selectPageUp", "pgdown": "pageDown", "shift+pgdown": "selectPageDown",
}

// keymap is the default shortcuts with the settings file's "keys" on top. A key set to
// "none" does nothing. Unknown command names are returned as problems to show.
func keymap(custom map[string]string) (map[string]string, []string) {
	keys := map[string]string{}
	for k, id := range defaultKeys {
		keys[k] = id
	}
	var problems []string
	for k, id := range custom {
		k = strings.ToLower(k)
		switch _, known := commandByID[id]; {
		case id == "none":
			delete(keys, k)
		case known:
			keys[k] = id
		default:
			problems = append(problems, fmt.Sprintf("unknown command %q for %s", id, k))
		}
	}
	slices.Sort(problems) // a map has no order; sorted, the message is the same every time
	return keys, problems
}

// keysFor lists the shortcuts of a command, for the palette ("ctrl+s").
func (m *Model) keysFor(id string) string {
	var ks []string
	for k, c := range m.keys {
		if c == id {
			ks = append(ks, k)
		}
	}
	slices.Sort(ks)
	return strings.Join(ks, ", ")
}

// --- small builders for the table above ---

// edit makes a command that edits the document, then updates the view.
func edit(f func(d *editor.Document)) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		f(m.doc())
		m.edited()
		return nil
	}
}

// selecting makes a command that changes only the selection.
func selecting(f func(d *editor.Document)) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		f(m.doc())
		m.moved()
		return nil
	}
}

// move makes a cursor move; extend is Shift (select while moving).
func move(f func(d *editor.Document, extend bool), extend bool) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		f(m.doc(), extend)
		m.moved()
		return nil
	}
}

// posMove turns a text move (Home, End, word moves) into a document move.
func posMove(f func(editor.Pos, *editor.Buffer) editor.Pos) func(d *editor.Document, extend bool) {
	return func(d *editor.Document, extend bool) { d.MoveTo(f(d.Cursor, d.Buf()), extend) }
}

// --- commands that need more than one line ---

func (m *Model) undoRedo(f func() bool, nothing string) tea.Cmd {
	if !f() {
		m.setInfo(nothing)
		return nil
	}
	m.edited()
	return nil
}

func (m *Model) dirtyTabs() []*tab {
	var dirty []*tab
	for _, t := range m.tabs {
		if t.doc.Dirty() {
			dirty = append(dirty, t)
		}
	}
	return dirty
}

func (m *Model) switchTab(step int) tea.Cmd {
	m.active = (m.active + step + len(m.tabs)) % len(m.tabs)
	m.focus = focusEditor
	m.scrollToCursor()
	return nil
}

func (m *Model) askOpen() tea.Cmd {
	m.askText("Open file:", m.folderOfCurrent()+string(filepath.Separator), func(m *Model, value string) tea.Cmd {
		if value == "" {
			return nil
		}
		m.openAndShow(value)
		return nil
	})
	return nil
}

// openAndShow opens path in a tab and moves the focus there; problems go to the status bar.
func (m *Model) openAndShow(path string) {
	isNew, err := m.openPath(path)
	if err != nil {
		m.setError(err.Error())
		return
	}
	m.focus = focusEditor
	if isNew {
		m.setInfo("New file: nothing is written until you save")
	}
	m.scrollToCursor()
}

// folderOfCurrent is the folder of the current file, or where cmshell started.
func (m *Model) folderOfCurrent() string {
	if p := m.doc().Path; p != "" {
		return filepath.Dir(p)
	}
	return m.startDir
}

// askGotoLine is Ctrl+G: "12" goes to line 12, "12:5" to line 12, column 5.
func (m *Model) askGotoLine() tea.Cmd {
	label := fmt.Sprintf("Go to line (1-%d), or line:column:", m.buf().LineCount())
	m.askText(label, "", func(m *Model, value string) tea.Cmd {
		lineText, colText, hasCol := strings.Cut(value, ":")
		row, err := strconv.Atoi(strings.TrimSpace(lineText))
		col := 1
		if err == nil && hasCol {
			col, err = strconv.Atoi(strings.TrimSpace(colText))
		}
		if err != nil || row < 1 || col < 1 {
			m.setError(fmt.Sprintf("%q is not a line number", value))
			return nil
		}
		row = min(row, m.buf().LineCount()) - 1
		m.doc().MoveTo(editor.Pos{Row: row, Col: min(col-1, m.buf().LineLen(row))}, false)
		m.moved()
		return nil
	})
	return nil
}

// openSettings opens the settings file in a tab. If it doesn't exist yet, it starts
// with the default settings filled in (not saved until Ctrl+S).
func (m *Model) openSettings() tea.Cmd {
	path, err := config.Path()
	if err != nil {
		m.setError(err.Error())
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.setError(err.Error())
		return nil
	}
	isNew, err := m.openPath(path)
	if err != nil {
		m.setError(err.Error())
		return nil
	}
	m.focus = focusEditor
	if isNew {
		defaults, _ := json.Marshal(config.Default(), jsontext.WithIndent("  "))
		m.doc().Paste(string(defaults) + "\n")
		m.doc().MoveTo(editor.Pos{}, false)
	}
	m.edited()
	m.setInfo("Settings apply the next time cmshell starts")
	return nil
}
