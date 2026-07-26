package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/setbap/ToMcP/internal/note"
	"github.com/setbap/ToMcP/internal/store"
)

type mode int

const (
	modeList mode = iota
	modeView
	modeEdit
	modeNew
	modeRename
	modeDelete
	modeSearch
	modeQuit
)

type Model struct {
	db            *store.Store
	mode          mode
	notes         []note.Note
	selected      int
	width, height int
	input         textinput.Model
	content       textarea.Model
	newFocus      int // 0: title, 1: content, 2: Create button
	editor        textarea.Model
	viewer        viewport.Model
	message       string
	mcpStatus     string
	help          bool
}

var (
	accent        = lipgloss.Color("62")
	muted         = lipgloss.Color("241")
	danger        = lipgloss.Color("204")
	border        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240"))
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(accent).Bold(true)
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
)

func New(db *store.Store, mcpStatus string) Model {
	ti := textinput.New()
	ti.Placeholder = "Note title"
	ti.CharLimit = 200
	ci := textarea.New()
	ci.Placeholder = "Write Markdown content…"
	ci.CharLimit = 20000
	ci.ShowLineNumbers = false
	configureTextarea(&ci)
	ed := textarea.New()
	ed.Placeholder = "Write Markdown…"
	ed.ShowLineNumbers = true
	ed.CharLimit = 0
	configureTextarea(&ed)
	m := Model{db: db, mode: modeList, input: ti, content: ci, editor: ed, viewer: viewport.New(20, 3), mcpStatus: mcpStatus}
	m.refresh()
	return m
}

// The textarea default paints a background behind the current line. In some
// terminals its wrapped style is rendered as a two-row block, which makes the
// editor look as though it inserts blank lines while moving the cursor.
func configureTextarea(input *textarea.Model) {
	input.FocusedStyle.CursorLine = lipgloss.NewStyle()
	input.FocusedStyle.CursorLineNumber = lipgloss.NewStyle().Foreground(accent)
}
func (m Model) Init() tea.Cmd { return nil }

func (m *Model) refresh() {
	old := m.selectedID()
	notes, err := m.db.List(context.Background())
	if err != nil {
		m.message = store.ErrorMessage(err)
		return
	}
	m.notes = notes
	if last, err := m.db.Setting(context.Background(), "last_selection"); err == nil && old == "" {
		old = last
	}
	m.selected = 0
	for i, n := range notes {
		if n.ID == old {
			m.selected = i
			break
		}
	}
	m.persistSelection()
	m.refreshViewer()
}
func (m Model) selectedNote() *note.Note {
	if m.selected < 0 || m.selected >= len(m.notes) {
		return nil
	}
	return &m.notes[m.selected]
}
func (m Model) selectedID() string {
	if n := m.selectedNote(); n != nil {
		return n.ID
	}
	return ""
}
func (m *Model) persistSelection() {
	_ = m.db.SetSetting(context.Background(), "last_selection", m.selectedID())
}
func (m *Model) move(d int) {
	if len(m.notes) == 0 {
		return
	}
	m.selected = (m.selected + d + len(m.notes)) % len(m.notes)
	m.persistSelection()
	m.refreshViewer()
}
func (m *Model) enterInput(v string) { m.input.SetValue(v); m.input.Focus() }
func (m *Model) leaveInput()         { m.input.Blur(); m.content.Blur() }
func (m *Model) focusNew() {
	m.input.Blur()
	m.content.Blur()
	switch m.newFocus {
	case 0:
		m.input.Focus()
	case 1:
		m.content.Focus()
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		return m.handleKey(key)
	}
	var cmd tea.Cmd
	switch m.mode {
	case modeNew:
		if m.newFocus == 0 {
			m.input, cmd = m.input.Update(msg)
		} else if m.newFocus == 1 {
			m.content, cmd = m.content.Update(msg)
		}
		return m, cmd
	case modeRename, modeSearch:
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	case modeEdit:
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		if m.mode == modeEdit && m.editor.Value() != selectedContent(m) {
			m.mode = modeQuit
			m.message = "Discard unsaved changes and quit? (y/n)"
			return m, nil
		}
		return m, tea.Quit
	}
	if m.help {
		if s == "?" || s == "esc" {
			m.help = false
		}
		return m, nil
	}
	switch m.mode {
	case modeList:
		switch s {
		case "up", "k":
			m.move(-1)
		case "down", "j":
			m.move(1)
		case "enter":
			if m.selectedNote() != nil {
				m.mode = modeView
			}
		case "n":
			m.mode = modeNew
			m.input.SetValue("")
			m.content.SetValue("")
			m.newFocus = 0
			m.focusNew()
		case "d":
			if m.selectedNote() != nil {
				m.mode = modeDelete
			}
		case "r":
			if n := m.selectedNote(); n != nil {
				m.mode = modeRename
				m.enterInput(n.Title)
			}
		case "/":
			m.mode = modeSearch
			m.enterInput("")
		case "q":
			return m, tea.Quit
		case "?":
			m.help = true
		}
		return m, nil
	case modeView:
		if s == "enter" {
			if n := m.selectedNote(); n != nil {
				m.mode = modeEdit
				m.editor.SetValue(n.Content)
				m.editor.Focus()
			}
		} else if s == "esc" {
			m.mode = modeList
		}
		var cmd tea.Cmd
		m.viewer, cmd = m.viewer.Update(k)
		return m, cmd
	case modeEdit:
		if s == "ctrl+s" {
			m.saveContent()
			return m, nil
		}
		if s == "esc" {
			m.saveContent()
			m.mode = modeView
			m.editor.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(k)
		return m, cmd
	case modeNew:
		if s == "esc" {
			m.mode = modeList
			m.leaveInput()
			return m, nil
		}
		if s == "tab" || s == "shift+tab" {
			if s == "tab" {
				m.newFocus = (m.newFocus + 1) % 3
			} else {
				m.newFocus = (m.newFocus + 2) % 3
			}
			m.focusNew()
			return m, nil
		}
		if m.newFocus == 2 && s == "enter" {
			m.create()
			return m, nil
		}
		if m.newFocus == 1 && (s == "ctrl+enter" || s == "ctrl+return" || s == "ctrl+j") {
			m.create()
			return m, nil
		}
		var cmd tea.Cmd
		if m.newFocus == 0 {
			m.input, cmd = m.input.Update(k)
		} else if m.newFocus == 1 {
			m.content, cmd = m.content.Update(k)
		}
		return m, cmd
	case modeRename:
		if s == "esc" {
			m.mode = modeList
			m.leaveInput()
			return m, nil
		}
		if s == "enter" {
			m.rename()
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		return m, cmd
	case modeDelete:
		if s == "y" {
			m.delete()
			return m, nil
		}
		if s == "n" || s == "esc" {
			m.mode = modeList
		}
		return m, nil
	case modeSearch:
		if s == "esc" {
			m.mode = modeList
			m.leaveInput()
			m.refresh()
			return m, nil
		}
		if s == "up" || s == "k" {
			m.move(-1)
			return m, nil
		}
		if s == "down" || s == "j" {
			m.move(1)
			return m, nil
		}
		if s == "enter" {
			if m.selectedNote() != nil {
				m.mode = modeView
				m.leaveInput()
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		m.search()
		return m, cmd
	case modeQuit:
		if s == "y" {
			return m, tea.Quit
		}
		if s == "n" || s == "esc" {
			m.mode = modeEdit
			m.message = ""
		}
		return m, nil
	}
	return m, nil
}

func selectedContent(m Model) string {
	if n := m.selectedNote(); n != nil {
		return n.Content
	}
	return ""
}
func (m *Model) create() {
	n, err := m.db.Create(context.Background(), m.input.Value(), m.content.Value())
	if err != nil {
		m.message = store.ErrorMessage(err)
		return
	}
	m.message = "Created “" + n.Title + "”"
	m.mode = modeList
	m.leaveInput()
	m.refresh()
	for i, x := range m.notes {
		if x.ID == n.ID {
			m.selected = i
		}
	}
	m.persistSelection()
}
func (m *Model) rename() {
	n := m.selectedNote()
	if n == nil {
		return
	}
	_, err := m.db.Update(context.Background(), n.ID, note.Update{Title: ptr(m.input.Value())})
	if err != nil {
		m.message = store.ErrorMessage(err)
		return
	}
	m.message = "Renamed note"
	m.mode = modeList
	m.leaveInput()
	m.refresh()
}
func (m *Model) delete() {
	id := m.selectedID()
	if id == "" {
		return
	}
	if err := m.db.Delete(context.Background(), id); err != nil {
		m.message = store.ErrorMessage(err)
	} else {
		m.message = "Deleted note"
	}
	m.mode = modeList
	m.refresh()
}
func (m *Model) saveContent() {
	n := m.selectedNote()
	if n == nil {
		return
	}
	_, err := m.db.Update(context.Background(), n.ID, note.Update{Content: ptr(m.editor.Value())})
	if err != nil {
		m.message = store.ErrorMessage(err)
		return
	}
	m.message = "Saved"
	m.refresh()
}
func (m *Model) search() {
	notes, err := m.db.Search(context.Background(), m.input.Value(), 50)
	if err != nil {
		m.message = store.ErrorMessage(err)
		return
	}
	m.notes = notes
	m.selected = 0
	m.refreshViewer()
}
func ptr(s string) *string { return &s }
func (m *Model) resize() {
	leftWidth := max(24, m.width/3)
	rightWidth := max(20, m.width-leftWidth-1)
	panelHeight := max(5, m.height-5)

	// Keep the textarea wholly inside the right panel. It needs room for the
	// note header (title + timestamp), while the panel itself owns its border.
	m.editor.SetWidth(max(20, rightWidth-5))
	m.editor.SetHeight(max(3, panelHeight-6))
	m.viewer.Width = max(20, rightWidth-5)
	m.viewer.Height = max(3, panelHeight-6)
	m.refreshViewer()
	m.content.SetWidth(max(26, min(70, m.width-14)))
	m.content.SetHeight(7)
}

func (m Model) View() string {
	if m.width == 0 {
		return "Loading ToMcP…"
	}
	body := m.panels()
	if m.help {
		body = m.helpView()
	} else if m.mode == modeNew || m.mode == modeRename || m.mode == modeDelete || m.mode == modeQuit {
		body = m.modalView()
	}
	status := m.status()
	if m.mcpStatus != "" {
		status += "  •  " + m.mcpStatus
	}
	if m.message != "" {
		status += "  •  " + m.message
	}
	return lipgloss.JoinVertical(lipgloss.Left, body, lipgloss.NewStyle().Foreground(muted).Render(status))
}
func (m Model) panels() string {
	leftWidth := max(24, m.width/3)
	rightWidth := max(20, m.width-leftWidth-1)
	left := border.Width(leftWidth - 2).Height(max(5, m.height-5)).Render(m.left())
	rightBorder := border
	if m.mode == modeView {
		rightBorder = rightBorder.BorderForeground(accent)
	}
	right := rightBorder.Width(rightWidth - 2).Height(max(5, m.height-5)).Render(m.right(rightWidth - 5))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}
func (m Model) left() string {
	lines := []string{titleStyle.Render("Notes")}
	if m.mode == modeSearch {
		lines = append(lines, "Search: "+m.input.View())
	}
	if len(m.notes) == 0 {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(muted).Render("No notes yet. Press n to create one."))
	}
	for i, n := range m.notes {
		t := truncate(n.Title, max(10, m.width/3-5))
		if i == m.selected {
			t = selectedStyle.Width(max(12, m.width/3-6)).Render("› " + t)
		}
		lines = append(lines, t)
	}
	return strings.Join(lines, "\n")
}
func (m Model) right(width int) string {
	n := m.selectedNote()
	if n == nil {
		return titleStyle.Render("Welcome") + "\n\nCreate a note with n."
	}
	head := titleStyle.Render(n.Title) + "\n" + lipgloss.NewStyle().Foreground(muted).Render("Updated "+n.UpdatedAt.Local().Format("Jan 2, 2006 15:04")) + "\n\n"
	if m.mode == modeEdit {
		return head + m.editor.View()
	}
	return head + m.viewer.View()
}

func (m *Model) refreshViewer() {
	n := m.selectedNote()
	if n == nil {
		m.viewer.SetContent("")
		m.viewer.GotoTop()
		return
	}
	if n.Content == "" {
		m.viewer.SetContent(lipgloss.NewStyle().Foreground(muted).Render("This note is empty. Press Enter to edit."))
		m.viewer.GotoTop()
		return
	}
	// Do not use glamour.WithAutoStyle here. It asks the terminal for its
	// background color on every redraw, which can block Bubble Tea's event loop
	// after the first keypress in otherwise fully supported terminals.
	r, err := glamour.NewTermRenderer(
		glamour.WithWordWrap(max(20, m.viewer.Width)),
		glamour.WithStandardStyle(styles.DarkStyle),
	)
	if err != nil {
		m.viewer.SetContent(n.Content)
		m.viewer.GotoTop()
		return
	}
	out, err := r.Render(n.Content)
	if err != nil {
		m.viewer.SetContent(n.Content)
		m.viewer.GotoTop()
		return
	}
	m.viewer.SetContent(out)
	m.viewer.GotoTop()
}
func (m Model) modalView() string {
	var text string
	switch m.mode {
	case modeNew:
		createButton := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 2).Render("Create note")
		if m.newFocus == 2 {
			createButton = selectedStyle.Render(" Create note ")
		}
		text = "New note\n\nTitle\n" + m.input.View() + "\n\nContent (Markdown)\n" + m.content.View() + "\n\n" + createButton + "\n\nTab: next field • Enter: newline / create button • Ctrl+Enter: create • Esc: cancel"
	case modeRename:
		text = "Rename note\n\n" + m.input.View() + "\n\nEnter: save • Esc: cancel"
	case modeDelete:
		text = "Delete “" + selectedTitle(m) + "”?\n\nThis cannot be undone.\n\ny: delete • n/Esc: cancel"
	case modeSearch:
		text = "Search notes\n\n" + m.input.View() + "\n\nSearches titles and content. Esc clears."
	case modeQuit:
		text = m.message
	}
	return lipgloss.Place(m.width, m.height-2, lipgloss.Center, lipgloss.Center, lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(accent).Padding(1, 2).Render(text))
}
func selectedTitle(m Model) string {
	if n := m.selectedNote(); n != nil {
		return n.Title
	}
	return "note"
}
func (m Model) helpView() string {
	t := `Keyboard help

List: ↑/↓ or j/k move • Enter view • n new • d delete • r rename • / search
View: Enter edit • Esc list
Edit: Ctrl+S save • Esc save and view • Ctrl+C discard/quit
Any: Ctrl+C quit • ? close help`
	return lipgloss.Place(m.width, m.height-2, lipgloss.Center, lipgloss.Center, lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(accent).Padding(1, 2).Render(t))
}
func (m Model) status() string {
	meta := fmt.Sprintf("Notes: %d", len(m.notes))
	switch m.mode {
	case modeList:
		return "↑/↓ navigate • Enter view • n new • / search • ? help • q quit • " + meta
	case modeView:
		return "↑/↓ scroll • Enter edit • Esc back • " + meta
	case modeEdit:
		return "Ctrl+S save • Esc save & view • Ctrl+C discard & quit • " + meta
	}
	return meta
}
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:max(1, n-1)]) + "…"
}
