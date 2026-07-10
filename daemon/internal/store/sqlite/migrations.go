package sqlite

import (
	"fmt"
	"sort"
)

type Migration struct {
	Version int
	Name    string
	SQL     string
}

func Migrations() []Migration {
	migrations := []Migration{
		{
			Version: 1,
			Name:    "core durable state",
			SQL:     coreSchemaSQL,
		},
		{
			Version: 2,
			Name:    "app factory agent session link",
			SQL:     appFactoryAgentSessionSQL,
		},
		{
			Version: 3,
			Name:    "agent session failure reason",
			SQL:     agentSessionFailureReasonSQL,
		},
		{
			Version: 4,
			Name:    "agent request message links",
			SQL:     agentRequestMessageLinksSQL,
		},
		{
			Version: 5,
			Name:    "agent tool terminal links",
			SQL:     agentToolTerminalLinksSQL,
		},
		{
			Version: 6,
			Name:    "task run agent message links",
			SQL:     taskRunAgentMessageLinksSQL,
		},
	}
	return append([]Migration(nil), migrations...)
}

func PendingMigrations(appliedVersions []int) ([]Migration, error) {
	applied := map[int]bool{}
	for _, version := range appliedVersions {
		applied[version] = true
	}

	known := map[int]bool{}
	var pending []Migration
	for _, migration := range Migrations() {
		known[migration.Version] = true
		if !applied[migration.Version] {
			pending = append(pending, migration)
		}
	}

	for version := range applied {
		if !known[version] {
			return nil, fmt.Errorf("unknown migration version %d", version)
		}
	}

	sort.SliceStable(pending, func(i, j int) bool {
		return pending[i].Version < pending[j].Version
	})
	return pending, nil
}

const coreSchemaSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
  version INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspaces (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  root TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspace_preferences (
  workspace_id TEXT NOT NULL,
  key TEXT NOT NULL,
  value_json TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (workspace_id, key)
);

CREATE TABLE IF NOT EXISTS workbench_snapshots (
  workspace_id TEXT PRIMARY KEY,
  version INTEGER NOT NULL,
  active_node TEXT NOT NULL,
  nodes_json TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_targets (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  label TEXT NOT NULL,
  status TEXT NOT NULL,
  metadata_json TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_sessions (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  target TEXT NOT NULL,
  status TEXT NOT NULL,
  status_reason TEXT NOT NULL DEFAULT '',
  pinned INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_messages (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  version INTEGER NOT NULL,
  role TEXT NOT NULL,
  text TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_tool_calls (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  name TEXT NOT NULL,
  status TEXT NOT NULL,
  summary TEXT NOT NULL,
  terminal_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_approvals (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  message_id TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  summary TEXT NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  resolved_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_interactive_requests (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  message_id TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  status TEXT NOT NULL,
  prompt TEXT NOT NULL,
  choices_json TEXT NOT NULL,
  answer TEXT NOT NULL,
  created_at TEXT NOT NULL,
  resolved_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agent_generated_files (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  path TEXT NOT NULL,
  status TEXT NOT NULL,
  summary TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  status TEXT NOT NULL,
  agent_session_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_runs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  task_id TEXT NOT NULL,
  agent_session_id TEXT NOT NULL,
  agent_message_id TEXT NOT NULL DEFAULT '',
  agent_message_version INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  summary TEXT NOT NULL,
  started_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  finished_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_run_logs (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL,
  sequence INTEGER NOT NULL,
  level TEXT NOT NULL,
  message TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspace_apps (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  app_id TEXT NOT NULL,
  status TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_packages (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  name TEXT NOT NULL,
  version TEXT NOT NULL,
  package_path TEXT NOT NULL,
  manifest_json TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_installations (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  status TEXT NOT NULL,
  package_dir TEXT NOT NULL,
  manifest_json TEXT NOT NULL,
  data_dir TEXT NOT NULL,
  log_dir TEXT NOT NULL,
  run_dir TEXT NOT NULL,
  stdout_path TEXT NOT NULL,
  stderr_path TEXT NOT NULL,
  runtime_url TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_factory_jobs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  prompt TEXT NOT NULL,
  provider TEXT NOT NULL,
  target TEXT NOT NULL,
  agent_session_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  validation_error TEXT NOT NULL,
  draft_dir TEXT NOT NULL,
  manifest_json TEXT NOT NULL,
  versions_dir TEXT NOT NULL,
  active_version_id TEXT NOT NULL,
  published_versions_json TEXT NOT NULL,
  current_installation_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_factory_job_logs (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL,
  sequence INTEGER NOT NULL,
  level TEXT NOT NULL,
  message TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS terminals (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  cwd TEXT NOT NULL,
  status TEXT NOT NULL,
  columns INTEGER NOT NULL,
  rows INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  closed_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS terminal_entries (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL,
  sequence INTEGER NOT NULL,
  direction TEXT NOT NULL,
  data TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS managed_credentials (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  label TEXT NOT NULL,
  status TEXT NOT NULL,
  metadata_json TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS event_cursors (
  consumer_id TEXT PRIMARY KEY,
  cursor TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_agent_sessions_workspace ON agent_sessions (workspace_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_agent_messages_session_version ON agent_messages (workspace_id, session_id, version);
CREATE INDEX IF NOT EXISTS idx_agent_tool_calls_message ON agent_tool_calls (workspace_id, session_id, message_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_agent_approvals_session_status ON agent_approvals (workspace_id, session_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_agent_interactive_requests_session_status ON agent_interactive_requests (workspace_id, session_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_agent_generated_files_message ON agent_generated_files (workspace_id, session_id, message_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_tasks_workspace_status ON tasks (workspace_id, status, updated_at);
CREATE INDEX IF NOT EXISTS idx_task_runs_task_updated ON task_runs (task_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_task_run_logs_run_sequence ON task_run_logs (run_id, sequence);
CREATE INDEX IF NOT EXISTS idx_app_installations_workspace ON app_installations (workspace_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_app_factory_job_logs_job_sequence ON app_factory_job_logs (job_id, sequence);
CREATE INDEX IF NOT EXISTS idx_terminal_entries_session_sequence ON terminal_entries (session_id, sequence);
`

const appFactoryAgentSessionSQL = `
ALTER TABLE app_factory_jobs ADD COLUMN agent_session_id TEXT NOT NULL DEFAULT '';
`

const agentSessionFailureReasonSQL = `
ALTER TABLE agent_sessions ADD COLUMN status_reason TEXT NOT NULL DEFAULT '';
`

const agentRequestMessageLinksSQL = `
ALTER TABLE agent_approvals ADD COLUMN message_id TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_interactive_requests ADD COLUMN message_id TEXT NOT NULL DEFAULT '';
`

const agentToolTerminalLinksSQL = `
ALTER TABLE agent_tool_calls ADD COLUMN terminal_id TEXT NOT NULL DEFAULT '';
`

const taskRunAgentMessageLinksSQL = `
ALTER TABLE task_runs ADD COLUMN agent_message_id TEXT NOT NULL DEFAULT '';
ALTER TABLE task_runs ADD COLUMN agent_message_version INTEGER NOT NULL DEFAULT 0;
`
