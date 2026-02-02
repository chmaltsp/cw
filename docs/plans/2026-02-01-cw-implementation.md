# cw Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a CLI tool that tracks Claude Code sessions with a TUI dashboard and tmux integration.

**Architecture:** Go CLI using Cobra for commands, SQLite for persistence, Bubbletea for TUI. Global hooks call `cw event` to track sessions, `cw start` wraps Claude in tmux.

**Tech Stack:** Go 1.22+, Cobra (CLI), Bubbletea (TUI), modernc.org/sqlite (pure Go SQLite)

---

## Task 1: Initialize Go Project

**Files:**
- Create: `go.mod`
- Create: `main.go`

**Step 1: Initialize Go module**

Run: `go mod init github.com/philipchmalts/cw`

**Step 2: Create minimal main.go**

```go
// main.go
package main

import "fmt"

func main() {
    fmt.Println("cw - Claude Code session tracker")
}
```

**Step 3: Verify it builds and runs**

Run: `go build -o cw . && ./cw`
Expected: `cw - Claude Code session tracker`

**Step 4: Commit**

```bash
git add go.mod main.go
git commit -m "feat: initialize Go project"
```

---

## Task 2: Add CLI Framework with Cobra

**Files:**
- Modify: `main.go`
- Create: `cmd/root.go`
- Create: `cmd/version.go`

**Step 1: Add Cobra dependency**

Run: `go get github.com/spf13/cobra@latest`

**Step 2: Create root command**

```go
// cmd/root.go
package cmd

import (
    "fmt"
    "os"

    "github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
    Use:   "cw",
    Short: "Claude Code session tracker",
    Long:  "Track and manage multiple Claude Code sessions with a unified dashboard.",
}

func Execute() {
    if err := rootCmd.Execute(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
```

**Step 3: Create version command**

```go
// cmd/version.go
package cmd

import (
    "fmt"

    "github.com/spf13/cobra"
)

var Version = "0.1.0"

var versionCmd = &cobra.Command{
    Use:   "version",
    Short: "Print version",
    Run: func(cmd *cobra.Command, args []string) {
        fmt.Printf("cw version %s\n", Version)
    },
}

func init() {
    rootCmd.AddCommand(versionCmd)
}
```

**Step 4: Update main.go**

```go
// main.go
package main

import "github.com/philipchmalts/cw/cmd"

func main() {
    cmd.Execute()
}
```

**Step 5: Run go mod tidy and verify**

Run: `go mod tidy && go build -o cw . && ./cw version`
Expected: `cw version 0.1.0`

**Step 6: Commit**

```bash
git add go.mod go.sum main.go cmd/
git commit -m "feat: add Cobra CLI framework with version command"
```

---

## Task 3: Add SQLite Database Layer

**Files:**
- Create: `internal/db/db.go`
- Create: `internal/db/db_test.go`

**Step 1: Add SQLite dependency**

Run: `go get modernc.org/sqlite@latest`

**Step 2: Write the failing test**

```go
// internal/db/db_test.go
package db

import (
    "os"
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
```

**Step 3: Run test to verify it fails**

Run: `go get github.com/stretchr/testify@latest && go test ./internal/db/... -v`
Expected: FAIL (package doesn't exist yet)

**Step 4: Implement the database layer**

```go
// internal/db/db.go
package db

import (
    "database/sql"
    "time"

    _ "modernc.org/sqlite"
)

type Status string

const (
    StatusWorking         Status = "working"
    StatusWaitingForInput Status = "waiting_for_input"
    StatusBlocked         Status = "blocked"
    StatusIdle            Status = "idle"
    StatusComplete        Status = "complete"
)

type Session struct {
    ID               string
    TmuxSession      string
    WorkingDirectory string
    GitBranch        string
    Status           Status
    BlockedReason    string
    CreatedAt        time.Time
    LastActivityAt   time.Time
}

type Store struct {
    db *sql.DB
}

func Open(path string) (*Store, error) {
    db, err := sql.Open("sqlite", path)
    if err != nil {
        return nil, err
    }

    store := &Store{db: db}
    if err := store.migrate(); err != nil {
        db.Close()
        return nil, err
    }

    return store, nil
}

func (s *Store) Close() error {
    return s.db.Close()
}

func (s *Store) migrate() error {
    schema := `
    CREATE TABLE IF NOT EXISTS sessions (
        id TEXT PRIMARY KEY,
        tmux_session TEXT,
        working_directory TEXT,
        git_branch TEXT,
        status TEXT NOT NULL DEFAULT 'waiting_for_input',
        blocked_reason TEXT,
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
        last_activity_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );

    CREATE TABLE IF NOT EXISTS task_references (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        session_id TEXT NOT NULL,
        ref_type TEXT NOT NULL,
        ref_id TEXT NOT NULL,
        ref_url TEXT,
        detected_at DATETIME DEFAULT CURRENT_TIMESTAMP,
        FOREIGN KEY (session_id) REFERENCES sessions(id)
    );

    CREATE TABLE IF NOT EXISTS events (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        session_id TEXT NOT NULL,
        event_type TEXT NOT NULL,
        event_data TEXT,
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
        FOREIGN KEY (session_id) REFERENCES sessions(id)
    );
    `
    _, err := s.db.Exec(schema)
    return err
}

func (s *Store) CreateSession(session *Session) error {
    _, err := s.db.Exec(`
        INSERT INTO sessions (id, tmux_session, working_directory, git_branch, status, blocked_reason)
        VALUES (?, ?, ?, ?, ?, ?)
    `, session.ID, session.TmuxSession, session.WorkingDirectory, session.GitBranch, session.Status, session.BlockedReason)
    return err
}

func (s *Store) GetSession(id string) (*Session, error) {
    row := s.db.QueryRow(`
        SELECT id, tmux_session, working_directory, git_branch, status, blocked_reason, created_at, last_activity_at
        FROM sessions WHERE id = ?
    `, id)

    var session Session
    var tmux, dir, branch, blocked sql.NullString
    err := row.Scan(&session.ID, &tmux, &dir, &branch, &session.Status, &blocked, &session.CreatedAt, &session.LastActivityAt)
    if err != nil {
        return nil, err
    }

    session.TmuxSession = tmux.String
    session.WorkingDirectory = dir.String
    session.GitBranch = branch.String
    session.BlockedReason = blocked.String

    return &session, nil
}

func (s *Store) ListSessions() ([]*Session, error) {
    rows, err := s.db.Query(`
        SELECT id, tmux_session, working_directory, git_branch, status, blocked_reason, created_at, last_activity_at
        FROM sessions
        WHERE status != 'complete'
        ORDER BY last_activity_at DESC
    `)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var sessions []*Session
    for rows.Next() {
        var session Session
        var tmux, dir, branch, blocked sql.NullString
        err := rows.Scan(&session.ID, &tmux, &dir, &branch, &session.Status, &blocked, &session.CreatedAt, &session.LastActivityAt)
        if err != nil {
            return nil, err
        }
        session.TmuxSession = tmux.String
        session.WorkingDirectory = dir.String
        session.GitBranch = branch.String
        session.BlockedReason = blocked.String
        sessions = append(sessions, &session)
    }

    return sessions, nil
}

func (s *Store) UpdateSessionStatus(id string, status Status) error {
    _, err := s.db.Exec(`
        UPDATE sessions SET status = ?, last_activity_at = CURRENT_TIMESTAMP WHERE id = ?
    `, status, id)
    return err
}
```

**Step 5: Run tests to verify they pass**

Run: `go mod tidy && go test ./internal/db/... -v`
Expected: PASS

**Step 6: Commit**

```bash
git add internal/db/ go.mod go.sum
git commit -m "feat: add SQLite database layer with session CRUD"
```

---

## Task 4: Add `cw event session-start` Command

**Files:**
- Create: `cmd/event.go`
- Create: `internal/config/config.go`

**Step 1: Create config for DB path**

```go
// internal/config/config.go
package config

import (
    "os"
    "path/filepath"
)

type Config struct {
    DBPath     string
    TmuxPrefix string
}

func Load() *Config {
    // Allow override via env for testing
    dbPath := os.Getenv("CW_DB")
    if dbPath == "" {
        home, _ := os.UserHomeDir()
        dbPath = filepath.Join(home, ".claude", "cw.db")
    }

    tmuxPrefix := os.Getenv("CW_TMUX_PREFIX")
    if tmuxPrefix == "" {
        tmuxPrefix = "cw"
    }

    return &Config{
        DBPath:     dbPath,
        TmuxPrefix: tmuxPrefix,
    }
}
```

**Step 2: Create event command with session-start subcommand**

```go
// cmd/event.go
package cmd

import (
    "fmt"
    "os"

    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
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
```

**Step 3: Add missing import to event.go**

```go
// Add to imports in cmd/event.go
import (
    "fmt"
    "os"
    "path/filepath"

    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
    "github.com/spf13/cobra"
)
```

**Step 4: Build and test manually**

Run: `go build -o cw . && CW_DB=/tmp/cw-test.db ./cw event session-start --session-id test-001 --dir /tmp/test`
Expected: No output (success)

**Step 5: Verify session was created**

Run: `sqlite3 /tmp/cw-test.db "SELECT * FROM sessions;"`
Expected: Row with `test-001`

**Step 6: Commit**

```bash
git add cmd/event.go internal/config/
git commit -m "feat: add cw event session-start command"
```

---

## Task 5: Add `cw event activity` Command

**Files:**
- Modify: `cmd/event.go`
- Modify: `internal/db/db.go`

**Step 1: Add test for activity update**

```go
// Add to internal/db/db_test.go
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
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/db/... -v -run TestUpdateSessionOnActivity`
Expected: FAIL (RecordActivity doesn't exist)

**Step 3: Add RecordActivity to db.go**

```go
// Add to internal/db/db.go
func (s *Store) RecordActivity(sessionID string, toolName string) error {
    // Update status to working and record event
    _, err := s.db.Exec(`
        UPDATE sessions SET status = ?, last_activity_at = CURRENT_TIMESTAMP WHERE id = ?
    `, StatusWorking, sessionID)
    if err != nil {
        return err
    }

    _, err = s.db.Exec(`
        INSERT INTO events (session_id, event_type, event_data) VALUES (?, 'activity', ?)
    `, sessionID, toolName)
    return err
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/db/... -v -run TestUpdateSessionOnActivity`
Expected: PASS

**Step 5: Add activity subcommand to event.go**

```go
// Add to cmd/event.go
var activityCmd = &cobra.Command{
    Use:   "activity",
    Short: "Record activity event",
    RunE:  runActivity,
}

var flagTool string

func init() {
    // ... existing init code ...
    eventCmd.AddCommand(activityCmd)

    activityCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
    activityCmd.Flags().StringVar(&flagTool, "tool", "", "Tool name")
    activityCmd.MarkFlagRequired("session-id")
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

    return nil
}
```

**Step 6: Build and verify**

Run: `go build -o cw . && CW_DB=/tmp/cw-test.db ./cw event activity --session-id test-001 --tool Edit`
Expected: No output (success)

**Step 7: Commit**

```bash
git add cmd/event.go internal/db/db.go internal/db/db_test.go
git commit -m "feat: add cw event activity command"
```

---

## Task 6: Add `cw event session-end` Command

**Files:**
- Modify: `cmd/event.go`

**Step 1: Add session-end subcommand**

```go
// Add to cmd/event.go
var sessionEndCmd = &cobra.Command{
    Use:   "session-end",
    Short: "Record session end event",
    RunE:  runSessionEnd,
}

func init() {
    // ... existing init code ...
    eventCmd.AddCommand(sessionEndCmd)

    sessionEndCmd.Flags().StringVar(&flagSessionID, "session-id", "", "Session ID")
    sessionEndCmd.MarkFlagRequired("session-id")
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
```

**Step 2: Build and test**

Run: `go build -o cw . && CW_DB=/tmp/cw-test.db ./cw event session-end --session-id test-001`
Expected: No output (success)

**Step 3: Verify status changed**

Run: `sqlite3 /tmp/cw-test.db "SELECT id, status FROM sessions WHERE id='test-001';"`
Expected: `test-001|complete`

**Step 4: Commit**

```bash
git add cmd/event.go
git commit -m "feat: add cw event session-end command"
```

---

## Task 7: Add `cw list` Command

**Files:**
- Create: `cmd/list.go`

**Step 1: Create list command with text and JSON output**

```go
// cmd/list.go
package cmd

import (
    "encoding/json"
    "fmt"
    "os"
    "text/tabwriter"
    "time"

    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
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
```

**Step 2: Build and test**

Run: `go build -o cw . && CW_DB=/tmp/cw-test.db ./cw list`
Expected: Table output (may be empty or show previous test sessions)

**Step 3: Test JSON output**

Run: `CW_DB=/tmp/cw-test.db ./cw list --json`
Expected: JSON array

**Step 4: Commit**

```bash
git add cmd/list.go
git commit -m "feat: add cw list command with text and JSON output"
```

---

## Task 8: Add Integration Tests for Event Commands

**Files:**
- Create: `test/integration/event_test.go`

**Step 1: Create integration test file**

```go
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
    require.NoError(t, cmd.Run())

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
```

**Step 2: Run integration tests**

Run: `go test ./test/integration/... -v`
Expected: PASS

**Step 3: Commit**

```bash
git add test/integration/
git commit -m "test: add integration tests for event commands"
```

---

## Task 9: Add Bubbletea TUI Dashboard

**Files:**
- Create: `internal/tui/tui.go`
- Modify: `cmd/root.go`

**Step 1: Add Bubbletea dependency**

Run: `go get github.com/charmbracelet/bubbletea@latest && go get github.com/charmbracelet/lipgloss@latest`

**Step 2: Create TUI model**

```go
// internal/tui/tui.go
package tui

import (
    "fmt"
    "time"

    "github.com/charmbracelet/bubbles/key"
    tea "github.com/charmbracelet/bubbletea"
    "github.com/charmbracelet/lipgloss"
    "github.com/philipchmalts/cw/internal/db"
)

var (
    titleStyle = lipgloss.NewStyle().
        Bold(true).
        Foreground(lipgloss.Color("205"))

    selectedStyle = lipgloss.NewStyle().
        Background(lipgloss.Color("237")).
        Foreground(lipgloss.Color("255"))

    statusWorking  = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("◐")
    statusWaiting  = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Render("●")
    statusBlocked  = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("⚠")
    statusIdle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("○")
)

type Model struct {
    sessions []*db.Session
    cursor   int
    store    *db.Store
    width    int
    height   int
    err      error
}

func New(store *db.Store) Model {
    return Model{
        store: store,
    }
}

type refreshMsg struct{}

func (m Model) Init() tea.Cmd {
    return tea.Batch(
        m.loadSessions,
        tea.Every(5*time.Second, func(t time.Time) tea.Msg {
            return refreshMsg{}
        }),
    )
}

func (m Model) loadSessions() tea.Msg {
    sessions, err := m.store.ListSessions()
    if err != nil {
        return err
    }
    return sessions
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.KeyMsg:
        switch {
        case key.Matches(msg, keys.Quit):
            return m, tea.Quit
        case key.Matches(msg, keys.Up):
            if m.cursor > 0 {
                m.cursor--
            }
        case key.Matches(msg, keys.Down):
            if m.cursor < len(m.sessions)-1 {
                m.cursor++
            }
        case key.Matches(msg, keys.Refresh):
            return m, m.loadSessions
        }

    case tea.WindowSizeMsg:
        m.width = msg.Width
        m.height = msg.Height

    case []*db.Session:
        m.sessions = msg
        if m.cursor >= len(m.sessions) {
            m.cursor = max(0, len(m.sessions)-1)
        }

    case refreshMsg:
        return m, m.loadSessions

    case error:
        m.err = msg
    }

    return m, nil
}

func (m Model) View() string {
    if m.err != nil {
        return fmt.Sprintf("Error: %v\n\nPress q to quit.", m.err)
    }

    s := titleStyle.Render("Active Sessions") + "\n\n"

    if len(m.sessions) == 0 {
        s += "No active sessions\n"
    } else {
        for i, session := range m.sessions {
            line := m.renderSession(session)
            if i == m.cursor {
                line = selectedStyle.Render(line)
            }
            s += line + "\n"
        }
    }

    s += "\n" + m.renderHelp()

    return s
}

func (m Model) renderSession(session *db.Session) string {
    status := statusIcon(session.Status)

    dir := session.WorkingDirectory
    if len(dir) > 25 {
        dir = "..." + dir[len(dir)-22:]
    }

    age := formatAge(time.Since(session.LastActivityAt))

    return fmt.Sprintf(" %s  %-12s  %-25s  %-18s  %s",
        status,
        truncate(session.ID, 12),
        dir,
        session.Status,
        age,
    )
}

func (m Model) renderHelp() string {
    return "j/k: navigate • enter: attach • r: refresh • q: quit"
}

func statusIcon(status db.Status) string {
    switch status {
    case db.StatusWorking:
        return statusWorking
    case db.StatusWaitingForInput:
        return statusWaiting
    case db.StatusBlocked:
        return statusBlocked
    default:
        return statusIdle
    }
}

func truncate(s string, max int) string {
    if len(s) <= max {
        return s
    }
    return s[:max-1] + "…"
}

func formatAge(d time.Duration) string {
    if d < time.Minute {
        return "just now"
    }
    if d < time.Hour {
        return fmt.Sprintf("%dm ago", int(d.Minutes()))
    }
    return fmt.Sprintf("%dh ago", int(d.Hours()))
}

type keyMap struct {
    Up      key.Binding
    Down    key.Binding
    Quit    key.Binding
    Refresh key.Binding
}

var keys = keyMap{
    Up:      key.NewBinding(key.WithKeys("up", "k")),
    Down:    key.NewBinding(key.WithKeys("down", "j")),
    Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c")),
    Refresh: key.NewBinding(key.WithKeys("r")),
}

func max(a, b int) int {
    if a > b {
        return a
    }
    return b
}
```

**Step 3: Update root command to launch TUI by default**

```go
// Update cmd/root.go
package cmd

import (
    "fmt"
    "os"

    tea "github.com/charmbracelet/bubbletea"
    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
    "github.com/philipchmalts/cw/internal/tui"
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

    p := tea.NewProgram(tui.New(store), tea.WithAltScreen())
    _, err = p.Run()
    return err
}

func Execute() {
    if err := rootCmd.Execute(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
```

**Step 4: Build and test TUI**

Run: `go mod tidy && go build -o cw .`

First create some test data:
```bash
CW_DB=/tmp/cw-test.db ./cw event session-start --session-id demo-1 --dir /projects/demo1
CW_DB=/tmp/cw-test.db ./cw event session-start --session-id demo-2 --dir /projects/demo2
CW_DB=/tmp/cw-test.db ./cw event activity --session-id demo-1 --tool Edit
```

Then run TUI:
```bash
CW_DB=/tmp/cw-test.db ./cw
```
Expected: TUI dashboard with sessions listed. Press q to quit.

**Step 5: Commit**

```bash
git add internal/tui/ cmd/root.go go.mod go.sum
git commit -m "feat: add Bubbletea TUI dashboard"
```

---

## Task 10: Add `cw start` Command with tmux Integration

**Files:**
- Create: `cmd/start.go`

**Step 1: Create start command**

```go
// cmd/start.go
package cmd

import (
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"

    "github.com/philipchmalts/cw/internal/config"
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

    // Create new tmux session with Claude
    // The session-start hook will be triggered by Claude itself
    createCmd := exec.Command("tmux", "new-session", "-s", tmuxSession, "claude")
    createCmd.Stdin = os.Stdin
    createCmd.Stdout = os.Stdout
    createCmd.Stderr = os.Stderr

    return createCmd.Run()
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
```

**Step 2: Build and test**

Run: `go build -o cw .`

Test (outside of tmux):
Run: `./cw start test-session`
Expected: Opens tmux session with Claude (or fails if Claude isn't installed)

Press Ctrl+B then D to detach, then:
Run: `tmux list-sessions | grep cw-test-session`
Expected: Shows the session

**Step 3: Commit**

```bash
git add cmd/start.go
git commit -m "feat: add cw start command with tmux integration"
```

---

## Task 11: Add `cw attach` Command

**Files:**
- Create: `cmd/attach.go`

**Step 1: Create attach command**

```go
// cmd/attach.go
package cmd

import (
    "fmt"
    "os"
    "os/exec"

    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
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
```

**Step 2: Build and test**

Run: `go build -o cw . && ./cw attach test-session`
Expected: Attaches to the tmux session (if it exists)

**Step 3: Commit**

```bash
git add cmd/attach.go
git commit -m "feat: add cw attach command"
```

---

## Task 12: Add TUI Attach Action

**Files:**
- Modify: `internal/tui/tui.go`

**Step 1: Add enter key to attach to selected session**

```go
// Update internal/tui/tui.go - add to Update function
case key.Matches(msg, keys.Enter):
    if len(m.sessions) > 0 && m.cursor < len(m.sessions) {
        session := m.sessions[m.cursor]
        return m, m.attachToSession(session)
    }
```

**Step 2: Add attach command and keys**

```go
// Add to internal/tui/tui.go
type attachMsg struct {
    sessionID string
    err       error
}

func (m Model) attachToSession(session *db.Session) tea.Cmd {
    return func() tea.Msg {
        tmuxSession := session.TmuxSession
        if tmuxSession == "" {
            tmuxSession = "cw-" + session.ID
        }

        // We need to quit the TUI first, then attach
        // Return a special message that triggers quit + attach
        return attachMsg{sessionID: tmuxSession}
    }
}

// Update keys struct
var keys = keyMap{
    Up:      key.NewBinding(key.WithKeys("up", "k")),
    Down:    key.NewBinding(key.WithKeys("down", "j")),
    Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c")),
    Refresh: key.NewBinding(key.WithKeys("r")),
    Enter:   key.NewBinding(key.WithKeys("enter")),
}

type keyMap struct {
    Up      key.Binding
    Down    key.Binding
    Quit    key.Binding
    Refresh key.Binding
    Enter   key.Binding
}
```

**Step 3: Handle attachMsg in Update**

```go
// Add to Update function in internal/tui/tui.go
case attachMsg:
    if msg.err != nil {
        m.err = msg.err
        return m, nil
    }
    // Store the session to attach to and quit
    m.attachSession = msg.sessionID
    return m, tea.Quit
```

**Step 4: Add attachSession field and getter**

```go
// Update Model struct
type Model struct {
    sessions      []*db.Session
    cursor        int
    store         *db.Store
    width         int
    height        int
    err           error
    attachSession string
}

// Add method to get session to attach
func (m Model) AttachSession() string {
    return m.attachSession
}
```

**Step 5: Update root.go to handle attach after TUI exits**

```go
// Update runDashboard in cmd/root.go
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

// Import attachToTmux or inline it
func attachToTmux(name string) error {
    cmd := exec.Command("tmux", "attach-session", "-t", name)
    cmd.Stdin = os.Stdin
    cmd.Stdout = os.Stdout
    cmd.Stderr = os.Stderr
    return cmd.Run()
}
```

**Step 6: Build and test**

Run: `go build -o cw .`

Create a test session and test attach from TUI:
```bash
CW_DB=/tmp/cw-test.db ./cw event session-start --session-id attach-test --dir /tmp
tmux new-session -d -s cw-attach-test
CW_DB=/tmp/cw-test.db ./cw
```
Navigate to session and press Enter.
Expected: TUI exits and attaches to tmux session.

**Step 7: Commit**

```bash
git add internal/tui/tui.go cmd/root.go
git commit -m "feat: add attach action to TUI dashboard"
```

---

## Task 13: Add Reference Parser

**Files:**
- Create: `internal/refs/parser.go`
- Create: `internal/refs/parser_test.go`

**Step 1: Write failing tests**

```go
// internal/refs/parser_test.go
package refs

import (
    "testing"

    "github.com/stretchr/testify/assert"
)

func TestParseLinearRefs(t *testing.T) {
    tests := []struct {
        input    string
        expected []string
    }{
        {"Working on LIN-421", []string{"LIN-421"}},
        {"LIN-421 and LIN-389", []string{"LIN-421", "LIN-389"}},
        {"No references here", nil},
        {"Mixed: LIN-1, PR #99, LIN-2", []string{"LIN-1", "LIN-2"}},
        {"lowercase lin-123 doesn't match", nil},
    }

    for _, tt := range tests {
        t.Run(tt.input, func(t *testing.T) {
            refs := ParseLinearRefs(tt.input)
            assert.Equal(t, tt.expected, refs)
        })
    }
}

func TestParsePRRefs(t *testing.T) {
    tests := []struct {
        input    string
        expected []string
    }{
        {"Created PR #127", []string{"#127"}},
        {"See #1, #2, #3", []string{"#1", "#2", "#3"}},
        {"Issue #50 and PR #51", []string{"#50", "#51"}},
        {"No hash refs", nil},
    }

    for _, tt := range tests {
        t.Run(tt.input, func(t *testing.T) {
            refs := ParsePRRefs(tt.input)
            assert.Equal(t, tt.expected, refs)
        })
    }
}

func TestParseAllRefs(t *testing.T) {
    input := "Working on LIN-421, created PR #89"
    refs := ParseAll(input)

    assert.Contains(t, refs, Ref{Type: "linear", ID: "LIN-421"})
    assert.Contains(t, refs, Ref{Type: "github", ID: "#89"})
}
```

**Step 2: Run tests to verify they fail**

Run: `go test ./internal/refs/... -v`
Expected: FAIL (package doesn't exist)

**Step 3: Implement parser**

```go
// internal/refs/parser.go
package refs

import (
    "regexp"
)

type Ref struct {
    Type string // "linear", "github", "notion"
    ID   string
}

var (
    linearPattern = regexp.MustCompile(`\b(LIN-\d+)\b`)
    prPattern     = regexp.MustCompile(`#(\d+)\b`)
)

func ParseLinearRefs(text string) []string {
    matches := linearPattern.FindAllStringSubmatch(text, -1)
    if len(matches) == 0 {
        return nil
    }

    refs := make([]string, len(matches))
    for i, m := range matches {
        refs[i] = m[1]
    }
    return refs
}

func ParsePRRefs(text string) []string {
    matches := prPattern.FindAllStringSubmatch(text, -1)
    if len(matches) == 0 {
        return nil
    }

    refs := make([]string, len(matches))
    for i, m := range matches {
        refs[i] = "#" + m[1]
    }
    return refs
}

func ParseAll(text string) []Ref {
    var refs []Ref

    for _, id := range ParseLinearRefs(text) {
        refs = append(refs, Ref{Type: "linear", ID: id})
    }

    for _, id := range ParsePRRefs(text) {
        refs = append(refs, Ref{Type: "github", ID: id})
    }

    return refs
}
```

**Step 4: Run tests**

Run: `go test ./internal/refs/... -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/refs/
git commit -m "feat: add reference parser for Linear and GitHub"
```

---

## Task 14: Integrate Reference Detection into Activity Events

**Files:**
- Modify: `internal/db/db.go`
- Modify: `cmd/event.go`

**Step 1: Add method to store task references**

```go
// Add to internal/db/db.go
func (s *Store) AddTaskReference(sessionID, refType, refID string) error {
    // Check if reference already exists
    var count int
    s.db.QueryRow(`
        SELECT COUNT(*) FROM task_references WHERE session_id = ? AND ref_id = ?
    `, sessionID, refID).Scan(&count)

    if count > 0 {
        return nil // Already exists
    }

    _, err := s.db.Exec(`
        INSERT INTO task_references (session_id, ref_type, ref_id) VALUES (?, ?, ?)
    `, sessionID, refType, refID)
    return err
}

func (s *Store) GetTaskReferences(sessionID string) ([]string, error) {
    rows, err := s.db.Query(`
        SELECT ref_id FROM task_references WHERE session_id = ?
    `, sessionID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var refs []string
    for rows.Next() {
        var ref string
        rows.Scan(&ref)
        refs = append(refs, ref)
    }
    return refs, nil
}
```

**Step 2: Update activity command to parse output for refs**

```go
// Update cmd/event.go - add flag and update runActivity
var flagOutput string

func init() {
    // ... existing ...
    activityCmd.Flags().StringVar(&flagOutput, "output", "", "Command output to parse for references")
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
```

**Step 3: Add import**

```go
// Add to imports in cmd/event.go
import (
    // ...
    "github.com/philipchmalts/cw/internal/refs"
)
```

**Step 4: Build and test**

Run: `go build -o cw .`

```bash
CW_DB=/tmp/cw-test.db ./cw event session-start --session-id ref-test --dir /tmp
CW_DB=/tmp/cw-test.db ./cw event activity --session-id ref-test --tool Bash --output "Working on LIN-421"
sqlite3 /tmp/cw-test.db "SELECT * FROM task_references;"
```
Expected: Row with LIN-421

**Step 5: Commit**

```bash
git add internal/db/db.go cmd/event.go
git commit -m "feat: detect and store task references from activity output"
```

---

## Task 15: Display References in TUI

**Files:**
- Modify: `internal/db/db.go`
- Modify: `internal/tui/tui.go`

**Step 1: Update Session struct to include refs**

```go
// Update Session struct in internal/db/db.go
type Session struct {
    ID               string
    TmuxSession      string
    WorkingDirectory string
    GitBranch        string
    Status           Status
    BlockedReason    string
    CreatedAt        time.Time
    LastActivityAt   time.Time
    Refs             []string // Add this
}

// Update ListSessions to fetch refs
func (s *Store) ListSessions() ([]*Session, error) {
    rows, err := s.db.Query(`
        SELECT id, tmux_session, working_directory, git_branch, status, blocked_reason, created_at, last_activity_at
        FROM sessions
        WHERE status != 'complete'
        ORDER BY last_activity_at DESC
    `)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var sessions []*Session
    for rows.Next() {
        var session Session
        var tmux, dir, branch, blocked sql.NullString
        err := rows.Scan(&session.ID, &tmux, &dir, &branch, &session.Status, &blocked, &session.CreatedAt, &session.LastActivityAt)
        if err != nil {
            return nil, err
        }
        session.TmuxSession = tmux.String
        session.WorkingDirectory = dir.String
        session.GitBranch = branch.String
        session.BlockedReason = blocked.String

        // Fetch refs
        session.Refs, _ = s.GetTaskReferences(session.ID)

        sessions = append(sessions, &session)
    }

    return sessions, nil
}
```

**Step 2: Update TUI to show refs**

```go
// Update renderSession in internal/tui/tui.go
func (m Model) renderSession(session *db.Session) string {
    status := statusIcon(session.Status)

    dir := session.WorkingDirectory
    if len(dir) > 20 {
        dir = "..." + dir[len(dir)-17:]
    }

    age := formatAge(time.Since(session.LastActivityAt))

    refStr := ""
    if len(session.Refs) > 0 {
        refStr = " [" + strings.Join(session.Refs, ", ") + "]"
    }

    return fmt.Sprintf(" %s  %-12s  %-20s  %-15s  %s%s",
        status,
        truncate(session.ID, 12),
        dir,
        session.Status,
        age,
        refStr,
    )
}
```

**Step 3: Add strings import**

```go
// Add to imports in internal/tui/tui.go
import (
    // ...
    "strings"
)
```

**Step 4: Build and test**

Run: `go build -o cw . && CW_DB=/tmp/cw-test.db ./cw`
Expected: TUI shows refs next to sessions that have them

**Step 5: Commit**

```bash
git add internal/db/db.go internal/tui/tui.go
git commit -m "feat: display task references in TUI dashboard"
```

---

## Task 16: Add `cw link` Command

**Files:**
- Create: `cmd/link.go`

**Step 1: Create link command**

```go
// cmd/link.go
package cmd

import (
    "fmt"
    "os"

    "github.com/philipchmalts/cw/internal/config"
    "github.com/philipchmalts/cw/internal/db"
    "github.com/philipchmalts/cw/internal/refs"
    "github.com/spf13/cobra"
)

var linkCmd = &cobra.Command{
    Use:   "link <reference>",
    Short: "Link a task reference to the current session",
    Long:  "Link a Linear ticket, GitHub PR, or other reference to the current session.\nRun this inside a tmux session started with 'cw start'.",
    Args:  cobra.ExactArgs(1),
    RunE:  runLink,
}

func init() {
    rootCmd.AddCommand(linkCmd)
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

    // Determine current session from tmux
    sessionID := getCurrentSessionID(cfg.TmuxPrefix)
    if sessionID == "" {
        return fmt.Errorf("not inside a cw session (no tmux session found)")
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

func getCurrentSessionID(prefix string) string {
    // Get current tmux session name
    tmuxSession := os.Getenv("TMUX_PANE")
    if tmuxSession == "" {
        return ""
    }

    // Try to get session name via tmux
    // For now, use a simpler approach: check CW_SESSION env var
    if sessionID := os.Getenv("CW_SESSION"); sessionID != "" {
        return sessionID
    }

    return ""
}
```

**Step 2: Build and test**

Run: `go build -o cw .`

Note: This command works best inside a cw-started session. For now, manual testing is limited.

**Step 3: Commit**

```bash
git add cmd/link.go
git commit -m "feat: add cw link command for manual task linking"
```

---

## Task 17: Final Integration Test

**Files:**
- Create: `test/integration/full_workflow_test.go`

**Step 1: Write comprehensive integration test**

```go
// test/integration/full_workflow_test.go
package integration

import (
    "encoding/json"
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
    sessions := listSessions(t, cwBinary, dbPath)
    require.Len(t, sessions, 2)

    // 4. Verify statuses
    var projectA, projectB *sessionJSON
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

    // 5. End one session
    runCWCmd(t, cwBinary, dbPath, "event", "session-end",
        "--session-id", "project-b")

    sessions = listSessions(t, cwBinary, dbPath)
    assert.Len(t, sessions, 1)
    assert.Equal(t, "project-a", sessions[0].ID)
}

func runCWCmd(t *testing.T, binary, dbPath string, args ...string) {
    t.Helper()
    cmd := exec.Command(binary, args...)
    cmd.Env = append(cmd.Environ(), "CW_DB="+dbPath)
    out, err := cmd.CombinedOutput()
    require.NoError(t, err, "command failed: %s\noutput: %s", args, out)
}
```

**Step 2: Run integration tests**

Run: `go test ./test/integration/... -v`
Expected: PASS

**Step 3: Commit**

```bash
git add test/integration/full_workflow_test.go
git commit -m "test: add full workflow integration test"
```

---

## Task 18: Create Example Hooks Configuration

**Files:**
- Create: `examples/hooks.json`

**Step 1: Create example hooks file**

```json
// examples/hooks.json
{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cw event session-start --session-id $CLAUDE_SESSION_ID --dir $PWD --branch $(git branch --show-current 2>/dev/null || echo '')"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Bash|Edit|Write",
        "hooks": [
          {
            "type": "command",
            "command": "cw event activity --session-id $CLAUDE_SESSION_ID --tool $TOOL_NAME"
          }
        ]
      }
    ],
    "SessionEnd": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cw event session-end --session-id $CLAUDE_SESSION_ID"
          }
        ]
      }
    ]
  }
}
```

**Step 2: Commit**

```bash
git add examples/
git commit -m "docs: add example hooks configuration"
```

---

## Summary

This plan implements the core `cw` functionality in 18 tasks:

1. **Tasks 1-2**: Project setup with Go and Cobra CLI
2. **Tasks 3-6**: Database layer and event commands
3. **Tasks 7-8**: List command and integration tests
4. **Task 9**: TUI dashboard with Bubbletea
5. **Tasks 10-12**: tmux integration (start, attach, TUI attach)
6. **Tasks 13-16**: Task reference detection and linking
7. **Tasks 17-18**: Final tests and documentation

Each task is self-contained with clear verification steps.
