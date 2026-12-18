package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/abhishekkumar236/cmshell/internal/terminal"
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

	// The full-window screen is now set in View (v.AltScreen), not here.
	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
