package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

type fixture struct {
	ctx   context.Context
	dir   string
	root  string
	path  string
	db    *auth.Database
	store *Store
	user  auth.User
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{ctx: context.Background(), dir: t.TempDir()}
	f.root = filepath.Join(f.dir, "root")
	if err := os.Mkdir(f.root, 0o700); err != nil {
		t.Fatal(err)
	}
	var err error
	f.db, err = auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.SQL.Close() })
	f.user, err = f.db.ProvisionInitialAdmin(f.ctx, "admin", "fixture-hash")
	if err != nil {
		t.Fatal(err)
	}
	f.user.AuthVersion, err = f.db.ChangePassword(f.ctx, f.user.ID, f.user.AuthVersion, "changed-fixture-hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO discovery_settings VALUES (1, ?, 1)`, f.root); err != nil {
		t.Fatal(err)
	}
	f.store = openTestStore(t, f.db.SQL)
	f.path = f.addProject(t, "one", "example")
	return f
}

func openTestStore(t *testing.T, application *sql.DB) *Store {
	t.Helper()
	store, err := OpenStore(t.Context(), application)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func TestActionStoreUsesFullDurabilityAcrossConnections(t *testing.T) {
	f := newFixture(t)
	f.store.db.SetMaxIdleConns(0)
	for range 2 {
		var synchronous int
		if err := f.store.db.QueryRowContext(f.ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil || synchronous != 2 {
			t.Fatalf("authoritative connection durability = %d, want FULL: %v", synchronous, err)
		}
	}
	var applicationSynchronous int
	if err := f.db.SQL.QueryRowContext(f.ctx, `PRAGMA synchronous`).Scan(&applicationSynchronous); err != nil || applicationSynchronous != 1 {
		t.Fatalf("ordinary application connection settings changed: %d, %v", applicationSynchronous, err)
	}
}

func (f *fixture) addProject(t *testing.T, folder, name string) string {
	t.Helper()
	path := filepath.Join(f.root, folder)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "compose.yaml"), []byte("name: "+name+"\nservices:\n  web:\n    image: example:one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO discovered_projects VALUES (?, ?, 1, 1, '')`, path, f.root); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *fixture) prepare(t *testing.T, path string, action Action) *Confirmation {
	t.Helper()
	c, err := f.store.Prepare(f.ctx, Request{
		UserID: f.user.ID, AuthVersion: f.user.AuthVersion,
		Path: path, EngineID: "fixture-engine", Action: action,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fixture) confirm(t *testing.T, c *Confirmation, replaceID string) Admission {
	t.Helper()
	admission, err := f.store.Confirm(f.ctx, c, replaceID)
	if err != nil {
		t.Fatal(err)
	}
	return admission
}

func TestConfirmationTracksDefaultPlatformAndRestoresLegacySnapshots(t *testing.T) {
	f := newFixture(t)
	env := filepath.Join(f.path, ".env")
	if err := os.WriteFile(env, []byte("DOCKER_DEFAULT_PLATFORM=linux/amd64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	confirmation := f.prepare(t, f.path, Update)
	if err := os.WriteFile(env, []byte("DOCKER_DEFAULT_PLATFORM=linux/arm64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := f.store.Confirm(f.ctx, confirmation, "")
	var changed *ConfigurationChangedError
	if !errors.As(err, &changed) {
		t.Fatalf("default platform change did not require reconfirmation: %v", err)
	}
	admission := f.confirm(t, changed.Confirmation, "")
	if err := os.WriteFile(env, []byte("DOCKER_DEFAULT_PLATFORM=linux/amd64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	project, err := f.store.Configuration(f.ctx, admission.Job.ID)
	if err != nil || project.Environment["DOCKER_DEFAULT_PLATFORM"] != "linux/arm64" {
		t.Fatalf("accepted snapshot did not retain confirmed platform: %v", err)
	}
	legacy := *project
	legacy.Environment = nil
	legacyFingerprint, err := discovery.ConfigurationFingerprint(&legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_snapshots SET fingerprint = ?
		WHERE id = (SELECT snapshot_id FROM action_jobs WHERE id = ?)`, legacyFingerprint, admission.Job.ID); err != nil {
		t.Fatal(err)
	}
	restored, err := f.store.Configuration(f.ctx, admission.Job.ID)
	if err != nil || restored.Environment["DOCKER_DEFAULT_PLATFORM"] != "linux/arm64" {
		t.Fatalf("legacy accepted snapshot could not be restored: %v", err)
	}
}

func TestConfirmationCapturesInactiveServiceInputs(t *testing.T) {
	f := newFixture(t)
	compose := "name: example\nservices:\n  web:\n    image: example:one\n  worker:\n    image: worker:one\n    profiles: [extra]\n    env_file: worker.env\n    label_file: worker.labels\n"
	for name, content := range map[string]string{
		"compose.yaml": compose, "worker.env": "MODE=one\n", "worker.labels": "example.role=worker\n",
	} {
		if err := os.WriteFile(filepath.Join(f.path, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := f.prepare(t, f.path, Update)
	if err := os.WriteFile(filepath.Join(f.path, "worker.env"), []byte("MODE=two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := f.store.Confirm(f.ctx, c, "")
	var changed *ConfigurationChangedError
	if !errors.As(err, &changed) {
		t.Fatalf("inactive environment edit did not require reconfirmation: %v", err)
	}
	admission := f.confirm(t, changed.Confirmation, "")
	for _, name := range []string{"worker.env", "worker.labels"} {
		if err := os.Remove(filepath.Join(f.path, name)); err != nil {
			t.Fatal(err)
		}
	}
	project, err := f.store.Configuration(f.ctx, admission.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	worker := project.DisabledServices["worker"]
	if len(project.Services) != 1 || len(project.DisabledServices) != 1 ||
		worker.Environment["MODE"] == nil || *worker.Environment["MODE"] != "two" ||
		worker.Labels["example.role"] != "worker" {
		t.Fatal("snapshot lost inactive inputs or changed profile selection")
	}
	if name, err := discovery.ResolveProjectName(f.ctx, f.root, f.path); err != nil || name != "example" {
		t.Fatalf("ordinary discovery unexpectedly requires inactive inputs: %q, %v", name, err)
	}
	if _, err := f.store.Prepare(f.ctx, Request{UserID: f.user.ID, AuthVersion: f.user.AuthVersion,
		Path: f.path, EngineID: "fixture-engine", Action: Update}); err == nil {
		t.Fatal("new action capture accepted missing inactive inputs")
	}
}

func TestConfirmationLoopFreezesOptionsAndPersistsSnapshot(t *testing.T) {
	f := newFixture(t)
	c := f.prepare(t, f.path, Up)
	deadline := c.expiresAt
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Defaults = Options{ForceRecreate: true, Wait: true}
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"two", "three"} {
		if err := os.WriteFile(filepath.Join(f.path, "compose.override.yaml"), []byte("services:\n  web:\n    image: example:"+tag+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := f.store.Confirm(f.ctx, c, "")
		var changed *ConfigurationChangedError
		if !errors.As(err, &changed) || !errors.Is(err, ErrConfigurationChanged) {
			t.Fatalf("changed confirmation error = %v", err)
		}
		c = changed.Confirmation
		if !c.expiresAt.Equal(deadline) {
			t.Fatal("configuration reconfirmation extended the confirmation lifetime")
		}
		pending, err := f.store.Pending(f.ctx)
		if err != nil || len(pending) != 0 {
			t.Fatalf("configuration difference admitted a job: count=%d error=%v", len(pending), err)
		}
	}
	if c.Options().ForceRecreate || c.Options().Wait {
		t.Fatal("reconfirmation replaced previously displayed effective options")
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.override.yaml"), []byte("services: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := f.store.Confirm(f.ctx, c, ""); err == nil || errors.Is(err, ErrConfigurationChanged) || result.Job.ID != "" {
		t.Fatal("resolution failure accepted a previous snapshot or claimed a configuration change")
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.override.yaml"), []byte("services:\n  web:\n    image: example:three\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	admission := f.confirm(t, c, "")
	if admission.Job.State != Pending || admission.Job.Options != (Options{}) {
		t.Fatal("acceptance lost pending state or confirmed options")
	}
	fresh := f.prepare(t, f.path, Up)
	if !fresh.Options().ForceRecreate || !fresh.Options().Wait {
		t.Fatal("new confirmation did not inherit updated defaults")
	}
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.path, "compose.override.yaml")); err != nil {
		t.Fatal(err)
	}
	repeated := f.confirm(t, c, "")
	if repeated.Job.ID != admission.Job.ID || repeated.PendingCount != 1 {
		t.Fatal("repeated confirmation redispatched an accepted action")
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SQL.Close(); err != nil {
		t.Fatal(err)
	}
	f.db, err = auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	f.store = openTestStore(t, f.db.SQL)
	job, err := f.store.Job(f.ctx, admission.Job.ID)
	if err != nil || job.Options != admission.Job.Options || job.State != Pending {
		t.Fatalf("reopened job lost confirmed state: %v", err)
	}
	project, err := f.store.Configuration(f.ctx, job.ID)
	if err != nil || project.Services["web"].Image != "example:three" {
		t.Fatalf("stored configuration was replaced or required source files: %v", err)
	}
	project.Name = "caller-mutation"
	again, err := f.store.Configuration(f.ctx, job.ID)
	if err != nil || again.Name != "example" {
		t.Fatal("caller mutation modified the saved snapshot")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_snapshots SET payload = X'7b7d' WHERE id = ?`, job.SnapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Configuration(f.ctx, job.ID); err == nil {
		t.Fatal("corrupt snapshot was accepted as executable configuration")
	}
}

func TestStoredUpdateConfirmationRefreshesAndIsConsumedByAdmission(t *testing.T) {
	f := newFixture(t)
	confirmation := f.prepare(t, f.path, Update)
	if err := f.store.SaveConfirmation(f.ctx, confirmation); err != nil {
		t.Fatal(err)
	}
	loaded, err := f.store.LoadConfirmation(f.ctx, confirmation.ID(), f.user.ID, f.user.AuthVersion)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Fingerprint() != confirmation.Fingerprint() || loaded.Options() != confirmation.Options() {
		t.Fatal("reloaded confirmation changed its reviewed configuration or options")
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.override.yaml"),
		[]byte("services:\n  web:\n    image: example:two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = f.store.Confirm(f.ctx, loaded, "")
	var changed *ConfigurationChangedError
	if !errors.As(err, &changed) || changed.Confirmation.ID() != loaded.ID() {
		t.Fatalf("configuration change did not refresh the stored confirmation: %v", err)
	}
	refreshed, err := f.store.LoadConfirmation(f.ctx, loaded.ID(), f.user.ID, f.user.AuthVersion)
	if err != nil || refreshed.Fingerprint() != changed.Confirmation.Fingerprint() {
		t.Fatalf("refreshed confirmation was not persisted: %v", err)
	}
	if _, err := f.store.Confirm(f.ctx, loaded, ""); !errors.Is(err, ErrConfirmationNotFound) {
		t.Fatalf("stale confirmation refreshed over the reviewed snapshot: %v", err)
	}
	override := filepath.Join(f.path, "compose.override.yaml")
	if err := os.Remove(override); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Confirm(f.ctx, loaded, ""); !errors.Is(err, ErrConfirmationNotFound) {
		t.Fatalf("stale confirmation admitted after configuration reverted: %v", err)
	}
	if _, err := f.store.Job(f.ctx, loaded.ID()); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stale confirmation unexpectedly created a job: %v", err)
	}
	if err := os.WriteFile(override, []byte("services:\n  web:\n    image: example:two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	admission, err := f.store.Confirm(f.ctx, refreshed, "")
	if err != nil || admission.Job.ID != refreshed.ID() {
		t.Fatalf("refreshed confirmation was not admitted: job=%q err=%v", admission.Job.ID, err)
	}
	if _, err := f.store.LoadConfirmation(f.ctx, refreshed.ID(), f.user.ID, f.user.AuthVersion); !errors.Is(err, ErrConfirmationNotFound) {
		t.Fatalf("accepted confirmation remained reusable: %v", err)
	}
	repeated, err := f.store.Confirm(f.ctx, refreshed, "")
	if err != nil || repeated.Job.ID != admission.Job.ID {
		t.Fatalf("accepted confirmation retry was not idempotent: job=%q err=%v", repeated.Job.ID, err)
	}
}

func TestStoredUpdateConfirmationBudgetCancellationAndExpiry(t *testing.T) {
	f := newFixture(t)
	first := f.prepare(t, f.path, Update)
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.SnapshotBudgetBytes = int64(len(first.payload))
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveConfirmation(f.ctx, first); err != nil {
		t.Fatal(err)
	}
	second := f.prepare(t, f.path, Update)
	if err := f.store.SaveConfirmation(f.ctx, second); !errors.Is(err, ErrSnapshotBudget) {
		t.Fatalf("confirmation snapshots did not share the storage budget: %v", err)
	}
	if err := f.store.CancelConfirmation(f.ctx, first.ID(), f.user.ID, f.user.AuthVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.LoadConfirmation(f.ctx, first.ID(), f.user.ID, f.user.AuthVersion); !errors.Is(err, ErrConfirmationNotFound) {
		t.Fatalf("canceled confirmation remained available: %v", err)
	}
	if err := f.store.SaveConfirmation(f.ctx, second); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_confirmations SET expires_at_ns = 1 WHERE id = ?`, second.ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.LoadConfirmation(f.ctx, second.ID(), f.user.ID, f.user.AuthVersion); !errors.Is(err, ErrConfirmationExpired) {
		t.Fatalf("expired confirmation was not rejected: %v", err)
	}
	expired, err := f.store.ExpireConfirmations(f.ctx, time.Now().UTC())
	if err != nil || expired != 1 {
		t.Fatalf("expired confirmation cleanup = %d, %v", expired, err)
	}
}

func TestAdmissionRechecksMembershipAndIdentityUnderWriterOwnership(t *testing.T) {
	tests := []struct {
		name     string
		mutation string
		want     error
	}{
		{"inactive", `UPDATE discovered_projects SET active = 0`, ErrProjectUnavailable},
		{"changed root", `UPDATE discovery_settings SET root = root || '-changed'`, ErrProjectUnavailable},
		{"required setup", `UPDATE users SET must_change_password = 1`, ErrActorUnavailable},
		{"changed credentials", `UPDATE users SET auth_version = auth_version + 1`, ErrActorUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			first := f.confirm(t, f.prepare(t, f.path, Up), "")
			replacement := f.prepare(t, f.path, Down)
			if _, err := f.db.SQL.ExecContext(f.ctx, test.mutation); err != nil {
				t.Fatal(err)
			}
			if _, err := f.store.admit(f.ctx, replacement, first.Job.ID); !errors.Is(err, test.want) {
				t.Fatalf("final admission error = %v, want %v", err, test.want)
			}
			job, err := f.store.Job(f.ctx, first.Job.ID)
			if err != nil || job.State != Pending {
				t.Fatalf("failed eligibility check discarded replacement target: %v", err)
			}
		})
	}
}

func TestReplacementIsAtomicAcrossBudgetAndStorageFailures(t *testing.T) {
	f := newFixture(t)
	first := f.confirm(t, f.prepare(t, f.path, Up), "")
	other := f.prepare(t, f.path, Down)
	if _, err := f.store.Confirm(f.ctx, other, ""); !errors.Is(err, ErrPendingLimit) {
		t.Fatalf("full manual slot error = %v", err)
	}
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.SnapshotBudgetBytes = 1
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Confirm(f.ctx, other, first.Job.ID); !errors.Is(err, ErrSnapshotBudget) {
		t.Fatalf("protected budget error = %v", err)
	}
	settings.SnapshotBudgetBytes = 64 << 20
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_fixture_job BEFORE INSERT ON action_jobs
		BEGIN SELECT RAISE(ABORT, 'fixture admission failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Confirm(f.ctx, other, first.Job.ID); err == nil {
		t.Fatal("failed job persistence reported acceptance")
	}
	job, err := f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Pending || job.CompletedAt != nil {
		t.Fatal("failed replacement canceled the existing job")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DROP TRIGGER reject_fixture_job`); err != nil {
		t.Fatal(err)
	}
	replaced := f.confirm(t, other, first.Job.ID)
	job, err = f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Canceled || job.CompletedAt == nil || replaced.PendingCount != 1 {
		t.Fatal("accepted replacement did not atomically cancel only the pending target")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'running' WHERE id = ?`, replaced.Job.ID); err != nil {
		t.Fatal(err)
	}
	next := f.prepare(t, f.path, Up)
	if _, err := f.store.Confirm(f.ctx, next, replaced.Job.ID); !errors.Is(err, ErrReplacementUnavailable) {
		t.Fatalf("running replacement target error = %v", err)
	}
	if f.confirm(t, next, "").PendingCount != 1 {
		t.Fatal("running job consumed a pending slot")
	}
}

func TestReplacementIDDoesNotCancelWhenPendingLimitHasRoom(t *testing.T) {
	f := newFixture(t)
	first := f.confirm(t, f.prepare(t, f.path, Up), "")
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.PendingLimit = 2
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}

	admission := f.confirm(t, f.prepare(t, f.path, Down), first.Job.ID)
	job, err := f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Pending || admission.PendingCount != 2 {
		t.Fatalf("unnecessary replacement changed the existing job: state=%q pending=%d err=%v",
			job.State, admission.PendingCount, err)
	}
}

func TestSameStackReplacementCanUseTheFinalGlobalQueueSlot(t *testing.T) {
	f := newFixture(t)
	first := f.confirm(t, f.prepare(t, f.path, Up), "")
	if _, err := f.db.SQL.ExecContext(f.ctx, `WITH RECURSIVE sequence(n) AS (
		VALUES(1) UNION ALL SELECT n + 1 FROM sequence WHERE n < ?
	) INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
		SELECT 'fixture-' || n, NULL, '/fixture/' || n, ?, 'engine', '', 'check',
			'{"ForceRecreate":false,"Wait":false,"Rebuild":false}', NULL, 'pending', n + 1, 1
		FROM sequence`, MaxPending-1, f.root); err != nil {
		t.Fatal(err)
	}
	replacement := f.prepare(t, f.path, Down)
	if _, err := f.store.Confirm(f.ctx, replacement, ""); !errors.Is(err, ErrPendingLimit) {
		t.Fatalf("full same-stack limit error = %v, want explicit replacement", err)
	}
	job, err := f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("rejected admission changed existing pending action: %v", err)
	}

	admission := f.confirm(t, replacement, first.Job.ID)
	job, err = f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Canceled || admission.PendingCount != MaxPending {
		t.Fatalf("accepted replacement did not fit within the global ceiling: state=%q count=%d err=%v",
			job.State, admission.PendingCount, err)
	}
}

func TestConcurrentAdmissionsAndRetriesAcrossDatabaseHandles(t *testing.T) {
	f := newFixture(t)
	second, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.SQL.Close()
	stores := []*Store{f.store, openTestStore(t, second.SQL)}
	confirmations := []*Confirmation{f.prepare(t, f.path, Up), f.prepare(t, f.path, Down)}
	type result struct {
		admission Admission
		err       error
	}
	results := make(chan result, 2)
	for i := range stores {
		go func(i int) {
			admission, err := stores[i].Confirm(f.ctx, confirmations[i], "")
			results <- result{admission, err}
		}(i)
	}
	var winner Job
	accepted := 0
	for range stores {
		result := <-results
		if result.err == nil {
			accepted++
			winner = result.admission.Job
		} else if !errors.Is(result.err, ErrPendingLimit) {
			t.Fatalf("unexpected concurrent admission error: %v", result.err)
		}
	}
	if accepted != 1 {
		t.Fatalf("concurrent admissions accepted %d jobs into one slot", accepted)
	}
	var c *Confirmation
	for _, candidate := range confirmations {
		if candidate.id == winner.ID {
			c = candidate
		}
	}
	for _, store := range stores {
		admission, err := store.Confirm(f.ctx, c, "")
		if err != nil || admission.Job.ID != winner.ID || admission.PendingCount != 1 {
			t.Fatalf("retry redispatched a durably accepted job: %v", err)
		}
	}
}

func TestTopPlacementPreservesSharedLaneAndFolderPredecessors(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "unrelated")
	alias := f.addProject(t, "alias", "example")
	limit := 4
	if err := f.store.SetProjectPolicy(f.ctx, f.path, ProjectPolicy{PendingLimit: &limit}); err != nil {
		t.Fatal(err)
	}
	first := f.confirm(t, f.prepare(t, f.path, Up), "")
	unrelated := f.confirm(t, f.prepare(t, other, Up), "")
	top := Top
	if err := f.store.SetProjectPolicy(f.ctx, alias, ProjectPolicy{Placement: &top}); err != nil {
		t.Fatal(err)
	}
	shared := f.confirm(t, f.prepare(t, alias, Up), "")
	if err := f.store.SetProjectPolicy(f.ctx, f.path, ProjectPolicy{Placement: &top, PendingLimit: &limit}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("name: changed\nservices:\n  web:\n    image: example:one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	renamed := f.confirm(t, f.prepare(t, f.path, Up), "")
	jobs, err := f.store.Pending(f.ctx)
	if err != nil || len(jobs) != 4 {
		t.Fatalf("pending queue: count=%d error=%v", len(jobs), err)
	}
	want := []string{first.Job.ID, renamed.Job.ID, shared.Job.ID, unrelated.Job.ID}
	for i := range jobs {
		if jobs[i].ID != want[i] {
			t.Fatal("Top overtook a shared-lane or folder predecessor")
		}
	}
}

func (f *fixture) seedPending(t *testing.T, base Job, total int) {
	t.Helper()
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 1; i < total; i++ {
		if _, err := tx.ExecContext(f.ctx, `INSERT INTO action_jobs (`+jobColumns+`)
			SELECT ?, user_id, path, root, engine_id, project_name, action, options, snapshot_id,
				'pending', ?, created_at_ns, NULL, '' FROM action_jobs WHERE id = ?`,
			fmt.Sprintf("fixture-pending-%04d", i), i+1, base.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalWarningAndCeilingExcludeRunningAndSerializeFinalSlot(t *testing.T) {
	f := newFixture(t)
	base := f.confirm(t, f.prepare(t, f.path, Up), "")
	other := f.addProject(t, "other", "other")
	f.seedPending(t, base.Job, 63)
	warning := f.confirm(t, f.prepare(t, other, Up), "")
	if warning.PendingCount != 64 || !warning.WarnPending {
		t.Fatalf("warning threshold: pending=%d warning=%v", warning.PendingCount, warning.WarnPending)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DELETE FROM action_jobs WHERE id != ?`, base.Job.ID); err != nil {
		t.Fatal(err)
	}
	f.seedPending(t, base.Job, 1023)
	if _, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO action_jobs (`+jobColumns+`)
		SELECT 'fixture-running', user_id, path, root, engine_id, project_name, action, options,
			snapshot_id, 'running', 1024, created_at_ns, NULL, '' FROM action_jobs WHERE id = ?`, base.Job.ID); err != nil {
		t.Fatal(err)
	}
	third := f.addProject(t, "third", "third")
	confirmations := []*Confirmation{f.prepare(t, other, Up), f.prepare(t, third, Up)}
	second, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.SQL.Close()
	stores := []*Store{f.store, openTestStore(t, second.SQL)}
	results := make(chan error, 2)
	for i := range stores {
		go func(i int) {
			_, err := stores[i].Confirm(f.ctx, confirmations[i], "")
			results <- err
		}(i)
	}
	accepted := 0
	for range stores {
		err := <-results
		if err == nil {
			accepted++
		} else if !errors.Is(err, ErrQueueFull) {
			t.Fatalf("final global slot error = %v", err)
		}
	}
	jobs, err := f.store.Pending(f.ctx)
	if err != nil || len(jobs) != 1024 || accepted != 1 {
		t.Fatalf("global ceiling: pending=%d accepted=%d error=%v", len(jobs), accepted, err)
	}
}

func TestSnapshotPayloadBoundaryAndActualBudgetAccounting(t *testing.T) {
	f := newFixture(t)
	writePadding := func(size int) {
		t.Helper()
		content := "name: example\nservices:\n  web:\n    image: example:one\nx-padding: " + strings.Repeat("p", size) + "\n"
		if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writePadding(1)
	base := f.prepare(t, f.path, Up)
	padding := MaxSnapshotBytes - len(base.payload) + 1
	writePadding(padding)
	exact := f.prepare(t, f.path, Up)
	if len(exact.payload) != 1<<20 {
		t.Fatalf("boundary fixture payload = %d, want 1 MiB", len(exact.payload))
	}
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.SnapshotBudgetBytes = int64(len(exact.payload))
	settings.PendingLimit = 3
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	first := f.confirm(t, exact, "")
	f.confirm(t, f.prepare(t, f.path, Down), "")
	var used int64
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT SUM(length(payload)) FROM action_snapshots`).Scan(&used); err != nil || used != 1<<20 {
		t.Fatalf("identical snapshots exceeded payload budget: bytes=%d error=%v", used, err)
	}
	writePadding(padding + 1)
	if _, err := f.store.Prepare(f.ctx, Request{UserID: f.user.ID, AuthVersion: f.user.AuthVersion,
		Path: f.path, EngineID: "fixture-engine", Action: Up}); !errors.Is(err, ErrSnapshotTooLarge) {
		t.Fatalf("one-byte oversized snapshot error = %v", err)
	}
	writePadding(2)
	next := f.prepare(t, f.path, Up)
	if _, err := f.store.Confirm(f.ctx, next, first.Job.ID); !errors.Is(err, ErrSnapshotBudget) {
		t.Fatalf("distinct snapshot exceeded actual payload budget: %v", err)
	}
	job, err := f.store.Job(f.ctx, first.Job.ID)
	if err != nil || job.State != Pending {
		t.Fatal("budget failure evicted a pending job")
	}
}

func TestExpiredConfirmationCannotRecreatePrunedCanceledJob(t *testing.T) {
	f := newFixture(t)
	before := time.Now().UTC()
	c := f.prepare(t, f.path, Up)
	if c.expiresAt.Before(before.Add(time.Hour)) || c.expiresAt.After(time.Now().UTC().Add(time.Hour)) {
		t.Fatal("prepared confirmation does not have a one-hour lifetime")
	}
	first := f.confirm(t, c, "")
	second := f.confirm(t, f.prepare(t, f.path, Down), first.Job.ID)
	c.expiresAt = time.Now().UTC().Add(-time.Nanosecond)
	repeated := f.confirm(t, c, "")
	if repeated.Job.ID != first.Job.ID || repeated.Job.State != Canceled {
		t.Fatal("expired accepted confirmation did not attach to its retained canceled job")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs
		SET completed_at_ns = ?, confirmation_expires_at_ns = ? WHERE id = ?`,
		time.Now().Add(-25*time.Hour).UnixNano(), c.expiresAt.UnixNano(), first.Job.ID); err != nil {
		t.Fatal(err)
	}
	third := f.confirm(t, f.prepare(t, f.path, Up), second.Job.ID)
	if _, err := f.store.Job(f.ctx, first.Job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expired canceled history was not pruned: %v", err)
	}
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Confirm(f.ctx, c, third.Job.ID); !errors.Is(err, ErrConfirmationExpired) {
		t.Fatalf("pruned confirmation retry = %v, want explicit expiry", err)
	}
	if _, err := f.store.admit(f.ctx, c, third.Job.ID); !errors.Is(err, ErrConfirmationExpired) {
		t.Fatalf("serialized admission accepted expired confirmation: %v", err)
	}
	pending, err := f.store.Pending(f.ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != third.Job.ID {
		t.Fatalf("expired confirmation changed pending work: %#v, %v", pending, err)
	}
}

func TestProtectedCanceledHistoryRejectsAdmissionUntilSpaceCanBeReclaimed(t *testing.T) {
	f := newFixture(t)
	c := f.prepare(t, f.path, Up)
	first := f.confirm(t, c, "")
	current := f.confirm(t, f.prepare(t, f.path, Down), first.Job.ID)
	old := time.Now().Add(-25 * time.Hour).UnixNano()
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs
		SET created_at_ns = ?, completed_at_ns = ? WHERE id = ?`, old, old, first.Job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `WITH RECURSIVE sequence(number) AS (
		VALUES (1) UNION ALL SELECT number + 1 FROM sequence WHERE number + 1 < ?
	) INSERT INTO action_jobs (`+jobColumns+`, confirmation_expires_at_ns)
		SELECT printf('protected-%05d', number), user_id, path, root, engine_id, project_name,
			action, options, snapshot_id, state, queue_position, created_at_ns, completed_at_ns, failure_reason,
			confirmation_expires_at_ns FROM action_jobs CROSS JOIN sequence WHERE id = ?`,
		maxCanceledHistory, first.Job.ID); err != nil {
		t.Fatal(err)
	}
	next := f.prepare(t, f.path, Up)
	if _, err := f.store.Confirm(f.ctx, next, current.Job.ID); !errors.Is(err, ErrAdmissionHistoryFull) {
		t.Fatalf("protected history cap did not reject admission: %v", err)
	}
	job, err := f.store.Job(f.ctx, current.Job.ID)
	if err != nil || job.State != Pending {
		t.Fatal("history-cap rejection lost the requested replacement")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET confirmation_expires_at_ns = 0, completed_at_ns = ?
		WHERE id = 'protected-00001'`, time.Now().UnixNano()); err != nil {
		t.Fatal(err)
	}
	f.confirm(t, next, current.Job.ID)
	repeated := f.confirm(t, c, "")
	if repeated.Job.ID != first.Job.ID || repeated.Job.State != Canceled {
		t.Fatal("history cleanup discarded a live retry record based on job age")
	}
	var count int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'canceled'`).Scan(&count); err != nil || count != maxCanceledHistory {
		t.Fatalf("protected canceled history count = %d, error = %v", count, err)
	}
}

func TestCanceledHistoryIsBoundedWithoutDroppingSnapshots(t *testing.T) {
	f := newFixture(t)
	base := f.confirm(t, f.prepare(t, f.path, Up), "")
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	now := time.Now().UnixNano()
	for i := 0; i < 10002; i++ {
		completed := now
		if i == 0 {
			completed = time.Now().Add(-25 * time.Hour).UnixNano()
		}
		if _, err := tx.ExecContext(f.ctx, `INSERT INTO action_jobs (`+jobColumns+`)
			SELECT ?, user_id, path, root, engine_id, project_name, action, options, snapshot_id,
				'canceled', 1, created_at_ns, ?, '' FROM action_jobs WHERE id = ?`,
			fmt.Sprintf("fixture-canceled-%05d", i), completed, base.Job.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	replacement := f.confirm(t, f.prepare(t, f.path, Down), base.Job.ID)
	var count int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'canceled'`).Scan(&count); err != nil || count != 10000 {
		t.Fatalf("canceled history cap: count=%d error=%v", count, err)
	}
	if _, err := f.store.Job(f.ctx, "fixture-canceled-00000"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("expired canceled history retained: %v", err)
	}
	if _, err := f.store.Configuration(f.ctx, replacement.Job.ID); err != nil {
		t.Fatal("history cleanup removed required configuration")
	}
}
