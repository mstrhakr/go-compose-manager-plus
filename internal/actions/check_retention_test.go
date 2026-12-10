package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func insertCheckEvidence(t *testing.T, f *fixture, source string, distinct bool) []string {
	t.Helper()
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var ids []string
	for i := range 4 {
		id := fmt.Sprintf("check-evidence-%d", i)
		copyID := "copy-0"
		if distinct {
			copyID = fmt.Sprintf("copy-%d", i)
		}
		payload := checkObservationPayload{Observations: []CheckObservation{{
			Service: "web", ContainerID: copyID, Target: "target", Status: "available",
		}}}
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		payload.Observations[0].Problem = strings.Repeat("x", maxCheckObservationBytes-len(encoded)-13)
		encoded, err = json.Marshal(payload)
		if err != nil || len(encoded) != maxCheckObservationBytes {
			t.Fatalf("construct full observation payload: %d bytes, %v", len(encoded), err)
		}
		_, err = tx.ExecContext(f.ctx, `INSERT INTO action_jobs
			(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id,
			state, queue_position, created_at_ns, completed_at_ns)
			SELECT ?, user_id, path, root, engine_id, 'example', action, options, NULL,
				'succeeded', queue_position, ?, ? FROM action_jobs WHERE id = ?`, id, i+1, i+1, source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(f.ctx, `INSERT INTO image_check_observations(job_id, checked_at_ns, payload)
			VALUES (?, ?, ?)`, id, i+1, encoded); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, err := tx.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'canceled' WHERE id = ?`, source); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestCheckObservationBudgetEvictsSupersededDetailsAndKeepsOutcomes(t *testing.T) {
	f := newFixture(t)
	source, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	ids := insertCheckEvidence(t, f, source.Job.ID, false)
	check, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil || !created {
		t.Fatalf("admission without reservation = %+v, %t, %v", check, created, err)
	}
	for _, id := range ids {
		if _, _, err := f.store.CheckObservations(f.ctx, id); err != nil {
			t.Fatalf("pending check evicted observation %s: %v", id, err)
		}
	}
	started, _, err := f.store.claimScheduledCheck(f.ctx)
	if err != nil || started.ID != check.Job.ID || started.State != Running {
		t.Fatalf("check start after eviction = %+v, %v", started, err)
	}
	if _, _, err := f.store.CheckObservations(f.ctx, ids[0]); !errors.Is(err, ErrCheckObservationsNotFound) {
		t.Fatalf("oldest superseded details were not evicted: %v", err)
	}
	if _, _, err := f.store.CheckObservations(f.ctx, ids[1]); err != nil {
		t.Fatalf("newer details were unnecessarily evicted: %v", err)
	}
	job, err := f.store.Job(f.ctx, ids[0])
	if err != nil || job.State != Succeeded {
		t.Fatalf("eviction changed the job outcome: %+v, %v", job, err)
	}
}

func TestCheckObservationBudgetDefersWhenAllEvidenceIsProtected(t *testing.T) {
	f := newFixture(t)
	source, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	ids := insertCheckEvidence(t, f, source.Job.ID, true)
	check, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil || !created {
		t.Fatalf("admission without a reservation = %+v, %t, %v", check, created, err)
	}
	if _, notices, err := f.store.claimScheduledCheck(f.ctx); !errors.Is(err, ErrNoEligibleJob) ||
		len(notices) != 1 || notices[0].ID != check.Job.ID || !errors.Is(notices[0].Reason, ErrCheckObservationBudget) {
		t.Fatalf("capacity-blocked reservation = %+v, %v", notices, err)
	}
	pending, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || pending.State != Pending {
		t.Fatalf("capacity-blocked check did not remain pending: %+v, %v", pending, err)
	}
	for _, id := range ids {
		if _, _, err := f.store.CheckObservations(f.ctx, id); err != nil {
			t.Fatalf("protected evidence %s was lost: %v", id, err)
		}
	}
}

func TestConcurrentCheckAdmissionsDoNotReserveObservationCapacity(t *testing.T) {
	f := newFixture(t)
	paths := []string{f.path}
	for i := range 4 {
		paths = append(paths, f.addProject(t, fmt.Sprintf("other-%d", i), fmt.Sprintf("other-%d", i)))
	}
	stores := []*Store{f.store, openTestStore(t, f.db.SQL)}
	results := make(chan error, len(paths))
	for i, path := range paths {
		go func(store *Store, path string) {
			_, _, err := store.EnqueueScheduledCheck(f.ctx, path, "fixture-engine")
			results <- err
		}(stores[i%len(stores)], path)
	}
	var accepted, refused int
	for range paths {
		switch err := <-results; {
		case err == nil:
			accepted++
		case errors.Is(err, ErrCheckObservationBudget):
			refused++
		default:
			t.Fatalf("concurrent admission failed: %v", err)
		}
	}
	if accepted != len(paths) || refused != 0 {
		t.Fatalf("admissions without running reservations: accepted=%d refused=%d", accepted, refused)
	}
}
