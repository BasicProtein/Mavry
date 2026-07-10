package sqlite

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestApplyPendingMigrationsExecutesSQLAndRecordsVersion(t *testing.T) {
	db := &recordingMigrationDB{}
	applied, err := ApplyPendingMigrations(context.Background(), db, []Migration{
		{Version: 1, Name: "first", SQL: "CREATE TABLE IF NOT EXISTS one (id TEXT);"},
		{Version: 2, Name: "second", SQL: "CREATE TABLE IF NOT EXISTS two (id TEXT);"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(applied, []int{1, 2}) {
		t.Fatalf("applied = %#v, want [1 2]", applied)
	}
	if !reflect.DeepEqual(db.executed, []string{
		"CREATE TABLE IF NOT EXISTS one (id TEXT);",
		"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
		"CREATE TABLE IF NOT EXISTS two (id TEXT);",
		"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
	}) {
		t.Fatalf("executed = %#v", db.executed)
	}
	if !reflect.DeepEqual(db.recordedVersions, []int{1, 2}) {
		t.Fatalf("recorded versions = %#v, want [1 2]", db.recordedVersions)
	}
}

func TestApplyPendingMigrationsSkipsAlreadyAppliedVersions(t *testing.T) {
	db := &recordingMigrationDB{knownVersions: []int{1}}
	applied, err := ApplyPendingMigrations(context.Background(), db, []Migration{
		{Version: 1, Name: "first", SQL: "CREATE TABLE IF NOT EXISTS one (id TEXT);"},
		{Version: 2, Name: "second", SQL: "CREATE TABLE IF NOT EXISTS two (id TEXT);"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(applied, []int{2}) {
		t.Fatalf("applied = %#v, want [2]", applied)
	}
	if !reflect.DeepEqual(db.recordedVersions, []int{2}) {
		t.Fatalf("recorded versions = %#v, want [2]", db.recordedVersions)
	}
}

func TestApplyPendingMigrationsStopsAfterSQLFailure(t *testing.T) {
	db := &recordingMigrationDB{failOnExec: "CREATE TABLE IF NOT EXISTS one"}
	_, err := ApplyPendingMigrations(context.Background(), db, []Migration{
		{Version: 1, Name: "first", SQL: "CREATE TABLE IF NOT EXISTS one (id TEXT);"},
		{Version: 2, Name: "second", SQL: "CREATE TABLE IF NOT EXISTS two (id TEXT);"},
	})
	if err == nil {
		t.Fatal("expected migration failure")
	}
	if len(db.recordedVersions) != 0 {
		t.Fatalf("recorded versions = %#v, want none", db.recordedVersions)
	}
}

func TestApplyPendingMigrationsRecordsSkippedDuplicateColumn(t *testing.T) {
	db := &recordingMigrationDB{
		failOnExec: "ALTER TABLE app_factory_jobs ADD COLUMN agent_session_id",
		failWith:   errors.New("SQL logic error: duplicate column name: agent_session_id"),
	}
	applied, err := ApplyPendingMigrations(context.Background(), db, []Migration{
		{Version: 2, Name: "app factory agent session link", SQL: "ALTER TABLE app_factory_jobs ADD COLUMN agent_session_id TEXT NOT NULL DEFAULT '';"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(applied, []int{2}) {
		t.Fatalf("applied = %#v, want [2]", applied)
	}
	if !reflect.DeepEqual(db.recordedVersions, []int{2}) {
		t.Fatalf("recorded versions = %#v, want [2]", db.recordedVersions)
	}
}

type recordingMigrationDB struct {
	knownVersions    []int
	executed         []string
	recordedVersions []int
	failOnExec       string
	failWith         error
}

func (db *recordingMigrationDB) AppliedMigrationVersions(context.Context) ([]int, error) {
	return append([]int(nil), db.knownVersions...), nil
}

func (db *recordingMigrationDB) ExecMigration(ctx context.Context, sql string, args ...any) error {
	if db.failOnExec != "" && len(sql) >= len(db.failOnExec) && sql[:len(db.failOnExec)] == db.failOnExec {
		if db.failWith != nil {
			return db.failWith
		}
		return errors.New("exec failed")
	}
	db.executed = append(db.executed, sql)
	if sql == "INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)" {
		db.recordedVersions = append(db.recordedVersions, args[0].(int))
		db.knownVersions = append(db.knownVersions, args[0].(int))
	}
	_ = ctx
	return nil
}
