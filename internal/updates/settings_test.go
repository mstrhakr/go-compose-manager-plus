package updates

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func TestSettingsDefaultsPersistAndRejectStaleSaves(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "state")
	database, err := auth.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	store := NewSettingsStore(database.SQL)
	initial, err := store.Settings(ctx)
	if err != nil || !initial.Enabled || initial.Interval != 6*time.Hour {
		t.Fatalf("new installation defaults = %+v, %v", initial, err)
	}
	invalid := initial
	invalid.Interval = 0
	if err := store.Save(ctx, invalid); err == nil {
		t.Fatal("zero interval accepted")
	}
	changed := initial
	changed.Enabled = false
	changed.Interval = 3 * time.Hour
	if err := store.Save(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, initial); !errors.Is(err, ErrStaleSettings) {
		t.Fatalf("stale save = %v", err)
	}
	if err := database.SQL.Close(); err != nil {
		t.Fatal(err)
	}
	database, err = auth.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.SQL.Close() })
	saved, err := NewSettingsStore(database.SQL).Settings(ctx)
	if err != nil || saved.Enabled || saved.Interval != changed.Interval || saved.Revision != initial.Revision+1 {
		t.Fatalf("reopened settings = %+v, %v", saved, err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DELETE FROM image_check_settings WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := NewSettingsStore(database.SQL).Save(ctx, saved); err == nil || errors.Is(err, ErrStaleSettings) {
		t.Fatalf("missing settings row must be reported as a storage error, got %v", err)
	}
}

func TestSettingsUpgradePreservesExistingApplicationState(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "state")
	database, err := auth.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `INSERT INTO discovery_settings VALUES (1, '/projects', 5)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE action_confirmations`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE update_result_views`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE update_overview`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE update_preparation_results`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE image_check_observations`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DROP TABLE image_check_settings`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `ALTER TABLE action_jobs DROP COLUMN update_result_evicted`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `ALTER TABLE action_jobs DROP COLUMN failure_reason`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version >= 10`); err != nil {
		t.Fatal(err)
	}
	if err := database.SQL.Close(); err != nil {
		t.Fatal(err)
	}
	database, err = auth.OpenDatabase(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.SQL.Close() })
	settings, err := NewSettingsStore(database.SQL).Settings(ctx)
	if err != nil || !settings.Enabled || settings.Interval != 6*time.Hour {
		t.Fatalf("upgrade defaults = %+v, %v", settings, err)
	}
	var root string
	var revision int
	if err := database.SQL.QueryRowContext(ctx, `SELECT root, revision FROM discovery_settings WHERE id = 1`).Scan(&root, &revision); err != nil || root != "/projects" || revision != 5 {
		t.Fatalf("existing discovery = %q revision %d, %v", root, revision, err)
	}
}
