package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// handle help/version before touching config
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-h", "--help":
			printHelp()
			return
		case "-v", "--version":
			fmt.Println("pakava v0.1.0")
			return
		}
	}

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "pakava:", err)
		os.Exit(1)
	}
	m := newModel(cfg)
	if len(os.Args) > 1 {
		q := os.Args[1]
		m.input.SetValue(q)
		m.mode = modeSearch
		m.inputActive = true
		m.flash = "press Enter to search"
		m.items = nil
		m.allItems = nil
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "pakava:", err)
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println(`pakava - universal package manager TUI

Usage:
  pakava              open TUI (installed packages)
  pakava <query>      open TUI with a search query prefilled
  pakava -h|--help    show help
  pakava -v|--version show version

Keys (vim-style):
  INPUT mode:  type to filter/search, Enter run/open, Esc -> NORMAL
  NORMAL mode: j/k move, g/G top/bottom, Enter/Space detail, / input
               i install, d remove, u update, r reload, e edit config
               Tab/Shift+Tab source, Ctrl+S mode, ? help, q quit

Config: ~/.config/pakava/config.toml (auto-created)`)
}
