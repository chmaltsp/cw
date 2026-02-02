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
	Refs             []string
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

		// Fetch refs for this session
		session.Refs, _ = s.GetTaskReferences(session.ID)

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
