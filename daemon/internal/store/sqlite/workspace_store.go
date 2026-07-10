package sqlite

import (
	"database/sql"

	"github.com/mavry/mavry/daemon/internal/workspace"
)

type WorkspaceStore struct {
	db *sql.DB
}

func NewWorkspaceStore(db *sql.DB) *WorkspaceStore {
	return &WorkspaceStore{db: db}
}

func (s *WorkspaceStore) Save(workspace workspace.Workspace) error {
	_, err := s.db.Exec(`
INSERT INTO workspaces (id, name, root, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name = excluded.name,
  root = excluded.root,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, workspace.ID, workspace.Name, workspace.Root, formatTime(workspace.CreatedAt), formatTime(workspace.UpdatedAt))
	return err
}

func (s *WorkspaceStore) List() ([]workspace.Workspace, error) {
	rows, err := s.db.Query(`
SELECT id, name, root, created_at, updated_at
FROM workspaces
ORDER BY updated_at DESC, id ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var workspaces []workspace.Workspace
	for rows.Next() {
		found, err := scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		workspaces = append(workspaces, found)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return workspaces, nil
}

func (s *WorkspaceStore) Get(id string) (workspace.Workspace, bool, error) {
	row := s.db.QueryRow(`
SELECT id, name, root, created_at, updated_at
FROM workspaces
WHERE id = ?
`, id)
	found, err := scanWorkspace(row)
	if err == sql.ErrNoRows {
		return workspace.Workspace{}, false, nil
	}
	if err != nil {
		return workspace.Workspace{}, false, err
	}
	return found, true, nil
}

func scanWorkspace(row scanner) (workspace.Workspace, error) {
	var found workspace.Workspace
	var createdAt string
	var updatedAt string
	if err := row.Scan(&found.ID, &found.Name, &found.Root, &createdAt, &updatedAt); err != nil {
		return workspace.Workspace{}, err
	}
	found.CreatedAt = parseTime(createdAt)
	found.UpdatedAt = parseTime(updatedAt)
	return found, nil
}
