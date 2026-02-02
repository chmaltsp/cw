// test/integration/event_test.go
package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventSessionLifecycle(t *testing.T) {
	// Setup
	dbPath := t.TempDir() + "/test.db"
	cwBinary := buildCW(t)

	// Session start
	cmd := exec.Command(cwBinary, "event", "session-start",
		"--session-id", "int-test-001",
		"--dir", "/projects/test",
		"--branch", "main")
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	require.NoError(t, cmd.Run())

	// Verify via list
	sessions := listSessions(t, cwBinary, dbPath)
	require.Len(t, sessions, 1)
	assert.Equal(t, "int-test-001", sessions[0].ID)
	assert.Equal(t, "waiting_for_input", sessions[0].Status)

	// Activity
	cmd = exec.Command(cwBinary, "event", "activity",
		"--session-id", "int-test-001",
		"--tool", "Edit")
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	require.NoError(t, cmd.Run())

	sessions = listSessions(t, cwBinary, dbPath)
	assert.Equal(t, "working", sessions[0].Status)

	// Session end
	cmd = exec.Command(cwBinary, "event", "session-end",
		"--session-id", "int-test-001")
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	require.NoError(t, cmd.Run())

	// Completed sessions don't show in list
	sessions = listSessions(t, cwBinary, dbPath)
	assert.Len(t, sessions, 0)
}

type sessionJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func listSessions(t *testing.T, binary, dbPath string) []sessionJSON {
	cmd := exec.Command(binary, "list", "--json")
	cmd.Env = append(os.Environ(), "CW_DB="+dbPath)
	out, err := cmd.Output()
	require.NoError(t, err)

	var sessions []sessionJSON
	require.NoError(t, json.Unmarshal(out, &sessions))
	return sessions
}

func buildCW(t *testing.T) string {
	t.Helper()

	// Build to temp directory
	binary := filepath.Join(t.TempDir(), "cw")
	cmd := exec.Command("go", "build", "-o", binary, ".")
	cmd.Dir = findProjectRoot(t)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+":/opt/homebrew/bin")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "build failed: %s", out)

	return binary
}

func findProjectRoot(t *testing.T) string {
	t.Helper()

	// Walk up to find go.mod
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find project root")
		}
		dir = parent
	}
}
