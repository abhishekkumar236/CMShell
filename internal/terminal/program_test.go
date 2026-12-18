package terminal

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The whole program on the bytes a real terminal sends, not on ready-made key messages:
// this checks that Bubble Tea turns them into the keys the model expects.
func TestRealProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ci.yml")
	m, err := InitialModel(path)
	if err != nil {
		t.Fatal(err)
	}

	// \r = Enter, \x7f = Backspace, \x1b[A = Up, \x1b[F = End, \x13 = Ctrl+S, \x11 = Ctrl+Q
	keys := "jobs:\rbuild:\rrun: |\recho hi\x7f\x7fHI\x1b[A\x1b[F x\x13\x11"

	// If Ctrl+Q didn't quit, the program would wait for more keys forever: stop it after 10 s.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p := tea.NewProgram(m,
		tea.WithInput(strings.NewReader(keys)),
		tea.WithOutput(io.Discard),
		tea.WithWindowSize(80, 24),
		tea.WithContext(ctx),
	)
	if _, err := p.Run(); err != nil {
		t.Fatalf("the program didn't end by itself: %v", err)
	}

	want := "jobs:\n  build:\n    run: | x\n      echo HI"
	if got := saved(t, path); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
