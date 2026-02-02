# cw: Claude Code Session Tracker

## Problem

When running multiple Claude Code sessions simultaneously across IDE terminals and standalone terminals, it's difficult to:

1. **Track what each session is doing** - Coming back to a terminal and forgetting the task
2. **Sync progress to external tools** - Claude finishes work but Linear/GitHub/Notion don't reflect it
3. **Know which session needs attention** - No unified view of which sessions are waiting for input
4. **Jump between sessions** - Context switching requires remembering which window/IDE has which task
5. **Maintain context across sessions** - Work spans multiple sessions, context gets lost

## Solution

A unified CLI tool (`cw`) that:

- Automatically tracks all Claude Code sessions via global hooks
- Wraps all sessions in tmux for jump-in capability
- Provides a TUI dashboard showing all active work
- Links sessions to Linear tickets, GitHub PRs, and other references
- Tracks session status (working, waiting for input, blocked, idle)

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        Global Hooks                              │
│                  (~/.claude/settings.json)                       │
│                                                                  │
│   On session start/activity/end → calls `cw event ...`          │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                         cw CLI                                   │
│                     (single Go binary)                           │
│                                                                  │
│   cw              → TUI dashboard                                │
│   cw start [task] → launch tmux + claude                         │
│   cw attach <id>  → jump into session                            │
│   cw list         → quick text output                            │
│   cw link <ref>   → link current session to ticket/PR            │
│   cw event ...    → (internal) receive hook events               │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                        SQLite DB                                 │
│                  (~/.claude/cw.db)                               │
│                                                                  │
│   Sessions, events, task references, status history              │
└─────────────────────────────────────────────────────────────────┘
```

## Components

### 1. Global Claude Code Hooks

Configured in `~/.claude/settings.json` to fire for all sessions:

```json
{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cw event session-start --session-id $SESSION_ID --dir $PWD"
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cw event activity --session-id $SESSION_ID --tool $TOOL_NAME"
          }
        ]
      }
    ],
    "SessionEnd": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cw event session-end --session-id $SESSION_ID"
          }
        ]
      }
    ]
  }
}
```

### 2. Claude Wrapper (tmux by default)

All `claude` invocations are wrapped in tmux via shell alias:

```zsh
# In ~/.zshrc
alias claude='cw start'
```

The `cw start` command:

1. Generates a session name (from git branch, directory, or argument)
2. Creates a tmux session with that name
3. Starts Claude inside the tmux session
4. Hooks automatically register it with the tracker

Escape hatch for raw Claude: `command claude` or `claude-raw`

### 3. Session Data Model

```sql
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    tmux_session TEXT,
    working_directory TEXT,
    git_branch TEXT,
    status TEXT,  -- 'working', 'waiting_for_input', 'blocked', 'idle', 'complete'
    blocked_reason TEXT,
    created_at TIMESTAMP,
    last_activity_at TIMESTAMP
);

CREATE TABLE task_references (
    id INTEGER PRIMARY KEY,
    session_id TEXT,
    ref_type TEXT,  -- 'linear', 'github_pr', 'github_issue', 'notion', 'other'
    ref_id TEXT,    -- 'LIN-421', 'PR #89', etc.
    ref_url TEXT,
    detected_at TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id)
);

CREATE TABLE events (
    id INTEGER PRIMARY KEY,
    session_id TEXT,
    event_type TEXT,
    event_data TEXT,  -- JSON
    created_at TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id)
);
```

### 4. Session Status Detection

| Status | Detection |
|--------|-----------|
| `working` | Recent tool use activity |
| `waiting_for_input` | Claude finished response, no activity |
| `blocked` | Claude used AskUserQuestion, or command failed |
| `idle` | No activity for N minutes |
| `complete` | Session ended or explicitly marked |

### 5. Task Reference Detection

References are linked to sessions through:

1. **Explicit at start**: `cw start LIN-421`
2. **Detected during session**: Hooks parse Claude output for patterns:
   - `LIN-\d+` → Linear ticket
   - `#\d+` or `PR #\d+` → GitHub PR/issue
   - URLs to Linear, GitHub, Notion
3. **Manual linking**: `cw link LIN-421` from another terminal
4. **PR creation**: Hooks detect `gh pr create` output

Sessions can have multiple references (ticket + PR + related issues).

### 6. TUI Dashboard

```
┌─ Active Sessions ─────────────────────────────────────────────────┐
│                                                                   │
│  ● LIN-421   track-finder     waiting_for_input    2m ago        │
│              └─ PR #89                                            │
│  ◐ LIN-389   revnu-ai         working              just now      │
│  ⚠ —         tns              blocked: test fail   5m ago        │
│  ○ LIN-418   phils-portfolio  idle                 12m ago       │
│                                                                   │
└───────────────────────────────────────────────────────────────────┘
 [j/k] navigate  [enter] attach  [d] details  [l] link  [q] quit

Status: ● waiting  ◐ working  ⚠ blocked  ○ idle
```

**Keybindings:**
- `j/k` or arrows: Navigate sessions
- `enter`: Attach to tmux session (jump in)
- `d`: Show session details (recent actions, full references)
- `l`: Link a task reference to selected session
- `r`: Refresh
- `q`: Quit

### 7. Jump-In Behavior

When attaching to a session:

- **tmux session exists**: `tmux attach -t <session-name>`
- **Session was in IDE**: Display message with IDE/window hint

Since all sessions are tmux-wrapped by default, jump-in always works.

## CLI Commands

| Command | Description |
|---------|-------------|
| `cw` | Open TUI dashboard |
| `cw start [task]` | Start new tmux session with Claude, optionally linked to task |
| `cw attach <session>` | Attach to existing session |
| `cw list` | List sessions as text (for scripting) |
| `cw list --json` | List sessions as JSON |
| `cw link <ref>` | Link reference to current session (run inside a session) |
| `cw status` | Show current session status (run inside a session) |
| `cw event <type> [args]` | Internal: receive hook events |

## Tech Stack

- **Language**: Go
- **TUI**: bubbletea
- **Database**: SQLite (via modernc.org/sqlite, pure Go)
- **Distribution**: Single binary, installable via Homebrew or direct download

## File Locations

| File | Purpose |
|------|---------|
| `~/.claude/settings.json` | Global hooks configuration |
| `~/.claude/cw.db` | SQLite database |
| `~/.local/bin/cw` | CLI binary |
| `~/.zshrc` | Shell alias for `claude` |

## Future Enhancements

### Web UI
- Local web server mode: `cw serve`
- Same data, browser-based dashboard
- Check on sessions from phone or another machine

### Linear/GitHub Integration (Level 2+)
- Fetch ticket titles and PR status from APIs
- Display richer context in dashboard
- Optionally: two-way sync (update Linear when work completes)

### Notifications
- Desktop notifications when session needs input
- Or when a long-running task completes

### Session Resume
- Store conversation summary when session ends
- Surface context when starting new session on same branch/ticket

## Testing Strategy

Testing focuses on E2E and integration tests - these prove the system actually works as a whole. Unit tests supplement for complex logic.

### Test Priority

1. **E2E tests** (highest priority) - Full workflow scenarios
2. **Integration tests** - CLI commands with real SQLite and tmux
3. **Unit tests** - Complex parsing and state logic only

### E2E Test Scenarios

All E2E tests are written in Go (not shell scripts) for:
- Proper assertions and error messages
- Easy async handling with `require.Eventually`
- Cross-platform compatibility
- Same tooling as the rest of the project

Each scenario runs the full stack: hooks → cw CLI → SQLite → TUI.

```go
// test/e2e/multi_session_test.go
func TestMultipleSessionsWithDifferentStates(t *testing.T) {
    env := setupE2EEnv(t)
    defer env.Cleanup()

    // Start 3 sessions
    env.StartSession("project-a")
    env.StartSession("project-b")
    env.StartSession("project-c")

    // Verify all appear in list
    sessions := env.ListSessions()
    require.Len(t, sessions, 3)
    assert.True(t, env.SessionExists("project-a"))
    assert.True(t, env.SessionExists("project-b"))
    assert.True(t, env.SessionExists("project-c"))

    // Simulate activity in project-a
    env.SimulateHookEvent("activity", "--session", "project-a", "--tool", "Edit")
    assert.Equal(t, "working", env.GetSessionStatus("project-a"))

    // Verify project-b and c show as waiting
    assert.Equal(t, "waiting_for_input", env.GetSessionStatus("project-b"))
    assert.Equal(t, "waiting_for_input", env.GetSessionStatus("project-c"))

    // Test attach works
    env.Attach("project-b")
    require.Eventually(t, func() bool {
        return env.TmuxHasClients("project-b")
    }, 3*time.Second, 100*time.Millisecond)
}
```

```go
// test/e2e/task_linking_test.go
func TestTaskReferencesDetectedAndLinked(t *testing.T) {
    env := setupE2EEnv(t)
    defer env.Cleanup()

    // Start session with explicit task
    env.StartSessionWithTask("my-feature", "LIN-421")
    assert.Contains(t, env.GetSessionRefs("my-feature"), "LIN-421")

    // Simulate Claude mentioning another ticket
    env.SimulateHookEvent("activity",
        "--session", "my-feature",
        "--tool", "Bash",
        "--output", "Looking at related issue LIN-389")
    assert.Contains(t, env.GetSessionRefs("my-feature"), "LIN-389")

    // Simulate PR creation
    env.SimulateHookEvent("activity",
        "--session", "my-feature",
        "--tool", "Bash",
        "--output", "Created PR #127")
    assert.Contains(t, env.GetSessionRefs("my-feature"), "PR #127")

    // Verify all refs present
    refs := env.GetSessionRefs("my-feature")
    assert.Len(t, refs, 3)
}
```

```go
// test/e2e/jump_in_test.go
func TestAttachToSessionFromDifferentTerminal(t *testing.T) {
    if !tmuxAvailable() {
        t.Skip("tmux not available")
    }

    env := setupE2EEnv(t)
    defer env.Cleanup()

    // Start a session
    env.StartSession("test-session")
    env.WaitForSessions(1)

    // Verify tmux session exists
    require.True(t, env.TmuxSessionExists("test-session"))

    // Detach (simulating user switching windows)
    env.TmuxDetach("test-session")

    // Attach via cw
    env.Attach("test-session")

    // Verify we're attached
    require.Eventually(t, func() bool {
        return env.TmuxHasClients("test-session")
    }, 3*time.Second, 100*time.Millisecond)
}
```

```go
// test/e2e/status_transitions_test.go
func TestSessionStatusTransitions(t *testing.T) {
    env := setupE2EEnv(t)
    defer env.Cleanup()

    env.StartSession("my-session")
    env.WaitForSessions(1)

    // Initial state: waiting for input
    assert.Equal(t, "waiting_for_input", env.GetSessionStatus("my-session"))

    // Activity → working
    env.SimulateHookEvent("activity", "--session", "my-session", "--tool", "Read")
    assert.Equal(t, "working", env.GetSessionStatus("my-session"))

    // Response complete → waiting
    env.SimulateHookEvent("response-complete", "--session", "my-session")
    assert.Equal(t, "waiting_for_input", env.GetSessionStatus("my-session"))

    // AskUserQuestion → blocked
    env.SimulateHookEvent("activity", "--session", "my-session", "--tool", "AskUserQuestion")
    assert.Equal(t, "blocked", env.GetSessionStatus("my-session"))

    // Simulate idle timeout (mock time)
    env.SimulateIdleTimeout("my-session")
    assert.Equal(t, "idle", env.GetSessionStatus("my-session"))

    // Session ends → complete
    env.SimulateHookEvent("session-end", "--session", "my-session")
    assert.Equal(t, "complete", env.GetSessionStatus("my-session"))
}

### Integration Tests

Test CLI commands with real SQLite, mocked tmux where needed.

```go
// test/integration/event_test.go
func TestEventCommandsWriteToDB(t *testing.T) {
    db := setupTestDB(t)
    defer db.Close()

    // Session start
    runCW(t, "event", "session-start",
        "--session-id", "test-123",
        "--dir", "/projects/foo",
        "--branch", "feature-x")

    session := db.GetSession("test-123")
    require.NotNil(t, session)
    assert.Equal(t, "/projects/foo", session.WorkingDirectory)
    assert.Equal(t, "feature-x", session.GitBranch)
    assert.Equal(t, "waiting_for_input", session.Status)

    // Activity
    runCW(t, "event", "activity",
        "--session-id", "test-123",
        "--tool", "Edit")

    session = db.GetSession("test-123")
    assert.Equal(t, "working", session.Status)

    // Session end
    runCW(t, "event", "session-end", "--session-id", "test-123")

    session = db.GetSession("test-123")
    assert.Equal(t, "complete", session.Status)
}

func TestListCommandFormats(t *testing.T) {
    db := setupTestDB(t)
    insertTestSessions(db, 3)

    // Text format
    out := runCW(t, "list")
    assert.Contains(t, out, "session-1")
    assert.Contains(t, out, "session-2")

    // JSON format
    out = runCW(t, "list", "--json")
    var sessions []Session
    require.NoError(t, json.Unmarshal([]byte(out), &sessions))
    assert.Len(t, sessions, 3)
}

func TestStartCreatesSession(t *testing.T) {
    if !tmuxAvailable() {
        t.Skip("tmux not available")
    }

    db := setupTestDB(t)
    prefix := fmt.Sprintf("test-%d", time.Now().Unix())

    // Start session
    runCWBackground(t, "start", "--name", prefix+"-mysession")
    defer killTmuxSession(prefix + "-mysession")

    // Verify tmux session exists
    require.Eventually(t, func() bool {
        return tmuxSessionExists(prefix + "-mysession")
    }, 5*time.Second, 100*time.Millisecond)

    // Verify DB entry
    sessions := db.ListSessions()
    require.Len(t, sessions, 1)
}

func TestAttachConnectsToSession(t *testing.T) {
    if !tmuxAvailable() {
        t.Skip("tmux not available")
    }

    // Create tmux session directly
    sessionName := fmt.Sprintf("test-%d", time.Now().Unix())
    exec.Command("tmux", "new-session", "-d", "-s", sessionName).Run()
    defer killTmuxSession(sessionName)

    // Register it in DB
    db := setupTestDB(t)
    db.InsertSession(Session{
        ID:          sessionName,
        TmuxSession: sessionName,
        Status:      "waiting_for_input",
    })

    // Attach (in background, since it blocks)
    cmd := exec.Command("cw", "attach", sessionName)
    cmd.Env = testEnv(db)
    require.NoError(t, cmd.Start())
    defer cmd.Process.Kill()

    // Verify client attached
    require.Eventually(t, func() bool {
        out, _ := exec.Command("tmux", "list-clients", "-t", sessionName).Output()
        return len(out) > 0
    }, 3*time.Second, 100*time.Millisecond)
}
```

### Unit Tests

Only for complex logic that's hard to test at integration level.

```go
// internal/refs/parser_test.go
func TestParseLinearReferences(t *testing.T) {
    tests := []struct {
        input    string
        expected []string
    }{
        {"Working on LIN-421", []string{"LIN-421"}},
        {"LIN-421 and LIN-389", []string{"LIN-421", "LIN-389"}},
        {"No references here", nil},
        {"Mixed: LIN-1, PR #99, LIN-2", []string{"LIN-1", "LIN-2"}},
    }

    for _, tt := range tests {
        refs := ParseLinearRefs(tt.input)
        assert.Equal(t, tt.expected, refs, "input: %s", tt.input)
    }
}

func TestParsePRReferences(t *testing.T) {
    tests := []struct {
        input    string
        expected []string
    }{
        {"Created PR #127", []string{"#127"}},
        {"See #1, #2, #3", []string{"#1", "#2", "#3"}},
        {"PR#99 (no space)", []string{"#99"}},
        {"Issue #50 and PR #51", []string{"#50", "#51"}},
    }

    for _, tt := range tests {
        refs := ParsePRRefs(tt.input)
        assert.Equal(t, tt.expected, refs, "input: %s", tt.input)
    }
}
```

### Test Helpers

```go
// test/e2e/helpers_test.go
package e2e

import (
    "encoding/json"
    "os"
    "os/exec"
    "path/filepath"
    "testing"
    "time"

    "github.com/stretchr/testify/require"
)

type E2EEnv struct {
    t          *testing.T
    dbPath     string
    tmuxPrefix string
    cwBinary   string
}

func setupE2EEnv(t *testing.T) *E2EEnv {
    t.Helper()

    // Create temp DB
    dbFile, err := os.CreateTemp("", "cw-test-*.db")
    require.NoError(t, err)
    dbFile.Close()

    env := &E2EEnv{
        t:          t,
        dbPath:     dbFile.Name(),
        tmuxPrefix: fmt.Sprintf("cwtest-%d", time.Now().UnixNano()),
        cwBinary:   findCWBinary(t),
    }

    return env
}

func (e *E2EEnv) Cleanup() {
    os.Remove(e.dbPath)
    exec.Command("tmux", "kill-session", "-t", e.tmuxPrefix).Run()
}

func (e *E2EEnv) runCW(args ...string) (string, error) {
    cmd := exec.Command(e.cwBinary, args...)
    cmd.Env = append(os.Environ(),
        "CW_DB="+e.dbPath,
        "CW_TMUX_PREFIX="+e.tmuxPrefix,
        "CW_TEST_MODE=1",
    )
    out, err := cmd.CombinedOutput()
    return string(out), err
}

func (e *E2EEnv) StartSession(name string) {
    e.t.Helper()
    go e.runCW("start", name)
    time.Sleep(500 * time.Millisecond) // Let tmux start
}

func (e *E2EEnv) StartSessionWithTask(name, task string) {
    e.t.Helper()
    go e.runCW("start", "--task", task, name)
    time.Sleep(500 * time.Millisecond)
}

func (e *E2EEnv) ListSessions() []Session {
    e.t.Helper()
    out, err := e.runCW("list", "--json")
    require.NoError(e.t, err)

    var sessions []Session
    require.NoError(e.t, json.Unmarshal([]byte(out), &sessions))
    return sessions
}

func (e *E2EEnv) SessionExists(name string) bool {
    for _, s := range e.ListSessions() {
        if strings.Contains(s.ID, name) {
            return true
        }
    }
    return false
}

func (e *E2EEnv) GetSessionStatus(name string) string {
    for _, s := range e.ListSessions() {
        if strings.Contains(s.ID, name) {
            return s.Status
        }
    }
    return ""
}

func (e *E2EEnv) GetSessionRefs(name string) []string {
    for _, s := range e.ListSessions() {
        if strings.Contains(s.ID, name) {
            return s.Refs
        }
    }
    return nil
}

func (e *E2EEnv) SimulateHookEvent(eventType string, args ...string) {
    e.t.Helper()
    fullArgs := append([]string{"event", eventType}, args...)
    _, err := e.runCW(fullArgs...)
    require.NoError(e.t, err)
}

func (e *E2EEnv) WaitForSessions(count int) {
    e.t.Helper()
    require.Eventually(e.t, func() bool {
        return len(e.ListSessions()) == count
    }, 5*time.Second, 100*time.Millisecond)
}

func (e *E2EEnv) Attach(name string) {
    go e.runCW("attach", name)
}

func (e *E2EEnv) TmuxSessionExists(name string) bool {
    sessionName := e.tmuxPrefix + "-" + name
    err := exec.Command("tmux", "has-session", "-t", sessionName).Run()
    return err == nil
}

func (e *E2EEnv) TmuxHasClients(name string) bool {
    sessionName := e.tmuxPrefix + "-" + name
    out, _ := exec.Command("tmux", "list-clients", "-t", sessionName).Output()
    return len(out) > 0
}

func (e *E2EEnv) TmuxDetach(name string) {
    sessionName := e.tmuxPrefix + "-" + name
    exec.Command("tmux", "detach", "-s", sessionName).Run()
}

func (e *E2EEnv) SimulateIdleTimeout(name string) {
    // In test mode, we can force idle by updating DB directly
    // or by using a test-only flag
    e.runCW("test-force-idle", "--session", name)
}

func tmuxAvailable() bool {
    _, err := exec.LookPath("tmux")
    return err == nil
}

func findCWBinary(t *testing.T) string {
    // Look for binary in common locations
    locations := []string{
        "./cw",
        "../cw",
        "../../cw",
    }
    for _, loc := range locations {
        if _, err := os.Stat(loc); err == nil {
            abs, _ := filepath.Abs(loc)
            return abs
        }
    }
    t.Fatal("cw binary not found - run 'go build' first")
    return ""
}
```

### CI Pipeline

```yaml
# .github/workflows/test.yml
name: Test

on: [push, pull_request]

jobs:
  test:
    runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-latest, macos-latest]
        go: ['1.22']

    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: ${{ matrix.go }}

      - name: Install tmux (Linux)
        if: runner.os == 'Linux'
        run: sudo apt-get install -y tmux

      - name: Install tmux (macOS)
        if: runner.os == 'macOS'
        run: brew install tmux

      - name: Build binary
        run: go build -o cw .

      - name: Unit tests
        run: go test ./internal/... -v

      - name: Integration tests
        run: go test ./test/integration/... -v

      - name: E2E tests
        run: go test ./test/e2e/... -v -timeout 5m
```

## Implementation Phases

### Phase 1: Core Tracking
- [ ] Go project setup with bubbletea, SQLite
- [ ] `cw event` command for receiving hook events
- [ ] SQLite schema and basic queries
- [ ] `cw list` command
- [ ] Global hooks configuration

### Phase 2: TUI Dashboard
- [ ] Basic TUI with session list
- [ ] Status indicators and formatting
- [ ] Keyboard navigation
- [ ] Session details view

### Phase 3: Claude Wrapper
- [ ] `cw start` command with tmux integration
- [ ] `cw attach` command
- [ ] Shell alias setup instructions
- [ ] Session naming logic

### Phase 4: Task Linking
- [ ] Pattern detection in hook events
- [ ] `cw link` command
- [ ] Multiple references per session
- [ ] Reference display in TUI

### Phase 5: Polish
- [ ] Status detection refinement
- [ ] Error handling and edge cases
- [ ] Homebrew formula
- [ ] Documentation

## Open Questions

1. **Session naming**: Auto-generate from branch/directory, or always require explicit name?
2. **Idle timeout**: How long before a session is marked idle? Configurable?
3. **History retention**: How long to keep ended sessions in the database?
4. **Hook event batching**: Should activity events be batched to reduce DB writes?
