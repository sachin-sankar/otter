package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sachin-sankar/otter/internal/config"
	"github.com/sachin-sankar/otter/internal/ui"
)

func main() {
	cfg, _ := config.Load()

	targetDirs := cfg.Directories
	if len(os.Args) > 1 {
		targetDirs = os.Args[1:]
	}

	app := ui.NewAppModelWithOptions(ui.AppOptions{
		TargetDirs: targetDirs,
		UserCols:   cfg.Columns,
		Filter:     cfg.Filter,
		GroupMode:  config.ParseGroupingMode(cfg.Grouping),
	})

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
