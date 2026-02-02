// cmd/event.go
package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/spf13/cobra"
)

var eventCmd = &cobra.Command{
	Use:   "event",
	Short: "Handle hook events (internal)",
}

var sessionStartCmd = &cobra.Command{
	Use:   "session-start",
	Short: "Record session start event",
	RunE:  runSessionStart,
}

var (
	flagSessionID string
	flagDir       string
	flagBranch    string
)

func init() {
	rootCmd.AddCommand(eventCmd)
	eventCmd.AddCommand(sessionStartCmd)

	sessionStartCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
	sessionStartCmd.Flags().StringVar(&flagDir, "dir", "", "Working directory")
	sessionStartCmd.Flags().StringVar(&flagBranch, "branch", "", "Git branch")
	sessionStartCmd.MarkFlagRequired("session-id")
}

func runSessionStart(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0755); err != nil {
		return err
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	session := &db.Session{
		ID:               flagSessionID,
		WorkingDirectory: flagDir,
		GitBranch:        flagBranch,
		Status:           db.StatusWaitingForInput,
	}

	if err := store.CreateSession(session); err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}

	return nil
}
