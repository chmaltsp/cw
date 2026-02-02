// cmd/event.go
package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/chmaltsp/cw/internal/refs"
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

var activityCmd = &cobra.Command{
	Use:   "activity",
	Short: "Record activity event",
	RunE:  runActivity,
}

var sessionEndCmd = &cobra.Command{
	Use:   "session-end",
	Short: "Record session end event",
	RunE:  runSessionEnd,
}

var (
	flagSessionID string
	flagDir       string
	flagBranch    string
	flagTool      string
	flagOutput    string
)

func init() {
	rootCmd.AddCommand(eventCmd)
	eventCmd.AddCommand(sessionStartCmd)
	eventCmd.AddCommand(activityCmd)
	eventCmd.AddCommand(sessionEndCmd)

	sessionStartCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
	sessionStartCmd.Flags().StringVar(&flagDir, "dir", "", "Working directory")
	sessionStartCmd.Flags().StringVar(&flagBranch, "branch", "", "Git branch")
	sessionStartCmd.MarkFlagRequired("session-id")

	activityCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
	activityCmd.Flags().StringVar(&flagTool, "tool", "", "Tool name")
	activityCmd.Flags().StringVar(&flagOutput, "output", "", "Command output to parse for references")
	activityCmd.MarkFlagRequired("session-id")

	sessionEndCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
	sessionEndCmd.MarkFlagRequired("session-id")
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

func runActivity(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	if err := store.RecordActivity(flagSessionID, flagTool); err != nil {
		return fmt.Errorf("failed to record activity: %w", err)
	}

	// Parse output for references
	if flagOutput != "" {
		for _, ref := range refs.ParseAll(flagOutput) {
			store.AddTaskReference(flagSessionID, ref.Type, ref.ID)
		}
	}

	return nil
}

func runSessionEnd(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	if err := store.UpdateSessionStatus(flagSessionID, db.StatusComplete); err != nil {
		return fmt.Errorf("failed to end session: %w", err)
	}

	return nil
}
