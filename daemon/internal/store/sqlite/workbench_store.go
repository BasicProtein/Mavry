package sqlite

import (
	"database/sql"
	"encoding/json"

	"github.com/mavry/mavry/daemon/internal/workbench"
)

type WorkbenchStore struct {
	db *sql.DB
}

func NewWorkbenchStore(db *sql.DB) *WorkbenchStore {
	return &WorkbenchStore{db: db}
}

func (s *WorkbenchStore) Save(snapshot workbench.Snapshot) error {
	nodes, err := json.Marshal(snapshot.Nodes)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO workbench_snapshots (workspace_id, version, active_node, nodes_json, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(workspace_id) DO UPDATE SET
  version = excluded.version,
  active_node = excluded.active_node,
  nodes_json = excluded.nodes_json,
  updated_at = excluded.updated_at
`, snapshot.WorkspaceID, snapshot.Version, snapshot.ActiveNode, string(nodes), formatTime(snapshot.UpdatedAt))
	return err
}

func (s *WorkbenchStore) Load(workspaceID string) (workbench.Snapshot, bool, error) {
	row := s.db.QueryRow(`
SELECT workspace_id, version, active_node, nodes_json, updated_at
FROM workbench_snapshots
WHERE workspace_id = ?
`, workspaceID)
	var snapshot workbench.Snapshot
	var nodesJSON string
	var updatedAt string
	if err := row.Scan(&snapshot.WorkspaceID, &snapshot.Version, &snapshot.ActiveNode, &nodesJSON, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return workbench.Snapshot{}, false, nil
		}
		return workbench.Snapshot{}, false, err
	}
	if nodesJSON != "" {
		if err := json.Unmarshal([]byte(nodesJSON), &snapshot.Nodes); err != nil {
			return workbench.Snapshot{}, false, err
		}
	}
	snapshot.UpdatedAt = parseTime(updatedAt)
	return snapshot, true, nil
}
