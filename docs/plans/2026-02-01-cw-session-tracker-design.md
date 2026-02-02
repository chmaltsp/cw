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
