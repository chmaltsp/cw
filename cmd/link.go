// cmd/link.go
package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/chmaltsp/cw/internal/refs"
	"github.com/spf13/cobra"
)

var linkCmd = &cobra.Command{
	Use:   "link <reference>",
	Short: "Link a task reference to the current session",
	Long:  "Link a Linear ticket, GitHub PR, or other reference to the current session.\nRun this inside a tmux session started with 'cw start'.",
	Args:  cobra.ExactArgs(1),
	RunE:  runLink,
}

var flagLinkSession string

func init() {
	rootCmd.AddCommand(linkCmd)
	linkCmd.Flags().StringVar(&flagLinkSession, "session", "", "Session ID (auto-detected if in cw tmux session)")
}

func runLink(cmd *cobra.Command, args []string) error {
	cfg := config.Load()
	refStr := args[0]

	// Parse the reference
	parsed := refs.ParseAll(refStr)
	if len(parsed) == 0 {
		// Treat as generic reference
		parsed = []refs.Ref{{Type: "other", ID: refStr}}
	}

	// Determine current session
	sessionID := flagLinkSession
	if sessionID == "" {
		sessionID = detectCurrentSession(cfg.TmuxPrefix)
	}
	if sessionID == "" {
		return fmt.Errorf("could not detect session; use --session flag or run inside a cw tmux session")
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	for _, ref := range parsed {
		if err := store.AddTaskReference(sessionID, ref.Type, ref.ID); err != nil {
			return fmt.Errorf("failed to add reference: %w", err)
		}
		fmt.Printf("Linked %s to session %s\n", ref.ID, sessionID)
	}

	return nil
}

func detectCurrentSession(prefix string) string {
	// Check if we're in a tmux session
	if os.Getenv("TMUX") == "" {
		return ""
	}

	// Get current tmux session name
	out, err := exec.Command("tmux", "display-message", "-p", "#S").Output()
	if err != nil {
		return ""
	}

	tmuxSession := strings.TrimSpace(string(out))

	// Check if it's a cw session (starts with prefix)
	if strings.HasPrefix(tmuxSession, prefix+"-") {
		// Extract session ID (remove prefix)
		return strings.TrimPrefix(tmuxSession, prefix+"-")
	}

	return ""
}
