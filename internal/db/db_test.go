// internal/db/db_test.go
package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenCreatesSchema(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"

	store, err := Open(dbPath)
	require.NoError(t, err)
	defer store.Close()

	// Verify tables exist by inserting and querying
	err = store.CreateSession(&Session{
		ID:               "test-123",
		WorkingDirectory: "/tmp/test",
		Status:           StatusWaitingForInput,
	})
	require.NoError(t, err)

	session, err := store.GetSession("test-123")
	require.NoError(t, err)
	assert.Equal(t, "test-123", session.ID)
	assert.Equal(t, "/tmp/test", session.WorkingDirectory)
	assert.Equal(t, StatusWaitingForInput, session.Status)
}

func TestListSessions(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	store, err := Open(dbPath)
	require.NoError(t, err)
	defer store.Close()

	// Insert multiple sessions
	store.CreateSession(&Session{ID: "s1", Status: StatusWorking})
	store.CreateSession(&Session{ID: "s2", Status: StatusWaitingForInput})
	store.CreateSession(&Session{ID: "s3", Status: StatusIdle})

	sessions, err := store.ListSessions()
	require.NoError(t, err)
	assert.Len(t, sessions, 3)
}

func TestUpdateSessionOnActivity(t *testing.T) {
	dbPath := t.TempDir() + "/test.db"
	store, err := Open(dbPath)
	require.NoError(t, err)
	defer store.Close()

	store.CreateSession(&Session{ID: "s1", Status: StatusWaitingForInput})

	err = store.RecordActivity("s1", "Edit")
	require.NoError(t, err)

	session, _ := store.GetSession("s1")
	assert.Equal(t, StatusWorking, session.Status)
}
