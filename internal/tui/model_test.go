package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spichen/ate9s/internal/client"

	tea "github.com/charmbracelet/bubbletea"
)

func loadDemoModel(t *testing.T) Model {
	t.Helper()
	ctx := context.Background()
	ds := client.NewDemoDataSource()
	m := NewModel(ctx, ds, Options{
		InitialView:     ViewActors,
		RefreshInterval: time.Second,
	})
	snap := ds.FetchSnapshot(ctx, "")
	updated, _ := m.Update(snapshotMsg{snap: snap})
	return updated.(Model)
}

func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}

func TestViewSwitchingAndRendering(t *testing.T) {
	m := loadDemoModel(t)

	if view := m.View(); !strings.Contains(view, "coding-agent-01") {
		t.Fatalf("expected Actors view to contain coding-agent-01, got:\n%s", view)
	}

	// Press '2' -> ActorTemplates
	next, _ := m.Update(keyMsg("2"))
	m = next.(Model)
	if m.activeView != ViewActorTemplates {
		t.Fatalf("expected ViewActorTemplates, got %v", m.activeView)
	}
	if view := m.View(); !strings.Contains(view, "claude-sandbox") || !strings.Contains(view, "golden-claude-v4") {
		t.Fatalf("expected ActorTemplates view to render template and golden tag, got:\n%s", view)
	}

	// Press '3' -> WorkerPools
	next, _ = m.Update(keyMsg("3"))
	m = next.(Model)
	if m.activeView != ViewWorkerPools {
		t.Fatalf("expected ViewWorkerPools, got %v", m.activeView)
	}
	if view := m.View(); !strings.Contains(view, "gvisor-pool") || !strings.Contains(view, "microvm-pool") {
		t.Fatalf("expected WorkerPools view to render pools, got:\n%s", view)
	}

	// Press '4' -> Workers
	next, _ = m.Update(keyMsg("4"))
	m = next.(Model)
	if m.activeView != ViewWorkers {
		t.Fatalf("expected ViewWorkers, got %v", m.activeView)
	}
	if view := m.View(); !strings.Contains(view, "wkr-gvisor-01") {
		t.Fatalf("expected Workers view to render worker, got:\n%s", view)
	}
}

func TestCommandMode(t *testing.T) {
	m := loadDemoModel(t)

	// Open command prompt with ':'
	next, _ := m.Update(keyMsg(":"))
	m = next.(Model)
	if m.mode != modeCommand {
		t.Fatalf("expected modeCommand, got %v", m.mode)
	}

	// Type "wp" and press Enter
	for _, r := range "wp" {
		next, _ = m.Update(keyMsg(string(r)))
		m = next.(Model)
	}
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)
	if m.mode != modeNormal || m.activeView != ViewWorkerPools {
		t.Fatalf("expected modeNormal + ViewWorkerPools, got mode=%v view=%v", m.mode, m.activeView)
	}

	// Command ":as prod" filters atespace
	m, cmd := m.executeCommand("as prod")
	if m.atespace != "prod" {
		t.Fatalf("expected atespace=prod, got %q", m.atespace)
	}
	if cmd == nil {
		t.Fatalf("expected fetch command after changing atespace")
	}
}

func TestFilterMode(t *testing.T) {
	m := loadDemoModel(t)
	if len(m.rowItems) != 4 {
		t.Fatalf("expected 4 demo actors, got %d", len(m.rowItems))
	}

	next, _ := m.Update(keyMsg("/"))
	m = next.(Model)
	for _, r := range "microvm" {
		next, _ = m.Update(keyMsg(string(r)))
		m = next.(Model)
	}
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)

	if len(m.rowItems) != 1 {
		t.Fatalf("expected 1 filtered actor matching 'microvm', got %d", len(m.rowItems))
	}

	// Esc clears filter
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)
	if m.filter != "" || len(m.rowItems) != 4 {
		t.Fatalf("expected filter cleared and 4 rows restored, got filter=%q rows=%d", m.filter, len(m.rowItems))
	}
}

func TestYAMLDetailView(t *testing.T) {
	m := loadDemoModel(t)

	// Open YAML detail on first actor
	next, _ := m.Update(keyMsg("y"))
	m = next.(Model)
	if m.mode != modeDetail {
		t.Fatalf("expected modeDetail, got %v", m.mode)
	}
	view := m.View()
	if !strings.Contains(view, "YAML: Actor") || !strings.Contains(view, "coding-agent-01") {
		t.Fatalf("expected YAML detail view for coding-agent-01, got:\n%s", view)
	}

	// Esc returns to normal table view
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)
	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after Esc, got %v", m.mode)
	}
}

func TestErrorBannerStillRendersPools(t *testing.T) {
	m := loadDemoModel(t)
	m.snap.ControlPlaneErr = errors.New("connection refused")
	m = m.switchView(ViewWorkerPools)

	view := m.View()
	if !strings.Contains(view, "WARN:") || !strings.Contains(view, "connection refused") {
		t.Fatalf("expected warning banner for control-plane error, got:\n%s", view)
	}
	if !strings.Contains(view, "gvisor-pool") {
		t.Fatalf("expected WorkerPools to still render despite control-plane error, got:\n%s", view)
	}
}
