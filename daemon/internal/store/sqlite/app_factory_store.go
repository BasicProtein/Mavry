package sqlite

import (
	"database/sql"
	"encoding/json"

	"github.com/mavry/mavry/daemon/internal/appfactory"
)

type AppFactoryStore struct {
	db *sql.DB
}

func NewAppFactoryStore(db *sql.DB) *AppFactoryStore {
	return &AppFactoryStore{db: db}
}

func (s *AppFactoryStore) Save(job appfactory.Job) error {
	manifest, err := json.Marshal(job.Manifest)
	if err != nil {
		return err
	}
	publishedVersions, err := json.Marshal(job.PublishedVersions)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO app_factory_jobs (
  id, workspace_id, prompt, provider, target, agent_session_id, status, validation_error, draft_dir, manifest_json, versions_dir,
  active_version_id, published_versions_json, current_installation_id, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  prompt = excluded.prompt,
  provider = excluded.provider,
  target = excluded.target,
  agent_session_id = excluded.agent_session_id,
  status = excluded.status,
  validation_error = excluded.validation_error,
  draft_dir = excluded.draft_dir,
  manifest_json = excluded.manifest_json,
  versions_dir = excluded.versions_dir,
  active_version_id = excluded.active_version_id,
  published_versions_json = excluded.published_versions_json,
  current_installation_id = excluded.current_installation_id,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, job.ID, job.WorkspaceID, job.Prompt, job.Provider, job.Target, job.AgentSessionID, job.Status, job.ValidationError, job.DraftDir, string(manifest), job.VersionsDir, job.ActiveVersionID, string(publishedVersions), job.InstallationID, formatTime(job.CreatedAt), formatTime(job.UpdatedAt))
	return err
}

func (s *AppFactoryStore) Delete(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM app_factory_job_logs WHERE job_id = ?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM app_factory_jobs WHERE id = ?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *AppFactoryStore) Get(id string) (appfactory.Job, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, prompt, provider, target, agent_session_id, status, validation_error, draft_dir, manifest_json, versions_dir,
       active_version_id, published_versions_json, current_installation_id, created_at, updated_at
FROM app_factory_jobs
WHERE id = ?
`, id)
	job, err := scanAppFactoryJob(row)
	if err == sql.ErrNoRows {
		return appfactory.Job{}, false, nil
	}
	if err != nil {
		return appfactory.Job{}, false, err
	}
	return job, true, nil
}

func (s *AppFactoryStore) List(workspaceID string) ([]appfactory.Job, error) {
	query := `
SELECT id, workspace_id, prompt, provider, target, agent_session_id, status, validation_error, draft_dir, manifest_json, versions_dir,
       active_version_id, published_versions_json, current_installation_id, created_at, updated_at
FROM app_factory_jobs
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

	var jobs []appfactory.Job
	for rows.Next() {
		job, err := scanAppFactoryJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *AppFactoryStore) AppendLog(log appfactory.JobLog) error {
	_, err := s.db.Exec(`
INSERT INTO app_factory_job_logs (id, job_id, sequence, level, message, created_at)
VALUES (?, ?, ?, ?, ?, ?)
`, log.ID, log.JobID, log.Sequence, log.Level, log.Message, formatTime(log.CreatedAt))
	return err
}

func (s *AppFactoryStore) ListLogs(jobID string) ([]appfactory.JobLog, error) {
	rows, err := s.db.Query(`
SELECT id, job_id, sequence, level, message, created_at
FROM app_factory_job_logs
WHERE job_id = ?
ORDER BY sequence ASC, id ASC
`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []appfactory.JobLog
	for rows.Next() {
		log, err := scanAppFactoryJobLog(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

func scanAppFactoryJob(row scanner) (appfactory.Job, error) {
	var job appfactory.Job
	var manifest string
	var publishedVersions string
	var createdAt string
	var updatedAt string
	if err := row.Scan(
		&job.ID,
		&job.WorkspaceID,
		&job.Prompt,
		&job.Provider,
		&job.Target,
		&job.AgentSessionID,
		&job.Status,
		&job.ValidationError,
		&job.DraftDir,
		&manifest,
		&job.VersionsDir,
		&job.ActiveVersionID,
		&publishedVersions,
		&job.InstallationID,
		&createdAt,
		&updatedAt,
	); err != nil {
		return appfactory.Job{}, err
	}
	if manifest != "" {
		if err := json.Unmarshal([]byte(manifest), &job.Manifest); err != nil {
			return appfactory.Job{}, err
		}
	}
	if publishedVersions != "" {
		if err := json.Unmarshal([]byte(publishedVersions), &job.PublishedVersions); err != nil {
			return appfactory.Job{}, err
		}
	}
	job.CreatedAt = parseTime(createdAt)
	job.UpdatedAt = parseTime(updatedAt)
	return job, nil
}

func scanAppFactoryJobLog(row scanner) (appfactory.JobLog, error) {
	var log appfactory.JobLog
	var createdAt string
	if err := row.Scan(
		&log.ID,
		&log.JobID,
		&log.Sequence,
		&log.Level,
		&log.Message,
		&createdAt,
	); err != nil {
		return appfactory.JobLog{}, err
	}
	log.CreatedAt = parseTime(createdAt)
	return log, nil
}
