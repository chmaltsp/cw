// cmd/list.go
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/chmaltsp/cw/internal/config"
	"github.com/chmaltsp/cw/internal/db"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List active sessions",
	RunE:  runList,
}

var flagJSON bool

func init() {
	rootCmd.AddCommand(listCmd)
	listCmd.Flags().BoolVar(&flagJSON, "json", false, "Output as JSON")
}

type SessionOutput struct {
	ID               string   `json:"id"`
	WorkingDirectory string   `json:"working_directory"`
	GitBranch        string   `json:"git_branch,omitempty"`
	Status           string   `json:"status"`
	LastActivity     string   `json:"last_activity"`
	Refs             []string `json:"refs,omitempty"`
}

func runList(cmd *cobra.Command, args []string) error {
	cfg := config.Load()

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer store.Close()

	sessions, err := store.ListSessions()
	if err != nil {
		return fmt.Errorf("failed to list sessions: %w", err)
	}

	if flagJSON {
		return outputJSON(sessions)
	}
	return outputTable(sessions)
}

func outputJSON(sessions []*db.Session) error {
	output := make([]SessionOutput, len(sessions))
	for i, s := range sessions {
		output[i] = SessionOutput{
			ID:               s.ID,
			WorkingDirectory: s.WorkingDirectory,
			GitBranch:        s.GitBranch,
			Status:           string(s.Status),
			LastActivity:     formatDuration(time.Since(s.LastActivityAt)),
			Refs:             s.Refs,
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(output)
}

func outputTable(sessions []*db.Session) error {
	if len(sessions) == 0 {
		fmt.Println("No active sessions")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tDIRECTORY\tSTATUS\tLAST ACTIVITY")

	for _, s := range sessions {
		dir := s.WorkingDirectory
		if len(dir) > 30 {
			dir = "..." + dir[len(dir)-27:]
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
			s.ID,
			dir,
			s.Status,
			formatDuration(time.Since(s.LastActivityAt)),
		)
	}

	return w.Flush()
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}
