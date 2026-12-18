package main

import (
	"fmt"
	"os"

	"github.com/abhishekkumar236/cmshell/internal/terminal"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: cmshell <filename>")
		os.Exit(1)
	}

	filename := os.Args[1]
	model, err := terminal.InitialModel(filename)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cmshell:", err)
		os.Exit(1)
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
