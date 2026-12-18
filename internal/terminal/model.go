package terminal

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/abhishekkumar236/cmshell/internal/editor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type Model struct {
	content  *editor.Buffer
	filename string
	status   string // last message for the status bar, e.g. "Saved"
	width    int
	height   int
	cursorX  int
	cursorY  int
}

var (
	lineNumberStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			Width(5).
			Align(lipgloss.Right)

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

	return Model{
		content:  editor.NewBuffer(fileData),
		filename: filename,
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
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "ctrl+s":
			if err := editor.Save(m.filename, m.content); err != nil {
				m.status = "Save failed: " + err.Error()
			} else {
				m.status = "Saved"
			}
		}
	}

	return m, nil
}

func (m Model) View() string {
	// Nothing to draw until the first WindowSizeMsg tells us the window size.
	if m.width == 0 || m.height == 0 {
		return ""
	}

	var b strings.Builder

	lineCount := m.content.LineCount()

	// Reserve 2 rows for status bar and footer.
	editorHeight := m.height - 2

	if editorHeight < 1 {
		editorHeight = 1
	}

	// The line number (5 columns) and one space come before the text.
	textWidth := m.width - 6

	// Render file content.
	for i := 0; i < lineCount && i < editorHeight; i++ {
		lineNumber := lineNumberStyle.Render(
			fmt.Sprintf("%d", i+1),
		)

		line := fit(m.content.Line(i), textWidth)

		if i == m.cursorY {
			line = activeLineStyle.Width(textWidth).Render(line)
		}

		b.WriteString(lineNumber)
		b.WriteByte(' ')
		b.WriteString(line)
		b.WriteString("\n")
	}

	// Fill remaining editor space.
	for i := lineCount; i < editorHeight; i++ {
		b.WriteString("\n")
	}

	// Status bar. Its padding takes 1 column on each side.
	status := fmt.Sprintf(
		"%s | Lines: %d | Ln %d, Col %d",
		m.filename,
		lineCount,
		m.cursorY+1,
		m.cursorX+1,
	)
	if m.status != "" {
		status += " | " + m.status
	}

	statusBar := statusBarStyle.
		Width(m.width).
		Render(fit(status, m.width-2))

	b.WriteString(statusBar)

	// Footer.
	footer := footerStyle.
		Width(m.width).
		Render(fit("Ctrl+S: Save   Ctrl+C: Exit", m.width-2))

	b.WriteString("\n")
	b.WriteString(footer)

	return b.String()
}

// fit makes s safe to draw in one row that is width columns wide: tabs become
// 4 spaces (as lipgloss does) and the rest is cut off. Only the screen changes;
// the file keeps its tabs.
//
//	fit("a\tb", 4)  → "a   "
//	fit("hello", 3) → "hel"
func fit(s string, width int) string {
	return ansi.Truncate(strings.ReplaceAll(s, "\t", "    "), width, "")
}
