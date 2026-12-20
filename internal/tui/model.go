package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spichen/ate9s/internal/client"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ViewKind selects which Substrate resource table is active.
type ViewKind int

const (
	ViewActors ViewKind = iota
	ViewActorTemplates
	ViewWorkerPools
	ViewWorkers
)

func (v ViewKind) Title() string {
	switch v {
	case ViewActors:
		return "Actors"
	case ViewActorTemplates:
		return "ActorTemplates"
	case ViewWorkerPools:
		return "WorkerPools"
	case ViewWorkers:
		return "Workers"
	default:
		return "Unknown"
	}
}

type inputMode int

const (
	modeNormal inputMode = iota
	modeCommand
	modeFilter
	modeDetail
	modeHelp
)

type snapshotMsg struct {
	snap client.Snapshot
}

type tickMsg time.Time

type wpWatchEventMsg struct{}

// Options configures the Bubble Tea Model.
type Options struct {
	InitialView     ViewKind
	InitialAtespace string
	RefreshInterval time.Duration
}

// Model is the root Bubble Tea model for ate9s.
type Model struct {
	ctx        context.Context
	ds         client.DataSource
	info       client.ClusterInfo
	refresh    time.Duration
	wpWatchCh  <-chan struct{}
	activeView ViewKind
	atespace   string
	filter     string
	mode       inputMode
	statusNote string

	snap client.Snapshot

	// Parallel slice to table rows so Enter/y inspects the exact selected item.
	rowItems []selectedItem

	tbl      table.Model
	cmdInput textinput.Model
	vp       viewport.Model

	width  int
	height int
}

type selectedItem struct {
	title string
	yaml  func() (string, error)
}

// NewModel creates an initialized ate9s Bubble Tea model.
func NewModel(ctx context.Context, ds client.DataSource, opts Options) Model {
	if opts.RefreshInterval <= 0 {
		opts.RefreshInterval = 2 * time.Second
	}

	ti := textinput.New()
	ti.CharLimit = 128

	tbl := table.New(
		table.WithFocused(true),
		table.WithHeight(15),
	)
	ts := table.DefaultStyles()
	ts.Header = ts.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colorBorder).
		BorderBottom(true).
		Foreground(colorAccent).
		Bold(true)
	ts.Selected = ts.Selected.
		Foreground(colorSelectFg).
		Background(colorSelectBg).
		Bold(true)
	tbl.SetStyles(ts)

	m := Model{
		ctx:        ctx,
		ds:         ds,
		info:       ds.Info(),
		refresh:    opts.RefreshInterval,
		activeView: opts.InitialView,
		atespace:   opts.InitialAtespace,
		tbl:        tbl,
		cmdInput:   ti,
		vp:         viewport.New(80, 20),
		width:      120,
		height:     36,
	}
	m.rebuildTable()
	return m
}

func (m Model) Init() tea.Cmd {
	m.wpWatchCh = m.ds.WatchWorkerPools(m.ctx)
	return tea.Batch(
		m.fetchCmd(),
		m.tickCmd(),
		waitForWatchCmd(m.wpWatchCh),
	)
}

func (m Model) fetchCmd() tea.Cmd {
	atespace := m.atespace
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(m.ctx, 10*time.Second)
		defer cancel()
		return snapshotMsg{snap: m.ds.FetchSnapshot(reqCtx, atespace)}
	}
}

func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(m.refresh, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func waitForWatchCmd(ch <-chan struct{}) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		_, ok := <-ch
		if !ok {
			return nil
		}
		return wpWatchEventMsg{}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		return m, nil

	case snapshotMsg:
		m.snap = msg.snap
		m.rebuildTable()
		return m, nil

	case tickMsg:
		return m, tea.Batch(m.fetchCmd(), m.tickCmd())

	case wpWatchEventMsg:
		return m, tea.Batch(m.fetchCmd(), waitForWatchCmd(m.wpWatchCh))

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.mode == modeDetail {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.mode {
	case modeCommand:
		switch msg.String() {
		case "esc":
			m.mode = modeNormal
			m.cmdInput.Blur()
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.cmdInput.Value())
			m.mode = modeNormal
			m.cmdInput.Blur()
			return m.executeCommand(raw)
		default:
			var cmd tea.Cmd
			m.cmdInput, cmd = m.cmdInput.Update(msg)
			return m, cmd
		}

	case modeFilter:
		switch msg.String() {
		case "esc":
			m.filter = ""
			m.mode = modeNormal
			m.cmdInput.Blur()
			m.rebuildTable()
			return m, nil
		case "enter":
			m.filter = strings.TrimSpace(m.cmdInput.Value())
			m.mode = modeNormal
			m.cmdInput.Blur()
			m.rebuildTable()
			return m, nil
		default:
			var cmd tea.Cmd
			m.cmdInput, cmd = m.cmdInput.Update(msg)
			m.filter = strings.TrimSpace(m.cmdInput.Value())
			m.rebuildTable()
			return m, cmd
		}

	case modeDetail:
		switch msg.String() {
		case "esc", "q":
			m.mode = modeNormal
			return m, nil
		default:
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		}

	case modeHelp:
		switch msg.String() {
		case "esc", "q", "?":
			m.mode = modeNormal
			return m, nil
		}
		return m, nil
	}

	// Normal mode
	m.statusNote = ""
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "1":
		return m.switchView(ViewActors), nil
	case "2":
		return m.switchView(ViewActorTemplates), nil
	case "3":
		return m.switchView(ViewWorkerPools), nil
	case "4":
		return m.switchView(ViewWorkers), nil
	case "tab":
		return m.switchView((m.activeView + 1) % 4), nil
	case "shift+tab":
		return m.switchView((m.activeView + 3) % 4), nil
	case ":":
		m.mode = modeCommand
		m.cmdInput.Prompt = ": "
		m.cmdInput.Placeholder = "actors | templates | pools | workers | atespace <name> | q"
		m.cmdInput.SetValue("")
		m.cmdInput.Focus()
		return m, textinput.Blink
	case "/":
		m.mode = modeFilter
		m.cmdInput.Prompt = "/ "
		m.cmdInput.Placeholder = "filter rows..."
		m.cmdInput.SetValue(m.filter)
		m.cmdInput.Focus()
		return m, textinput.Blink
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.rebuildTable()
		}
		return m, nil
	case "a":
		m.cycleAtespace()
		m.rebuildTable()
		return m, m.fetchCmd()
	case "r":
		m.statusNote = "Refreshing..."
		return m, m.fetchCmd()
	case "enter", "y":
		return m.openDetail(), nil
	case "?":
		m.mode = modeHelp
		return m, nil
	default:
		var cmd tea.Cmd
		m.tbl, cmd = m.tbl.Update(msg)
		return m, cmd
	}
}

func (m Model) switchView(v ViewKind) Model {
	if m.activeView == v {
		return m
	}
	m.activeView = v
	m.tbl.SetCursor(0)
	m.rebuildTable()
	return m
}

func (m *Model) cycleAtespace() {
	spaces := slices.Clone(m.snap.Atespaces)
	slices.Sort(spaces)
	if len(spaces) == 0 {
		m.atespace = ""
		m.statusNote = "No atespaces discovered"
		return
	}
	if m.atespace == "" {
		m.atespace = spaces[0]
		return
	}
	idx := slices.Index(spaces, m.atespace)
	if idx < 0 || idx+1 >= len(spaces) {
		m.atespace = ""
		return
	}
	m.atespace = spaces[idx+1]
}

func (m Model) executeCommand(raw string) (Model, tea.Cmd) {
	if raw == "" {
		return m, nil
	}
	fields := strings.Fields(raw)
	cmd := strings.ToLower(fields[0])
	switch cmd {
	case "q", "quit", "exit":
		return m, tea.Quit
	case "a", "ac", "actor", "actors":
		return m.switchView(ViewActors), nil
	case "at", "template", "templates", "actortemplate", "actortemplates", "actor-template", "actor-templates":
		return m.switchView(ViewActorTemplates), nil
	case "wp", "pool", "pools", "workerpool", "workerpools":
		return m.switchView(ViewWorkerPools), nil
	case "w", "wk", "worker", "workers":
		return m.switchView(ViewWorkers), nil
	case "as", "ns", "atespace":
		if len(fields) < 2 || fields[1] == "all" || fields[1] == "*" {
			m.atespace = ""
		} else {
			m.atespace = fields[1]
		}
		m.rebuildTable()
		return m, m.fetchCmd()
	default:
		m.statusNote = fmt.Sprintf("Unknown command %q (try :actors, :templates, :pools, :workers, :atespace <name>)", raw)
		return m, nil
	}
}

func (m Model) openDetail() Model {
	idx := m.tbl.Cursor()
	if idx < 0 || idx >= len(m.rowItems) {
		return m
	}
	item := m.rowItems[idx]
	content, err := item.yaml()
	if err != nil {
		content = fmt.Sprintf("Error rendering YAML: %v\n", err)
	}
	m.vp.Width = max(40, m.width-6)
	m.vp.Height = max(10, m.height-9)
	m.vp.SetContent(content)
	m.vp.GotoTop()
	m.statusNote = item.title
	m.mode = modeDetail
	return m
}

func (m *Model) resize() {
	m.rebuildTable()
	m.vp.Width = max(40, m.width-6)
	m.vp.Height = max(10, m.height-9)
}

func (m *Model) rebuildTable() {
	now := m.snap.FetchedAt
	if now.IsZero() {
		now = time.Now()
	}

	availW := max(70, m.width-6)
	tableH := max(6, m.height-11)
	if m.snap.ControlPlaneErr != nil || m.snap.KubeErr != nil {
		tableH = max(5, tableH-2)
	}
	if m.mode == modeCommand || m.mode == modeFilter {
		tableH = max(5, tableH-3)
	}

	var cols []table.Column
	var rows []table.Row
	var items []selectedItem

	switch m.activeView {
	case ViewActors:
		cols = scaleColumns(availW, []colSpec{
			{"ATESPACE", 14, 1},
			{"NAME", 20, 2},
			{"TEMPLATE", 22, 2},
			{"STATE", 12, 1},
			{"WORKER POD", 24, 2},
			{"IPS", 15, 1},
			{"VER", 5, 0},
			{"AGE", 7, 0},
		})
		for _, a := range sortedActors(m.snap.Actors) {
			r := actorRow(a, now)
			if !rowMatchesFilter(r, m.filter) {
				continue
			}
			actor := a
			rows = append(rows, r)
			items = append(items, selectedItem{
				title: fmt.Sprintf("Actor %s/%s", actor.GetMetadata().GetAtespace(), actor.GetMetadata().GetName()),
				yaml:  func() (string, error) { return protoToYAML(actor) },
			})
		}

	case ViewActorTemplates:
		cols = scaleColumns(availW, []colSpec{
			{"ATESPACE", 16, 1},
			{"NAME", 26, 2},
			{"GOLDEN TAG", 28, 2},
			{"STATUS", 12, 1},
			{"AGE", 8, 0},
		})
		for _, t := range sortedActorTemplates(m.snap.ActorTemplates) {
			r := actorTemplateRow(t, now)
			if !rowMatchesFilter(r, m.filter) {
				continue
			}
			tmpl := t
			rows = append(rows, r)
			items = append(items, selectedItem{
				title: fmt.Sprintf("ActorTemplate %s/%s", tmpl.GetMetadata().GetAtespace(), tmpl.GetMetadata().GetName()),
				yaml:  func() (string, error) { return protoToYAML(tmpl) },
			})
		}

	case ViewWorkerPools:
		cols = scaleColumns(availW, []colSpec{
			{"NAMESPACE", 14, 1},
			{"NAME", 18, 2},
			{"CLASS", 9, 0},
			{"READY", 16, 1},
			{"SANDBOX CONFIG", 20, 1},
			{"RESOLVED", 12, 1},
			{"IMAGE", 26, 2},
			{"AGE", 7, 0},
		})
		for _, p := range sortedWorkerPools(m.snap.WorkerPools) {
			r := workerPoolRow(p, now)
			if !rowMatchesFilter(r, m.filter) {
				continue
			}
			pool := p
			rows = append(rows, r)
			items = append(items, selectedItem{
				title: fmt.Sprintf("WorkerPool %s/%s", pool.Namespace, pool.Name),
				yaml:  func() (string, error) { return objectToYAML(pool) },
			})
		}

	case ViewWorkers:
		cols = scaleColumns(availW, []colSpec{
			{"NAME", 18, 2},
			{"POOL", 16, 1},
			{"CLASS", 9, 0},
			{"STATE", 10, 0},
			{"ACTORS", 8, 0},
			{"CPU", 12, 1},
			{"MEMORY", 12, 1},
			{"POD", 24, 2},
			{"AGE", 7, 0},
		})
		for _, w := range sortedWorkers(m.snap.Workers) {
			r := workerRow(w, now)
			if !rowMatchesFilter(r, m.filter) {
				continue
			}
			worker := w
			rows = append(rows, r)
			items = append(items, selectedItem{
				title: fmt.Sprintf("Worker %s", worker.GetMetadata().GetName()),
				yaml:  func() (string, error) { return protoToYAML(worker) },
			})
		}
	}

	prevCursor := m.tbl.Cursor()
	// Clear rows before updating columns to avoid panics when column counts shrink.
	m.tbl.SetRows(nil)
	m.tbl.SetColumns(cols)
	m.tbl.SetRows(rows)
	m.tbl.SetHeight(tableH)
	if len(rows) > 0 {
		if prevCursor >= len(rows) {
			prevCursor = len(rows) - 1
		}
		if prevCursor < 0 {
			prevCursor = 0
		}
		m.tbl.SetCursor(prevCursor)
	}
	m.rowItems = items
}

type colSpec struct {
	title  string
	minW   int
	weight int
}

func scaleColumns(totalW int, specs []colSpec) []table.Column {
	// Account for bubbles/table cell padding (2 chars per column).
	usable := totalW - len(specs)*2
	if usable < 20 {
		usable = 20
	}
	minSum := 0
	weightSum := 0
	for _, s := range specs {
		minSum += s.minW
		weightSum += s.weight
	}
	extra := usable - minSum
	cols := make([]table.Column, len(specs))
	for i, s := range specs {
		w := s.minW
		if extra > 0 && weightSum > 0 && s.weight > 0 {
			w += (extra * s.weight) / weightSum
		} else if extra < 0 && minSum > 0 {
			w = max(5, (s.minW*usable)/minSum)
		}
		cols[i] = table.Column{Title: s.title, Width: w}
	}
	return cols
}

func (m Model) View() string {
	var sections []string
	sections = append(sections, m.renderHeader())

	if errBanner := m.renderErrors(); errBanner != "" {
		sections = append(sections, errBanner)
	}

	if m.mode == modeCommand || m.mode == modeFilter {
		sections = append(sections, stylePromptBox.Width(max(40, m.width-4)).Render(m.cmdInput.View()))
	}

	switch m.mode {
	case modeDetail:
		header := styleTitle.Render("YAML: "+m.statusNote) + "  " + styleMuted.Render("(↑/↓/PgUp/PgDn scroll • Esc/q back)")
		body := styleFrame.Width(max(44, m.width-2)).Render(header + "\n\n" + m.vp.View())
		sections = append(sections, body)

	case modeHelp:
		sections = append(sections, m.renderHelp())

	default:
		sections = append(sections, m.renderTabs())
		tableContent := m.tbl.View()
		if len(m.rowItems) == 0 {
			tableContent += "\n\n" + styleMuted.Render("  No matching "+strings.ToLower(m.activeView.Title())+" found.")
		}
		sections = append(sections, styleFrame.Width(max(44, m.width-2)).Render(tableContent))
	}

	sections = append(sections, m.renderFooter())
	return strings.Join(sections, "\n")
}

func (m Model) renderHeader() string {
	brand := styleTitle.Render("ate9s") + styleMuted.Render(" — Substrate Live TUI")
	if m.info.Demo {
		brand += " " + styleDemoBadge.Render("DEMO")
	}

	asLabel := m.atespace
	if asLabel == "" {
		asLabel = "all"
	}
	syncStr := "syncing..."
	if !m.snap.FetchedAt.IsZero() {
		syncStr = m.snap.FetchedAt.Format("15:04:05")
	}

	left := strings.Join([]string{
		brand,
		fmt.Sprintf("%s %s   %s %s",
			styleLabel.Render("Context:"), styleValue.Render(m.info.Context),
			styleLabel.Render("Atespace:"), styleValue.Render(asLabel),
		),
		fmt.Sprintf("%s %s   %s %s (%s)",
			styleLabel.Render("API:"), styleValue.Render(m.info.Endpoint),
			styleLabel.Render("Updated:"), styleValue.Render(syncStr), m.refresh,
		),
	}, "\n")

	right := strings.Join([]string{
		fmt.Sprintf("%s %s   %s %s", styleKey.Render("<1-4>"), styleMuted.Render("Views"), styleKey.Render("<:>"), styleMuted.Render("Command")),
		fmt.Sprintf("%s %s   %s %s", styleKey.Render("</>"), styleMuted.Render("Filter"), styleKey.Render("<a>"), styleMuted.Render("Atespace")),
		fmt.Sprintf("%s %s   %s %s", styleKey.Render("<y/⏎>"), styleMuted.Render("YAML"), styleKey.Render("<?>"), styleMuted.Render("Help")),
	}, "\n")

	gap := max(2, m.width-lipgloss.Width(left)-lipgloss.Width(right)-2)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", gap), right)
}

func (m Model) renderTabs() string {
	tabs := []struct {
		key   string
		view  ViewKind
		count int
	}{
		{"1", ViewActors, len(m.snap.Actors)},
		{"2", ViewActorTemplates, len(m.snap.ActorTemplates)},
		{"3", ViewWorkerPools, len(m.snap.WorkerPools)},
		{"4", ViewWorkers, len(m.snap.Workers)},
	}
	rendered := make([]string, 0, len(tabs))
	for _, t := range tabs {
		label := fmt.Sprintf("[%s] %s (%d)", t.key, t.view.Title(), t.count)
		if t.view == m.activeView {
			rendered = append(rendered, styleTabActive.Render(label))
		} else {
			rendered = append(rendered, styleTabInactive.Render(label))
		}
	}
	bar := strings.Join(rendered, " ")
	if m.filter != "" {
		bar += "  " + styleLabel.Render("Filter:") + " " + styleValue.Render("/"+m.filter)
	}
	return bar
}

func (m Model) renderErrors() string {
	var parts []string
	if m.snap.ControlPlaneErr != nil {
		parts = append(parts, "ate-api: "+m.snap.ControlPlaneErr.Error())
	}
	if m.snap.KubeErr != nil {
		parts = append(parts, "k8s: "+m.snap.KubeErr.Error())
	}
	if len(parts) == 0 {
		return ""
	}
	return styleErrorBanner.Width(max(40, m.width-2)).Render("WARN: " + strings.Join(parts, " | "))
}

func (m Model) renderHelp() string {
	lines := []string{
		styleTitle.Render("ate9s Keybindings & Commands"),
		"",
		styleKey.Render("1 / 2 / 3 / 4") + "   Switch between Actors, ActorTemplates, WorkerPools, Workers",
		styleKey.Render("Tab / Shift+Tab") + " Cycle resource views",
		styleKey.Render(":") + "               Command mode (:actors, :templates, :pools, :workers, :atespace <name>, :q)",
		styleKey.Render("/") + "               Live substring filter on the current table (Esc to clear)",
		styleKey.Render("a") + "               Cycle active atespace filter",
		styleKey.Render("Enter / y") + "       Inspect selected resource YAML",
		styleKey.Render("r") + "               Force immediate refresh",
		styleKey.Render("? / q / Ctrl+C") + "  Toggle help / Quit",
		"",
		styleMuted.Render("Press Esc, q, or ? to close help."),
	}
	return styleHelpBox.Width(max(50, m.width-4)).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter() string {
	msg := fmt.Sprintf("Showing %d %s", len(m.rowItems), strings.ToLower(m.activeView.Title()))
	if m.statusNote != "" && m.mode != modeDetail {
		msg += "  •  " + m.statusNote
	}
	return styleStatusBar.Render(msg + "  •  q to quit")
}
