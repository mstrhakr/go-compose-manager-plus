package auth

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateV18TracksRunningUpdatesWithoutInventingHistoricalOrder(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "migration.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`CREATE TABLE action_jobs(id TEXT PRIMARY KEY, path TEXT, action TEXT, state TEXT)`,
		`INSERT INTO action_jobs VALUES
			('running', '/projects/one', 'update', 'running'),
			('finished', '/projects/one', 'update', 'failed'),
			('queued', '/projects/one', 'update', 'pending'),
			('check', '/projects/two', 'check', 'running')`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateV18(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var job string
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), MIN(job_id) FROM update_overview`).Scan(&count, &job); err != nil ||
		count != 1 || job != "running" {
		t.Fatalf("migration invented start history: count=%d job=%q, %v", count, job, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_jobs WHERE id = 'running'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM update_overview`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted job retained orphaned Overview state: %d, %v", count, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
