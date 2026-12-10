package actions

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

func TestReconcileCheckHistoryPreservesCopyEvidence(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	row := func(id, target string, status updates.Status) CheckObservation {
		return CheckObservation{Service: "web", ContainerID: id, Target: target, Status: status}
	}
	inventory := func(at time.Time, ids ...string) *updates.CheckInventory {
		result := &updates.CheckInventory{ObservedAt: at}
		for _, id := range ids {
			result.Copies = append(result.Copies, updates.InventoryCopy{Service: "web", ContainerID: id})
		}
		return result
	}
	history := []checkHistoryBatch{
		{jobID: "one", checkedAt: start, payload: checkObservationPayload{
			Inventory: inventory(start, "a", "b"),
			Observations: []CheckObservation{
				row("a", "old-target", updates.Available), row("b", "old-target", updates.Current),
			},
		}},
		{jobID: "two", checkedAt: start.Add(time.Hour), payload: checkObservationPayload{
			Inventory: inventory(start.Add(time.Hour), "a", "b"),
			Observations: []CheckObservation{
				row("a", "new-target", updates.Inconclusive), row("b", "old-target", updates.Available),
			},
		}},
	}
	copies, err := reconcileCheckHistory(history)
	if err != nil {
		t.Fatal(err)
	}
	a, b := copies[checkCopyKey{"web", "a"}], copies[checkCopyKey{"web", "b"}]
	if !a.notReverified || len(a.prior) != 1 || a.prior[0].jobID != "one" ||
		!a.prior[0].checkedAt.Equal(start) || b.notReverified || b.current.jobID != "two" {
		t.Fatalf("mixed copy evidence = a:%+v b:%+v", a, b)
	}
	history = append(history, checkHistoryBatch{jobID: "three", checkedAt: start.Add(2 * time.Hour),
		payload: checkObservationPayload{Observations: []CheckObservation{row("a", "new-target", updates.Current)}}})
	copies, err = reconcileCheckHistory(history)
	if err != nil {
		t.Fatal(err)
	}
	a, b = copies[checkCopyKey{"web", "a"}], copies[checkCopyKey{"web", "b"}]
	if len(a.prior) != 0 || a.notReverified || a.current.jobID != "three" ||
		!b.notReverified || !b.removedAt.IsZero() {
		t.Fatalf("new-target confirmation or unknown inventory = a:%+v b:%+v", a, b)
	}
}

func TestReconcileCheckHistoryStartsRemovalClockOnObservedAbsence(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	missing := start.Add(48 * time.Hour)
	history := []checkHistoryBatch{
		{jobID: "first", checkedAt: start, payload: checkObservationPayload{
			Observations: []CheckObservation{{Service: "web", ContainerID: "a", Status: updates.Available}},
		}},
		{jobID: "failure", checkedAt: start.Add(time.Hour)},
		{jobID: "absent", checkedAt: missing, payload: checkObservationPayload{
			Inventory: &updates.CheckInventory{ObservedAt: missing},
		}},
	}
	copies, err := reconcileCheckHistory(history)
	if err != nil {
		t.Fatal(err)
	}
	copy := copies[checkCopyKey{"web", "a"}]
	if !copy.removedAt.Equal(missing) || copy.removalJob != "absent" || !copy.notReverified {
		t.Fatalf("removed copy = %+v", copy)
	}
	if got := sortedReconciledCheckCopies(copies, missing.Add(24*time.Hour-time.Nanosecond)); len(got) != 1 {
		t.Fatalf("copy expired too early: %+v", got)
	}
	if got := sortedReconciledCheckCopies(copies, missing.Add(24*time.Hour)); len(got) != 0 {
		t.Fatalf("copy outlived its history window: %+v", got)
	}
}

func TestReconcileCheckHistoryRejectsInventedAbsence(t *testing.T) {
	now := time.Now().UTC()
	_, err := reconcileCheckHistory([]checkHistoryBatch{{jobID: "one", checkedAt: now,
		payload: checkObservationPayload{
			Inventory:    &updates.CheckInventory{ObservedAt: now},
			Observations: []CheckObservation{{Service: "web", ContainerID: "missing", Status: updates.Current}},
		}}})
	if err == nil {
		t.Fatal("accepted a copy absent from its claimed inventory")
	}
}

func TestProtectedCheckHistoryKeepsRemovalProofUntilOldRowsAreGone(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	history := []checkHistoryBatch{
		{jobID: "original", checkedAt: start, payload: checkObservationPayload{Observations: []CheckObservation{
			{Service: "web", ContainerID: "a", Status: updates.Available},
		}}},
		{jobID: "removed", checkedAt: start.Add(time.Hour), payload: checkObservationPayload{
			Inventory: &updates.CheckInventory{ObservedAt: start.Add(time.Hour)},
		}},
		{jobID: "latest", checkedAt: start.Add(2 * time.Hour)},
	}
	protected, err := protectedCheckHistory(history, start.Add(26*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if protected["original"] || !protected["removed"] || !protected["latest"] {
		t.Fatalf("expired copy protection = %+v", protected)
	}
	protected, err = protectedCheckHistory(history[1:], start.Add(26*time.Hour))
	if err != nil || protected["removed"] || !protected["latest"] {
		t.Fatalf("obsolete removal proof = %+v, %v", protected, err)
	}
}

func TestProtectedCheckHistoryKeepsRestorationProof(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	history := []checkHistoryBatch{
		{jobID: "original", checkedAt: start, payload: checkObservationPayload{Observations: []CheckObservation{
			{Service: "web", ContainerID: "a", Status: updates.Available},
		}}},
		{jobID: "removed", checkedAt: start.Add(time.Hour), payload: checkObservationPayload{
			Inventory: &updates.CheckInventory{ObservedAt: start.Add(time.Hour)},
		}},
		{jobID: "restored", checkedAt: start.Add(2 * time.Hour), payload: checkObservationPayload{
			Inventory: &updates.CheckInventory{ObservedAt: start.Add(2 * time.Hour),
				Copies: []updates.InventoryCopy{{Service: "web", ContainerID: "a"}}},
		}},
		{jobID: "latest", checkedAt: start.Add(3 * time.Hour)},
	}

	protected, err := protectedCheckHistory(history, start.Add(30*time.Hour))
	if err != nil || !protected["original"] || !protected["restored"] || !protected["latest"] {
		t.Fatalf("restored copy protection = %+v, %v", protected, err)
	}
}

func TestReconciledCheckObservationsRetainRemovedCopyUntilItsDeadline(t *testing.T) {
	f := newFixture(t)
	first, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	firstAt := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	insertCompletedCheck(t, f, first.Job.ID, firstAt, checkObservationPayload{
		Observations: []CheckObservation{{Service: "web", ContainerID: "copy-a", Target: "target",
			Status: updates.Available}},
		Inventory: &updates.CheckInventory{ObservedAt: firstAt,
			Copies: []updates.InventoryCopy{{Service: "web", ContainerID: "copy-a"}}},
	})
	second, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	removedAt := firstAt.Add(time.Hour)
	insertCompletedCheck(t, f, second.Job.ID, removedAt, checkObservationPayload{
		Observations: []CheckObservation{},
		Inventory:    &updates.CheckInventory{ObservedAt: removedAt},
	})
	job, err := f.store.Job(f.ctx, second.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	copies, expiresAt, err := f.store.ReconciledCheckObservations(f.ctx, job, "example", removedAt.Add(23*time.Hour))
	if err != nil || len(copies) != 1 || copies[0].Current.Observation.Status != updates.Available ||
		!copies[0].Current.CheckedAt.Equal(firstAt) || !copies[0].RemovedAt.Equal(removedAt) ||
		!expiresAt.Equal(removedAt.Add(24*time.Hour)) {
		t.Fatalf("removed copy evidence = %+v, expiry=%v, err=%v", copies, expiresAt, err)
	}
	copies, expiresAt, err = f.store.ReconciledCheckObservations(f.ctx, job, "example", removedAt.Add(24*time.Hour))
	if err != nil || len(copies) != 0 || !expiresAt.IsZero() {
		t.Fatalf("expired copy evidence = %+v, expiry=%v, err=%v", copies, expiresAt, err)
	}
}

func TestReconciledCheckObservationsHidePriorProjectNameEvidence(t *testing.T) {
	f := newFixture(t)
	prior, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	priorAt := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	insertCompletedCheck(t, f, prior.Job.ID, priorAt, checkObservationPayload{
		Observations: []CheckObservation{{Service: "web", ContainerID: "old-copy", Target: "target",
			Status: updates.Available}},
		Inventory: &updates.CheckInventory{ObservedAt: priorAt,
			Copies: []updates.InventoryCopy{{Service: "web", ContainerID: "old-copy"}}},
	})
	current, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	currentAt := priorAt.Add(time.Hour)
	payload, err := json.Marshal(checkObservationPayload{
		Observations: []CheckObservation{},
		Inventory:    &updates.CheckInventory{ObservedAt: currentAt},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(f.ctx, `UPDATE action_jobs
		SET project_name = 'renamed', state = 'succeeded', completed_at_ns = ?
		WHERE id = ?`, currentAt.UnixNano(), current.Job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `INSERT INTO image_check_observations(job_id, checked_at_ns, payload)
		VALUES (?, ?, ?)`, current.Job.ID, currentAt.UnixNano(), payload); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Job(f.ctx, current.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	copies, expiresAt, err := f.store.ReconciledCheckObservations(f.ctx, job, "renamed", currentAt)
	if err != nil || len(copies) != 0 || !expiresAt.IsZero() {
		t.Fatalf("prior-name evidence crossed project identity: copies=%+v expiry=%v err=%v",
			copies, expiresAt, err)
	}
}

func insertCompletedCheck(t *testing.T, f *fixture, id string, checkedAt time.Time, payload checkObservationPayload) {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.SQL.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(f.ctx, `UPDATE action_jobs SET project_name = 'example',
		state = 'succeeded', completed_at_ns = ? WHERE id = ?`, checkedAt.UnixNano(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(f.ctx, `INSERT INTO image_check_observations(job_id, checked_at_ns, payload)
		VALUES (?, ?, ?)`, id, checkedAt.UnixNano(), encoded); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
