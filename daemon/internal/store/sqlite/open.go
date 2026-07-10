package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	_ "modernc.org/sqlite"
)

type DB struct {
	SQL        *sql.DB
	Agent      *AgentStore
	Workspace  *WorkspaceStore
	Workbench  *WorkbenchStore
	Tasks      *TaskStore
	Terminals  *TerminalStore
	Apps       *AppStore
	AppFactory *AppFactoryStore
}

func Open(path string) (*DB, error) {
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)

	store := &DB{
		SQL:        sqlDB,
		Agent:      NewAgentStore(sqlDB),
		Workspace:  NewWorkspaceStore(sqlDB),
		Workbench:  NewWorkbenchStore(sqlDB),
		Tasks:      NewTaskStore(sqlDB),
		Terminals:  NewTerminalStore(sqlDB),
		Apps:       NewAppStore(sqlDB),
		AppFactory: NewAppFactoryStore(sqlDB),
	}
	if _, err := ApplyPendingMigrations(context.Background(), NewMigrationDB(sqlDB), Migrations()); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return store, nil
}

func (db *DB) Close() error {
	if db == nil || db.SQL == nil {
		return nil
	}
	return db.SQL.Close()
}

type SQLMigrationDB struct {
	db *sql.DB
}

func NewMigrationDB(db *sql.DB) *SQLMigrationDB {
	return &SQLMigrationDB{db: db}
}

func (db *SQLMigrationDB) AppliedMigrationVersions(ctx context.Context) ([]int, error) {
	rows, err := db.db.QueryContext(ctx, "SELECT version FROM schema_migrations ORDER BY version ASC")
	if err != nil {
		if isMissingSchemaMigrations(err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	var versions []int
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return versions, nil
}

func (db *SQLMigrationDB) ExecMigration(ctx context.Context, statement string, args ...any) error {
	_, err := db.db.ExecContext(ctx, statement, args...)
	return err
}

func isMissingSchemaMigrations(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "no such table") && strings.Contains(text, "schema_migrations")
}
