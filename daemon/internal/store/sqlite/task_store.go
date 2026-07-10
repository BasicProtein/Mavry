package sqlite

import (
	"database/sql"

	"github.com/mavry/mavry/daemon/internal/tasks"
)

type TaskStore struct {
	db *sql.DB
}

func NewTaskStore(db *sql.DB) *TaskStore {
	return &TaskStore{db: db}
}

func (s *TaskStore) Save(task tasks.Task) error {
	_, err := s.db.Exec(`
INSERT INTO tasks (id, workspace_id, title, body, status, agent_session_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  title = excluded.title,
  body = excluded.body,
  status = excluded.status,
  agent_session_id = excluded.agent_session_id,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, task.ID, task.WorkspaceID, task.Title, task.Body, task.Status, task.AgentSessionID, formatTime(task.CreatedAt), formatTime(task.UpdatedAt))
	return err
}

func (s *TaskStore) List(workspaceID string) ([]tasks.Task, error) {
	query := `
SELECT id, workspace_id, title, body, status, agent_session_id, created_at, updated_at
FROM tasks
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

	var listed []tasks.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		listed = append(listed, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return listed, nil
}

func (s *TaskStore) Get(id string) (tasks.Task, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, title, body, status, agent_session_id, created_at, updated_at
FROM tasks
WHERE id = ?
`, id)
	task, err := scanTask(row)
	if err == sql.ErrNoRows {
		return tasks.Task{}, false, nil
	}
	if err != nil {
		return tasks.Task{}, false, err
	}
	return task, true, nil
}

func (s *TaskStore) SaveRun(run tasks.Run) error {
	_, err := s.db.Exec(`
INSERT INTO task_runs (id, workspace_id, task_id, agent_session_id, agent_message_id, agent_message_version, status, summary, started_at, updated_at, finished_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  task_id = excluded.task_id,
  agent_session_id = excluded.agent_session_id,
  agent_message_id = excluded.agent_message_id,
  agent_message_version = excluded.agent_message_version,
  status = excluded.status,
  summary = excluded.summary,
  started_at = excluded.started_at,
  updated_at = excluded.updated_at,
  finished_at = excluded.finished_at
`, run.ID, run.WorkspaceID, run.TaskID, run.AgentSessionID, run.AgentMessageID, run.AgentMessageVersion, run.Status, run.Summary, formatTime(run.StartedAt), formatTime(run.UpdatedAt), formatOptionalTime(run.FinishedAt))
	return err
}

func (s *TaskStore) GetRun(id string) (tasks.Run, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, task_id, agent_session_id, agent_message_id, agent_message_version, status, summary, started_at, updated_at, finished_at
FROM task_runs
WHERE id = ?
`, id)
	run, err := scanTaskRun(row)
	if err == sql.ErrNoRows {
		return tasks.Run{}, false, nil
	}
	if err != nil {
		return tasks.Run{}, false, err
	}
	return run, true, nil
}

func (s *TaskStore) ListRuns(taskID string) ([]tasks.Run, error) {
	query := `
SELECT id, workspace_id, task_id, agent_session_id, agent_message_id, agent_message_version, status, summary, started_at, updated_at, finished_at
FROM task_runs
`
	var args []any
	if taskID != "" {
		query += "WHERE task_id = ? "
		args = append(args, taskID)
	}
	query += "ORDER BY updated_at DESC, id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var runs []tasks.Run
	for rows.Next() {
		run, err := scanTaskRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return runs, nil
}

func (s *TaskStore) AppendRunLog(log tasks.RunLog) error {
	_, err := s.db.Exec(`
INSERT INTO task_run_logs (id, run_id, sequence, level, message, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  run_id = excluded.run_id,
  sequence = excluded.sequence,
  level = excluded.level,
  message = excluded.message,
  created_at = excluded.created_at
`, log.ID, log.RunID, log.Sequence, log.Level, log.Message, formatTime(log.CreatedAt))
	return err
}

func (s *TaskStore) ListRunLogs(runID string) ([]tasks.RunLog, error) {
	rows, err := s.db.Query(`
SELECT id, run_id, sequence, level, message, created_at
FROM task_run_logs
WHERE run_id = ?
ORDER BY sequence ASC, created_at ASC, id ASC
`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []tasks.RunLog
	for rows.Next() {
		log, err := scanTaskRunLog(rows)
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

func (s *TaskStore) NextRunLogSequence(runID string) int64 {
	row := s.db.QueryRow("SELECT COALESCE(MAX(sequence), 0) + 1 FROM task_run_logs WHERE run_id = ?", runID)
	var sequence int64
	if err := row.Scan(&sequence); err != nil {
		return 1
	}
	return sequence
}

func scanTask(row scanner) (tasks.Task, error) {
	var task tasks.Task
	var createdAt string
	var updatedAt string
	if err := row.Scan(&task.ID, &task.WorkspaceID, &task.Title, &task.Body, &task.Status, &task.AgentSessionID, &createdAt, &updatedAt); err != nil {
		return tasks.Task{}, err
	}
	task.CreatedAt = parseTime(createdAt)
	task.UpdatedAt = parseTime(updatedAt)
	return task, nil
}

func scanTaskRun(row scanner) (tasks.Run, error) {
	var run tasks.Run
	var startedAt string
	var updatedAt string
	var finishedAt string
	if err := row.Scan(&run.ID, &run.WorkspaceID, &run.TaskID, &run.AgentSessionID, &run.AgentMessageID, &run.AgentMessageVersion, &run.Status, &run.Summary, &startedAt, &updatedAt, &finishedAt); err != nil {
		return tasks.Run{}, err
	}
	run.StartedAt = parseTime(startedAt)
	run.UpdatedAt = parseTime(updatedAt)
	run.FinishedAt = parseOptionalTime(finishedAt)
	return run, nil
}

func scanTaskRunLog(row scanner) (tasks.RunLog, error) {
	var log tasks.RunLog
	var createdAt string
	if err := row.Scan(&log.ID, &log.RunID, &log.Sequence, &log.Level, &log.Message, &createdAt); err != nil {
		return tasks.RunLog{}, err
	}
	log.CreatedAt = parseTime(createdAt)
	return log, nil
}
