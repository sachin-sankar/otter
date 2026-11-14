package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sachin-sankar/otter/internal/ui"
)

func main() {
	targetDirs := []string{
		"~/Projects",
		"~/Deck",
	}

	if len(os.Args) > 1 {
		targetDirs = os.Args[1:]
	}

	app := ui.NewAppModel(targetDirs)
	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running otter: %v\n", err)
		os.Exit(1)
	}
}
