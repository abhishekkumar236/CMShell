package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/config"
)

// Run with: go test ./internal/terminal/ -run XXX -bench . -benchmem
// Target: one key press plus drawing the whole screen in under 16 ms (one screen refresh).

func benchModel(b *testing.B, name, content string, wrap bool) *Model {
	path := filepath.Join(b.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.Fatal(err)
	}
	cfg := config.Default()
	cfg.WordWrap = wrap
	m, err := New(cfg, []string{path}, "")
	if err != nil {
		b.Fatal(err)
	}
	m.clip = &fakeClipboard{}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 50})
	// Warm up: the first colouring also prepares Chroma's rules for the language, which
	// is slow once. After a pause the colours are measured as in normal use.
	_ = m.View()
	m.Update(recolourMsg{})
	_ = m.View()
	return m
}

// typeAndDraw types one letter and draws the screen, like every key in real use.
func typeAndDraw(b *testing.B, m *Model) {
	for b.Loop() {
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		_ = m.View()
	}
}

// 2M lines of YAML with colours, typing in the middle.
func BenchmarkKeyAndDraw2MLinesYAML(b *testing.B) {
	m := benchModel(b, "big.yml", strings.Repeat("jobs:\n  build:\n    run: go test ./... # check\n", 700_000), false)
	m.press("ctrl+g")
	for _, r := range "1000000" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.press("enter")
	typeAndDraw(b, m)
}

// A Go file with colours, typing inside a function.
func BenchmarkKeyAndDrawGoFile(b *testing.B) {
	fn := "func f(a int) (int, error) {\n\tif a > 0 {\n\t\treturn a * 2, nil // double\n\t}\n\treturn 0, errors.New(\"negative\")\n}\n\n"
	m := benchModel(b, "main.go", "package main\n\n"+strings.Repeat(fn, 20_000), false)
	m.press("ctrl+g")
	m.Update(tea.KeyPressMsg{Code: '5', Text: "5"})
	m.Update(tea.KeyPressMsg{Code: '0', Text: "0"})
	m.press("enter")
	typeAndDraw(b, m)
}

var longLines = strings.Repeat(strings.Repeat("some words in a long line ", 40)+"\n", 5_000)

// Word wrap on a file of long lines (no colours: .txt).
func BenchmarkKeyAndDrawWordWrap(b *testing.B) {
	m := benchModel(b, "notes.txt", longLines, true)
	m.press("down")
	typeAndDraw(b, m)
}

// Markdown with long paragraphs and word wrap: Chroma is slow here, so colours are
// redone after a pause in typing, not at every key.
func BenchmarkKeyAndDrawMarkdownWrap(b *testing.B) {
	m := benchModel(b, "notes.md", longLines, true)
	m.press("down")
	typeAndDraw(b, m)
}

// The same, when the colours are redone (what each pause in typing costs).
func BenchmarkRecolourMarkdownWrap(b *testing.B) {
	m := benchModel(b, "notes.md", longLines, true)
	m.press("down")
	for b.Loop() {
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		m.Update(recolourMsg{})
		_ = m.View()
	}
}

// press sends one named key (benchmarks can't use the test helpers, which take a *testing.T).
func (m *Model) press(name string) {
	msg, _ := key(name)
	m.Update(msg)
}
