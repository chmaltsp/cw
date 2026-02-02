// cmd/attach.go
package cmd

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/spf13/cobra"
)

var attachCmd = &cobra.Command{
	Use:   "attach <session>",
	Short: "Attach to an existing session",
	Args:  cobra.ExactArgs(1),
	RunE:  runAttach,
}

func init() {
	rootCmd.AddCommand(attachCmd)
}

func runAttach(cmd *cobra.Command, args []string) error {
	cfg := config.Load()
	sessionID := args[0]

	// Look up session in DB to get tmux session name
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	session, err := store.GetSession(sessionID)
	if err != nil {
		// Try with prefix
		tmuxSession := cfg.TmuxPrefix + "-" + sessionID
		return attachToTmux(tmuxSession)
	}

	tmuxSession := session.TmuxSession
	if tmuxSession == "" {
		tmuxSession = cfg.TmuxPrefix + "-" + sessionID
	}

	return attachToTmux(tmuxSession)
}

func attachToTmux(name string) error {
	// Check if session exists
	checkCmd := exec.Command("tmux", "has-session", "-t", name)
	if err := checkCmd.Run(); err != nil {
		return fmt.Errorf("tmux session %q not found", name)
	}

	cmd := exec.Command("tmux", "attach-session", "-t", name)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
