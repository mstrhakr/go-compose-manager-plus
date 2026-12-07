package actions

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func insertUpdateEvidence(t *testing.T, f *fixture, source string, count int, state State, paused bool) []string {
	t.Helper()
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ids := make([]string, 0, count)
	for i := range count {
		id := fmt.Sprintf("evidence-%s-%02d", state, i)
		_, err := tx.ExecContext(f.ctx, `INSERT INTO action_jobs
			(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id,
			state, queue_position, created_at_ns, completed_at_ns)
			SELECT ?, user_id, ?, root, ?, ?, 'update', options, snapshot_id, ?, queue_position,
				?, CASE WHEN ? = 'unknown' THEN NULL ELSE ? END
			FROM action_jobs WHERE id = ?`,
			id, "/fixture/"+id, id, id, state, i+1, state, i+1, source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(f.ctx, `INSERT INTO update_preparation_results(job_id, payload)
			VALUES (?, zeroblob(?))`, id, maxUpdatePreparationBytes); err != nil {
			t.Fatal(err)
		}
		if paused {
			if _, err := tx.ExecContext(f.ctx, `INSERT INTO action_pauses(job_id, path, engine_id, project_name, reason)
				VALUES (?, ?, ?, ?, 'unknown')`, id, "/fixture/"+id, id, id); err != nil {
				t.Fatal(err)
			}
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestUpdateResultBudgetReservesBeforeRunningAndEvictsOldest(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	second := f.confirm(t, f.prepare(t, other, Update), "").Job
	old := insertUpdateEvidence(t, f, first.ID, 31, Succeeded, false)

	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != first.ID {
		t.Fatalf("first reservation = %s, %v", job.ID, err)
	}
	var retained int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM update_preparation_results`).Scan(&retained); err != nil || retained != 31 {
		t.Fatalf("exact budget should not evict: count=%d, err=%v", retained, err)
	}
	job, _, _, err = f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != second.ID {
		t.Fatalf("second reservation = %s, %v", job.ID, err)
	}
	if _, err := f.store.UpdatePreparationResult(f.ctx, old[0]); !errors.Is(err, ErrUpdatePreparationEvicted) {
		t.Fatalf("oldest details not marked evicted: %v", err)
	}
	outcome, err := f.store.Job(f.ctx, old[0])
	if err != nil || outcome.State != Succeeded {
		t.Fatalf("eviction changed job outcome: %+v, %v", outcome, err)
	}
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM update_preparation_results`).Scan(&retained); err != nil || retained != 30 {
		t.Fatalf("wrong number of results evicted: count=%d, err=%v", retained, err)
	}
	var nextStillPresent bool
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT EXISTS(SELECT 1 FROM update_preparation_results WHERE job_id = ?)`, old[1]).Scan(&nextStillPresent); err != nil || !nextStillPresent {
		t.Fatalf("newer result was evicted: present=%v, err=%v", nextStillPresent, err)
	}
	fullResult := UpdatePreparation{AppliedServices: []string{"web"}, Services: []UpdateServicePreparation{{Status: ImagePrepared}}}
	payload, err := makeUpdatePreparationResult(fullResult, nil)
	if err != nil {
		t.Fatal(err)
	}
	fullResult.Services[0].Service = strings.Repeat("x", maxUpdatePreparationBytes-len(payload))
	payload, err = makeUpdatePreparationResult(fullResult, nil)
	if err != nil || len(payload) != maxUpdatePreparationBytes {
		t.Fatalf("construct exact-limit result: bytes=%d, err=%v", len(payload), err)
	}
	if err := f.store.finish(f.ctx, first.ID, Partial, "", nil, payload); err != nil {
		t.Fatalf("reserved result could not be committed: %v", err)
	}
	if result, err := f.store.UpdatePreparationResult(f.ctx, first.ID); err != nil || len(result.Preparation.AppliedServices) != 1 {
		t.Fatalf("reserved result was not retained: %+v, %v", result, err)
	}
}

func TestUpdateResultBudgetProtectsUnknownUntilAcknowledged(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	third := f.addProject(t, "third", "third")
	waiting := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	alsoWaiting := f.confirm(t, f.prepare(t, other, Update), "").Job
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, third, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	protected := insertUpdateEvidence(t, f, waiting.ID, 32, Unknown, true)

	job, _, notices, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != check.Job.ID {
		t.Fatalf("independent check was blocked by Update capacity: %+v, %v", job, err)
	}
	if len(notices) != 2 || notices[0].ID != waiting.ID || notices[1].ID != alsoWaiting.ID ||
		!errors.Is(notices[0].Reason, ErrUpdateResultBudget) || !errors.Is(notices[1].Reason, ErrUpdateResultBudget) {
		t.Fatalf("waiting Update capacity was not reported: %+v", notices)
	}
	if err := f.store.Finish(f.ctx, check.Job.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("protected results did not block reservation: %v", err)
	}
	if err := f.store.ResumePause(f.ctx, protected[0], true); err != nil {
		t.Fatal(err)
	}
	job, _, _, err = f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != waiting.ID {
		t.Fatalf("Update did not resume after acknowledgement: %+v, %v", job, err)
	}
	if _, err := f.store.UpdatePreparationResult(f.ctx, protected[0]); !errors.Is(err, ErrUpdatePreparationEvicted) {
		t.Fatalf("acknowledged result was not marked evicted: %v", err)
	}
	outcome, err := f.store.Job(f.ctx, protected[0])
	if err != nil || outcome.State != Unknown {
		t.Fatalf("acknowledgement or eviction changed unknown outcome: %+v, %v", outcome, err)
	}
	var remaining int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM action_pauses WHERE reason = 'unknown'`).Scan(&remaining); err != nil || remaining != 31 {
		t.Fatalf("other unknown pauses changed: count=%d, err=%v", remaining, err)
	}
}

func TestUpdateResultEvictionRollsBackWhenReservationFails(t *testing.T) {
	f := newFixture(t)
	waiting := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	old := insertUpdateEvidence(t, f, waiting.ID, 32, Succeeded, false)
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_update_result_reservation
		BEFORE UPDATE OF state ON action_jobs WHEN NEW.state = 'running'
		BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := f.store.ClaimNext(f.ctx); err == nil {
		t.Fatal("reservation failure was not reported")
	}
	var marker, retained int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT update_result_evicted FROM action_jobs WHERE id = ?`, old[0]).Scan(&marker); err != nil || marker != 0 {
		t.Fatalf("eviction marker survived rollback: marker=%d, err=%v", marker, err)
	}
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM update_preparation_results`).Scan(&retained); err != nil || retained != 32 {
		t.Fatalf("result deletion survived rollback: count=%d, err=%v", retained, err)
	}
	job, err := f.store.Job(f.ctx, waiting.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("failed reservation changed job: %+v, %v", job, err)
	}
}

func TestConcurrentUpdateReservationsRespectProtectedBudget(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	second := f.confirm(t, f.prepare(t, other, Update), "").Job
	insertUpdateEvidence(t, f, first.ID, 31, Unknown, true)
	database, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.SQL.Close()
	another := openTestStore(t, database.SQL)
	results := make(chan error, 2)
	for _, store := range []*Store{f.store, another} {
		go func(store *Store) {
			_, _, _, err := store.ClaimNext(f.ctx)
			results <- err
		}(store)
	}
	var claimed, waiting int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			claimed++
		case errors.Is(err, ErrNoEligibleJob):
			waiting++
		default:
			t.Fatalf("concurrent reservation: %v", err)
		}
	}
	if claimed != 1 || waiting != 1 {
		t.Fatalf("capacity reservations claimed=%d waiting=%d", claimed, waiting)
	}
	firstJob, err := f.store.Job(f.ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondJob, err := f.store.Job(f.ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !((firstJob.State == Running && secondJob.State == Pending) ||
		(firstJob.State == Pending && secondJob.State == Running)) {
		t.Fatalf("unexpected states after concurrent reservations: %s, %s", firstJob.State, secondJob.State)
	}
	running, pending := firstJob, secondJob
	if secondJob.State == Running {
		running, pending = secondJob, firstJob
	}
	payload, err := makeUpdatePreparationResult(UpdatePreparation{AppliedServices: []string{"web"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.finish(f.ctx, running.ID, Partial, "", nil, payload); err != nil {
		t.Fatal(err)
	}
	next, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || next.ID != pending.ID {
		t.Fatalf("finished reservation did not release unused capacity: %+v, %v", next, err)
	}
}

func TestInterruptedUpdateReleasesReservationButRemainsUnknown(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	second := f.confirm(t, f.prepare(t, other, Update), "").Job
	insertUpdateEvidence(t, f, first.ID, 31, Unknown, true)
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if count, err := f.store.RecoverInterrupted(f.ctx); err != nil || count != 1 {
		t.Fatalf("interrupted recovery = %d, %v", count, err)
	}
	interrupted, err := f.store.Job(f.ctx, first.ID)
	if err != nil || interrupted.State != Unknown {
		t.Fatalf("interrupted outcome = %+v, %v", interrupted, err)
	}
	if _, err := f.store.UpdatePreparationResult(f.ctx, first.ID); !errors.Is(err, ErrUpdatePreparationNotFound) {
		t.Fatalf("interruption invented or evicted an unrecorded result: %v", err)
	}
	next, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || next.ID != second.ID {
		t.Fatalf("interruption did not release unused capacity: %+v, %v", next, err)
	}
}
