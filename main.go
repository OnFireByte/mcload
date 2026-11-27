package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/onfirebyte/mcload/internal/tui"
)

func main() {
	ref := ""
	if len(os.Args) > 1 {
		ref = os.Args[1]
	}

	m := tui.New(ref)
	p := tea.NewProgram(m)
	m.SetProgram(p)

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mcload:", err)
		os.Exit(1)
	}
	if err := m.Err(); err != nil {
		os.Exit(1)
	}
}
