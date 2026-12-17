package terminal

import (
	"os"
	"path/filepath"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

type Model struct {
    filename string
    content string
    textarea textarea.Model
    width int
    height int
    status string
}

func InitialModel(filename string) (Model, error) {
    absPath, err := filepath.Abs(filename)

    if err != nil {
        return Model{}, nil
    }
    file, err := os.OpenFile(absPath, os.O_CREATE|os.O_RDONLY, 0644)

    if err != nil {
        return Model{}, nil
    }

    file.Close()

    data, err := os.ReadFile(absPath)
    if err != nil {
        return Model{}, nil
    }

    ta := textarea.New()
    ta.SetValue(string(data))
    ta.Focus()
    ta.ShowLineNumbers = true

    return Model{
        filename: absPath,
        content: string(data),
        textarea: ta,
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
        m.textarea.SetWidth(msg.Width)
        m.textarea.SetHeight(msg.Height - 2)
        return m, nil
    case tea.KeyMsg:
        switch msg.String() {
        case "ctrl+c":
            return m, tea.Quit

        case "ctrl+s":
            err := os.WriteFile(m.filename, []byte(m.textarea.Value()), 0644)
            if err != nil {
                return m, nil
            }
            return m, nil
        }
    }

    var cmd tea.Cmd
    m.textarea, cmd = m.textarea.Update(msg)

    return m, cmd
}

func (m Model) View() string {
    return m.textarea.View() +
        "\n" + m.status +
        "\nCtrl+S: Save | Ctrl+C: Exit"
}