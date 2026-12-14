package actions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func TestCheckReservationHonorsRunningDomainsAndWorkers(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	mutation := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	shared, _, err := f.store.EnqueueScheduledCheck(f.ctx, alias, mutation.EngineID)
	if err != nil {
		t.Fatal(err)
	}
	independent, _, err := f.store.EnqueueScheduledCheck(f.ctx, other, mutation.EngineID)
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := f.store.claimScheduledCheck(f.ctx)
	if err != nil || job.ID != independent.Job.ID || job.ProjectName != "other" || job.State != Running {
		t.Fatalf("independent check = %+v, %v", job, err)
	}
	if _, _, err := f.store.claimScheduledCheck(f.ctx); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("worker limit = %v", err)
	}
	if err := f.store.Finish(f.ctx, mutation.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	job, _, err = f.store.claimScheduledCheck(f.ctx)
	if err != nil || job.ID != shared.Job.ID || job.ProjectName != "example" {
		t.Fatalf("shared lane successor = %+v, %v", job, err)
	}
}

func TestConcurrentCheckReservationsSerializeRuntimeAliases(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	for _, path := range []string{f.path, alias} {
		if _, _, err := f.store.EnqueueScheduledCheck(f.ctx, path, "engine"); err != nil {
			t.Fatal(err)
		}
	}
	db, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.SQL.Close()
	results := make(chan error, 2)
	for _, store := range []*Store{f.store, openTestStore(t, db.SQL)} {
		go func(store *Store) {
			_, _, err := store.claimScheduledCheck(f.ctx)
			results <- err
		}(store)
	}
	var claimed, blocked int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			claimed++
		case errors.Is(err, ErrNoEligibleJob):
			blocked++
		default:
			t.Fatalf("claim error: %v", err)
		}
	}
	if claimed != 1 || blocked != 1 {
		t.Fatalf("claims = %d, blocked = %d", claimed, blocked)
	}
}

func TestCheckReservationRechecksContextAndManualPriority(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	candidate := checkCandidate{id: check.Job.ID, path: f.path, root: f.root, engine: "fixture-engine", position: check.Job.Position, revision: 1}
	manual := f.confirm(t, f.prepare(t, other, Up), "").Job
	if _, err := f.store.reserveCheck(f.ctx, candidate, "example"); !errors.Is(err, errManualReady) {
		t.Fatalf("manual priority = %v", err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != manual.ID {
		t.Fatalf("manual action = %+v, %v", job, err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovery_settings SET revision = revision + 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.reserveCheck(f.ctx, candidate, "example"); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("stale discovery context = %v", err)
	}
}

func TestCheckReservationReportsInvalidInputsAndContinues(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	bad, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}
	good, _, err := f.store.EnqueueScheduledCheck(f.ctx, other, "engine")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("services: [invalid]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, _, blocked, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != good.Job.ID || len(blocked) != 1 ||
		blocked[0].ID != bad.Job.ID || blocked[0].State != Failed || !errors.Is(blocked[0].Reason, ErrCheckInputsUnavailable) {
		t.Fatalf("claim = %+v, blocked = %+v, err = %v", job, blocked, err)
	}
	failed, err := f.store.Job(f.ctx, bad.Job.ID)
	if err != nil || failed.State != Failed || failed.CompletedAt == nil || failed.FailureReason != CheckInputsUnavailable {
		t.Fatalf("unresolvable check = %+v, %v", failed, err)
	}
	next, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil || !created || next.Job.ID == bad.Job.ID {
		t.Fatalf("later scheduled check = %+v, created = %v, err = %v", next, created, err)
	}
}

func TestUnresolvableCheckFailsBeforeConfirmedUpdate(t *testing.T) {
	for _, mode := range []string{"invalid", "missing"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
			if err != nil {
				t.Fatal(err)
			}
			update := f.confirm(t, f.prepare(t, f.path, Update), "").Job
			compose := filepath.Join(f.path, "compose.yaml")
			if mode == "invalid" {
				err = os.WriteFile(compose, []byte("services: [invalid]\n"), 0o600)
			} else {
				err = os.Remove(compose)
			}
			if err != nil {
				t.Fatal(err)
			}
			job, project, notices, err := f.store.ClaimNext(f.ctx)
			if err != nil || job.ID != update.ID || project.Services["web"].Image != "example:one" {
				t.Fatalf("confirmed update = %+v, %v", job, err)
			}
			if len(notices) != 1 || notices[0].ID != check.Job.ID || notices[0].State != Failed ||
				!errors.Is(notices[0].Reason, ErrCheckInputsUnavailable) {
				t.Fatalf("input failure notice = %+v", notices)
			}
			failed, err := f.store.Job(f.ctx, check.Job.ID)
			if err != nil || failed.State != Failed || failed.CompletedAt == nil || failed.FailureReason != CheckInputsUnavailable {
				t.Fatalf("check failure = %+v, %v", failed, err)
			}
			pauses, err := f.store.Pauses(f.ctx)
			if err != nil || len(pauses) != 0 {
				t.Fatalf("input failure paused lane: %+v, %v", pauses, err)
			}
			if err := f.store.Close(); err != nil {
				t.Fatal(err)
			}
			reopened := openTestStore(t, f.db.SQL)
			failed, err = reopened.Job(f.ctx, check.Job.ID)
			if err != nil || failed.FailureReason != CheckInputsUnavailable {
				t.Fatalf("failure reason after reopen = %+v, %v", failed, err)
			}
		})
	}
}

func TestCheckInputFailureStorageErrorDoesNotStartUpdate(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	update := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_input_failure BEFORE UPDATE OF state ON action_jobs
			WHEN NEW.state = 'failed' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err == nil {
		t.Fatal("failed storage reported a successful claim")
	}
	for _, id := range []string{check.Job.ID, update.ID} {
		job, err := f.store.Job(f.ctx, id)
		if err != nil || job.State != Pending {
			t.Fatalf("job changed after storage failure: %+v, %v", job, err)
		}
	}
}

func TestInputFailureNoticeSurvivesLaterReservationError(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	update := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_update_reservation BEFORE UPDATE OF state ON action_jobs
		WHEN NEW.state = 'running' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, _, notices, err := f.store.ClaimNext(f.ctx)
	if err == nil || len(notices) != 1 || notices[0].ID != check.Job.ID ||
		notices[0].State != Failed || !errors.Is(notices[0].Reason, ErrCheckInputsUnavailable) {
		t.Fatalf("reservation error = %v, notices = %+v", err, notices)
	}
	job, err := f.store.Job(f.ctx, update.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("update after reservation failure = %+v, %v", job, err)
	}
}

func TestFailureReasonMigrationPreservesPendingCheck(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DROP TABLE action_confirmations`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DROP TABLE update_result_views`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DROP TABLE update_overview`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DROP TABLE update_preparation_results`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DROP TABLE image_check_observations`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `ALTER TABLE action_jobs DROP COLUMN update_result_evicted`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `ALTER TABLE action_jobs DROP COLUMN failure_reason`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `DELETE FROM schema_migrations WHERE version >= 12`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SQL.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.SQL.Close()
	store := openTestStore(t, db.SQL)
	job, err := store.Job(f.ctx, check.Job.ID)
	if err != nil || job.State != Pending || job.FailureReason != "" || job.Path != f.path {
		t.Fatalf("migrated check = %+v, %v", job, err)
	}
}

func TestInputFailureDoesNotUseStaleDiscoveryContext(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	f.confirm(t, f.prepare(t, f.path, Update), "")
	candidate := checkCandidate{id: check.Job.ID, path: f.path, root: f.root, engine: "fixture-engine", position: check.Job.Position, revision: 1}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovery_settings SET revision = revision + 1`); err != nil {
		t.Fatal(err)
	}
	failed, err := f.store.failUnresolvableCheck(f.ctx, candidate)
	if err != nil || failed {
		t.Fatalf("stale failure recorded: %v, %v", failed, err)
	}
	job, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || job.State != Pending || job.FailureReason != "" {
		t.Fatalf("stale context changed check: %+v, %v", job, err)
	}
}

func TestInputFailureDoesNotBypassNewUnknownPause(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	candidate := checkCandidate{id: check.Job.ID, path: f.path, root: f.root, engine: "fixture-engine", position: check.Job.Position, revision: 1}
	if _, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO action_pauses(job_id, path, engine_id, project_name, reason)
		VALUES ('uncertain', ?, 'fixture-engine', 'example', 'unknown')`, f.path); err != nil {
		t.Fatal(err)
	}
	failed, err := f.store.failUnresolvableCheck(f.ctx, candidate)
	if err != nil || failed {
		t.Fatalf("paused check marked failed: %v, %v", failed, err)
	}
	job, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || job.State != Pending || job.FailureReason != "" {
		t.Fatalf("paused check changed: %+v, %v", job, err)
	}
}
