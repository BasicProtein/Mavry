package sqlite

import (
	"database/sql"

	"github.com/mavry/mavry/daemon/internal/terminal"
)

type TerminalStore struct {
	db *sql.DB
}

func NewTerminalStore(db *sql.DB) *TerminalStore {
	return &TerminalStore{db: db}
}

func (s *TerminalStore) Save(session terminal.Session) error {
	_, err := s.db.Exec(`
INSERT INTO terminals (id, workspace_id, cwd, status, columns, rows, created_at, updated_at, closed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  cwd = excluded.cwd,
  status = excluded.status,
  columns = excluded.columns,
  rows = excluded.rows,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at,
  closed_at = excluded.closed_at
`, session.ID, session.WorkspaceID, session.CWD, session.Status, session.Columns, session.Rows, formatTime(session.CreatedAt), formatTime(session.UpdatedAt), formatOptionalTime(session.ClosedAt))
	return err
}

func (s *TerminalStore) Get(id string) (terminal.Session, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, cwd, status, columns, rows, created_at, updated_at, closed_at
FROM terminals
WHERE id = ?
`, id)
	session, err := scanTerminal(row)
	if err == sql.ErrNoRows {
		return terminal.Session{}, false, nil
	}
	if err != nil {
		return terminal.Session{}, false, err
	}
	return session, true, nil
}

func (s *TerminalStore) AppendEntry(entry terminal.Entry) error {
	_, err := s.db.Exec(`
INSERT INTO terminal_entries (id, session_id, sequence, direction, data, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  session_id = excluded.session_id,
  sequence = excluded.sequence,
  direction = excluded.direction,
  data = excluded.data,
  created_at = excluded.created_at
`, entry.ID, entry.SessionID, entry.Sequence, entry.Direction, entry.Data, formatTime(entry.CreatedAt))
	return err
}

func (s *TerminalStore) ListEntries(sessionID string) ([]terminal.Entry, error) {
	rows, err := s.db.Query(`
SELECT id, session_id, sequence, direction, data, created_at
FROM terminal_entries
WHERE session_id = ?
ORDER BY sequence ASC, created_at ASC, id ASC
`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []terminal.Entry
	for rows.Next() {
		var entry terminal.Entry
		var createdAt string
		if err := rows.Scan(&entry.ID, &entry.SessionID, &entry.Sequence, &entry.Direction, &entry.Data, &createdAt); err != nil {
			return nil, err
		}
		entry.CreatedAt = parseTime(createdAt)
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *TerminalStore) NextSequence(sessionID string) int64 {
	row := s.db.QueryRow("SELECT COALESCE(MAX(sequence), 0) + 1 FROM terminal_entries WHERE session_id = ?", sessionID)
	var sequence int64
	if err := row.Scan(&sequence); err != nil {
		return 1
	}
	return sequence
}

func scanTerminal(row scanner) (terminal.Session, error) {
	var session terminal.Session
	var createdAt string
	var updatedAt string
	var closedAt string
	if err := row.Scan(&session.ID, &session.WorkspaceID, &session.CWD, &session.Status, &session.Columns, &session.Rows, &createdAt, &updatedAt, &closedAt); err != nil {
		return terminal.Session{}, err
	}
	session.CreatedAt = parseTime(createdAt)
	session.UpdatedAt = parseTime(updatedAt)
	session.ClosedAt = parseOptionalTime(closedAt)
	return session, nil
}
