package actions

import (
	"errors"
	"sort"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type checkHistoryBatch struct {
	jobID     string
	checkedAt time.Time
	payload   checkObservationPayload
}

type retainedCheckObservation struct {
	row       CheckObservation
	jobID     string
	checkedAt time.Time
}

type reconciledCheckCopy struct {
	current       retainedCheckObservation
	prior         []retainedCheckObservation
	removedAt     time.Time
	removalJob    string
	restoredJob   string
	notReverified bool
}

type checkCopyKey struct {
	service, container string
}

// reconcileCheckHistory requires one project and engine, ordered by observation
// time. A missing inventory never establishes that a copy has disappeared.
func reconcileCheckHistory(history []checkHistoryBatch) (map[checkCopyKey]reconciledCheckCopy, error) {
	copies := make(map[checkCopyKey]reconciledCheckCopy)
	var previous time.Time
	for _, batch := range history {
		if batch.jobID == "" || batch.checkedAt.IsZero() || batch.checkedAt.Before(previous) {
			return nil, errors.New("image check history is not ordered or identified")
		}
		previous = batch.checkedAt
		observed := make(map[string]bool)
		if batch.payload.Inventory != nil {
			if batch.payload.Inventory.ObservedAt.IsZero() || batch.payload.Inventory.ObservedAt.After(batch.checkedAt) {
				return nil, errors.New("image check inventory has an invalid observation time")
			}
			for _, copy := range batch.payload.Inventory.Copies {
				if copy.ContainerID == "" {
					return nil, errors.New("image check inventory has an unidentified copy")
				}
				observed[copy.ContainerID] = true
			}
			for key, copy := range copies {
				if key.container == "" {
					continue
				}
				if observed[key.container] {
					if !copy.removedAt.IsZero() {
						copy.restoredJob = batch.jobID
					}
					copy.removedAt = time.Time{}
					copy.removalJob = ""
				} else if copy.removedAt.IsZero() {
					copy.removedAt = batch.payload.Inventory.ObservedAt
					copy.removalJob = batch.jobID
				}
				copies[key] = copy
			}
		}
		for key, copy := range copies {
			copy.notReverified = true
			copies[key] = copy
		}
		seen := make(map[checkCopyKey]bool, len(batch.payload.Observations))
		for _, row := range batch.payload.Observations {
			key := checkCopyKey{service: row.Service, container: row.ContainerID}
			if seen[key] || row.Service == "" {
				return nil, errors.New("image check contains an invalid or duplicate copy")
			}
			if batch.payload.Inventory != nil && row.ContainerID != "" && !observed[row.ContainerID] {
				return nil, errors.New("image check result is absent from its inventory")
			}
			seen[key] = true
			copy := copies[key]
			prior := append([]retainedCheckObservation(nil), copy.prior...)
			if copy.current.row.Status == updates.Available {
				prior = append(prior, copy.current)
			}
			switch row.Status {
			case updates.Current:
				prior = nil
			case updates.Available:
				kept := prior[:0]
				for _, old := range prior {
					if old.row.Target != row.Target {
						kept = append(kept, old)
					}
				}
				prior = kept
			case updates.Inconclusive, updates.Unsupported:
			default:
				return nil, errors.New("image check contains an invalid status")
			}
			copy.current = retainedCheckObservation{row: row, jobID: batch.jobID, checkedAt: batch.checkedAt}
			copy.prior = prior
			copy.notReverified = row.Status == updates.Inconclusive || row.Status == updates.Unsupported
			copies[key] = copy
		}
	}
	return copies, nil
}

// protectedCheckHistory retains the source jobs and inventory transitions
// needed to replay current and stale copy evidence without inventing removal.
func protectedCheckHistory(history []checkHistoryBatch, now time.Time) (map[string]bool, error) {
	copies, err := reconcileCheckHistory(history)
	if err != nil {
		return nil, err
	}
	protected := make(map[string]bool)
	if len(history) > 0 {
		protected[history[len(history)-1].jobID] = true
	}
	expired := make(map[checkCopyKey]reconciledCheckCopy)
	for key, copy := range copies {
		if !copy.removedAt.IsZero() && !now.Before(copy.removedAt.Add(24*time.Hour)) {
			expired[key] = copy
			continue
		}
		protected[copy.current.jobID] = true
		for _, prior := range copy.prior {
			protected[prior.jobID] = true
		}
		if copy.removalJob != "" {
			protected[copy.removalJob] = true
		}
		if copy.restoredJob != "" {
			protected[copy.restoredJob] = true
		}
	}
	for _, batch := range history {
		for _, row := range batch.payload.Observations {
			copy, ok := expired[checkCopyKey{service: row.Service, container: row.ContainerID}]
			if !ok {
				continue
			}
			protected[copy.removalJob] = true
			if copy.restoredJob != "" {
				protected[copy.restoredJob] = true
			}
		}
	}
	return protected, nil
}

func sortedReconciledCheckCopies(copies map[checkCopyKey]reconciledCheckCopy, now time.Time) []reconciledCheckCopy {
	keys := make([]checkCopyKey, 0, len(copies))
	for key, copy := range copies {
		if !copy.removedAt.IsZero() && !now.Before(copy.removedAt.Add(24*time.Hour)) {
			continue
		}
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].service != keys[j].service {
			return keys[i].service < keys[j].service
		}
		return keys[i].container < keys[j].container
	})
	result := make([]reconciledCheckCopy, 0, len(keys))
	for _, key := range keys {
		result = append(result, copies[key])
	}
	return result
}
