package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/mavry/mavry/daemon/internal/agent"
	_ "modernc.org/sqlite"
)

func TestOpenAppliesMigrationsAndReturnsAgentStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mavry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	defer db.Close()

	var tableName string
	if err := db.SQL.QueryRow("SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'agent_sessions'").Scan(&tableName); err != nil {
		t.Fatalf("query agent_sessions table: %v", err)
	}
	if tableName != "agent_sessions" {
		t.Fatalf("table name = %q, want agent_sessions", tableName)
	}

	session := agent.Session{ID: "agent_session_1", WorkspaceID: "workspace_1", Provider: "generic", Target: "shell", Status: "active"}
	if err := db.Agent.SaveSession(session); err != nil {
		t.Fatalf("save session: %v", err)
	}
	got, ok, err := db.Agent.GetSession(session.ID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if !ok || got.ID != session.ID {
		t.Fatalf("session = %#v, ok = %v", got, ok)
	}
}

func TestSQLMigrationDBReadsEmptyVersionListBeforeSchemaExists(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open memory sqlite: %v", err)
	}
	defer db.Close()

	versions, err := NewMigrationDB(db).AppliedMigrationVersions(t.Context())
	if err != nil {
		t.Fatalf("read migration versions: %v", err)
	}
	if len(versions) != 0 {
		t.Fatalf("versions = %#v, want none", versions)
	}
}
