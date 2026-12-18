package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type viewState int

const (
	viewBrowse viewState = iota
	viewDetail
	viewHelp
	viewLog
	viewConfirm
)

type modeKind int

const (
	modeSearch modeKind = iota
	modeInstalled
)

type packagesMsg struct {
	source string
	items  []Package
	err    error
	mode   modeKind
	query  string
}

type actionDoneMsg struct {
	title string
	out   string
	err   error
}

type editorFinishedMsg struct{ err error }

type infoMsg struct {
	name   string
	source string
	text   string
	err    error
}

type model struct {
	cfg      *Config
	sources  []Source
	elevator string

	width  int
	height int
	state  viewState

	mode        modeKind
	input       textinput.Model
	inputActive bool
	searching   bool

	sourceFilter string // "" = all
	items        []Package
	allItems     []Package
	cursor       int
	scroll       int

	detail      Package
	detailInfo  string
	infoLoading bool

	confirmAction string // install/remove/update
	confirmPkg    Package

	logTitle string
	logText  string
	logErr   error
	running  bool

	flash string
	lastQ string
}

func newModel(cfg *Config) model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "filter installed / type to search..."
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 40

	srcs := AllSources(cfg)
	return model{
		cfg:          cfg,
		sources:      srcs,
		elevator:     cfg.Elevator.Command,
		state:        viewBrowse,
		mode:         modeInstalled,
		input:        ti,
		inputActive:  true,
		sourceFilter: "",
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.loadInstalledCmd())
}

func (m model) editConfigCmd() tea.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	// ensure config exists, but never overwrite an existing config
	path := configPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		_ = writeDefaultConfig(path)
	}
	c := exec.Command(editor, path)
	return tea.ExecProcess(c, func(err error) tea.Msg { return editorFinishedMsg{err: err} })
}

func (m model) loadInstalledCmd() tea.Cmd {
	srcs := m.filteredSources()
	mode := m.mode
	query := m.query()
	return func() tea.Msg {
		var all []Package
		for _, s := range srcs {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			items, err := s.ListInstalled(ctx)
			cancel()
			if err != nil {
				continue
			}
			all = append(all, items...)
		}
		sort.Slice(all, func(i, j int) bool {
			if all[i].Name == all[j].Name {
				return all[i].Source < all[j].Source
			}
			return all[i].Name < all[j].Name
		})
		return packagesMsg{items: all, mode: mode, query: query}
	}
}

func (m model) searchCmd() tea.Cmd {
	srcs := m.filteredSources()
	q := strings.TrimSpace(m.input.Value())
	mode := m.mode
	return func() tea.Msg {
		if q == "" {
			return packagesMsg{items: nil, mode: mode, query: q}
		}
		var all []Package
		for _, s := range srcs {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			items, err := s.Search(ctx, q)
			cancel()
			if err != nil {
				continue
			}
			all = append(all, items...)
		}
		sort.Slice(all, func(i, j int) bool {
			// installed first, then name
			ai, aj := all[i].Installed != "", all[j].Installed != ""
			if ai != aj {
				return ai
			}
			if all[i].Name == all[j].Name {
				return all[i].Source < all[j].Source
			}
			return all[i].Name < all[j].Name
		})
		return packagesMsg{items: all, mode: mode, query: q}
	}
}

func (m model) infoCmd(p Package) tea.Cmd {
	src := findSource(m.sources, p.Source)
	if src == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		text, err := src.Info(ctx, p.Name)
		return infoMsg{name: p.Name, source: p.Source, text: text, err: err}
	}
}

func (m model) actionCmd(action string, p Package) tea.Cmd {
	src := findSource(m.sources, p.Source)
	elevator := m.elevator
	return func() tea.Msg {
		if src == nil {
			return actionDoneMsg{title: action, err: fmt.Errorf("source %s not found", p.Source)}
		}
		var cmdName string
		var args []string
		switch action {
		case "install":
			cmdName, args = src.InstallCmd(p.Name, elevator)
		case "remove":
			cmdName, args = src.RemoveCmd(p.Name, elevator)
		case "update":
			cmdName, args = src.UpdateCmd(p.Name, elevator)
		case "refresh":
			var ok bool
			cmdName, args, ok = src.RefreshCmd(elevator)
			if !ok {
				return actionDoneMsg{title: "refresh " + p.Source, out: "refresh not supported for " + p.Source}
			}
		default:
			return actionDoneMsg{title: action, err: fmt.Errorf("unknown action")}
		}
		if cmdName == "" {
			return actionDoneMsg{title: action, err: fmt.Errorf("no command for action")}
		}
		// run with captured output; no stdin (TUI owns terminal)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, cmdName, args...)
		out, err := cmd.CombinedOutput()
		return actionDoneMsg{title: fmt.Sprintf("%s %s (%s)", action, p.Name, p.Source), out: string(out), err: err}
	}
}

func (m model) filteredSources() []Source {
	if m.sourceFilter == "" {
		return m.sources
	}
	var out []Source
	for _, s := range m.sources {
		if s.Name() == m.sourceFilter {
			out = append(out, s)
		}
	}
	return out
}

func (m model) query() string { return m.input.Value() }

func (m *model) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(m.input.Value()))
	if q == "" {
		m.items = append([]Package(nil), m.allItems...)
		return
	}
	var out []Package
	for _, p := range m.allItems {
		hay := strings.ToLower(p.Name + " " + p.Desc + " " + p.Source)
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	m.items = out
	if m.cursor >= len(m.items) {
		m.cursor = max(0, len(m.items)-1)
	}
	if m.scroll > m.cursor {
		m.scroll = m.cursor
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = clamp(msg.Width/2-10, 10, 60)
		return m, nil
	case packagesMsg:
		m.searching = false
		// only accept if mode/query match current state
		if msg.mode != m.mode {
			return m, nil
		}
		if msg.mode == modeSearch && msg.query != strings.TrimSpace(m.input.Value()) {
			return m, nil
		}
		m.allItems = msg.items
		m.applyFilter()
		m.cursor = 0
		m.scroll = 0
		return m, nil
	case infoMsg:
		m.infoLoading = false
		if msg.err != nil {
			m.detailInfo = "error: " + msg.err.Error() + "\n\n" + msg.text
		} else {
			m.detailInfo = msg.text
		}
		return m, nil
	case actionDoneMsg:
		m.running = false
		m.logTitle = msg.title
		m.logText = msg.out
		m.logErr = msg.err
		m.state = viewLog
		return m, nil
	case editorFinishedMsg:
		if msg.err != nil {
			m.flash = "editor: " + msg.err.Error()
		}
		// reload config
		cfg, err := LoadConfig()
		if err == nil {
			m.cfg = cfg
			m.sources = AllSources(cfg)
			m.elevator = cfg.Elevator.Command
			if m.sourceFilter != "" && findSource(m.sources, m.sourceFilter) == nil {
				m.sourceFilter = ""
			}
			m.flash = "config reloaded"
		} else {
			m.flash = "config error: " + err.Error()
		}
		m.searching = true
		return m, m.reloadCmd()
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.state == viewConfirm {
		switch k {
		case "y", "Y", "enter":
			m.state = viewBrowse
			m.running = true
			m.logTitle = m.confirmAction + " " + m.confirmPkg.Name
			m.logText = "running..."
			return m, m.actionCmd(m.confirmAction, m.confirmPkg)
		default:
			m.state = viewBrowse
			m.flash = "cancelled"
			return m, nil
		}
	}
	if m.state == viewLog {
		switch k {
		case "q", "esc", "enter", " ":
			m.state = viewBrowse
			m.searching = true
			return m, m.reloadCmd()
		}
		return m, nil
	}
	if m.state == viewHelp {
		switch k {
		case "?", "esc", "q", "enter":
			m.state = viewBrowse
		}
		return m, nil
	}
	if m.state == viewDetail {
		switch k {
		case "esc", "q", "h", "backspace":
			m.state = viewBrowse
			return m, nil
		case "i":
			return m.startConfirm("install")
		case "d":
			return m.startConfirm("remove")
		case "u":
			return m.startConfirm("update")
		case "c":
			if m.detail.Name != "" {
				_ = clipboard.WriteAll(m.detail.Name)
				m.flash = "copied name"
			}
			return m, nil
		}
		return m, nil
	}

	// browse: global commands first
	switch k {
	case "ctrl+c":
		return m, tea.Quit
	case "tab":
		m.cycleSource(1)
		return m, m.reloadCmd()
	case "shift+tab":
		m.cycleSource(-1)
		return m, m.reloadCmd()
	case "ctrl+s":
		if m.mode == modeInstalled {
			m.mode = modeSearch
			m.items = nil
			m.allItems = nil
			m.cursor = 0
			m.scroll = 0
			m.input.SetValue("")
			m.input.Focus()
			m.inputActive = true
			m.flash = "search mode (type + Enter)"
			return m, nil
		}
		m.mode = modeInstalled
		m.input.SetValue("")
		m.input.Focus()
		m.inputActive = true
		m.flash = "installed mode (type to filter)"
		m.searching = true
		return m, m.loadInstalledCmd()
	}

	// when typing, only a few keys are commands
	if m.inputActive {
		switch k {
		case "enter":
			if m.mode == modeSearch {
				m.searching = true
				m.lastQ = strings.TrimSpace(m.input.Value())
				return m, m.searchCmd()
			}
			// installed mode: enter opens detail
			return m.openDetail()
		case "esc":
			m.inputActive = false
			m.input.Blur()
			return m, nil
		case "up":
			if m.cursor > 0 {
				m.cursor--
				m.ensureScroll()
			}
			return m, nil
		case "down":
			if len(m.items) > 0 && m.cursor < len(m.items)-1 {
				m.cursor++
				m.ensureScroll()
			}
			return m, nil
		case "pgup", "ctrl+u":
			m.moveCursor(-m.pageSize() / 2)
			return m, nil
		case "pgdown", "ctrl+d":
			m.moveCursor(m.pageSize() / 2)
			return m, nil
		}
		// pass to input
		old := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != old && m.mode == modeInstalled {
			m.applyFilter()
		}
		return m, cmd
	}

	// navigation mode (input not active)
	switch k {
	case "q":
		return m, tea.Quit
	case "?":
		m.state = viewHelp
		return m, nil
	case "/":
		m.inputActive = true
		m.input.Focus()
		return m, nil
	case "enter", " ":
		if m.mode == modeSearch && strings.TrimSpace(m.input.Value()) != "" && len(m.items) == 0 {
			m.searching = true
			return m, m.searchCmd()
		}
		return m.openDetail()
	case "down", "j":
		if len(m.items) > 0 && m.cursor < len(m.items)-1 {
			m.cursor++
			m.ensureScroll()
		}
		return m, nil
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.ensureScroll()
		}
		return m, nil
	case "g":
		m.cursor = 0
		m.scroll = 0
		return m, nil
	case "G":
		if len(m.items) > 0 {
			m.cursor = len(m.items) - 1
			m.ensureScroll()
		}
		return m, nil
	case "ctrl+d":
		m.moveCursor(m.pageSize() / 2)
		return m, nil
	case "ctrl+u":
		m.moveCursor(-m.pageSize() / 2)
		return m, nil
	case "r":
		m.searching = true
		return m, m.reloadCmd()
	case "e":
		return m, m.editConfigCmd()
	case "i":
		if p, ok := m.selected(); ok {
			m.confirmAction = "install"
			m.confirmPkg = p
			m.state = viewConfirm
		}
		return m, nil
	case "d":
		if p, ok := m.selected(); ok {
			m.confirmAction = "remove"
			m.confirmPkg = p
			m.state = viewConfirm
		}
		return m, nil
	case "u":
		if p, ok := m.selected(); ok {
			m.confirmAction = "update"
			m.confirmPkg = p
			m.state = viewConfirm
		}
		return m, nil
	case "c":
		if p, ok := m.selected(); ok {
			_ = clipboard.WriteAll(p.Name)
			m.flash = "copied: " + p.Name
		}
		return m, nil
	}
	// any printable char activates input
	if len(k) == 1 {
		m.inputActive = true
		m.input.Focus()
		old := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != old && m.mode == modeInstalled {
			m.applyFilter()
		}
		return m, cmd
	}
	return m, nil
}

func (m model) reloadCmd() tea.Cmd {
	if m.mode == modeSearch && strings.TrimSpace(m.input.Value()) != "" {
		return m.searchCmd()
	}
	m2 := m
	m2.searching = true
	return m2.loadInstalledCmd()
}

func (m model) openDetail() (tea.Model, tea.Cmd) {
	p, ok := m.selected()
	if !ok {
		return m, nil
	}
	m.detail = p
	m.detailInfo = "loading info..."
	m.infoLoading = true
	m.state = viewDetail
	return m, m.infoCmd(p)
}

func (m model) startConfirm(action string) (tea.Model, tea.Cmd) {
	p, ok := m.selected()
	if !ok && m.state == viewDetail {
		p = m.detail
		ok = true
	}
	if !ok {
		return m, nil
	}
	m.confirmPkg = p
	m.confirmAction = action
	m.state = viewConfirm
	return m, nil
}

func (m model) selected() (Package, bool) {
	if len(m.items) == 0 || m.cursor < 0 || m.cursor >= len(m.items) {
		return Package{}, false
	}
	return m.items[m.cursor], true
}

func (m *model) moveCursor(delta int) {
	if len(m.items) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.items) {
		m.cursor = len(m.items) - 1
	}
	m.ensureScroll()
}

func (m *model) pageSize() int {
	h := m.height - 10
	if h < 5 {
		h = 5
	}
	return h
}

func (m *model) ensureScroll() {
	ps := m.pageSize()
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+ps {
		m.scroll = m.cursor - ps + 1
	}
}

func (m *model) cycleSource(dir int) {
	opts := []string{""}
	for _, s := range m.sources {
		opts = append(opts, s.Name())
	}
	idx := 0
	for i, v := range opts {
		if v == m.sourceFilter {
			idx = i
			break
		}
	}
	idx += dir
	for idx < 0 {
		idx += len(opts)
	}
	idx = idx % len(opts)
	m.sourceFilter = opts[idx]
}
