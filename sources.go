package main

import (
	"context"
	"sort"
	"strings"
	"time"
)

type Source interface {
	Name() string
	Search(ctx context.Context, query string) ([]Package, error)
	ListInstalled(ctx context.Context) ([]Package, error)
	Info(ctx context.Context, name string) (string, error)
	InstallCmd(name string, elevator string) (string, []string)
	RemoveCmd(name string, elevator string) (string, []string)
	UpdateCmd(name string, elevator string) (string, []string) // name empty = update all for this source
	RefreshCmd(elevator string) (string, []string, bool)       // bool=false means not supported
}

func NewSource(name string) Source {
	switch name {
	case "apt":
		return &AptSource{}
	case "apk":
		return &ApkSource{}
	case "dnf":
		return &DnfSource{}
	case "pacman":
		return &PacmanSource{}
	case "paru":
		return &ParuSource{}
	case "yay":
		return &YaySource{}
	case "zypper":
		return &ZypperSource{}
	case "xbps":
		return &XbpsSource{}
	case "eopkg":
		return &EopkgSource{}
	case "emerge":
		return &EmergeSource{}
	case "rpm-ostree":
		return &RpmOstreeSource{}
	case "guix":
		return &GuixSource{}
	case "opkg":
		return &OpkgSource{}
	case "flatpak":
		return &FlatpakSource{}
	case "snap":
		return &SnapSource{}
	case "brew":
		return &BrewSource{}
	case "nix":
		return &NixSource{}
	default:
		return nil
	}
}

func AllSources(cfg *Config) []Source {
	var out []Source
	for _, name := range cfg.EnabledSources() {
		if s := NewSource(name); s != nil {
			out = append(out, s)
		}
	}
	return out
}

func findSource(sources []Source, name string) Source {
	for _, s := range sources {
		if s.Name() == name {
			return s
		}
	}
	return nil
}

// ---------- helpers ----------

func pkg(name, ver, inst, desc, source string) Package {
	return Package{Name: name, Version: ver, Installed: inst, Desc: desc, Source: source}
}

func containsFold(s, q string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(q))
}

// ---------- apt ----------

type AptSource struct{}

func (a *AptSource) Name() string { return "apt" }

func (a *AptSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, err := runCmd(ctx, "apt-cache", "search", "--names-only", query)
	if err != nil && out == "" {
		// fallback broader search
		out, err = runCmd(ctx, "apt-cache", "search", query)
	}
	_ = err
	var res []Package
	for _, l := range lines(out) {
		name, desc, _ := strings.Cut(l, " - ")
		name = firstField(name)
		if name == "" || !containsFold(name, query) {
			if name == "" || query == "" {
				// keep
			} else {
				continue
			}
		}
		ver, _ := runCmdTimeout(2*time.Second, "dpkg-query", "-W", "-f=${Version}", name)
		inst := strings.TrimSpace(ver)
		// available version (best effort)
		cand := ""
		pol, _ := runCmdTimeout(2*time.Second, "apt-cache", "policy", name)
		for _, pl := range lines(pol) {
			pl = strings.TrimSpace(pl)
			if strings.HasPrefix(pl, "Candidate:") {
				cand = strings.TrimSpace(strings.TrimPrefix(pl, "Candidate:"))
				break
			}
		}
		if cand == "(none)" {
			cand = ""
		}
		res = append(res, pkg(name, cand, inst, strings.TrimSpace(desc), "apt"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}

func (a *AptSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "dpkg-query", "-W", "-f=${Package}\t${Version}\t${binary:Summary}\n")
	if err != nil {
		// fallback
		out, err = runCmd(ctx, "dpkg", "-l")
		if err != nil {
			return nil, err
		}
		return parseDpkgL(out), nil
	}
	var res []Package
	for _, l := range lines(out) {
		parts := strings.SplitN(l, "\t", 3)
		if len(parts) < 2 {
			continue
		}
		name, ver := parts[0], parts[1]
		desc := ""
		if len(parts) == 3 {
			desc = parts[2]
		}
		res = append(res, pkg(name, ver, ver, desc, "apt"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

func parseDpkgL(out string) []Package {
	var res []Package
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, "ii ") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		desc := ""
		if len(f) > 3 {
			desc = strings.Join(f[3:], " ")
		}
		res = append(res, pkg(f[1], f[2], f[2], desc, "apt"))
	}
	return res
}

func (a *AptSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "apt-cache", "show", name)
	if err != nil {
		out2, err2 := runCmd(ctx, "dpkg", "-s", name)
		if err2 == nil {
			return out2, nil
		}
		return out, err
	}
	return out, nil
}
func (a *AptSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"apt-get", "install", "-y", name}
}
func (a *AptSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"apt-get", "remove", "-y", name}
}
func (a *AptSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"apt-get", "upgrade", "-y"}
	}
	return elevator, []string{"apt-get", "install", "--only-upgrade", "-y", name}
}
func (a *AptSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"apt-get", "update"}, true
}
