package sqlite

import (
	"database/sql"
	"encoding/json"

	"github.com/mavry/mavry/daemon/internal/apps"
)

type AppStore struct {
	db *sql.DB
}

func NewAppStore(db *sql.DB) *AppStore {
	return &AppStore{db: db}
}

func (s *AppStore) Save(installation apps.Installation) error {
	manifest, err := json.Marshal(installation.Manifest)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO app_installations (
  id, workspace_id, status, package_dir, manifest_json, data_dir, log_dir, run_dir,
  stdout_path, stderr_path, runtime_url, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  status = excluded.status,
  package_dir = excluded.package_dir,
  manifest_json = excluded.manifest_json,
  data_dir = excluded.data_dir,
  log_dir = excluded.log_dir,
  run_dir = excluded.run_dir,
  stdout_path = excluded.stdout_path,
  stderr_path = excluded.stderr_path,
  runtime_url = excluded.runtime_url,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, installation.ID, installation.WorkspaceID, installation.Status, installation.PackageDir, string(manifest), installation.DataDir, installation.LogDir, installation.RunDir, installation.Logs.StdoutPath, installation.Logs.StderrPath, installation.RuntimeURL, formatTime(installation.CreatedAt), formatTime(installation.UpdatedAt))
	return err
}

func (s *AppStore) Get(id string) (apps.Installation, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, status, package_dir, manifest_json, data_dir, log_dir, run_dir,
       stdout_path, stderr_path, runtime_url, created_at, updated_at
FROM app_installations
WHERE id = ?
`, id)
	installation, err := scanAppInstallation(row)
	if err == sql.ErrNoRows {
		return apps.Installation{}, false, nil
	}
	if err != nil {
		return apps.Installation{}, false, err
	}
	return installation, true, nil
}

func (s *AppStore) List(workspaceID string) ([]apps.Installation, error) {
	query := `
SELECT id, workspace_id, status, package_dir, manifest_json, data_dir, log_dir, run_dir,
       stdout_path, stderr_path, runtime_url, created_at, updated_at
FROM app_installations
`
	var args []any
	if workspaceID != "" {
		query += "WHERE workspace_id = ? "
		args = append(args, workspaceID)
	}
	query += "ORDER BY updated_at DESC, id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var installations []apps.Installation
	for rows.Next() {
		installation, err := scanAppInstallation(rows)
		if err != nil {
			return nil, err
		}
		installations = append(installations, installation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return installations, nil
}

func (s *AppStore) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM app_installations WHERE id = ?", id)
	return err
}

func scanAppInstallation(row scanner) (apps.Installation, error) {
	var installation apps.Installation
	var manifest string
	var createdAt string
	var updatedAt string
	if err := row.Scan(
		&installation.ID,
		&installation.WorkspaceID,
		&installation.Status,
		&installation.PackageDir,
		&manifest,
		&installation.DataDir,
		&installation.LogDir,
		&installation.RunDir,
		&installation.Logs.StdoutPath,
		&installation.Logs.StderrPath,
		&installation.RuntimeURL,
		&createdAt,
		&updatedAt,
	); err != nil {
		return apps.Installation{}, err
	}
	if err := json.Unmarshal([]byte(manifest), &installation.Manifest); err != nil {
		return apps.Installation{}, err
	}
	installation.CreatedAt = parseTime(createdAt)
	installation.UpdatedAt = parseTime(updatedAt)
	return installation, nil
}
