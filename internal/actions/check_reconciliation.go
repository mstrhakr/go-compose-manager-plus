package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

type RetainedCheckObservation struct {
	Observation CheckObservation
	CheckedAt   time.Time
}

type ReconciledCheckCopy struct {
	Current       RetainedCheckObservation
	Prior         []RetainedCheckObservation
	RemovedAt     time.Time
	NotReverified bool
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

// ReconciledCheckObservations returns current and still-relevant per-copy
// evidence for a completed check. The observation payload budget bounds replay.
func (s *Store) ReconciledCheckObservations(
	ctx context.Context,
	job Job,
	now time.Time,
) ([]ReconciledCheckCopy, time.Time, error) {
	if job.Action != Check || job.Path == "" || job.Root == "" || job.EngineID == "" {
		return nil, time.Time{}, errors.New("image check history requires a scoped check job")
	}
	projectName := job.ProjectName
	if projectName == "" {
		err := s.db.QueryRowContext(ctx, `SELECT project_name FROM action_jobs
			WHERE action = 'check' AND path = ? AND root = ? AND engine_id = ? AND project_name != ''
			ORDER BY COALESCE(completed_at_ns, created_at_ns) DESC, id DESC LIMIT 1`,
			job.Path, job.Root, job.EngineID).Scan(&projectName)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, time.Time{}, fmt.Errorf("read image check history identity: %w", err)
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT j.id,
		COALESCE(o.checked_at_ns, j.completed_at_ns, j.created_at_ns), o.payload
		FROM action_jobs j LEFT JOIN image_check_observations o ON o.job_id = j.id
		WHERE j.action = 'check' AND j.path = ? AND j.root = ? AND j.engine_id = ?
			AND (j.project_name = ? OR j.id = ?) AND (o.job_id IS NOT NULL OR j.id = ?)
			AND j.state NOT IN ('pending', 'running')
		ORDER BY COALESCE(o.checked_at_ns, j.completed_at_ns, j.created_at_ns), j.id`,
		job.Path, job.Root, job.EngineID, projectName, job.ID, job.ID)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read image check history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	history := make([]checkHistoryBatch, 0)
	for rows.Next() {
		var batch checkHistoryBatch
		var checkedAt int64
		var payload []byte
		if err := rows.Scan(&batch.jobID, &checkedAt, &payload); err != nil {
			return nil, time.Time{}, fmt.Errorf("read image check history: %w", err)
		}
		batch.checkedAt = time.Unix(0, checkedAt).UTC()
		if len(payload) == 0 {
			batch.payload.Observations = []CheckObservation{}
			if job.State == Unknown && batch.jobID == job.ID {
				batch.checkedAt = now.UTC()
			}
		} else {
			decoded, err := decodeCheckObservationPayload(payload)
			if err != nil {
				return nil, time.Time{}, fmt.Errorf("decode image check history: %w", err)
			}
			batch.payload = decoded
		}
		history = append(history, batch)
	}
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, fmt.Errorf("read image check history: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, time.Time{}, fmt.Errorf("close image check history: %w", err)
	}
	sort.Slice(history, func(i, j int) bool {
		if !history[i].checkedAt.Equal(history[j].checkedAt) {
			return history[i].checkedAt.Before(history[j].checkedAt)
		}
		return history[i].jobID < history[j].jobID
	})
	copies, err := reconcileCheckHistory(history)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("reconcile image check history: %w", err)
	}
	var nextExpiry time.Time
	for _, copy := range copies {
		if copy.removedAt.IsZero() || copy.current.row.Status != updates.Available && len(copy.prior) == 0 {
			continue
		}
		expires := copy.removedAt.Add(24 * time.Hour)
		if expires.After(now) && (nextExpiry.IsZero() || expires.Before(nextExpiry)) {
			nextExpiry = expires
		}
	}
	internal := sortedReconciledCheckCopies(copies, now)
	result := make([]ReconciledCheckCopy, 0, len(internal))
	for _, copy := range internal {
		retained := ReconciledCheckCopy{
			Current: RetainedCheckObservation{
				Observation: copy.current.row, CheckedAt: copy.current.checkedAt,
			},
			RemovedAt: copy.removedAt, NotReverified: copy.notReverified,
		}
		for _, prior := range copy.prior {
			retained.Prior = append(retained.Prior, RetainedCheckObservation{
				Observation: prior.row, CheckedAt: prior.checkedAt,
			})
		}
		result = append(result, retained)
	}
	return result, nextExpiry, nil
}
