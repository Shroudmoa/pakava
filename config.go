package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

const configRel = ".config/pakava/config.toml"

type Config struct {
	Sources  SourcesConfig  `toml:"sources"`
	Elevator ElevatorConfig `toml:"elevator"`
}

type SourcesConfig struct {
	Apt       bool `toml:"apt"`
	Apk       bool `toml:"apk"`
	Dnf       bool `toml:"dnf"`
	Pacman    bool `toml:"pacman"`
	Paru      bool `toml:"paru"`
	Yay       bool `toml:"yay"`
	Zypper    bool `toml:"zypper"`
	Xbps      bool `toml:"xbps"`
	Eopkg     bool `toml:"eopkg"`
	Emerge    bool `toml:"emerge"`
	RpmOstree bool `toml:"rpm-ostree"`
	Guix      bool `toml:"guix"`
	Opkg      bool `toml:"opkg"`
	Flatpak   bool `toml:"flatpak"`
	Snap      bool `toml:"snap"`
	Brew      bool `toml:"brew"`
	Nix       bool `toml:"nix"`
}

type ElevatorConfig struct {
	Command string `toml:"command"`
}

var sourceOrder = []string{"apt", "apk", "dnf", "pacman", "paru", "yay", "zypper", "xbps", "eopkg", "emerge", "rpm-ostree", "guix", "opkg", "flatpak", "snap", "brew", "nix"}

var sourceBinaries = map[string]string{
	"apt":        "apt",
	"apk":        "apk",
	"dnf":        "dnf",
	"pacman":     "pacman",
	"paru":       "paru",
	"yay":        "yay",
	"zypper":     "zypper",
	"xbps":       "xbps-query",
	"eopkg":      "eopkg",
	"emerge":     "emerge",
	"rpm-ostree": "rpm-ostree",
	"guix":       "guix",
	"opkg":       "opkg",
	"flatpak":    "flatpak",
	"snap":       "snap",
	"brew":       "brew",
	"nix":        "nix",
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, configRel)
}

func detectElevator() string {
	for _, c := range []string{"sudo", "doas", "pkexec"} {
		if _, err := exec.LookPath(c); err == nil {
			return c
		}
	}
	return ""
}

func LoadConfig() (*Config, error) {
	path := configPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := writeDefaultConfig(path); err != nil {
			// fall back to an in-memory config so the app still runs
			return defaultConfig(), nil
		}
		fmt.Fprintf(os.Stderr, "pakava: created config at %s\n", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultConfig(), nil
	}
	// Start from defaults so missing/unknown-new keys stay enabled (opt-out).
	cfg := defaultConfig()
	if err := toml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Elevator.Command == "" {
		cfg.Elevator.Command = detectElevator()
	}
	return cfg, nil
}

func defaultConfig() *Config {
	// All sources default to true (opt-out). EnabledSources() still filters
	// to binaries that actually exist on PATH.
	cfg := &Config{
		Sources: SourcesConfig{
			Apt:       true,
			Apk:       true,
			Dnf:       true,
			Pacman:    true,
			Paru:      true,
			Yay:       true,
			Zypper:    true,
			Xbps:      true,
			Eopkg:     true,
			Emerge:    true,
			RpmOstree: true,
			Guix:      true,
			Opkg:      true,
			Flatpak:   true,
			Snap:      true,
			Brew:      true,
			Nix:       true,
		},
	}
	cfg.Elevator.Command = detectElevator()
	return cfg
}

func writeDefaultConfig(path string) error {
	cfg := defaultConfig()
	var b strings.Builder
	b.WriteString("# pakava config — auto-created. Set a source to false to disable it.\n")
	b.WriteString("# All sources default to true; only installed managers are shown.\n")
	b.WriteString("[sources]\n")
	for _, s := range sourceOrder {
		b.WriteString(fmt.Sprintf("%s = %v\n", s, cfg.sourceEnabled(s)))
	}
	b.WriteString("\n[elevator]\n")
	b.WriteString(fmt.Sprintf("command = %q # sudo, doas, or pkexec\n", cfg.Elevator.Command))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func (c *Config) sourceEnabled(name string) bool {
	switch name {
	case "apt":
		return c.Sources.Apt
	case "apk":
		return c.Sources.Apk
	case "dnf":
		return c.Sources.Dnf
	case "pacman":
		return c.Sources.Pacman
	case "paru":
		return c.Sources.Paru
	case "yay":
		return c.Sources.Yay
	case "zypper":
		return c.Sources.Zypper
	case "xbps":
		return c.Sources.Xbps
	case "eopkg":
		return c.Sources.Eopkg
	case "emerge":
		return c.Sources.Emerge
	case "rpm-ostree":
		return c.Sources.RpmOstree
	case "guix":
		return c.Sources.Guix
	case "opkg":
		return c.Sources.Opkg
	case "flatpak":
		return c.Sources.Flatpak
	case "snap":
		return c.Sources.Snap
	case "brew":
		return c.Sources.Brew
	case "nix":
		return c.Sources.Nix
	default:
		return false
	}
}

func (c *Config) EnabledSources() []string {
	var out []string
	for _, s := range sourceOrder {
		if !c.sourceEnabled(s) {
			continue
		}
		if _, err := exec.LookPath(sourceBinaries[s]); err == nil {
			out = append(out, s)
		}
	}
	return out
}
