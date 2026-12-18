package terminal

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/abhishekkumar236/cmshell/internal/editor"
	"github.com/charmbracelet/x/ansi"
)

type Model struct {
	content  *editor.Buffer
	filename string
	indent   editor.Indent // how this file is indented: decides Tab, Enter and Backspace
	cursor   editor.Cursor
	wantX    int // the screen column Up and Down try to keep, like VS Code
	top      int // first line on screen (vertical scrolling)
	left     int // first screen column shown (horizontal scrolling)
	width    int
	height   int
	method   ansi.Method // how the terminal measures wide letters (see ModeReportMsg)
	dirty    bool        // changed since the last save; shown as ●
	quitting bool        // the "Save changes?" question is showing
	status   string      // last message for the status bar, e.g. "Saved"
}

var (
	lineNumberStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	statusBarStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#303446")).
			Foreground(lipgloss.Color("#c6d0f5")).
			Padding(0, 1).
			Bold(true)

	activeLineStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#292d3e")).
			Foreground(lipgloss.Color("#ffffff"))

	footerStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#89b4fa")).
			Foreground(lipgloss.Color("#1e1e2e")).
			Bold(true).
			Padding(0, 1)
)

func InitialModel(filename string) (Model, error) {
	fileData, err := editor.LoadFile(filename, editor.MaxFileSize)

	status := ""
	switch {
	case errors.Is(err, os.ErrNotExist):
		status = "New file" // open it empty; the first Ctrl+S creates it
	case err != nil:
		return Model{}, err
	}

	content := editor.NewBuffer(fileData)
	return Model{
		content:  content,
		filename: filename,
		indent:   editor.DetectIndent(content, filename),
		status:   status,
	}, nil
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m.scrollToCursor(), nil

	case tea.ModeReportMsg:
		// Bubble Tea measures wide letters by visible letter when the terminal supports
		// Unicode mode 2027. Do the same, so the cursor lands where letters are drawn.
		supported := msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet
		if msg.Mode == ansi.ModeUnicodeCore && supported {
			m.method = ansi.GraphemeWidth
		}
		return m, nil

	case tea.PasteMsg:
		return m.edited(m.content.InsertText(m.cursor.Row, m.cursor.Col, msg.Content)), nil

	case tea.KeyPressMsg:
		if m.quitting {
			return m.answerQuit(msg.String())
		}
		return m.pressed(msg)
	}

	return m, nil
}

// pressed handles one key press.
func (m Model) pressed(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	b, c, in := m.content, m.cursor, m.indent
	m.status = "" // an old message goes away at the next key

	switch msg.String() {
	case "ctrl+s":
		return m.save(), nil

	case "ctrl+q", "ctrl+c":
		if m.dirty {
			m.quitting = true
			m.status = "Save changes? y = save, n = don't save, Esc = cancel"
			return m, nil
		}
		return m, tea.Quit

	// Moving. Left, Right, Home and End are text moves; Up and Down need screen columns.
	case "left":
		return m.moved(c.Left(b)), nil
	case "right":
		return m.moved(c.Right(b)), nil
	case "home":
		return m.moved(c.Home(b)), nil
	case "end":
		return m.moved(c.End(b)), nil
	case "up":
		if c.Row == 0 {
			return m.moved(editor.Cursor{}), nil // like VS Code: Up on the first line goes to its start
		}
		return m.movedTo(c.Row - 1), nil
	case "down":
		if c.Row == b.LineCount()-1 {
			return m.moved(c.End(b)), nil // and Down on the last line goes to its end
		}
		return m.movedTo(c.Row + 1), nil
	case "pgup":
		m.top -= m.textRows() // the page scrolls together with the cursor
		return m.movedTo(c.Row - m.textRows()), nil
	case "pgdown":
		m.top += m.textRows()
		return m.movedTo(c.Row + m.textRows()), nil

	// Editing. Each edit returns where the cursor goes; edited() takes it from there.
	case "enter":
		return m.edited(b.Newline(c.Row, c.Col, in)), nil
	case "tab":
		return m.edited(b.InsertTab(c.Row, c.Col, in)), nil
	case "shift+tab":
		removed := b.Outdent(c.Row, in)
		if removed == 0 {
			return m, nil
		}
		return m.edited(c.Row, max(0, c.Col-removed)), nil
	case "backspace":
		if c.Row == 0 && c.Col == 0 {
			return m, nil // start of the file: nothing to delete, so don't mark the file as changed
		}
		return m.edited(b.Backspace(c.Row, c.Col, in)), nil
	case "delete":
		if c.Row == b.LineCount()-1 && c.Col == b.LineLen(c.Row) {
			return m, nil // end of the file: nothing to delete
		}
		return m.edited(b.DeleteAt(c.Row, c.Col)), nil
	}

	// Any other key that produces text (letters, digits, space, Hindi, emoji) is typed.
	if msg.Text != "" {
		return m.edited(b.Type(c.Row, c.Col, msg.Text, in)), nil
	}
	return m, nil
}

// answerQuit handles the key pressed while "Save changes?" is showing.
func (m Model) answerQuit(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y":
		m = m.save()
		m.quitting = false
		if m.dirty {
			return m, nil // the save failed: stay, so nothing is lost; the error is showing
		}
		return m, tea.Quit
	case "n":
		return m, tea.Quit
	case "esc":
		m.quitting = false
		m.status = ""
	}
	return m, nil
}

// save writes the file and shows the result in the status bar.
func (m Model) save() Model {
	if err := editor.Save(m.filename, m.content); err != nil {
		m.status = "Save failed: " + err.Error()
		return m
	}
	m.dirty = false
	m.status = "Saved"
	return m
}

// edited marks the file as changed and puts the cursor at (row, col).
func (m Model) edited(row, col int) Model {
	m.dirty = true
	return m.moved(editor.Cursor{Row: row, Col: col})
}

// moved puts the cursor at c after a sideways move or an edit. Its screen column
// becomes the one Up and Down aim for.
func (m Model) moved(c editor.Cursor) Model {
	m.cursor = c
	m.wantX = screenX(m.content.Line(c.Row), c.Col, m.method)
	return m.scrollToCursor()
}

// movedTo goes to row (kept inside the file), as close as possible to the screen
// column Up and Down aim for. Going through a short line and back keeps the column.
func (m Model) movedTo(row int) Model {
	row = max(0, min(row, m.content.LineCount()-1))
	m.cursor = editor.Cursor{Row: row, Col: colAt(m.content.Line(row), m.wantX, m.method)}
	return m.scrollToCursor()
}

// scrollToCursor scrolls just enough to keep the cursor on screen.
func (m Model) scrollToCursor() Model {
	rows := m.textRows()
	m.top = max(0, min(m.top, m.content.LineCount()-rows))
	if m.cursor.Row < m.top {
		m.top = m.cursor.Row
	}
	if m.cursor.Row >= m.top+rows {
		m.top = m.cursor.Row - rows + 1
	}

	if w := m.textWidth(); w > 0 {
		x := screenX(m.content.Line(m.cursor.Row), m.cursor.Col, m.method)
		if x < m.left {
			m.left = x
		}
		if x >= m.left+w {
			m.left = x - w + 1
		}
	}
	return m
}

// textRows is how many lines of text fit: the status bar and the footer take 2 rows.
func (m Model) textRows() int {
	return max(1, m.height-2)
}

// gutter is the width of the line-number column: enough digits for the last line.
func (m Model) gutter() int {
	return max(3, len(strconv.Itoa(m.content.LineCount())))
}

// textWidth is how many columns are left for text after the line numbers and a space.
func (m Model) textWidth() int {
	return m.width - m.gutter() - 1
}

func (m Model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	if m.width > 0 && m.height > 0 && m.textWidth() > 0 {
		// The real terminal cursor, placed where the cursor's letter is drawn.
		x := m.gutter() + 1 + screenX(m.content.Line(m.cursor.Row), m.cursor.Col, m.method) - m.left
		v.Cursor = tea.NewCursor(x, m.cursor.Row-m.top)
		v.Cursor.Shape = tea.CursorBar
	}
	return v
}

// screen draws the visible lines, the status bar and the footer: exactly one row per
// terminal row, each cut to the window width, so nothing wraps or scrolls away.
func (m Model) screen() string {
	// Nothing to draw until the first WindowSizeMsg tells us the window size.
	if m.width == 0 || m.height == 0 {
		return ""
	}

	gutter, textWidth := m.gutter(), m.textWidth()
	rows := make([]string, 0, m.height)

	// Render file content.
	for i := m.top; i < m.top+m.textRows(); i++ {
		if i >= m.content.LineCount() {
			rows = append(rows, "") // below the last line
			continue
		}
		lineNumber := lineNumberStyle.Render(fmt.Sprintf("%*d", gutter, i+1))
		line := drawLine(m.content.Line(i), m.left, textWidth, m.method)
		if i == m.cursor.Row {
			line = activeLineStyle.Render(line)
		}
		rows = append(rows, lineNumber+" "+line)
	}

	// Status bar. While "Save changes?" is showing, only the question, so it is never cut off.
	status := m.status
	if !m.quitting {
		name := m.filename
		if m.dirty {
			name += " ●"
		}
		status = fmt.Sprintf(
			"%s | Lines: %d | Ln %d, Col %d | %s | %s",
			name,
			m.content.LineCount(),
			m.cursor.Row+1,
			m.cursor.Col+1,
			m.indent.Label(),
			endingName(m.content.LineEnding()),
		)
		if m.status != "" {
			status += " | " + m.status
		}
	}
	// The padding takes 1 column on each side.
	rows = append(rows, statusBarStyle.Render(drawLine(status, 0, m.width-2, m.method)))

	// Footer.
	footer := "Ctrl+S: Save   Ctrl+Q: Quit"
	rows = append(rows, footerStyle.Render(drawLine(footer, 0, m.width-2, m.method)))

	return strings.Join(rows, "\n")
}

// endingName is how the status bar names a line ending, like VS Code.
func endingName(ending string) string {
	if ending == "\r\n" {
		return "CRLF"
	}
	return "LF"
}
