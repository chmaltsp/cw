// cmd/root.go
package cmd

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/chmaltsp/cw/internal/tui"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "cw",
	Short: "Claude Code session tracker",
	Long:  "Track and manage multiple Claude Code sessions with a unified dashboard.",
	RunE:  runDashboard,
}

func runDashboard(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	model := tui.New(store)
	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return err
	}

	// Check if we need to attach to a session
	if m, ok := finalModel.(tui.Model); ok {
		if session := m.AttachSession(); session != "" {
			return attachToTmux(session)
		}
	}

	return nil
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
