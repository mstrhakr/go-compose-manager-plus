package actions

import (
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
