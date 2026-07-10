package sqlite

import (
	"strings"
	"testing"
)

func TestMigrationsCoverDurableCoreTables(t *testing.T) {
	sql := joinMigrationSQL(Migrations())

	for _, table := range []string{
		"workspaces",
		"workspace_preferences",
		"workbench_snapshots",
		"agent_targets",
		"agent_sessions",
		"agent_messages",
		"agent_tool_calls",
		"agent_approvals",
		"agent_interactive_requests",
		"agent_generated_files",
		"tasks",
		"task_runs",
		"workspace_apps",
		"app_packages",
		"app_installations",
		"app_factory_jobs",
		"app_factory_job_logs",
		"terminals",
		"managed_credentials",
		"event_cursors",
	} {
		needle := "CREATE TABLE IF NOT EXISTS " + table
		if !strings.Contains(sql, needle) {
			t.Fatalf("migration SQL missing %s", table)
		}
	}
}

func TestAgentSessionsMigrationIncludesListManagementFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	for _, column := range []string{
		"pinned INTEGER NOT NULL",
		"status_reason TEXT NOT NULL",
	} {
		if !strings.Contains(sql, column) {
			t.Fatalf("agent session migration missing %s", column)
		}
	}
}

func TestAgentApprovalsMigrationIncludesDurableRequestFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	for _, column := range []string{
		"CREATE TABLE IF NOT EXISTS agent_approvals",
		"message_id TEXT NOT NULL",
		"kind TEXT NOT NULL",
		"summary TEXT NOT NULL",
		"resolved_at TEXT NOT NULL",
		"CREATE INDEX IF NOT EXISTS idx_agent_approvals_session_status",
	} {
		if !strings.Contains(sql, column) {
			t.Fatalf("agent approval migration missing %s", column)
		}
	}
}

func TestAgentInteractiveMigrationIncludesSessionStatusIndex(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	if !strings.Contains(tableSQL(t, sql, "agent_interactive_requests"), "message_id TEXT NOT NULL") {
		t.Fatal("agent interactive request migration missing message link")
	}
	if !strings.Contains(sql, "CREATE INDEX IF NOT EXISTS idx_agent_interactive_requests_session_status") {
		t.Fatal("agent interactive request migration missing session status index")
	}
}

func TestAgentActivityMigrationsIncludeMessageIndexes(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	for _, index := range []string{
		"CREATE INDEX IF NOT EXISTS idx_agent_tool_calls_message",
		"CREATE INDEX IF NOT EXISTS idx_agent_generated_files_message",
	} {
		if !strings.Contains(sql, index) {
			t.Fatalf("agent activity migration missing %s", index)
		}
	}
}

func TestAgentActivityMigrationsMatchDomainFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	for _, column := range []string{
		"message_id TEXT NOT NULL",
		"summary TEXT NOT NULL",
		"terminal_id TEXT NOT NULL",
	} {
		if !strings.Contains(sql, column) {
			t.Fatalf("agent activity migration missing %s", column)
		}
	}
	for _, oldColumn := range []string{
		"input_json TEXT NOT NULL",
		"output_json TEXT NOT NULL",
	} {
		if strings.Contains(sql, oldColumn) {
			t.Fatalf("agent activity migration still includes stale column %s", oldColumn)
		}
	}
}

func TestTerminalMigrationIncludesClosedTimestamp(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	if !strings.Contains(sql, "closed_at TEXT NOT NULL") {
		t.Fatal("terminal migration missing closed_at column")
	}
}

func TestAppInstallationMigrationMatchesDomainFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	appInstallationsSQL := tableSQL(t, sql, "app_installations")
	for _, column := range []string{
		"manifest_json TEXT NOT NULL",
		"stdout_path TEXT NOT NULL",
		"stderr_path TEXT NOT NULL",
		"created_at TEXT NOT NULL",
		"runtime_url TEXT NOT NULL",
	} {
		if !strings.Contains(appInstallationsSQL, column) {
			t.Fatalf("app installation migration missing %s", column)
		}
	}
	for _, staleColumn := range []string{
		"package_id TEXT NOT NULL",
		"name TEXT NOT NULL",
		"installed_at TEXT NOT NULL",
	} {
		if strings.Contains(appInstallationsSQL, staleColumn) {
			t.Fatalf("app installation migration still includes stale column %s", staleColumn)
		}
	}
}

func TestAppFactoryJobMigrationMatchesDomainFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	jobSQL := tableSQL(t, sql, "app_factory_jobs")
	for _, column := range []string{
		"provider TEXT NOT NULL",
		"target TEXT NOT NULL",
		"agent_session_id TEXT NOT NULL",
		"manifest_json TEXT NOT NULL",
		"versions_dir TEXT NOT NULL",
		"active_version_id TEXT NOT NULL",
		"published_versions_json TEXT NOT NULL",
		"current_installation_id TEXT NOT NULL",
		"validation_error TEXT NOT NULL",
	} {
		if !strings.Contains(jobSQL, column) {
			t.Fatalf("app factory job migration missing %s", column)
		}
	}
}

func TestAppFactoryJobLogMigrationMatchesDomainFields(t *testing.T) {
	sql := joinMigrationSQL(Migrations())
	logSQL := tableSQL(t, sql, "app_factory_job_logs")
	for _, column := range []string{
		"job_id TEXT NOT NULL",
		"sequence INTEGER NOT NULL",
		"level TEXT NOT NULL",
		"message TEXT NOT NULL",
		"created_at TEXT NOT NULL",
	} {
		if !strings.Contains(logSQL, column) {
			t.Fatalf("app factory job log migration missing %s", column)
		}
	}
	if !strings.Contains(sql, "CREATE INDEX IF NOT EXISTS idx_app_factory_job_logs_job_sequence") {
		t.Fatal("app factory job log migration missing sequence index")
	}
}

func TestMigrationsAreStableOrderedAndRepeatable(t *testing.T) {
	migrations := Migrations()
	if len(migrations) == 0 {
		t.Fatal("expected at least one migration")
	}

	previous := 0
	seen := map[int]bool{}
	for _, migration := range migrations {
		if migration.Version <= previous {
			t.Fatalf("migration versions must increase, got %d after %d", migration.Version, previous)
		}
		if seen[migration.Version] {
			t.Fatalf("duplicate migration version %d", migration.Version)
		}
		if strings.TrimSpace(migration.Name) == "" {
			t.Fatalf("migration %d must have a name", migration.Version)
		}
		if strings.TrimSpace(migration.SQL) == "" {
			t.Fatalf("migration %d must have SQL", migration.Version)
		}
		if strings.Contains(strings.ToUpper(migration.SQL), "DROP TABLE") {
			t.Fatalf("migration %d must not drop tables", migration.Version)
		}
		if migration.Version == 1 && !strings.Contains(migration.SQL, "IF NOT EXISTS") {
			t.Fatalf("migration %d must use repeatable create statements", migration.Version)
		}
		if migration.Version > 1 && !strings.Contains(strings.ToUpper(migration.SQL), "ALTER TABLE") {
			t.Fatalf("migration %d must be an incremental table migration", migration.Version)
		}
		previous = migration.Version
		seen[migration.Version] = true
	}
}

func TestPendingMigrationsSkipsAppliedVersions(t *testing.T) {
	pending, err := PendingMigrations([]int{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending count = %d, want 0", len(pending))
	}
}

func TestPendingMigrationsIncludesUnappliedIncrementalVersions(t *testing.T) {
	pending, err := PendingMigrations([]int{1})
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 4 || pending[0].Version != 2 || pending[1].Version != 3 || pending[2].Version != 4 || pending[3].Version != 5 {
		t.Fatalf("pending = %#v, want migrations 2, 3, 4, and 5", pending)
	}
}

func TestPendingMigrationsRejectsUnknownAppliedVersions(t *testing.T) {
	_, err := PendingMigrations([]int{999})
	if err == nil {
		t.Fatal("expected unknown applied version to fail")
	}
}

func joinMigrationSQL(migrations []Migration) string {
	var builder strings.Builder
	for _, migration := range migrations {
		builder.WriteString(migration.SQL)
		builder.WriteString("\n")
	}
	return builder.String()
}

func tableSQL(t *testing.T, sql string, table string) string {
	t.Helper()
	startNeedle := "CREATE TABLE IF NOT EXISTS " + table
	start := strings.Index(sql, startNeedle)
	if start < 0 {
		t.Fatalf("missing table %s", table)
	}
	rest := sql[start:]
	end := strings.Index(rest, ");")
	if end < 0 {
		t.Fatalf("missing end of table %s", table)
	}
	return rest[:end]
}
