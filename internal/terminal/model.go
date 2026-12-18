package terminal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/config"
	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
)

// Model is the whole app on screen: the open files (tabs), the file explorer, and
// whatever is asking for input (Find bar, a question, the command palette). Bubble Tea
// calls Update for every key and View to draw.
//
// Every editing rule lives in editor.Document; this layer turns keys into its calls
// and draws the result.
type Model struct {
	cfg   config.Config
	theme Theme
	keys  map[string]string // key name → command id (defaults + the settings file)
	ms    measure
	wrap  bool // word wrap

	tabs   []*tab
	active int

	explorer *explorer // nil until a folder is opened
	sidebar  bool      // the explorer is showing
	focus    focus

	find      *finder  // the Find bar, when open
	prompt    *prompt  // a one-line question, when open
	confirm   *confirm // a y/n question, when open
	picker    *picker  // the command palette or search results, when open
	lastQuery string   // for F3 after the Find bar is closed

	clip      clipboardAPI
	clipText  string // the last text we copied
	clipLine  bool   // ...and whether it was a whole line (copied with nothing selected)
	searchID  int    // the newest folder search; older results are ignored
	startDir  string // the folder cmshell was started in
	status    string
	statusErr bool // the status message is an error (shown in the error colour)

	width, height int
	wrapCache     wrapCache // see segs

	recolourPending bool // a recolourMsg timer is running
}

type focus int

const (
	focusEditor focus = iota
	focusExplorer
)

// tab is one open file and how it is scrolled.
type tab struct {
	doc    *editor.Document
	hl     *highlighter
	wantX  int // the screen column (inside its row) that Up and Down try to keep, like VS Code
	top    int // first line on screen...
	topSeg int // ...and which of its wrapped rows is first
	left   int // first screen column shown (horizontal scrolling, word wrap off)
}

// clipboardAPI is the system clipboard. Tests give a fake one, so running the tests
// never touches yours.
type clipboardAPI interface {
	Read() (string, error)
	Write(text string) error
}

type systemClipboard struct{}

func (systemClipboard) Read() (string, error)   { return clipboard.ReadAll() }
func (systemClipboard) Write(text string) error { return clipboard.WriteAll(text) }

// New opens files (none: an empty Untitled file) and, if folder is not "", shows it in
// the file explorer. An error means a file could not be opened (a folder given as a
// file, over the size limit, no permission): main prints it before the screen starts.
func New(cfg config.Config, files []string, folder string) (*Model, error) {
	theme := themes[cfg.Theme]
	m := &Model{
		cfg:   cfg,
		theme: theme,
		ms:    measure{method: ansi.WcWidth, tabSize: cfg.TabSize},
		wrap:  cfg.WordWrap,
		clip:  systemClipboard{},
	}
	m.startDir, _ = os.Getwd()

	var problems []string
	m.keys, problems = keymap(cfg.Keys)

	for _, path := range files {
		isNew, err := m.openPath(path)
		if err != nil {
			return nil, err
		}
		if isNew {
			m.status = "New file: nothing is written until you save"
		}
	}
	if len(m.tabs) == 0 {
		m.newTab(editor.NewDocument("", nil, cfg.TabSize))
	}
	m.active = 0

	if folder != "" {
		e, err := newExplorer(folder)
		if err != nil {
			return nil, err
		}
		m.explorer, m.sidebar, m.focus = e, true, focusExplorer
		m.startDir = e.root.path
	}
	if len(problems) > 0 {
		m.setError("Settings: " + strings.Join(problems, "; "))
	}
	return m, nil
}

// SetStatus shows a message in the status bar (main uses it for settings errors).
func (m *Model) SetStatus(msg string, isError bool) {
	m.status, m.statusErr = msg, isError
}

func (m *Model) setError(msg string) { m.SetStatus(msg, true) }
func (m *Model) setInfo(msg string)  { m.SetStatus(msg, false) }

func (m *Model) cur() *tab                 { return m.tabs[m.active] }
func (m *Model) doc() *editor.Document     { return m.cur().doc }
func (m *Model) buf() *editor.Buffer       { return m.doc().Buf() }
func (m *Model) line(row int) string       { return m.buf().Line(row) }
func (m *Model) highlightOn(p string) bool { return m.cfg.SyntaxColors && p != "" }

// newTab adds a tab for d and makes it the active one.
func (m *Model) newTab(d *editor.Document) {
	m.tabs = append(m.tabs, &tab{doc: d, hl: newHighlighter(d.Path, m.theme.Chroma, m.highlightOn(d.Path))})
	m.active = len(m.tabs) - 1
}

// openPath shows path in a tab: the tab it is already open in, or a new one.
func (m *Model) openPath(path string) (isNew bool, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	for i, t := range m.tabs {
		if t.doc.Path != "" && samePath(t.doc.Path, abs) {
			m.active = i
			return false, nil
		}
	}
	d, isNew, err := editor.OpenDocument(abs, m.cfg.MaxFileSize(), m.cfg.TabSize)
	if err != nil {
		return false, err
	}
	// A single untouched Untitled tab (how cmshell starts without a file) is replaced.
	if len(m.tabs) == 1 && m.tabs[0].doc.Path == "" && !m.tabs[0].doc.Dirty() {
		m.tabs = nil
	}
	m.newTab(d)
	return isNew, nil
}

func samePath(a, b string) bool {
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b) // Windows file names ignore upper/lower case
	}
	return a == b
}

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scrollToCursor()

	case tea.ModeReportMsg:
		// Bubble Tea measures wide letters by visible letter when the terminal supports
		// Unicode mode 2027. Do the same, so the cursor lands where letters are drawn.
		supported := msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet
		if msg.Mode == ansi.ModeUnicodeCore && supported {
			m.ms.method = ansi.GraphemeWidth
		}

	case tea.PasteMsg:
		return m, m.recolourLater(m.pasteText(msg.Content))

	case searchDoneMsg:
		m.showSearchResults(msg)

	case recolourMsg:
		m.recolourPending = false
		m.cur().hl.recolour = true

	case tea.KeyPressMsg:
		return m, m.recolourLater(m.keyPressed(msg))
	}
	return m, nil
}

// recolourMsg arrives recolourDelay after a key when colouring is slow: the colours
// are then redone once, instead of at every key.
type recolourMsg struct{}

// recolourLater adds a timer for recolourMsg to cmd when the colours are slow and no
// timer is waiting yet.
func (m *Model) recolourLater(cmd tea.Cmd) tea.Cmd {
	if !m.cur().hl.slow || m.recolourPending {
		return cmd
	}
	m.recolourPending = true
	return tea.Batch(cmd, tea.Tick(recolourDelay, func(time.Time) tea.Msg { return recolourMsg{} }))
}

// keyPressed sends a key to whatever has the focus: a question first, then a prompt,
// the palette, the Find bar, the explorer, and finally the editor.
func (m *Model) keyPressed(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case m.confirm != nil:
		return m.confirmKey(k)
	case m.prompt != nil:
		return m.promptKey(msg)
	case m.picker != nil:
		return m.pickerKey(msg)
	}
	if m.find != nil {
		if cmd, used := m.findKey(msg); used {
			return cmd
		}
	}
	if m.sidebar && m.focus == focusExplorer {
		if cmd, used := m.explorerKey(msg); used {
			return cmd
		}
	}

	m.status = "" // an old message goes away at the next key
	if id, ok := m.keys[k]; ok {
		return commandByID[id].run(m)
	}
	// Any other key that produces text (letters, digits, space, Hindi, emoji) is typed.
	if msg.Text != "" && m.focus == focusEditor {
		m.doc().Type(msg.Text)
		m.edited()
	}
	return nil
}

// confirmKey answers the y/n question.
func (m *Model) confirmKey(k string) tea.Cmd {
	c := m.confirm
	switch k {
	case "y", "Y":
		m.confirm = nil
		return c.yes(m)
	case "n", "N":
		m.confirm = nil
		if c.no != nil {
			return c.no(m)
		}
		m.status = ""
	case "esc", "ctrl+c":
		m.confirm = nil
		m.status = ""
	}
	return nil
}

func (m *Model) ask(question string, yes, no func(m *Model) tea.Cmd) {
	m.confirm = &confirm{question: question, yes: yes, no: no}
}

func (m *Model) promptKey(msg tea.KeyPressMsg) tea.Cmd {
	p := m.prompt
	switch msg.String() {
	case "enter":
		m.prompt = nil
		return p.submit(m, strings.TrimSpace(p.input.String()))
	case "esc", "ctrl+c":
		m.prompt = nil
		return nil
	}
	p.input.key(msg)
	return nil
}

func (m *Model) askText(label, value string, submit func(m *Model, value string) tea.Cmd) {
	m.prompt = &prompt{label: label, submit: submit}
	m.prompt.input.set(value)
}

// --- after a change ---

// edited is called after every edit: the cursor's column becomes the one Up and Down
// aim for, the view follows the cursor, and the Find count is brought up to date.
func (m *Model) edited() {
	m.moved()
	if m.find != nil {
		m.countMatches()
	}
}

// moved is called after a sideways move: the new column is the one Up and Down keep.
func (m *Model) moved() {
	t, d := m.cur(), m.doc()
	_, seg := m.segOf(d.Cursor.Row, d.Cursor.Col)
	t.wantX = m.ms.screenX(m.line(d.Cursor.Row), d.Cursor.Col) - seg.startX
	m.scrollToCursor()
}

// --- saving and quitting ---

// saveTab saves t and then runs then (if not nil). An Untitled file asks for a name
// first; a file another program changed asks before overwriting.
func (m *Model) saveTab(t *tab, then func(m *Model) tea.Cmd) tea.Cmd {
	if t.doc.Path == "" {
		m.askSaveAs(t, then)
		return nil
	}
	err := t.doc.Save(false)
	if errors.Is(err, editor.ErrChangedOnDisk) {
		m.ask(t.doc.Name()+" was changed by another program. Overwrite it? y = overwrite, n/Esc = cancel",
			func(m *Model) tea.Cmd {
				if err := t.doc.Save(true); err != nil {
					m.setError("Save failed: " + err.Error())
					return nil
				}
				m.setInfo("Saved")
				return runThen(m, then)
			}, nil)
		return nil
	}
	if err != nil {
		m.setError("Save failed: " + err.Error())
		return nil
	}
	m.setInfo("Saved")
	return runThen(m, then)
}

func runThen(m *Model, then func(m *Model) tea.Cmd) tea.Cmd {
	if then == nil {
		return nil
	}
	return then(m)
}

// askSaveAs asks for a file name, then saves t there. An existing file is only
// replaced after a yes.
func (m *Model) askSaveAs(t *tab, then func(m *Model) tea.Cmd) {
	start := t.doc.Path
	if start == "" {
		start = m.startDir + string(filepath.Separator)
	}
	m.askText("Save as:", start, func(m *Model, value string) tea.Cmd {
		if value == "" {
			return nil
		}
		path, err := filepath.Abs(value)
		if err != nil {
			m.setError(err.Error())
			return nil
		}
		save := func(m *Model) tea.Cmd {
			if err := t.doc.SaveAs(path, true); err != nil {
				m.setError("Save failed: " + err.Error())
				return nil
			}
			t.hl = newHighlighter(path, m.theme.Chroma, m.highlightOn(path)) // the language may have changed
			m.setInfo("Saved as " + path)
			m.refreshExplorer()
			return runThen(m, then)
		}
		if _, err := os.Stat(path); err == nil && !samePath(path, t.doc.Path) {
			m.ask(filepath.Base(path)+" already exists. Replace it? y = replace, n/Esc = cancel", save, nil)
			return nil
		}
		return save(m)
	})
}

// closeTab closes t, asking first if it has unsaved changes. Closing the last tab
// leaves an empty Untitled one, like an editor with nothing open.
func (m *Model) closeTab(t *tab) tea.Cmd {
	remove := func(m *Model) tea.Cmd {
		for i, x := range m.tabs {
			if x == t {
				m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
				break
			}
		}
		if len(m.tabs) == 0 {
			m.newTab(editor.NewDocument("", nil, m.cfg.TabSize))
		}
		m.active = min(m.active, len(m.tabs)-1)
		m.scrollToCursor()
		return nil
	}
	if !t.doc.Dirty() {
		return remove(m)
	}
	m.ask("Save changes to "+t.doc.Name()+"? y = save, n = don't save, Esc = cancel",
		func(m *Model) tea.Cmd { return m.saveTab(t, remove) }, remove)
	return nil
}

// quit leaves cmshell. With unsaved files it asks first; y saves every one of them.
func (m *Model) quit() tea.Cmd {
	var dirty []*tab
	for _, t := range m.tabs {
		if t.doc.Dirty() {
			dirty = append(dirty, t)
		}
	}
	if len(dirty) == 0 {
		return tea.Quit
	}
	question := "Save changes to " + dirty[0].doc.Name() + "?"
	if len(dirty) > 1 {
		question = fmt.Sprintf("%d files have unsaved changes. Save all?", len(dirty))
	}
	m.ask(question+" y = save, n = don't save, Esc = cancel",
		func(m *Model) tea.Cmd { return m.saveAll(dirty, func(*Model) tea.Cmd { return tea.Quit }) },
		func(*Model) tea.Cmd { return tea.Quit })
	return nil
}

// saveAll saves each tab in turn, then runs then. If one save stops (an error, or the
// user cancels a question), the rest wait, so nothing is lost.
func (m *Model) saveAll(tabs []*tab, then func(m *Model) tea.Cmd) tea.Cmd {
	if len(tabs) == 0 {
		return runThen(m, then) // then is nil for "Save All" from the palette
	}
	t := tabs[0]
	for i, x := range m.tabs {
		if x == t {
			m.active = i // show the file being saved (its Save As question, its error)
		}
	}
	return m.saveTab(t, func(m *Model) tea.Cmd { return m.saveAll(tabs[1:], then) })
}

// --- clipboard ---

// copyToClipboard keeps text for Paste and sends it to the system clipboard, both
// directly and through the terminal (OSC 52), which also works over SSH. Line breaks
// become the file's own, so other programs get what the file has.
func (m *Model) copyToClipboard(text string, wholeLine bool) tea.Cmd {
	m.clipText, m.clipLine = text, wholeLine
	text = strings.ReplaceAll(text, "\n", m.buf().LineEnding())
	_ = m.clip.Write(text) // without a system clipboard (Linux without xclip) OSC 52 still works
	return tea.SetClipboard(text)
}

// pasteFromClipboard is Ctrl+V: the system clipboard, or our own copy if it's empty.
// (Most terminals paste by themselves on Ctrl+V; that arrives as a PasteMsg.)
func (m *Model) pasteFromClipboard() tea.Cmd {
	text, err := m.clip.Read()
	if err != nil || text == "" {
		text = m.clipText
	}
	return m.pasteText(text)
}

// pasteText puts pasted text where the focus is.
func (m *Model) pasteText(text string) tea.Cmd {
	switch {
	case m.confirm != nil:
	case m.prompt != nil:
		m.prompt.input.insert(text)
	case m.picker != nil:
		m.picker.filter.insert(text)
		m.picker.refilter()
	case m.find != nil:
		m.find.input().insert(text)
		m.findFromOrigin()
	case m.focus == focusEditor:
		d := m.doc()
		if m.clipLine && editor.NormalizeBreaks(text) == m.clipText {
			d.PasteLine(m.clipText) // a whole line copied with nothing selected goes above
		} else {
			d.Paste(text)
		}
		m.edited()
	}
	return nil
}
