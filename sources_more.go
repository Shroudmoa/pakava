package main

import (
	"context"
	"sort"
	"strings"
	"time"
)

// ---------- flatpak ----------

type FlatpakSource struct{}

func (f *FlatpakSource) Name() string { return "flatpak" }

func (f *FlatpakSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "flatpak", "search", "--columns=application,name,version,description", query)
	var res []Package
	seen := map[string]bool{}
	for _, l := range lines(out) {
		parts := strings.Split(l, "\t")
		if len(parts) < 1 {
			continue
		}
		appID := strings.TrimSpace(parts[0])
		name := appID
		ver, desc := "", ""
		if len(parts) > 2 {
			ver = strings.TrimSpace(parts[2])
		}
		if len(parts) > 3 {
			desc = strings.TrimSpace(parts[3])
		}
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			desc = strings.TrimSpace(parts[1]) + " — " + desc
			desc = strings.Trim(desc, " —")
		}
		if appID == "" || seen[appID] {
			continue
		}
		seen[appID] = true
		inst := ""
		if runCmdSilent("flatpak", "info", appID) {
			inst = ver
		}
		res = append(res, pkg(name, ver, inst, desc, "flatpak"))
	}
	return res, nil
}

func (f *FlatpakSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "flatpak", "list", "--app", "--columns=application,name,version,description")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		parts := strings.Split(l, "\t")
		if len(parts) < 1 {
			continue
		}
		appID := strings.TrimSpace(parts[0])
		if appID == "" {
			continue
		}
		ver, desc := "", ""
		if len(parts) > 2 {
			ver = strings.TrimSpace(parts[2])
		}
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			desc = strings.TrimSpace(parts[1])
		}
		if len(parts) > 3 && strings.TrimSpace(parts[3]) != "" {
			if desc != "" {
				desc += " — "
			}
			desc += strings.TrimSpace(parts[3])
		}
		res = append(res, pkg(appID, ver, ver, desc, "flatpak"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

func (f *FlatpakSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "flatpak", "info", name)
	if err != nil {
		out2, err2 := runCmd(ctx, "flatpak", "remote-info", "--system", "flathub", name)
		if err2 == nil {
			return out2, nil
		}
	}
	return out, err
}
func (f *FlatpakSource) InstallCmd(name, elevator string) (string, []string) {
	return "flatpak", []string{"install", "-y", "flathub", name}
}
func (f *FlatpakSource) RemoveCmd(name, elevator string) (string, []string) {
	return "flatpak", []string{"uninstall", "-y", name}
}
func (f *FlatpakSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "flatpak", []string{"update", "-y"}
	}
	return "flatpak", []string{"update", "-y", name}
}
func (f *FlatpakSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "flatpak", []string{"update", "--appstream"}, true
}

// ---------- pacman ----------

type PacmanSource struct{}

func (p *PacmanSource) Name() string { return "pacman" }
func (p *PacmanSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "pacman", "-Ss", query)
	return parsePacmanSs(out, "pacman", query), nil
}
func (p *PacmanSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "pacman", "-Q")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "", "pacman"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (p *PacmanSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "pacman", "-Si", name)
	if err != nil {
		out2, err2 := runCmd(ctx, "pacman", "-Qi", name)
		if err2 == nil {
			return out2, nil
		}
	}
	return out, err
}
func (p *PacmanSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"pacman", "-S", "--noconfirm", name}
}
func (p *PacmanSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"pacman", "-Rns", "--noconfirm", name}
}
func (p *PacmanSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"pacman", "-Syu", "--noconfirm"}
	}
	return elevator, []string{"pacman", "-S", "--noconfirm", name}
}
func (p *PacmanSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"pacman", "-Sy"}, true
}

func parsePacmanSs(out, source, query string) []Package {
	var res []Package
	ls := lines(out)
	for i := 0; i < len(ls); i++ {
		l := ls[i]
		if strings.HasPrefix(l, "    ") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		// repo/name version [installed]
		namePart := f[0]
		_, name, _ := strings.Cut(namePart, "/")
		if name == "" {
			name = namePart
		}
		ver := f[1]
		inst := ""
		if strings.Contains(l, "[installed") {
			// extract installed version if present
			inst = ver
			if idx := strings.Index(l, "[installed:"); idx >= 0 {
				rest := l[idx+len("[installed:"):]
				rest = strings.TrimSuffix(strings.TrimSpace(rest), "]")
				inst = strings.TrimSpace(rest)
			}
		}
		desc := ""
		if i+1 < len(ls) && strings.HasPrefix(ls[i+1], "    ") {
			desc = strings.TrimSpace(ls[i+1])
			i++
		}
		if query != "" && !containsFold(name, query) && !containsFold(desc, query) {
			continue
		}
		res = append(res, pkg(name, ver, inst, desc, source))
	}
	return res
}

// ---------- paru / yay (AUR helpers) ----------

type ParuSource struct{}

func (p *ParuSource) Name() string { return "paru" }
func (p *ParuSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "paru", "-Ss", query)
	return parsePacmanSs(out, "paru", query), nil
}
func (p *ParuSource) ListInstalled(ctx context.Context) ([]Package, error) {
	// paru uses pacman DB; list foreign/packages via pacman -Qm is a decent proxy
	out, err := runCmd(ctx, "pacman", "-Qm")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "(AUR/foreign)", "paru"))
	}
	return res, nil
}
func (p *ParuSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "paru", "-Si", name)
	if err != nil {
		out2, err2 := runCmd(ctx, "paru", "-Qi", name)
		if err2 == nil {
			return out2, nil
		}
	}
	return out, err
}
func (p *ParuSource) InstallCmd(name, elevator string) (string, []string) {
	return "paru", []string{"-S", "--noconfirm", name}
}
func (p *ParuSource) RemoveCmd(name, elevator string) (string, []string) {
	return "paru", []string{"-Rns", "--noconfirm", name}
}
func (p *ParuSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "paru", []string{"-Syu", "--noconfirm"}
	}
	return "paru", []string{"-S", "--noconfirm", name}
}
func (p *ParuSource) RefreshCmd(elevator string) (string, []string, bool) { return "", nil, false }

type YaySource struct{}

func (y *YaySource) Name() string { return "yay" }
func (y *YaySource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "yay", "-Ss", query)
	return parsePacmanSs(out, "yay", query), nil
}
func (y *YaySource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "pacman", "-Qm")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "(AUR/foreign)", "yay"))
	}
	return res, nil
}
func (y *YaySource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "yay", "-Si", name)
	if err != nil {
		out2, err2 := runCmd(ctx, "yay", "-Qi", name)
		if err2 == nil {
			return out2, nil
		}
	}
	return out, err
}
func (y *YaySource) InstallCmd(name, elevator string) (string, []string) {
	return "yay", []string{"-S", "--noconfirm", name}
}
func (y *YaySource) RemoveCmd(name, elevator string) (string, []string) {
	return "yay", []string{"-Rns", "--noconfirm", name}
}
func (y *YaySource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "yay", []string{"-Syu", "--noconfirm"}
	}
	return "yay", []string{"-S", "--noconfirm", name}
}
func (y *YaySource) RefreshCmd(elevator string) (string, []string, bool) { return "", nil, false }

// ---------- dnf ----------

type DnfSource struct{}

func (d *DnfSource) Name() string { return "dnf" }
func (d *DnfSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "dnf", "-q", "search", query)
	var res []Package
	for _, l := range lines(out) {
		if strings.HasSuffix(l, ":") || strings.HasPrefix(l, "===") {
			continue
		}
		nameDesc := strings.SplitN(l, " : ", 2)
		left := strings.TrimSpace(nameDesc[0])
		name := firstField(left)
		// strip .arch suffix
		if i := strings.LastIndex(name, "."); i > 0 {
			name = name[:i]
		}
		if name == "" {
			continue
		}
		desc := ""
		if len(nameDesc) > 1 {
			desc = strings.TrimSpace(nameDesc[1])
		}
		instVer, _ := runCmdTimeout(2*time.Second, "rpm", "-q", "--qf", "%{VERSION}-%{RELEASE}", name)
		inst := ""
		if !strings.Contains(instVer, "not installed") {
			inst = strings.TrimSpace(instVer)
		}
		res = append(res, pkg(name, "", inst, desc, "dnf"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}
func (d *DnfSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "rpm", "-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\t%{SUMMARY}\n")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		parts := strings.SplitN(l, "\t", 3)
		if len(parts) < 2 {
			continue
		}
		desc := ""
		if len(parts) == 3 {
			desc = parts[2]
		}
		res = append(res, pkg(parts[0], parts[1], parts[1], desc, "dnf"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (d *DnfSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "dnf", "info", name)
	return out, err
}
func (d *DnfSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"dnf", "install", "-y", name}
}
func (d *DnfSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"dnf", "remove", "-y", name}
}
func (d *DnfSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"dnf", "upgrade", "-y"}
	}
	return elevator, []string{"dnf", "upgrade", "-y", name}
}
func (d *DnfSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"dnf", "check-update"}, true
}

// ---------- zypper ----------

type ZypperSource struct{}

func (z *ZypperSource) Name() string { return "zypper" }
func (z *ZypperSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "zypper", "search", query)
	var res []Package
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "S ") || strings.HasPrefix(l, "--") || strings.HasPrefix(l, "Loading") {
			continue
		}
		parts := strings.Split(l, "|")
		if len(parts) < 4 {
			continue
		}
		status := strings.TrimSpace(parts[0])
		name := strings.TrimSpace(parts[1])
		// type := strings.TrimSpace(parts[2])
		ver := strings.TrimSpace(parts[3])
		desc := ""
		if len(parts) > 4 {
			desc = strings.TrimSpace(parts[4])
		}
		if name == "" || name == "Name" {
			continue
		}
		inst := ""
		if status == "i" || status == "i+" {
			inst = ver
		}
		res = append(res, pkg(name, ver, inst, desc, "zypper"))
	}
	return res, nil
}
func (z *ZypperSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "zypper", "search", "-i")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "S ") || strings.HasPrefix(l, "--") {
			continue
		}
		parts := strings.Split(l, "|")
		if len(parts) < 4 {
			continue
		}
		name := strings.TrimSpace(parts[1])
		ver := strings.TrimSpace(parts[3])
		desc := ""
		if len(parts) > 4 {
			desc = strings.TrimSpace(parts[4])
		}
		if name == "" || name == "Name" {
			continue
		}
		res = append(res, pkg(name, ver, ver, desc, "zypper"))
	}
	return res, nil
}
func (z *ZypperSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "zypper", "info", name)
	return out, err
}
func (z *ZypperSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"zypper", "install", "-y", name}
}
func (z *ZypperSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"zypper", "remove", "-y", name}
}
func (z *ZypperSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"zypper", "update", "-y"}
	}
	return elevator, []string{"zypper", "update", "-y", name}
}
func (z *ZypperSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"zypper", "refresh"}, true
}

// ---------- brew ----------

type BrewSource struct{}

func (b *BrewSource) Name() string { return "brew" }
func (b *BrewSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "brew", "search", query)
	var res []Package
	for _, l := range lines(out) {
		// brew search can print headers like "==> Formulae"
		if strings.HasPrefix(l, "==>") || strings.HasPrefix(l, "No formulae") {
			continue
		}
		for _, name := range strings.Fields(l) {
			inst := ""
			if runCmdSilent("brew", "list", "--versions", name) {
				vout, _ := runCmdTimeout(2*time.Second, "brew", "list", "--versions", name)
				f := strings.Fields(strings.TrimSpace(vout))
				if len(f) >= 2 {
					inst = f[1]
				}
			}
			res = append(res, pkg(name, "", inst, "", "brew"))
			if len(res) >= 80 {
				return res, nil
			}
		}
	}
	return res, nil
}
func (b *BrewSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "brew", "list", "--versions")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "", "brew"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (b *BrewSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "brew", "info", name)
	return out, err
}
func (b *BrewSource) InstallCmd(name, elevator string) (string, []string) {
	return "brew", []string{"install", name}
}
func (b *BrewSource) RemoveCmd(name, elevator string) (string, []string) {
	return "brew", []string{"uninstall", name}
}
func (b *BrewSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "brew", []string{"upgrade"}
	}
	return "brew", []string{"upgrade", name}
}
func (b *BrewSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "brew", []string{"update"}, true
}

// ---------- util ----------

func runCmdSilent(name string, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := runCmd(ctx, name, args...)
	return err == nil
}

// ---------- apk (Alpine) ----------

type ApkSource struct{}

func (a *ApkSource) Name() string { return "apk" }

func (a *ApkSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "apk", "search", "-v", query)
	var res []Package
	seen := map[string]bool{}
	for _, l := range lines(out) {
		// format: name-version-description-ish is inconsistent; common: "pkg-1.2.3-r0" or "pkg-1.2.3-r0 - desc"
		name, desc := l, ""
		if left, right, ok := strings.Cut(l, " - "); ok {
			name, desc = left, right
		}
		nameVer := strings.TrimSpace(name)
		// split name and version: version starts at last '-' followed by digit
		pkgName, ver := splitApkNameVersion(nameVer)
		if pkgName == "" || seen[pkgName] {
			continue
		}
		seen[pkgName] = true
		instVer, _ := runCmdTimeout(2*time.Second, "apk", "info", "--installed", pkgName)
		inst := ""
		if strings.TrimSpace(instVer) != "" {
			// apk info --installed returns name if installed
			iv, _ := runCmdTimeout(2*time.Second, "apk", "version", pkgName)
			for _, vl := range lines(iv) {
				// "pkg-1.2.3-r0 = 1.2.3-r0" style or "pkg-1.2.3-r0 < ...";
				f := strings.Fields(vl)
				if len(f) >= 1 && strings.HasPrefix(f[0], pkgName+"-") {
					_, inst = splitApkNameVersion(f[0])
					break
				}
			}
			if inst == "" {
				inst = "installed"
			}
		}
		res = append(res, pkg(pkgName, ver, inst, strings.TrimSpace(desc), "apk"))
		if len(res) >= 100 {
			break
		}
	}
	return res, nil
}

func splitApkNameVersion(s string) (string, string) {
	// apk versions look like name-1.2.3-r0; find split where suffix starts with digit after '-'
	i := len(s) - 1
	// find last hyphen followed by a digit
	split := -1
	for j := len(s) - 1; j > 0; j-- {
		if s[j] == '-' && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9' {
			split = j
			_ = i
			break
		}
	}
	if split <= 0 {
		return s, ""
	}
	return s[:split], s[split+1:]
}

func (a *ApkSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "apk", "info", "-v")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		name, ver := splitApkNameVersion(strings.TrimSpace(l))
		if name == "" {
			continue
		}
		res = append(res, pkg(name, ver, ver, "", "apk"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

func (a *ApkSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "apk", "info", "-a", name)
	return out, err
}
func (a *ApkSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"apk", "add", name}
}
func (a *ApkSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"apk", "del", name}
}
func (a *ApkSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"apk", "upgrade"}
	}
	return elevator, []string{"apk", "add", "--upgrade", name}
}
func (a *ApkSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"apk", "update"}, true
}

// ---------- xbps (Void) ----------

type XbpsSource struct{}

func (x *XbpsSource) Name() string { return "xbps" }

func (x *XbpsSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "xbps-query", "-Rs", query)
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		// [*] pkgname-version desc...
		nameVer := f[1]
		name, ver := splitXBPSNameVersion(nameVer)
		desc := strings.Join(f[2:], " ")
		inst := ""
		if strings.HasPrefix(l, "[*]") {
			inst = ver
		}
		res = append(res, pkg(name, ver, inst, desc, "xbps"))
		if len(res) >= 100 {
			break
		}
	}
	return res, nil
}

func splitXBPSNameVersion(s string) (string, string) {
	// name-1.2.3_1
	for j := len(s) - 1; j > 0; j-- {
		if s[j] == '-' && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9' {
			return s[:j], s[j+1:]
		}
	}
	return s, ""
}

func (x *XbpsSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "xbps-query", "-l")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		name, ver := splitXBPSNameVersion(f[1])
		res = append(res, pkg(name, ver, ver, "", "xbps"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (x *XbpsSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "xbps-query", "-R", name)
	return out, err
}
func (x *XbpsSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"xbps-install", "-Sy", name}
}
func (x *XbpsSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"xbps-remove", "-R", name}
}
func (x *XbpsSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"xbps-install", "-Su"}
	}
	return elevator, []string{"xbps-install", "-u", name}
}
func (x *XbpsSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"xbps-install", "-S"}, true
}

// ---------- snap ----------

type SnapSource struct{}

func (s *SnapSource) Name() string { return "snap" }

func (s *SnapSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "snap", "find", query)
	ls := lines(out)
	var res []Package
	for i, l := range ls {
		if i == 0 && strings.HasPrefix(strings.ToLower(l), "name") { // header
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		name := f[0]
		ver := f[1]
		desc := ""
		if len(f) > 4 {
			desc = strings.Join(f[4:], " ")
		} else if len(f) > 2 {
			desc = strings.Join(f[2:], " ")
		}
		// check installed
		inst := ""
		iv, _ := runCmdTimeout(2*time.Second, "snap", "list", name)
		for _, il := range lines(iv) {
			if strings.HasPrefix(il, name+" ") {
				ff := strings.Fields(il)
				if len(ff) > 1 {
					inst = ff[1]
				}
				break
			}
		}
		res = append(res, pkg(name, ver, inst, desc, "snap"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}
func (s *SnapSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "snap", "list")
	if err != nil {
		return nil, err
	}
	var res []Package
	for i, l := range lines(out) {
		if i == 0 && strings.HasPrefix(strings.ToLower(l), "name") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		desc := ""
		if len(f) > 5 {
			desc = strings.Join(f[5:], " ")
		}
		res = append(res, pkg(f[0], f[1], f[1], desc, "snap"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (s *SnapSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "snap", "info", name)
	return out, err
}
func (s *SnapSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"snap", "install", name}
}
func (s *SnapSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"snap", "remove", name}
}
func (s *SnapSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"snap", "refresh"}
	}
	return elevator, []string{"snap", "refresh", name}
}
func (s *SnapSource) RefreshCmd(elevator string) (string, []string, bool) { return "", nil, false }

// ---------- nix (nix profile / nix-env) ----------

type NixSource struct{}

func (n *NixSource) Name() string { return "nix" }

func (n *NixSource) Search(ctx context.Context, query string) ([]Package, error) {
	// best effort: try nix search nixpkgs (flakes) then nix-env
	out, err := runCmd(ctx, "nix", "search", "nixpkgs", query, "--json")
	if err == nil && strings.TrimSpace(out) != "" {
		// very light parse: lines like "  \"nixpkgs#hello\": {"
		var res []Package
		for _, l := range lines(out) {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "\"") && strings.Contains(l, "#") {
				name := strings.Trim(l, "\": {")
				if idx := strings.LastIndex(name, "#"); idx >= 0 {
					name = name[idx+1:]
				}
				if name == "" {
					continue
				}
				res = append(res, pkg(name, "", "", "", "nix"))
				if len(res) >= 80 {
					break
				}
			}
		}
		if len(res) > 0 {
			return res, nil
		}
	}
	out2, _ := runCmd(ctx, "nix-env", "-qaP", "--description", query)
	var res []Package
	for _, l := range lines(out2) {
		// nixpkgs.hello  hello-2.12.1  Program that prints hello
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		attr := f[0]
		name := attr
		if idx := strings.LastIndex(attr, "."); idx >= 0 {
			name = attr[idx+1:]
		}
		ver := f[1]
		desc := ""
		if len(f) > 2 {
			desc = strings.Join(f[2:], " ")
		}
		res = append(res, pkg(name, ver, "", desc, "nix"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}
func (n *NixSource) ListInstalled(ctx context.Context) ([]Package, error) {
	// try nix profile list
	out, err := runCmd(ctx, "nix", "profile", "list")
	if err == nil && strings.TrimSpace(out) != "" {
		var res []Package
		for _, l := range lines(out) {
			// "Name:               hello" or flake-ish lines; be tolerant
			if strings.HasPrefix(l, "Name:") {
				name := strings.TrimSpace(strings.TrimPrefix(l, "Name:"))
				res = append(res, pkg(name, "", name, "", "nix"))
			} else {
				f := strings.Fields(l)
				if len(f) > 0 {
					name := f[0]
					if idx := strings.LastIndex(name, "#"); idx >= 0 {
						name = name[idx+1:]
					}
					res = append(res, pkg(name, "", "(installed)", "", "nix"))
				}
			}
		}
		if len(res) > 0 {
			sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
			return res, nil
		}
	}
	out2, err2 := runCmd(ctx, "nix-env", "-q")
	if err2 != nil {
		return nil, err2
	}
	var res []Package
	for _, l := range lines(out2) {
		name, ver := splitXBPSNameVersion(strings.TrimSpace(l)) // same pattern
		if name == "" {
			name = strings.TrimSpace(l)
		}
		res = append(res, pkg(name, ver, ver, "", "nix"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (n *NixSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "nix-env", "-qa", "--description", name)
	if err != nil || strings.TrimSpace(out) == "" {
		out2, err2 := runCmd(ctx, "nix", "search", "nixpkgs", name)
		return out2, err2
	}
	return out, err
}
func (n *NixSource) InstallCmd(name, elevator string) (string, []string) {
	return "nix", []string{"profile", "install", "nixpkgs#" + name}
}
func (n *NixSource) RemoveCmd(name, elevator string) (string, []string) {
	return "nix", []string{"profile", "remove", name}
}
func (n *NixSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "nix", []string{"profile", "upgrade", ".*"}
	}
	return "nix", []string{"profile", "upgrade", name}
}
func (n *NixSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "nix", []string{"flake", "update", "nixpkgs"}, true
}

// ---------- eopkg (Solus) ----------

type EopkgSource struct{}

func (e *EopkgSource) Name() string { return "eopkg" }
func (e *EopkgSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "eopkg", "sr", query)
	var res []Package
	for _, l := range lines(out) {
		// "name         - desc"
		parts := strings.SplitN(l, " - ", 2)
		name := strings.TrimSpace(parts[0])
		if name == "" || strings.HasPrefix(name, "Searching") {
			continue
		}
		desc := ""
		if len(parts) > 1 {
			desc = strings.TrimSpace(parts[1])
		}
		res = append(res, pkg(name, "", "", desc, "eopkg"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}
func (e *EopkgSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "eopkg", "li")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 1 {
			continue
		}
		name := f[0]
		ver := ""
		if len(f) > 1 {
			ver = f[1]
		}
		res = append(res, pkg(name, ver, ver, "", "eopkg"))
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (e *EopkgSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "eopkg", "info", name)
	return out, err
}
func (e *EopkgSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"eopkg", "it", "-y", name}
}
func (e *EopkgSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"eopkg", "rm", "-y", name}
}
func (e *EopkgSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"eopkg", "up", "-y"}
	}
	return e.InstallCmd(name, elevator)
}
func (e *EopkgSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"eopkg", "ur"}, true
}

// ---------- emerge (Gentoo) ----------

type EmergeSource struct{}

func (e *EmergeSource) Name() string { return "emerge" }
func (e *EmergeSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "emerge", "--search", query)
	var res []Package
	var cur Package
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "*  ") {
			if cur.Name != "" {
				res = append(res, cur)
			}
			name := strings.TrimSpace(strings.TrimPrefix(l, "*  "))
			cur = pkg(name, "", "", "", "emerge")
		} else if strings.HasPrefix(strings.TrimSpace(l), "Latest version available:") && cur.Name != "" {
			cur.Version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Latest version available:"))
		} else if strings.HasPrefix(strings.TrimSpace(l), "Latest version installed:") && cur.Name != "" {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Latest version installed:"))
			if v != "[ Not Installed ]" {
				cur.Installed = v
			}
		} else if strings.HasPrefix(strings.TrimSpace(l), "Description:") && cur.Name != "" {
			cur.Desc = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Description:"))
		}
	}
	if cur.Name != "" {
		res = append(res, cur)
	}
	return res, nil
}
func (e *EmergeSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "qlist", "-I", "-v")
	if err != nil {
		// fallback
		out, err = runCmd(ctx, "ls", "/var/db/pkg")
		if err != nil {
			return nil, err
		}
	}
	var res []Package
	for _, l := range lines(out) {
		name, ver := splitXBPSNameVersion(strings.TrimSpace(l))
		if name == "" {
			name = strings.TrimSpace(l)
		}
		res = append(res, pkg(name, ver, ver, "", "emerge"))
		if len(res) >= 500 {
			break
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}
func (e *EmergeSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "emerge", "--info", name)
	return out, err
}
func (e *EmergeSource) InstallCmd(name, elevator string) (string, []string) {
	return elevator, []string{"emerge", "--ask=n", name}
}
func (e *EmergeSource) RemoveCmd(name, elevator string) (string, []string) {
	return elevator, []string{"emerge", "--unmerge", name}
}
func (e *EmergeSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return elevator, []string{"emerge", "--update", "@world"}
	}
	return elevator, []string{"emerge", "--update", name}
}
func (e *EmergeSource) RefreshCmd(elevator string) (string, []string, bool) {
	return elevator, []string{"emerge", "--sync"}, true
}

// ---------- rpm-ostree ----------

type RpmOstreeSource struct{}

func (r *RpmOstreeSource) Name() string { return "rpm-ostree" }
func (r *RpmOstreeSource) Search(ctx context.Context, query string) ([]Package, error) {
	// best effort: use rpm/dnf if present, else search isn't native
	out, err := runCmd(ctx, "rpm-ostree", "search", query)
	if err != nil {
		return nil, nil
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		res = append(res, pkg(f[0], "", "", strings.Join(f[1:], " "), "rpm-ostree"))
		if len(res) >= 80 {
			break
		}
	}
	return res, nil
}
func (r *RpmOstreeSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "rpm-ostree", "status", "--json")
	_ = err
	if out == "" {
		out2, err2 := runCmd(ctx, "rpm", "-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n")
		if err2 != nil {
			return nil, err2
		}
		var res []Package
		for _, l := range lines(out2) {
			parts := strings.SplitN(l, "\t", 2)
			if len(parts) < 2 {
				continue
			}
			res = append(res, pkg(parts[0], parts[1], parts[1], "", "rpm-ostree"))
		}
		return res, nil
	}
	// fallback: just show raw not parsed
	return []Package{{Name: "(rpm-ostree status)", Desc: "see info for details", Source: "rpm-ostree"}}, nil
}
func (r *RpmOstreeSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "rpm-ostree", "status")
	return out, err
}
func (r *RpmOstreeSource) InstallCmd(name, elevator string) (string, []string) {
	return "rpm-ostree", []string{"install", name}
}
func (r *RpmOstreeSource) RemoveCmd(name, elevator string) (string, []string) {
	return "rpm-ostree", []string{"uninstall", name}
}
func (r *RpmOstreeSource) UpdateCmd(name, elevator string) (string, []string) {
	return "rpm-ostree", []string{"upgrade"}
}
func (r *RpmOstreeSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "rpm-ostree", []string{"refresh-md"}, true
}

// ---------- guix ----------

type GuixSource struct{}

func (g *GuixSource) Name() string { return "guix" }
func (g *GuixSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "guix", "search", query)
	var res []Package
	var cur Package
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "name: ") {
			if cur.Name != "" {
				res = append(res, cur)
			}
			cur = pkg(strings.TrimSpace(strings.TrimPrefix(l, "name: ")), "", "", "", "guix")
		} else if strings.HasPrefix(l, "version: ") && cur.Name != "" {
			cur.Version = strings.TrimSpace(strings.TrimPrefix(l, "version: "))
		} else if strings.HasPrefix(l, "synopsis: ") && cur.Name != "" {
			cur.Desc = strings.TrimSpace(strings.TrimPrefix(l, "synopsis: "))
		}
	}
	if cur.Name != "" {
		res = append(res, cur)
	}
	return res, nil
}
func (g *GuixSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "guix", "package", "--list-installed")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "", "guix"))
	}
	return res, nil
}
func (g *GuixSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "guix", "show", name)
	return out, err
}
func (g *GuixSource) InstallCmd(name, elevator string) (string, []string) {
	return "guix", []string{"install", name}
}
func (g *GuixSource) RemoveCmd(name, elevator string) (string, []string) {
	return "guix", []string{"remove", name}
}
func (g *GuixSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "guix", []string{"upgrade"}
	}
	return "guix", []string{"upgrade", name}
}
func (g *GuixSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "guix", []string{"pull"}, true
}

// ---------- opkg (OpenWrt) ----------

type OpkgSource struct{}

func (o *OpkgSource) Name() string { return "opkg" }
func (o *OpkgSource) Search(ctx context.Context, query string) ([]Package, error) {
	out, _ := runCmd(ctx, "opkg", "find", "*"+query+"*")
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		desc := ""
		if len(f) > 2 {
			desc = strings.Join(f[2:], " ")
		}
		res = append(res, pkg(f[0], f[1], "", desc, "opkg"))
		if len(res) >= 100 {
			break
		}
	}
	return res, nil
}
func (o *OpkgSource) ListInstalled(ctx context.Context) ([]Package, error) {
	out, err := runCmd(ctx, "opkg", "list-installed")
	if err != nil {
		return nil, err
	}
	var res []Package
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		res = append(res, pkg(f[0], f[1], f[1], "", "opkg"))
	}
	return res, nil
}
func (o *OpkgSource) Info(ctx context.Context, name string) (string, error) {
	out, err := runCmd(ctx, "opkg", "info", name)
	return out, err
}
func (o *OpkgSource) InstallCmd(name, elevator string) (string, []string) {
	return "opkg", []string{"install", name}
}
func (o *OpkgSource) RemoveCmd(name, elevator string) (string, []string) {
	return "opkg", []string{"remove", name}
}
func (o *OpkgSource) UpdateCmd(name, elevator string) (string, []string) {
	if name == "" {
		return "opkg", []string{"upgrade"}
	}
	return "opkg", []string{"upgrade", name}
}
func (o *OpkgSource) RefreshCmd(elevator string) (string, []string, bool) {
	return "opkg", []string{"update"}, true
}
