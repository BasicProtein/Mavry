package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type MigrationDB interface {
	AppliedMigrationVersions(context.Context) ([]int, error)
	ExecMigration(context.Context, string, ...any) error
}

func ApplyPendingMigrations(ctx context.Context, db MigrationDB, migrations []Migration) ([]int, error) {
	appliedVersions, err := db.AppliedMigrationVersions(ctx)
	if err != nil {
		return nil, err
	}

	pending, err := pendingFrom(migrations, appliedVersions)
	if err != nil {
		return nil, err
	}

	applied := make([]int, 0, len(pending))
	for _, migration := range pending {
		statement := strings.TrimSpace(migration.SQL)
		if err := db.ExecMigration(ctx, statement); err != nil {
			if !isSkippableMigrationError(statement, err) {
				return applied, fmt.Errorf("apply migration %d: %w", migration.Version, err)
			}
		}
		if err := db.ExecMigration(ctx, recordMigrationSQL, migration.Version, migration.Name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return applied, fmt.Errorf("record migration %d: %w", migration.Version, err)
		}
		applied = append(applied, migration.Version)
	}

	return applied, nil
}

func isSkippableMigrationError(statement string, err error) bool {
	if err == nil {
		return false
	}
	normalizedStatement := strings.ToUpper(strings.TrimSpace(statement))
	if !strings.HasPrefix(normalizedStatement, "ALTER TABLE ") || !strings.Contains(normalizedStatement, " ADD COLUMN ") {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "duplicate column name")
}

func pendingFrom(migrations []Migration, appliedVersions []int) ([]Migration, error) {
	applied := map[int]bool{}
	for _, version := range appliedVersions {
		applied[version] = true
	}

	known := map[int]bool{}
	var pending []Migration
	for _, migration := range migrations {
		if known[migration.Version] {
			return nil, fmt.Errorf("duplicate migration version %d", migration.Version)
		}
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

	return pending, nil
}

const recordMigrationSQL = "INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)"
