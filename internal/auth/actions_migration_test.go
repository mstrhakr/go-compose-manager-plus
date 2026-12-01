package auth

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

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
