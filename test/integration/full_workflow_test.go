// test/integration/full_workflow_test.go
package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFullWorkflow(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	cwBinary := buildCW(t)

	// 1. Start multiple sessions
	runCWCmd(t, cwBinary, dbPath, "event", "session-start",
		"--session-id", "project-a",
		"--dir", "/projects/a",
		"--branch", "feature-x")

	runCWCmd(t, cwBinary, dbPath, "event", "session-start",
		"--session-id", "project-b",
		"--dir", "/projects/b",
		"--branch", "main")

	// 2. Record activity with task reference
	runCWCmd(t, cwBinary, dbPath, "event", "activity",
		"--session-id", "project-a",
		"--tool", "Bash",
		"--output", "Working on LIN-421")

	// 3. List sessions
	sessions := listSessionsFull(t, cwBinary, dbPath)
	require.Len(t, sessions, 2)

	// 4. Verify statuses
	var projectA, projectB *sessionFullJSON
	for i := range sessions {
		if sessions[i].ID == "project-a" {
			projectA = &sessions[i]
		}
		if sessions[i].ID == "project-b" {
			projectB = &sessions[i]
		}
	}

	require.NotNil(t, projectA)
	require.NotNil(t, projectB)

	assert.Equal(t, "working", projectA.Status)
	assert.Equal(t, "waiting_for_input", projectB.Status)

	// 5. Verify refs were detected
	assert.Contains(t, projectA.Refs, "LIN-421")

	// 6. Manually link another ref
	runCWCmd(t, cwBinary, dbPath, "link", "PR #42", "--session", "project-a")

	sessions = listSessionsFull(t, cwBinary, dbPath)
	for i := range sessions {
		if sessions[i].ID == "project-a" {
			projectA = &sessions[i]
		}
	}
	assert.Contains(t, projectA.Refs, "#42")

	// 7. End one session
	runCWCmd(t, cwBinary, dbPath, "event", "session-end",
		"--session-id", "project-b")

	sessions = listSessionsFull(t, cwBinary, dbPath)
	assert.Len(t, sessions, 1)
	assert.Equal(t, "project-a", sessions[0].ID)
}

type sessionFullJSON struct {
	ID     string   `json:"id"`
	Status string   `json:"status"`
	Refs   []string `json:"refs"`
}

func listSessionsFull(t *testing.T, binary, dbPath string) []sessionFullJSON {
	cmd := exec.Command(binary, "list", "--json")
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	out, err := cmd.Output()
	require.NoError(t, err)

	var sessions []sessionFullJSON
	require.NoError(t, json.Unmarshal(out, &sessions))
	return sessions
}

func runCWCmd(t *testing.T, binary, dbPath string, args ...string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "command failed: %s\noutput: %s", args, out)
}
