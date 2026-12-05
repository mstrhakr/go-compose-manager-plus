package auth

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenDatabaseMigratesV7AndV8ActionState(t *testing.T) {
	for _, version := range []string{"v7", "v8", "v10"} {
		t.Run(version, func(t *testing.T) {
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
			for i, migration := range []func(context.Context, *sql.Tx) error{migrateV1, migrateV2, migrateV3, migrateV4, migrateV5, migrateV6, migrateV7} {
				if err := migration(ctx, tx); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (?)`, i+1); err != nil {
					t.Fatal(err)
				}
			}
			for _, statement := range []string{
				`UPDATE app_state SET value = '1' WHERE key = 'bootstrap_complete'`,
				`INSERT INTO users VALUES ('user', 'admin', 'fixture-hash', 0, 1, 123)`,
				`INSERT INTO action_snapshots VALUES ('snapshot', 'fingerprint', X'01')`,
				`INSERT INTO action_jobs VALUES ('failed', 'user', '/root/a', '/root', 'engine', 'project', 'up', X'7b7d', 'snapshot', 'failed', 1, 10, 20)`,
				`INSERT INTO action_jobs VALUES ('unknown', 'user', '/root/b', '/root', 'engine', 'other', 'down', X'7b7d', 'snapshot', 'unknown', 2, 11, NULL)`,
				`INSERT INTO action_jobs VALUES ('pending', 'user', '/root/c', '/root', 'engine', 'third', 'up', X'7b7d', 'snapshot', 'pending', 3, 12, NULL)`,
			} {
				if _, err := tx.ExecContext(ctx, statement); err != nil {
					t.Fatal(err)
				}
			}
			if version == "v8" || version == "v10" {
				if err := migrateV8(ctx, tx); err != nil {
					t.Fatal(err)
				}
				if version == "v10" {
					for _, statement := range []string{
						`ALTER TABLE action_jobs ADD COLUMN confirmation_expires_at_ns INTEGER NOT NULL DEFAULT 0 CHECK (confirmation_expires_at_ns >= 0)`,
						`UPDATE action_jobs SET confirmation_expires_at_ns = 123456 WHERE id = 'pending'`,
						`INSERT INTO schema_migrations VALUES (9)`,
						`CREATE TABLE image_check_settings (id INTEGER PRIMARY KEY, enabled INTEGER NOT NULL, interval_ns INTEGER NOT NULL, revision INTEGER NOT NULL)`,
						`INSERT INTO image_check_settings VALUES (1, 0, 123, 4)`,
						`INSERT INTO schema_migrations VALUES (10)`,
					} {
						if _, err := tx.ExecContext(ctx, statement); err != nil {
							t.Fatal(err)
						}
					}
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (8)`); err != nil {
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
			var count int
			if err := database.SQL.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_pauses
		WHERE (job_id = 'failed' AND path = '/root/a' AND reason = 'failed')
		OR (job_id = 'unknown' AND path = '/root/b' AND reason = 'unknown')`).Scan(&count); err != nil || count != 2 {
				t.Fatalf("migrated pauses = %d, error = %v", count, err)
			}
			if err := database.SQL.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs`).Scan(&count); err != nil || count != 3 {
				t.Fatalf("retained jobs = %d, error = %v", count, err)
			}
			if err := database.SQL.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_pauses`).Scan(&count); err != nil || count != 2 {
				t.Fatalf("unexpected pauses = %d, error = %v", count, err)
			}
			expectedLegacy := 3
			if version == "v10" {
				expectedLegacy = 2
			}
			if err := database.SQL.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE confirmation_expires_at_ns = 0`).Scan(&count); err != nil || count != expectedLegacy {
				t.Fatalf("prior jobs were changed or lost their explicit legacy deadline: %d, %v", count, err)
			}
			if version == "v10" {
				var deadline int
				if err := database.SQL.QueryRowContext(ctx, `SELECT confirmation_expires_at_ns FROM action_jobs WHERE id = 'pending'`).Scan(&deadline); err != nil || deadline != 123456 {
					t.Fatalf("confirmation deadline changed: %d, %v", deadline, err)
				}
				var enabled, interval, revision int
				if err := database.SQL.QueryRowContext(ctx, `SELECT enabled, interval_ns, revision FROM image_check_settings WHERE id = 1`).Scan(&enabled, &interval, &revision); err != nil || enabled != 0 || interval != 123 || revision != 4 {
					t.Fatalf("image settings changed during migration: enabled=%d interval=%d revision=%d error=%v", enabled, interval, revision, err)
				}
				if _, err := database.SQL.ExecContext(ctx, `INSERT INTO action_jobs
					(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
					VALUES ('bad-mutation', NULL, '/root/a', '/root', 'engine', 'project', 'up', X'7b7d', NULL, 'pending', 4, 10)`); err == nil {
					t.Fatal("mutation admitted without user or snapshot")
				}
			}
		})
	}
}
