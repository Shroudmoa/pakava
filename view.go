package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	cBorder = lipgloss.Color("#3a3a3a")
	cFocus  = lipgloss.Color("#d7af87")
	cTitle  = lipgloss.Color("#d7af87")
	cMuted  = lipgloss.Color("#707070")
	cLabel  = lipgloss.Color("#5f8787")
	cKey    = lipgloss.Color("#d7af87")
	cText   = lipgloss.Color("#c6c6c6")
	cGreen  = lipgloss.Color("#87af5f")
	cRed    = lipgloss.Color("#d75f5f")
	cYellow = lipgloss.Color("#d7af5f")

	titleSt = lipgloss.NewStyle().Foreground(cTitle).Bold(true)
	mutedSt = lipgloss.NewStyle().Foreground(cMuted)
	labelSt = lipgloss.NewStyle().Foreground(cLabel)
	keySt   = lipgloss.NewStyle().Foreground(cKey).Bold(true)
	nameSt  = lipgloss.NewStyle().Foreground(cGreen).Bold(true)
	selSt   = lipgloss.NewStyle().Foreground(cTitle).Bold(true)
	errSt   = lipgloss.NewStyle().Foreground(cRed)
	okSt    = lipgloss.NewStyle().Foreground(cGreen)
	warnSt  = lipgloss.NewStyle().Foreground(cYellow)
)

func (m model) View() string {
	if m.width == 0 {
		return "loading..."
	}
	switch m.state {
	case viewHelp:
		return m.viewHelp()
	case viewLog:
		return m.viewLog()
	case viewConfirm:
		return m.viewConfirm()
	case viewDetail:
		return m.viewDetail()
	default:
		return m.viewBrowse()
	}
}

func (m model) header() string {
	mode := "installed"
	if m.mode == modeSearch {
		mode = "search"
	}
	focus := "NORMAL"
	if m.inputActive {
		focus = "INPUT"
	}
	src := "all"
	if m.sourceFilter != "" {
		src = m.sourceFilter
	}
	left := titleSt.Render("pakava") + mutedSt.Render("  universal package tui")
	right := labelSt.Render("mode:") + " " + mode
	if m.inputActive {
		right += "  " + okSt.Render("["+focus+"]")
	} else {
		right += "  " + mutedSt.Render("["+focus+"]")
	}
	right += "  " + labelSt.Render("source:") + " " + src
	if m.elevator == "" {
		right += "  " + warnSt.Render("no elevator")
	} else {
		right += "  " + mutedSt.Render("elevator:"+m.elevator)
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m model) viewBrowse() string {
	w := m.width
	h := m.height
	if w < 40 {
		w = 40
	}
	if h < 12 {
		h = 12
	}

	top := m.header()
	searchLine := m.renderSearchLine(w)
	srcLine := m.renderSourceLine(w)

	// list area
	listH := h - 6
	if listH < 3 {
		listH = 3
	}
	list := m.renderList(w, listH)

	footer := m.renderFooter(w)

	return strings.Join([]string{top, searchLine, srcLine, list, footer}, "\n")
}

func (m model) renderSearchLine(w int) string {
	boxW := w - 2
	if boxW < 20 {
		boxW = 20
	}
	label := " / "
	if m.mode == modeInstalled {
		label = " filter "
	}
	content := label + m.input.View()
	content = ansi.Truncate(content, boxW-2, "…")
	inner := " " + content + strings.Repeat(" ", max(0, boxW-2-lipgloss.Width(content)))
	return boxStyle(cFocus, boxW).Render(inner)
}

func (m model) renderSourceLine(w int) string {
	var parts []string
	sel := func(name, label string) string {
		if m.sourceFilter == name {
			return selSt.Render("[" + label + "]")
		}
		return mutedSt.Render(" " + label + " ")
	}
	parts = append(parts, sel("", "all"))
	for _, s := range m.sources {
		parts = append(parts, sel(s.Name(), s.Name()))
	}
	line := strings.Join(parts, " ")
	if m.searching {
		line += "  " + warnSt.Render("loading...")
	} else {
		line += "  " + mutedSt.Render(fmt.Sprintf("%d pkgs", len(m.items)))
	}
	return ansi.Truncate(line, w, "…")
}

func (m model) renderList(w, h int) string {
	if len(m.sources) == 0 {
		msg := errSt.Render("No supported package manager detected.")
		hint := mutedSt.Render("Install apt/dnf/pacman/zypper/flatpak/brew or edit ~/.config/pakava/config.toml")
		return padBlock(msg+"\n"+hint, w, h)
	}
	if m.searching && len(m.items) == 0 {
		return padBlock(mutedSt.Render("  loading..."), w, h)
	}
	if len(m.items) == 0 {
		if m.mode == modeSearch {
			return padBlock(mutedSt.Render("  type a query and press Enter to search"), w, h)
		}
		return padBlock(mutedSt.Render("  no packages (press r to refresh, tab to switch source)"), w, h)
	}

	nameW := 28
	srcW := 10
	verW := 22
	if w < 90 {
		nameW = 20
		verW = 14
	}
	if w < 70 {
		nameW = 16
		srcW = 8
		verW = 10
	}
	descW := w - nameW - srcW - verW - 10
	if descW < 10 {
		descW = 10
	}

	var b strings.Builder
	// header
	hdr := fmt.Sprintf("  %-*s %-*s %-*s %-*s", nameW, "NAME", verW, "VERSION", srcW, "SOURCE", descW, "DESCRIPTION")
	b.WriteString(labelSt.Render(ansi.Truncate(hdr, w, "")))
	b.WriteString("\n")

	end := m.scroll + h - 1
	if end > len(m.items) {
		end = len(m.items)
	}
	for i := m.scroll; i < end; i++ {
		p := m.items[i]
		cursor := "  "
		style := lipgloss.NewStyle().Foreground(cText)
		if i == m.cursor {
			cursor = selSt.Render("> ")
			style = style.Bold(true)
		}
		status := " "
		ver := p.VersionLine()
		if p.Installed != "" && p.Version != "" && p.Installed != p.Version {
			status = warnSt.Render("↑")
		} else if p.Installed != "" {
			status = okSt.Render("●")
		} else {
			status = mutedSt.Render("○")
		}
		name := ansi.Truncate(p.Name, nameW, "…")
		ver = ansi.Truncate(ver, verW, "…")
		src := ansi.Truncate(p.Source, srcW, "…")
		desc := ansi.Truncate(p.Desc, descW, "…")
		line := fmt.Sprintf("%s%s %-*s %-*s %-*s %-*s", cursor, status, nameW, name, verW, ver, srcW, src, descW, desc)
		b.WriteString(style.Render(ansi.Truncate(line, w, "")))
		if i < end-1 {
			b.WriteString("\n")
		}
	}
	// pad
	lines := end - m.scroll + 1
	for lines < h {
		b.WriteString("\n")
		lines++
	}
	return b.String()
}

func (m model) renderFooter(w int) string {
	if m.flash != "" {
		return warnSt.Render(" " + m.flash)
	}
	if m.inputActive {
		help := " [INPUT] type to filter/search  Enter:run/open  Esc:normal  Tab:source  Ctrl+S:mode  ?:help"
		return mutedSt.Render(ansi.Truncate(help, w, "…"))
	}
	help := " [NORMAL] j/k:move  Enter/Space:detail  /:input  i:install  d:remove  u:update  r:reload  e:config  Tab:source  Ctrl+S:mode  ?:help  q:quit"
	return mutedSt.Render(ansi.Truncate(help, w, "…"))
}

func (m model) viewDetail() string {
	w := m.width
	p := m.detail
	title := titleSt.Render("pakava") + mutedSt.Render(" · detail")
	var b strings.Builder
	b.WriteString(title + "\n\n")
	b.WriteString(nameSt.Render(p.Name) + "\n")
	b.WriteString(labelSt.Render("source:    ") + p.Source + "\n")
	b.WriteString(labelSt.Render("version:   ") + nvl(p.Version, "-") + "\n")
	b.WriteString(labelSt.Render("installed: ") + nvl(p.Installed, "(not installed)") + "\n")
	b.WriteString(labelSt.Render("status:    ") + p.StatusLabel() + "\n")
	if p.Desc != "" {
		b.WriteString(labelSt.Render("desc:      ") + p.Desc + "\n")
	}
	b.WriteString("\n" + labelSt.Render("info") + "\n")
	info := m.detailInfo
	if info == "" {
		info = "(no info)"
	}
	// limit info lines
	infoLines := strings.Split(strings.ReplaceAll(info, "\r\n", "\n"), "\n")
	maxLines := m.height - 14
	if maxLines < 5 {
		maxLines = 5
	}
	if len(infoLines) > maxLines {
		infoLines = append(infoLines[:maxLines], "... (truncated)")
	}
	for _, l := range infoLines {
		b.WriteString(ansi.Truncate(l, w-2, "…") + "\n")
	}
	b.WriteString("\n" + mutedSt.Render("i install  d remove  u update  c copy name  esc back"))
	return b.String()
}

func (m model) viewHelp() string {
	var b strings.Builder
	b.WriteString(titleSt.Render("pakava — help") + "\n\n")
	rows := []struct{ k, v string }{
		{"type", "in INPUT mode: edit query/filter"},
		{"enter", "search (search mode) / open detail (installed mode)"},
		{"esc", "INPUT → NORMAL mode"},
		{"/ or type", "NORMAL → INPUT mode"},
		{"j/k or ↑/↓", "move selection"},
		{"g / G", "top / bottom"},
		{"ctrl+d / ctrl+u", "half page down/up"},
		{"space", "open detail"},
		{"tab / shift+tab", "cycle source filter (all/apt/...)"},
		{"ctrl+s", "toggle search ↔ installed mode"},
		{"i", "install selected package"},
		{"d", "remove selected package"},
		{"u", "update selected package"},
		{"r", "refresh / reload current view"},
		{"e", "edit config.toml in $EDITOR, then reload"},
		{"c", "copy package name"},
		{"?", "toggle this help"},
		{"q / ctrl+c", "quit (NORMAL mode)"},
	}
	for _, r := range rows {
		b.WriteString(fmt.Sprintf("  %s  %s\n", keySt.Render(fmt.Sprintf("%-18s", r.k)), r.v))
	}
	b.WriteString("\n" + labelSt.Render("sources") + "\n")
	if len(m.sources) == 0 {
		b.WriteString("  (none detected)\n")
	} else {
		for _, s := range m.sources {
			b.WriteString("  - " + s.Name() + "\n")
		}
	}
	b.WriteString("\n" + labelSt.Render("config") + "\n  " + configPath() + "\n")
	b.WriteString("\n" + mutedSt.Render("press ?, esc, or q to close"))
	return b.String()
}

func (m model) viewConfirm() string {
	var b strings.Builder
	b.WriteString(titleSt.Render("pakava — confirm") + "\n\n")
	b.WriteString(fmt.Sprintf("  %s %s %s (%s)?\n\n", m.confirmAction, nameSt.Render(m.confirmPkg.Name), mutedSt.Render(m.confirmPkg.VersionLine()), m.confirmPkg.Source))
	b.WriteString(mutedSt.Render("  This will run a system command."))
	b.WriteString("\n\n")
	b.WriteString("  " + keySt.Render("y/enter") + " confirm    " + keySt.Render("n/esc") + " cancel\n")
	return b.String()
}

func (m model) viewLog() string {
	var b strings.Builder
	b.WriteString(titleSt.Render("pakava — action") + "\n\n")
	b.WriteString(labelSt.Render("command: ") + m.logTitle + "\n")
	if m.logErr != nil {
		b.WriteString(labelSt.Render("status:  ") + errSt.Render(m.logErr.Error()) + "\n")
	} else {
		b.WriteString(labelSt.Render("status:  ") + okSt.Render("ok") + "\n")
	}
	b.WriteString("\n" + labelSt.Render("output") + "\n")
	out := m.logText
	if strings.TrimSpace(out) == "" {
		out = "(no output)"
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	maxLines := m.height - 10
	if maxLines < 5 {
		maxLines = 5
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], "... (truncated)")
	}
	for _, l := range lines {
		b.WriteString(ansi.Truncate(l, m.width-2, "…") + "\n")
	}
	b.WriteString("\n" + mutedSt.Render("press enter/esc to return"))
	return b.String()
}

func boxStyle(color lipgloss.Color, width int) lipgloss.Style {
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(color).Width(width)
}

func padBlock(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	for len(lines) < h {
		lines = append(lines, "")
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], w, "…")
	}
	return strings.Join(lines, "\n")
}

func nvl(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }
