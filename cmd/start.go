// cmd/start.go
package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/spf13/cobra"
)

var startCmd = &cobra.Command{
	Use:   "start [name]",
	Short: "Start a new Claude session in tmux",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runStart,
}

var flagTask string

func init() {
	rootCmd.AddCommand(startCmd)
	startCmd.Flags().StringVar(&flagTask, "task", "", "Link to task (e.g., LIN-421)")
}

func runStart(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	// Determine session name
	name := ""
	if len(args) > 0 {
		name = args[0]
	} else {
		name = generateSessionName()
	}

	tmuxSession := cfg.TmuxPrefix + "-" + name

	// Check if already in tmux
	if os.Getenv("TMUX") != "" {
		return fmt.Errorf("already inside tmux session; run 'command claude' for raw Claude")
	}

	// Check if tmux session already exists
	checkCmd := exec.Command("tmux", "has-session", "-t", tmuxSession)
	if checkCmd.Run() == nil {
		// Session exists, attach to it
		return attachToSession(tmuxSession)
	}

	// Register session in database
	if err := registerSession(cfg, name, tmuxSession); err != nil {
		// Log but don't fail - session tracking is nice-to-have
		fmt.Fprintf(os.Stderr, "Warning: failed to register session: %v\n", err)
	}

	// Get the path to the cw binary for cleanup
	cwPath, _ := os.Executable()

	// Build command that runs Claude and then marks session complete
	// We pass CW_DB so the cleanup uses the same database
	shellCmd := fmt.Sprintf("claude; %s event session-end --session-id %s", cwPath, name)
	if cfg.DBPath != "" {
		shellCmd = fmt.Sprintf("CW_DB=%s %s", cfg.DBPath, shellCmd)
	}

	// Create new tmux session with Claude + cleanup
	createCmd := exec.Command("tmux", "new-session", "-s", tmuxSession, "sh", "-c", shellCmd)
	createCmd.Stdin = os.Stdin
	createCmd.Stdout = os.Stdout
	createCmd.Stderr = os.Stderr

	return createCmd.Run()
}

func registerSession(cfg *config.Config, name, tmuxSession string) error {
	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0755); err != nil {
		return err
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()

	dir, _ := os.Getwd()
	branch := getGitBranch()

	session := &db.Session{
		ID:               name,
		TmuxSession:      tmuxSession,
		WorkingDirectory: dir,
		GitBranch:        branch,
		Status:           db.StatusWaitingForInput,
	}

	return store.CreateSession(session)
}

func attachToSession(name string) error {
	cmd := exec.Command("tmux", "attach-session", "-t", name)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func generateSessionName() string {
	// Try git branch first
	if branch := getGitBranch(); branch != "" {
		return sanitizeName(branch)
	}

	// Fall back to directory name
	dir, _ := os.Getwd()
	return sanitizeName(filepath.Base(dir))
}

func getGitBranch() string {
	cmd := exec.Command("git", "branch", "--show-current")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func sanitizeName(name string) string {
	// tmux session names can't have dots or colons
	name = strings.ReplaceAll(name, ".", "-")
	name = strings.ReplaceAll(name, ":", "-")
	name = strings.ReplaceAll(name, "/", "-")
	return name
}
