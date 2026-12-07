package actions

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func TestScheduledCheckAdmissionIsDeduplicatedAcrossStores(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET active = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	second, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.SQL.Close()
	type result struct {
		admission Admission
		created   bool
		err       error
	}
	results := make(chan result, 2)
	for _, store := range []*Store{f.store, openTestStore(t, second.SQL)} {
		go func(store *Store) {
			admission, created, err := store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
			results <- result{admission, created, err}
		}(store)
	}
	first, next := <-results, <-results
	if first.err != nil || next.err != nil || first.created == next.created || first.admission.Job.ID != next.admission.Job.ID {
		t.Fatalf("concurrent admission = %+v, %+v", first, next)
	}
	job := first.admission.Job
	if job.Action != Check || job.State != Pending || job.UserID != "" || job.SnapshotID != "" {
		t.Fatalf("scheduled check = %+v", job)
	}
	claimed, project, blocked, err := f.store.ClaimNext(f.ctx)
	if err != nil || claimed.ID != job.ID || claimed.State != Running || project != nil || len(blocked) != 0 {
		t.Fatalf("inactive check reservation = %+v, project=%v, blocked=%+v err=%v", claimed, project, blocked, err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, job.ID); err != nil {
		t.Fatalf("inactive check inputs = %v", err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET available = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine"); !errors.Is(err, ErrCheckProjectUnavailable) {
		t.Fatalf("unavailable project admission = %v", err)
	}
}

func TestScheduledCheckDoesNotConsumeOrReplaceManualSlot(t *testing.T) {
	f := newFixture(t)
	check, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil || !created {
		t.Fatalf("enqueue check = %+v, %v", check, err)
	}

	confirmation := f.prepare(t, f.path, Up)
	if _, err := f.store.Confirm(f.ctx, confirmation, check.Job.ID); !errors.Is(err, ErrReplacementUnavailable) {
		t.Fatalf("scheduled check replaced as manual action: %v", err)
	}
	manual := f.confirm(t, confirmation, "").Job
	other := f.addProject(t, "other", "other")
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
	job, _, blocked, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != unrelated.ID || len(blocked) != 0 {
		t.Fatalf("unrelated action should run: job=%+v blocked=%+v err=%v", job, blocked, err)
	}
	job, err = f.store.Job(f.ctx, manual.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("same-folder successor = %+v, %v", job, err)
	}
}

func TestScheduledCheckRespectsGlobalQueueCeiling(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	overflow := f.addProject(t, "overflow", "overflow")
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.db.SQL.ExecContext(f.ctx, `WITH RECURSIVE sequence(n) AS (
		VALUES(1) UNION ALL SELECT n + 1 FROM sequence WHERE n < 62
	) INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
		SELECT 'fixture-' || n, NULL, '/fixture/' || n, ?, 'engine', '', 'check',
			'{"ForceRecreate":false,"Wait":false,"Rebuild":false}', NULL, 'pending', n + 1, 1
		FROM sequence`, f.root); err != nil {
		t.Fatal(err)
	}

	warning, created, err := f.store.EnqueueScheduledCheck(f.ctx, other, "engine")
	if err != nil || !created || !warning.WarnPending || warning.PendingCount != PendingWarning {
		t.Fatalf("warning threshold = %+v, created=%v err=%v", warning, created, err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `WITH RECURSIVE sequence(n) AS (
		VALUES(63) UNION ALL SELECT n + 1 FROM sequence WHERE n < 1022
	) INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
		SELECT 'fixture-' || n, NULL, '/fixture/' || n, ?, 'engine', '', 'check',
			'{"ForceRecreate":false,"Wait":false,"Rebuild":false}', NULL, 'pending', n + 2, 1
		FROM sequence`, f.root); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.store.EnqueueScheduledCheck(f.ctx, overflow, "engine"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("full queue admission = %v", err)
	}
	duplicate, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil || created || duplicate.Job.ID != check.Job.ID || duplicate.PendingCount != MaxPending {
		t.Fatalf("duplicate at capacity = %+v, created=%v err=%v", duplicate, created, err)
	}
}

func TestFailedReadOnlyCheckDoesNotPauseQueuedMutation(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}
	mutation := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'running', project_name = ?
		WHERE id = ?`, mutation.ProjectName, check.Job.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Finish(f.ctx, check.Job.ID, Failed); err != nil {
		t.Fatal(err)
	}
	failed, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || failed.State != Failed || failed.CompletedAt == nil {
		t.Fatalf("check failure was not recorded: %+v, %v", failed, err)
	}
	pauses, err := f.store.Pauses(f.ctx)
	if err != nil || len(pauses) != 0 {
		t.Fatalf("read-only failure paused action lane: %+v, %v", pauses, err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != mutation.ID {
		t.Fatalf("queued mutation did not continue: %+v, %v", job, err)
	}
}

func TestUnknownCheckOutcomeStillRequiresAcknowledgement(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'running', project_name = 'example' WHERE id = ?`, check.Job.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Finish(f.ctx, check.Job.ID, Unknown); err != nil {
		t.Fatal(err)
	}
	if err := f.store.ResumePause(f.ctx, check.Job.ID, false); !errors.Is(err, ErrUncertaintyNotAcknowledged) {
		t.Fatalf("unknown check resumed without acknowledgement: %v", err)
	}
}

func TestRunningCheckInputFailureReasonPersists(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != check.Job.ID {
		t.Fatalf("reserve check = %+v, %v", job, err)
	}
	if err := f.store.finish(f.ctx, job.ID, Failed, CheckInputsUnavailable, nil, nil); err != nil {
		t.Fatal(err)
	}
	job, err = f.store.Job(f.ctx, job.ID)
	if err != nil || job.State != Failed || job.CompletedAt == nil || job.FailureReason != CheckInputsUnavailable {
		t.Fatalf("failed check = %+v, %v", job, err)
	}
	pauses, err := f.store.Pauses(f.ctx)
	if err != nil || len(pauses) != 0 {
		t.Fatalf("failed check paused lane = %+v, %v", pauses, err)
	}
}

func TestCheckInputFailureReasonCannotBeAppliedToMutation(t *testing.T) {
	f := newFixture(t)
	mutation := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.store.finish(f.ctx, mutation.ID, Failed, CheckInputsUnavailable, nil, nil); err == nil || errors.Is(err, ErrJobNotRunning) {
		t.Fatalf("mutation failure reason should be rejected explicitly: %v", err)
	}
	job, err := f.store.Job(f.ctx, mutation.ID)
	if err != nil || job.State != Running || job.FailureReason != "" {
		t.Fatalf("mutation changed = %+v, %v", job, err)
	}
}
