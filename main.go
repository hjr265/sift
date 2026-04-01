package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	cfg := LoadConfig()

	dir := expandHome(cfg.DefaultDir)
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	info, err := os.Stat(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sift: %v\n", err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "sift: %s is not a directory\n", dir)
		os.Exit(1)
	}

	files, err := ScanDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sift: scanning %s: %v\n", dir, err)
		os.Exit(1)
	}

	state, err := LoadState(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sift: loading state: %v\n", err)
		os.Exit(1)
	}

	m := newModel(dir, cfg, files, state)
	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sift: %v\n", err)
		os.Exit(1)
	}
}
