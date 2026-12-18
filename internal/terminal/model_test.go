package terminal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// openFile writes content to name in a temp folder and opens it like main.go does.
func openFile(t *testing.T, name, content string) (Model, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := InitialModel(path)
	if err != nil {
		t.Fatal(err)
	}
	return m, path
}

// resize sends a window size, as Bubble Tea does at the start and on every resize.
func resize(m Model, width, height int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return next.(Model)
}

func pressCtrlS(m Model) Model {
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	return next.(Model)
}

// When View returns more rows than the window has, Bubble Tea keeps the LAST rows,
// so one extra row pushes the top of the file off the screen.
func TestViewFitsWindow(t *testing.T) {
	long := strings.Repeat("x", 100)
	tabs := strings.Repeat("\t", 20)
	tests := []struct {
		name          string
		file          string
		content       string
		width, height int
	}{
		{"short file", "a.txt", "one\ntwo\nthree\n", 40, 10},
		{"long highlighted line", "a.txt", long + "\ntwo\n", 40, 10},
		{"long other line", "a.txt", "one\n" + long + "\n", 40, 10},
		{"tabs", "a.txt", tabs + "x\n" + tabs + "y\n", 40, 10},
		{"Hindi and emoji", "a.txt", strings.Repeat("नमस्ते 👋 ", 10) + "\n", 40, 10},
		{"long file name", strings.Repeat("n", 60) + ".txt", "one\n", 40, 10},
		{"more lines than rows", "a.txt", strings.Repeat("line\n", 50), 40, 10},
		{"narrow window", "a.txt", "one\n", 12, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := openFile(t, tt.file, tt.content)
			rows := strings.Split(resize(m, tt.width, tt.height).View(), "\n")

			if len(rows) != tt.height {
				t.Errorf("got %d rows, want %d", len(rows), tt.height)
			}
			for i, row := range rows {
				if w := lipgloss.Width(row); w > tt.width {
					t.Errorf("row %d is %d columns wide, the window is %d", i, w, tt.width)
				}
				if strings.Contains(row, "\t") {
					t.Errorf("row %d sends a raw tab; the terminal would move to its own tab stop", i)
				}
			}
		})
	}
}

// A missing file opens empty and says "New file". Nothing is created until Ctrl+S.
func TestOpenMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")

	m, err := InitialModel(path)
	if err != nil {
		t.Fatal(err)
	}
	m = resize(m, 200, 10)
	if !strings.Contains(m.View(), "New file") {
		t.Error(`the status bar doesn't say "New file"`)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("opening created the file")
	}

	m = pressCtrlS(m)
	if _, err := os.Stat(path); err != nil {
		t.Errorf("Ctrl+S didn't create the file: %v", err)
	}
	if !strings.Contains(m.View(), "Saved") {
		t.Error(`the status bar doesn't say "Saved"`)
	}
}

func TestOpenFolderFails(t *testing.T) {
	if _, err := InitialModel(t.TempDir()); err == nil {
		t.Fatal("got no error, want one for a folder")
	}
}

// Ctrl+S through the whole app: CRLF, tabs and no final newline come back exactly.
func TestCtrlSKeepsFileExact(t *testing.T) {
	content := "package main\r\n\r\nfunc main() {\r\n\tprintln(1)\r\n}"
	m, path := openFile(t, "main.go", content)

	m = pressCtrlS(resize(m, 200, 10))

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("file changed:\n got  %q\n want %q", got, content)
	}
	if !strings.Contains(m.View(), "Saved") {
		t.Error(`the status bar doesn't say "Saved"`)
	}
}

// A failed save must be shown, not swallowed.
func TestCtrlSOnReadOnlyFileShowsError(t *testing.T) {
	m, path := openFile(t, "locked.txt", "original\n")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) }) // so the test folder can be deleted

	m = pressCtrlS(resize(m, 200, 10))

	if !strings.Contains(m.View(), "Save failed") {
		t.Error(`the status bar doesn't say "Save failed"`)
	}
}
