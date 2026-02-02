// internal/tui/tui.go
package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/chmaltsp/cw/internal/db"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	selectedStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("237")).
			Foreground(lipgloss.Color("255"))

	statusWorking = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("◐")
	statusWaiting = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Render("●")
	statusBlocked = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("⚠")
	statusIdle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("○")
)

type Model struct {
	sessions      []*db.Session
	cursor        int
	store         *db.Store
	width         int
	height        int
	err           error
	attachSession string
}

func New(store *db.Store) Model {
	return Model{
		store: store,
	}
}

type refreshMsg time.Time

func doTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return refreshMsg(t)
	})
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadSessions, doTick())
}

func (m Model) loadSessions() tea.Msg {
	sessions, err := m.store.ListSessions()
	if err != nil {
		return err
	}
	return sessions
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key.Matches(msg, keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, keys.Up):
			if m.cursor > 0 {
				m.cursor--
			}
		case key.Matches(msg, keys.Down):
			if m.cursor < len(m.sessions)-1 {
				m.cursor++
			}
		case key.Matches(msg, keys.Refresh):
			return m, m.loadSessions
		case key.Matches(msg, keys.Enter):
			if len(m.sessions) > 0 && m.cursor < len(m.sessions) {
				session := m.sessions[m.cursor]
				tmuxSession := session.TmuxSession
				if tmuxSession == "" {
					tmuxSession = "cw-" + session.ID
				}
				m.attachSession = tmuxSession
				return m, tea.Quit
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case []*db.Session:
		m.sessions = msg
		if m.cursor >= len(m.sessions) {
			m.cursor = max(0, len(m.sessions)-1)
		}

	case refreshMsg:
		return m, tea.Batch(m.loadSessions, doTick())

	case error:
		m.err = msg
	}

	return m, nil
}

func (m Model) View() string {
	if m.err != nil {
		return fmt.Sprintf("Error: %v\n\nPress q to quit.", m.err)
	}

	s := titleStyle.Render("Active Sessions") + "\n\n"

	if len(m.sessions) == 0 {
		s += "No active sessions\n"
	} else {
		for i, session := range m.sessions {
			line := m.renderSession(session)
			if i == m.cursor {
				line = selectedStyle.Render(line)
			}
			s += line + "\n"
		}
	}

	s += "\n" + m.renderHelp()

	return s
}

func (m Model) renderSession(session *db.Session) string {
	status := statusIcon(session.Status)

	dir := session.WorkingDirectory
	if len(dir) > 20 {
		dir = "..." + dir[len(dir)-17:]
	}

	age := formatAge(time.Since(session.LastActivityAt))

	refStr := ""
	if len(session.Refs) > 0 {
		refStr = " [" + strings.Join(session.Refs, ", ") + "]"
	}

	return fmt.Sprintf(" %s  %-12s  %-20s  %-15s  %s%s",
		status,
		truncate(session.ID, 12),
		dir,
		session.Status,
		age,
		refStr,
	)
}

func (m Model) renderHelp() string {
	return "j/k: navigate • enter: attach • r: refresh • q: quit"
}

func (m Model) AttachSession() string {
	return m.attachSession
}

func statusIcon(status db.Status) string {
	switch status {
	case db.StatusWorking:
		return statusWorking
	case db.StatusWaitingForInput:
		return statusWaiting
	case db.StatusBlocked:
		return statusBlocked
	default:
		return statusIdle
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "…"
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh ago", int(d.Hours()))
}

type keyMap struct {
	Up      key.Binding
	Down    key.Binding
	Quit    key.Binding
	Refresh key.Binding
	Enter   key.Binding
}

var keys = keyMap{
	Up:      key.NewBinding(key.WithKeys("up", "k")),
	Down:    key.NewBinding(key.WithKeys("down", "j")),
	Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c")),
	Refresh: key.NewBinding(key.WithKeys("r")),
	Enter:   key.NewBinding(key.WithKeys("enter")),
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
