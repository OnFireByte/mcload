package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/onfirebyte/mchost/internal/tui"
)

func main() {
	ref := ""
	if len(os.Args) > 1 {
		ref = os.Args[1]
	}

	m := tui.New(ref)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.SetProgram(p)

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mchost:", err)
		os.Exit(1)
	}
}
