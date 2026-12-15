package main

import "fmt"

// Package is the normalized record shown in the TUI.
type Package struct {
	Name      string
	Version   string // available/latest version when known
	Installed string // installed version, empty when not installed
	Desc      string
	Source    string // apt, flatpak, pacman, ...
	Status    string // "", "installed", "update"
}

func (p Package) Title() string { return p.Name }

func (p Package) StatusLabel() string {
	switch {
	case p.Installed != "" && p.Version != "" && p.Installed != p.Version:
		return "update"
	case p.Installed != "":
		return "installed"
	default:
		return "available"
	}
}

func (p Package) VersionLine() string {
	switch {
	case p.Installed != "" && p.Version != "" && p.Installed != p.Version:
		return fmt.Sprintf("%s → %s", p.Installed, p.Version)
	case p.Installed != "":
		return p.Installed
	case p.Version != "":
		return p.Version
	default:
		return "-"
	}
}
