package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"
)

const checkObservationBudgetBytes = 32 << 20

var ErrCheckObservationBudget = errors.New("image check observation storage capacity is exhausted")

type checkHistoryDomain struct {
	path, root, engine, project string
}

type checkEvictionCandidate struct {
	id        string
	checkedAt int64
	size      int64
}

// reserveCheckObservationCapacity runs under the action-settings write lock.
// Pending checks reserve space at admission; legacy pending checks are also
// checked against running reservations before they start.
func reserveCheckObservationCapacity(ctx context.Context, tx *sql.Tx, includePending bool) error {
	var used, reservations int64
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT SUM(length(payload)) FROM image_check_observations), 0),
		(SELECT COUNT(*) FROM action_jobs WHERE action = 'check'
			AND (state = 'running' OR (? = 1 AND state = 'pending')))`, includePending).Scan(&used, &reservations)
	if err != nil {
		return fmt.Errorf("measure image check observation budget: %w", err)
	}
	needed := used + (reservations+1)*maxCheckObservationBytes - checkObservationBudgetBytes
	if needed <= 0 {
		return nil
	}
	for needed > 0 {
		candidates, err := evictableCheckObservations(ctx, tx, time.Now().UTC())
		if err != nil {
			return err
		}
		if len(candidates) == 0 {
			return ErrCheckObservationBudget
		}
		for _, candidate := range candidates {
			result, err := tx.ExecContext(ctx, `DELETE FROM image_check_observations WHERE job_id = ?`, candidate.id)
			if err != nil {
				return fmt.Errorf("evict image check observations: %w", err)
			}
			if err := requireUpdated(result, "image check observations changed during eviction"); err != nil {
				return err
			}
			needed -= candidate.size
			if needed <= 0 {
				break
			}
		}
	}
	return nil
}

func evictableCheckObservations(ctx context.Context, tx *sql.Tx, now time.Time) ([]checkEvictionCandidate, error) {
	rows, err := tx.QueryContext(ctx, `SELECT j.path, j.root, j.engine_id, j.project_name,
		j.id, o.checked_at_ns, o.payload, length(o.payload)
		FROM image_check_observations o JOIN action_jobs j ON j.id = o.job_id
		ORDER BY j.path, j.root, j.engine_id, j.project_name, o.checked_at_ns, j.id`)
	if err != nil {
		return nil, fmt.Errorf("read image check observation history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var candidates []checkEvictionCandidate
	var history []checkHistoryBatch
	var entries []checkEvictionCandidate
	var domain checkHistoryDomain
	haveDomain := false
	collect := func() error {
		if !haveDomain {
			return nil
		}
		protected, err := protectedCheckHistory(history, now)
		if err != nil {
			return fmt.Errorf("reconcile image check observation history: %w", err)
		}
		for _, entry := range entries {
			if !protected[entry.id] {
				candidates = append(candidates, entry)
			}
		}
		return nil
	}
	for rows.Next() {
		var current checkHistoryDomain
		var entry checkEvictionCandidate
		var payload []byte
		if err := rows.Scan(&current.path, &current.root, &current.engine, &current.project,
			&entry.id, &entry.checkedAt, &payload, &entry.size); err != nil {
			return nil, fmt.Errorf("read image check observation history: %w", err)
		}
		if haveDomain && current != domain {
			if err := collect(); err != nil {
				return nil, err
			}
			history, entries = nil, nil
		}
		domain, haveDomain = current, true
		decoded, err := decodeCheckObservationPayload(payload)
		if err != nil {
			return nil, fmt.Errorf("decode image check observation history: %w", err)
		}
		history = append(history, checkHistoryBatch{
			jobID: entry.id, checkedAt: time.Unix(0, entry.checkedAt).UTC(), payload: decoded,
		})
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read image check observation history: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close image check observation history: %w", err)
	}
	if err := collect(); err != nil {
		return nil, err
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].checkedAt != candidates[j].checkedAt {
			return candidates[i].checkedAt < candidates[j].checkedAt
		}
		return candidates[i].id < candidates[j].id
	})
	return candidates, nil
}
