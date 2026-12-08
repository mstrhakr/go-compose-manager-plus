package auth

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateV15PreservesUpdateEvidenceAndAllowsPartialState(t *testing.T) {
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
	for _, statement := range []string{
		`CREATE TABLE users (id TEXT PRIMARY KEY NOT NULL)`,
		`CREATE TABLE action_snapshots (id TEXT PRIMARY KEY NOT NULL)`,
		`CREATE TABLE action_jobs (
			id TEXT PRIMARY KEY NOT NULL,
			user_id TEXT REFERENCES users(id),
			path TEXT NOT NULL,
			root TEXT NOT NULL,
			engine_id TEXT NOT NULL,
			project_name TEXT NOT NULL,
			action TEXT NOT NULL CHECK (action IN ('up', 'down', 'update', 'check')),
			options BLOB NOT NULL,
			snapshot_id TEXT REFERENCES action_snapshots(id),
			state TEXT NOT NULL CHECK (state IN ('pending', 'running', 'succeeded', 'failed', 'canceled', 'unknown')),
			queue_position INTEGER NOT NULL CHECK (queue_position > 0),
			created_at_ns INTEGER NOT NULL,
			completed_at_ns INTEGER,
			confirmation_expires_at_ns INTEGER NOT NULL DEFAULT 0 CHECK (confirmation_expires_at_ns >= 0),
			failure_reason TEXT NOT NULL DEFAULT '' CHECK (failure_reason IN ('', 'check_inputs_unavailable')),
			CHECK ((action = 'check' AND snapshot_id IS NULL)
				OR (action != 'check' AND user_id IS NOT NULL AND snapshot_id IS NOT NULL))
		)`,
		`CREATE INDEX action_jobs_pending ON action_jobs(state, queue_position)`,
		`CREATE INDEX action_jobs_folder ON action_jobs(path, state)`,
		`CREATE INDEX action_jobs_runtime ON action_jobs(engine_id, project_name, state)`,
		`CREATE TABLE image_check_observations (
			job_id TEXT PRIMARY KEY NOT NULL REFERENCES action_jobs(id) ON DELETE RESTRICT,
			checked_at_ns INTEGER NOT NULL, payload BLOB NOT NULL
		)`,
		`CREATE TABLE update_preparation_results (
			job_id TEXT PRIMARY KEY NOT NULL REFERENCES action_jobs(id) ON DELETE RESTRICT,
			payload BLOB NOT NULL
		)`,
		`INSERT INTO users VALUES ('user')`,
		`INSERT INTO action_snapshots VALUES ('snapshot')`,
		`INSERT INTO action_jobs VALUES ('job', 'user', '/project', '/root', 'engine', 'stack',
			'update', X'7B7D', 'snapshot', 'succeeded', 1, 1, 2, 0, '')`,
		`INSERT INTO image_check_observations VALUES ('job', 1, X'7B7D')`,
		`INSERT INTO update_preparation_results VALUES ('job', X'7B7D')`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			_ = tx.Rollback()
			t.Fatalf("create version-14 fixture: %v\n%s", err, statement)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV15(ctx, tx); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var checked, prepared int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM image_check_observations WHERE job_id = 'job'`).Scan(&checked); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM update_preparation_results WHERE job_id = 'job'`).Scan(&prepared); err != nil {
		t.Fatal(err)
	}
	if checked != 1 || prepared != 1 {
		t.Fatalf("migration lost child evidence: observations=%d preparation=%d", checked, prepared)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO action_jobs VALUES ('partial', 'user', '/project', '/root',
		'engine', 'stack', 'update', X'7B7D', 'snapshot', 'partial', 2, 3, 4, 0, '')`); err != nil {
		t.Fatalf("partial terminal state rejected: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO action_jobs VALUES ('bad-partial', 'user', '/project', '/root',
		'engine', 'stack', 'up', X'7B7D', 'snapshot', 'partial', 3, 4, 5, 0, '')`); err == nil {
		t.Fatal("partial outcome was accepted for a non-Update action")
	}
	var violations int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil || violations != 0 {
		t.Fatalf("foreign keys after migration: violations=%d err=%v", violations, err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV16(ctx, tx); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var evicted int
	if err := db.QueryRowContext(ctx, `SELECT update_result_evicted FROM action_jobs WHERE id = 'job'`).Scan(&evicted); err != nil || evicted != 0 {
		t.Fatalf("migration changed existing result marker: marker=%d err=%v", evicted, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM update_preparation_results WHERE job_id = 'job'`).Scan(&prepared); err != nil || prepared != 1 {
		t.Fatalf("migration lost Update evidence: count=%d err=%v", prepared, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE action_jobs SET update_result_evicted = 2 WHERE id = 'job'`); err == nil {
		t.Fatal("invalid eviction marker accepted")
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV17(ctx, tx); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO action_confirmations
		VALUES ('confirmation', 'user', 1, '/project', '/root', 'engine', 'update',
			X'7B7D', 'fingerprint', X'01', 'stack', 100)`); err != nil {
		t.Fatalf("valid Update confirmation rejected: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO action_confirmations
		VALUES ('invalid-action', 'user', 1, '/project', '/root', 'engine', 'up',
			X'7B7D', 'fingerprint', X'01', 'stack', 100)`); err == nil {
		t.Fatal("non-Update confirmation accepted")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO action_confirmations
		VALUES ('invalid-user', 'missing', 1, '/project', '/root', 'engine', 'update',
			X'7B7D', 'fingerprint', X'01', 'stack', 100)`); err == nil {
		t.Fatal("confirmation for a missing user accepted")
	}
}

func TestOpenDatabaseMigratesV6ActionStateWithoutChangingExistingData(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range []func(context.Context, *sql.Tx) error{migrateV1, migrateV2, migrateV3, migrateV4, migrateV5, migrateV6} {
		if err := migration(ctx, tx); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (?)`, i+1); err != nil {
			t.Fatal(err)
		}
	}
	for _, statement := range []string{
		`UPDATE app_state SET value = '1' WHERE key = 'bootstrap_complete'`,
		`INSERT INTO users VALUES ('fixture-user', 'admin', 'fixture-hash', 0, 3, 123)`,
		`INSERT INTO discovery_settings VALUES (1, '/fixture/root', 7)`,
		`INSERT INTO discovered_projects VALUES ('/fixture/root/project', '/fixture/root', 1, 1, '')`,
		`INSERT INTO sessions VALUES ('fixture-session', X'01', 500, 1000, 0)`,
		`UPDATE log_settings SET storage_limit_bytes = 123456 WHERE id = 1`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	database, err := OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer database.SQL.Close()
	user, err := database.UserByID(ctx, "fixture-user")
	if err != nil || user.PasswordHash != "fixture-hash" || user.AuthVersion != 3 || user.MustChange {
		t.Fatalf("action migration changed existing authentication: %v", err)
	}
	var revision, deadline, budget, active int
	if err := database.SQL.QueryRowContext(ctx, `SELECT revision FROM discovery_settings WHERE root = '/fixture/root'`).Scan(&revision); err != nil || revision != 7 {
		t.Fatalf("action migration changed discovery settings: %v", err)
	}
	if err := database.SQL.QueryRowContext(ctx, `SELECT active FROM discovered_projects WHERE path = '/fixture/root/project'`).Scan(&active); err != nil || active != 1 {
		t.Fatalf("action migration changed activation: %v", err)
	}
	if err := database.SQL.QueryRowContext(ctx, `SELECT deadline_unix FROM sessions WHERE token = 'fixture-session'`).Scan(&deadline); err != nil || deadline != 1000 {
		t.Fatalf("action migration changed sessions: %v", err)
	}
	if err := database.SQL.QueryRowContext(ctx, `SELECT storage_limit_bytes FROM log_settings WHERE id = 1`).Scan(&budget); err != nil || budget != 123456 {
		t.Fatalf("action migration changed observability settings: %v", err)
	}
	if _, err := database.SQL.ExecContext(ctx, `INSERT INTO action_project_policy(path, placement, pending_limit)
		VALUES ('/fixture/root/project', 'top', 2)`); err != nil {
		t.Fatalf("new action policy cannot reference the retained project: %v", err)
	}
}
