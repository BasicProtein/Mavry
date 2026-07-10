package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
)

type AgentStore struct {
	db *sql.DB
}

func NewAgentStore(db *sql.DB) *AgentStore {
	return &AgentStore{db: db}
}

func (s *AgentStore) SaveSession(session agent.Session) error {
	_, err := s.db.Exec(`
INSERT INTO agent_sessions (id, workspace_id, provider, target, status, status_reason, pinned, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  provider = excluded.provider,
  target = excluded.target,
  status = excluded.status,
  status_reason = excluded.status_reason,
  pinned = excluded.pinned,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, session.ID, session.WorkspaceID, session.Provider, session.Target, session.Status, session.StatusReason, boolToInt(session.Pinned), formatTime(session.CreatedAt), formatTime(session.UpdatedAt))
	return err
}

func (s *AgentStore) GetSession(id string) (agent.Session, bool, error) {
	row := s.db.QueryRow(`
SELECT id, workspace_id, provider, target, status, status_reason, pinned, created_at, updated_at
FROM agent_sessions
WHERE id = ?
`, id)
	session, err := scanSession(row)
	if err == sql.ErrNoRows {
		return agent.Session{}, false, nil
	}
	if err != nil {
		return agent.Session{}, false, err
	}
	return session, true, nil
}

func (s *AgentStore) ListSessions(workspaceID string) ([]agent.Session, error) {
	query := `
SELECT id, workspace_id, provider, target, status, status_reason, pinned, created_at, updated_at
FROM agent_sessions
WHERE status <> 'deleted'
`
	var args []any
	if workspaceID != "" {
		query += " AND workspace_id = ?"
		args = append(args, workspaceID)
	}
	query += " ORDER BY pinned DESC, updated_at DESC, id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []agent.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sessions, nil
}

func (s *AgentStore) AppendMessages(_ string, messages []agent.Message) error {
	for _, message := range messages {
		session, ok, err := s.GetSession(message.SessionID)
		if err != nil {
			return err
		}
		workspaceID := ""
		if ok {
			workspaceID = session.WorkspaceID
		}
		_, err = s.db.Exec(`
INSERT INTO agent_messages (id, workspace_id, session_id, version, role, text, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  session_id = excluded.session_id,
  version = excluded.version,
  role = excluded.role,
  text = excluded.text,
  created_at = excluded.created_at
`, message.ID, workspaceID, message.SessionID, message.Version, message.Role, message.Text, formatTime(message.CreatedAt))
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *AgentStore) ListMessages(sessionID string, afterVersion int64) ([]agent.Message, error) {
	rows, err := s.db.Query(`
SELECT id, session_id, version, role, text, created_at
FROM agent_messages
WHERE session_id = ? AND version > ?
ORDER BY version ASC, created_at ASC, id ASC
`, sessionID, afterVersion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []agent.Message
	for rows.Next() {
		var message agent.Message
		var createdAt string
		if err := rows.Scan(&message.ID, &message.SessionID, &message.Version, &message.Role, &message.Text, &createdAt); err != nil {
			return nil, err
		}
		message.CreatedAt = parseTime(createdAt)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return messages, nil
}

func (s *AgentStore) NextVersion(sessionID string) int64 {
	row := s.db.QueryRow("SELECT COALESCE(MAX(version), 0) + 1 FROM agent_messages WHERE session_id = ?", sessionID)
	var version int64
	if err := row.Scan(&version); err != nil {
		return 1
	}
	return version
}

func (s *AgentStore) TouchMessage(sessionID string, messageID string, _ time.Time) (agent.Message, error) {
	nextVersion := s.NextVersion(sessionID)
	result, err := s.db.Exec(`
UPDATE agent_messages
SET version = ?
WHERE session_id = ? AND id = ?
`, nextVersion, sessionID, messageID)
	if err != nil {
		return agent.Message{}, err
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		return agent.Message{}, errors.New("agent message was not found")
	}

	row := s.db.QueryRow(`
SELECT id, session_id, version, role, text, created_at
FROM agent_messages
WHERE session_id = ? AND id = ?
`, sessionID, messageID)
	return scanMessage(row)
}

func (s *AgentStore) SaveToolCall(call agent.ToolCall) error {
	workspaceID, err := s.workspaceIDForSession(call.SessionID)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO agent_tool_calls (id, workspace_id, session_id, message_id, name, status, summary, terminal_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  session_id = excluded.session_id,
  message_id = excluded.message_id,
  name = excluded.name,
  status = excluded.status,
  summary = excluded.summary,
  terminal_id = excluded.terminal_id,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, call.ID, workspaceID, call.SessionID, call.MessageID, call.Name, call.Status, call.Summary, call.TerminalID, formatTime(call.CreatedAt), formatTime(call.UpdatedAt))
	return err
}

func (s *AgentStore) ListToolCalls(sessionID string) ([]agent.ToolCall, error) {
	rows, err := s.db.Query(`
SELECT id, session_id, message_id, name, status, summary, terminal_id, created_at, updated_at
FROM agent_tool_calls
WHERE session_id = ?
ORDER BY created_at ASC, id ASC
`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var calls []agent.ToolCall
	for rows.Next() {
		var call agent.ToolCall
		var createdAt string
		var updatedAt string
		if err := rows.Scan(&call.ID, &call.SessionID, &call.MessageID, &call.Name, &call.Status, &call.Summary, &call.TerminalID, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		call.CreatedAt = parseTime(createdAt)
		call.UpdatedAt = parseTime(updatedAt)
		calls = append(calls, call)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return calls, nil
}

func (s *AgentStore) SaveGeneratedFile(file agent.GeneratedFile) error {
	workspaceID, err := s.workspaceIDForSession(file.SessionID)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO agent_generated_files (id, workspace_id, session_id, message_id, path, status, summary, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  session_id = excluded.session_id,
  message_id = excluded.message_id,
  path = excluded.path,
  status = excluded.status,
  summary = excluded.summary,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at
`, file.ID, workspaceID, file.SessionID, file.MessageID, file.Path, file.Change, file.Summary, formatTime(file.CreatedAt), formatTime(file.UpdatedAt))
	return err
}

func (s *AgentStore) ListGeneratedFiles(sessionID string) ([]agent.GeneratedFile, error) {
	rows, err := s.db.Query(`
SELECT id, session_id, message_id, path, status, summary, created_at, updated_at
FROM agent_generated_files
WHERE session_id = ?
ORDER BY created_at ASC, id ASC
`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []agent.GeneratedFile
	for rows.Next() {
		var file agent.GeneratedFile
		var createdAt string
		var updatedAt string
		if err := rows.Scan(&file.ID, &file.SessionID, &file.MessageID, &file.Path, &file.Change, &file.Summary, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		file.CreatedAt = parseTime(createdAt)
		file.UpdatedAt = parseTime(updatedAt)
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

func (s *AgentStore) SaveApproval(approval agent.Approval) error {
	workspaceID, err := s.workspaceIDForSession(approval.SessionID)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO agent_approvals (id, workspace_id, session_id, message_id, kind, summary, status, created_at, resolved_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  session_id = excluded.session_id,
  message_id = excluded.message_id,
  kind = excluded.kind,
  summary = excluded.summary,
  status = excluded.status,
  created_at = excluded.created_at,
  resolved_at = excluded.resolved_at
`, approval.ID, workspaceID, approval.SessionID, approval.MessageID, approval.Kind, approval.Summary, approval.Status, formatTime(approval.CreatedAt), formatOptionalTime(approval.ResolvedAt))
	return err
}

func (s *AgentStore) GetApproval(id string) (agent.Approval, bool, error) {
	row := s.db.QueryRow(`
SELECT id, session_id, message_id, kind, summary, status, created_at, resolved_at
FROM agent_approvals
WHERE id = ?
`, id)
	approval, err := scanApproval(row)
	if err == sql.ErrNoRows {
		return agent.Approval{}, false, nil
	}
	if err != nil {
		return agent.Approval{}, false, err
	}
	return approval, true, nil
}

func (s *AgentStore) ListApprovals(sessionID string, status string) ([]agent.Approval, error) {
	query := `
SELECT id, session_id, message_id, kind, summary, status, created_at, resolved_at
FROM agent_approvals
WHERE session_id = ?
`
	args := []any{sessionID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at ASC, id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var approvals []agent.Approval
	for rows.Next() {
		approval, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		approvals = append(approvals, approval)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return approvals, nil
}

func (s *AgentStore) SaveInteractive(prompt agent.InteractivePrompt) error {
	workspaceID, err := s.workspaceIDForSession(prompt.SessionID)
	if err != nil {
		return err
	}
	choices, err := json.Marshal(prompt.Choices)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO agent_interactive_requests (id, workspace_id, session_id, message_id, kind, status, prompt, choices_json, answer, created_at, resolved_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id = excluded.workspace_id,
  session_id = excluded.session_id,
  message_id = excluded.message_id,
  kind = excluded.kind,
  status = excluded.status,
  prompt = excluded.prompt,
  choices_json = excluded.choices_json,
  answer = excluded.answer,
  created_at = excluded.created_at,
  resolved_at = excluded.resolved_at
`, prompt.ID, workspaceID, prompt.SessionID, prompt.MessageID, "question", prompt.Status, prompt.Question, string(choices), prompt.Answer, formatTime(prompt.CreatedAt), formatOptionalTime(prompt.AnsweredAt))
	return err
}

func (s *AgentStore) GetInteractive(id string) (agent.InteractivePrompt, bool, error) {
	row := s.db.QueryRow(`
SELECT id, session_id, message_id, prompt, choices_json, status, answer, created_at, resolved_at
FROM agent_interactive_requests
WHERE id = ?
`, id)
	prompt, err := scanInteractive(row)
	if err == sql.ErrNoRows {
		return agent.InteractivePrompt{}, false, nil
	}
	if err != nil {
		return agent.InteractivePrompt{}, false, err
	}
	return prompt, true, nil
}

func (s *AgentStore) ListInteractive(sessionID string, status string) ([]agent.InteractivePrompt, error) {
	query := `
SELECT id, session_id, message_id, prompt, choices_json, status, answer, created_at, resolved_at
FROM agent_interactive_requests
WHERE session_id = ?
`
	args := []any{sessionID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at ASC, id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var prompts []agent.InteractivePrompt
	for rows.Next() {
		prompt, err := scanInteractive(rows)
		if err != nil {
			return nil, err
		}
		prompts = append(prompts, prompt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return prompts, nil
}

func (s *AgentStore) workspaceIDForSession(sessionID string) (string, error) {
	session, ok, err := s.GetSession(sessionID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return session.WorkspaceID, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(row scanner) (agent.Session, error) {
	var session agent.Session
	var pinned int
	var createdAt string
	var updatedAt string
	if err := row.Scan(&session.ID, &session.WorkspaceID, &session.Provider, &session.Target, &session.Status, &session.StatusReason, &pinned, &createdAt, &updatedAt); err != nil {
		return agent.Session{}, err
	}
	session.Pinned = pinned != 0
	session.CreatedAt = parseTime(createdAt)
	session.UpdatedAt = parseTime(updatedAt)
	return session, nil
}

func scanMessage(row scanner) (agent.Message, error) {
	var message agent.Message
	var createdAt string
	if err := row.Scan(&message.ID, &message.SessionID, &message.Version, &message.Role, &message.Text, &createdAt); err != nil {
		return agent.Message{}, err
	}
	message.CreatedAt = parseTime(createdAt)
	return message, nil
}

func scanApproval(row scanner) (agent.Approval, error) {
	var approval agent.Approval
	var createdAt string
	var resolvedAt string
	if err := row.Scan(&approval.ID, &approval.SessionID, &approval.MessageID, &approval.Kind, &approval.Summary, &approval.Status, &createdAt, &resolvedAt); err != nil {
		return agent.Approval{}, err
	}
	approval.CreatedAt = parseTime(createdAt)
	approval.ResolvedAt = parseOptionalTime(resolvedAt)
	return approval, nil
}

func scanInteractive(row scanner) (agent.InteractivePrompt, error) {
	var prompt agent.InteractivePrompt
	var choices string
	var createdAt string
	var resolvedAt string
	if err := row.Scan(&prompt.ID, &prompt.SessionID, &prompt.MessageID, &prompt.Question, &choices, &prompt.Status, &prompt.Answer, &createdAt, &resolvedAt); err != nil {
		return agent.InteractivePrompt{}, err
	}
	if choices != "" {
		if err := json.Unmarshal([]byte(choices), &prompt.Choices); err != nil {
			return agent.InteractivePrompt{}, err
		}
	}
	prompt.CreatedAt = parseTime(createdAt)
	prompt.AnsweredAt = parseOptionalTime(resolvedAt)
	return prompt, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatTime(*value)
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func parseOptionalTime(value string) *time.Time {
	parsed := parseTime(value)
	if parsed.IsZero() {
		return nil
	}
	return &parsed
}
