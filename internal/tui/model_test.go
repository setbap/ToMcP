package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/setbap/ToMcP/internal/note"
	"github.com/setbap/ToMcP/internal/store"
)

func testModel(t *testing.T) Model {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "notes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Create(context.Background(), "First", "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Create(context.Background(), "Second", "bravo"); err != nil {
		t.Fatal(err)
	}
	m := New(db, "")
	m.width, m.height = 100, 30
	m.resize()
	return m
}
func key(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestListViewAndSearchStates(t *testing.T) {
	m := testModel(t)
	start := m.selectedID()
	next, _ := m.Update(key("j"))
	m = next.(Model)
	if m.selectedID() == start {
		t.Fatal("j did not move selection")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.mode != modeView {
		t.Fatalf("want view, got %v", m.mode)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.mode != modeList {
		t.Fatal("esc did not return to list")
	}
	next, _ = m.Update(key("/"))
	m = next.(Model)
	if m.mode != modeSearch {
		t.Fatal("search mode not opened")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.mode != modeList || len(m.notes) != 2 {
		t.Fatal("search cancellation did not restore list")
	}
}

func TestSearchFiltersLiveByTitleAndContent(t *testing.T) {
	m := testModel(t)
	next, _ := m.Update(key("/"))
	m = next.(Model)
	next, _ = m.Update(key("First"))
	m = next.(Model)
	if len(m.notes) != 1 || m.notes[0].Title != "First" {
		t.Fatalf("title search did not filter live: %#v", m.notes)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	next, _ = m.Update(key("/"))
	m = next.(Model)
	next, _ = m.Update(key("bravo"))
	m = next.(Model)
	if len(m.notes) != 1 || m.notes[0].Title != "Second" {
		t.Fatalf("content search did not filter live: %#v", m.notes)
	}
	if !strings.Contains(m.View(), "Search:") {
		t.Fatal("search input should remain visible with the filtered list")
	}
}

func TestNewNoteUsesMultilineContentAndExplicitCreateButton(t *testing.T) {
	m := testModel(t)
	next, _ := m.Update(key("n"))
	m = next.(Model)
	if m.mode != modeNew || m.newFocus != 0 {
		t.Fatal("new-note modal did not focus title")
	}
	next, _ = m.Update(key("Draft"))
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.newFocus != 1 {
		t.Fatal("tab did not focus content")
	}
	next, _ = m.Update(key("first line"))
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.mode != modeNew || m.content.Value() != "first line\n" {
		t.Fatalf("enter should insert a newline, mode=%v content=%q", m.mode, m.content.Value())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.newFocus != 2 {
		t.Fatal("second tab did not focus Create button")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.mode != modeList || len(m.notes) != 3 {
		t.Fatalf("Create button did not close modal: mode=%v notes=%d", m.mode, len(m.notes))
	}
}

func TestViewDoesNotPerformTerminalAutoStyleDetection(t *testing.T) {
	m := testModel(t)
	for range 10 {
		if got := m.View(); got == "" {
			t.Fatal("view unexpectedly empty")
		}
	}
}

func TestEditorHasNoActiveLineBackground(t *testing.T) {
	m := testModel(t)
	if _, ok := m.editor.FocusedStyle.CursorLine.GetBackground().(lipgloss.NoColor); !ok {
		t.Fatal("editor cursor line should not paint a background")
	}
}

func TestStatusShowsNoteCountAndMCPState(t *testing.T) {
	m := testModel(t)
	m.mcpStatus = "MCP online · http://127.0.0.1:8765/mcp"
	status := m.status()
	if !strings.Contains(status, "Notes: 2") {
		t.Fatalf("note count missing from status: %q", status)
	}
	view := m.View()
	if !strings.Contains(view, m.mcpStatus) {
		t.Fatalf("MCP status missing from view: %q", view)
	}
}

func TestLongNoteContentStaysInsideRightPanel(t *testing.T) {
	m := testModel(t)
	content := strings.Repeat("a long note line\n", 100)
	if _, err := m.db.Update(context.Background(), m.selectedID(), note.Update{Content: &content}); err != nil {
		t.Fatal(err)
	}
	m.refresh()

	rightWidth := max(20, m.width-max(24, m.width/3)-1)
	if m.viewer.Width > rightWidth-5 {
		t.Fatalf("viewer width %d exceeds right panel width %d", m.viewer.Width, rightWidth-5)
	}
	if height := lipgloss.Height(m.View()); height > m.height {
		t.Fatalf("long note content expanded layout to %d rows; terminal is %d", height, m.height)
	}
}
