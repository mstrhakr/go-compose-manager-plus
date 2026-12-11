package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

const (
	maxUpdatePreparationBytes = 1 << 20
	updateResultBudgetBytes   = 32 << 20
)

var (
	ErrUpdatePreparationNotFound = errors.New("update preparation result was not found")
	ErrUpdatePreparationEvicted  = errors.New("update preparation result is unavailable because its details were evicted")
	ErrUpdateResultTooLarge      = errors.New("Update result exceeds the per-job limit")
)

const evictableUpdateResult = `(j.state IN ('succeeded', 'partial', 'failed')
	OR (j.state = 'unknown' AND NOT EXISTS (
		SELECT 1 FROM action_pauses p WHERE p.job_id = j.id AND p.reason = 'unknown'
	)))`

func updateResultCapacityAvailable(ctx context.Context, tx *sql.Tx) (bool, error) {
	var protectedBytes, running int64
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT SUM(length(r.payload)) FROM update_preparation_results r
			JOIN action_jobs j ON j.id = r.job_id WHERE NOT `+evictableUpdateResult+`), 0),
		(SELECT COUNT(*) FROM action_jobs WHERE action = 'update' AND state = 'running')`).Scan(&protectedBytes, &running)
	if err != nil {
		return false, fmt.Errorf("measure protected Update results: %w", err)
	}
	return protectedBytes <= updateResultBudgetBytes-maxUpdatePreparationBytes &&
		running <= (updateResultBudgetBytes-maxUpdatePreparationBytes-protectedBytes)/maxUpdatePreparationBytes, nil
}

// The caller holds the queue's write transaction; the running-state transition
// commits the reservation alongside any evictions.
func reserveUpdateResultCapacity(ctx context.Context, tx *sql.Tx) error {
	var used, running int64
	var inconsistent bool
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT SUM(length(payload)) FROM update_preparation_results), 0),
		(SELECT COUNT(*) FROM action_jobs WHERE action = 'update' AND state = 'running'),
		EXISTS(SELECT 1 FROM update_preparation_results r JOIN action_jobs j ON j.id = r.job_id
			WHERE j.update_result_evicted = 1)`).Scan(&used, &running, &inconsistent)
	if err != nil {
		return fmt.Errorf("measure Update result budget: %w", err)
	}
	if inconsistent {
		return errors.New("Update result eviction marker is inconsistent")
	}
	needed := used + (running+1)*maxUpdatePreparationBytes - updateResultBudgetBytes
	if needed <= 0 {
		return nil
	}
	// Unknown outcomes lack a completion time. Prefer known completed results,
	// then acknowledged unknowns ordered by their original job time.
	result, err := tx.ExecContext(ctx, `WITH evictable AS (
		SELECT r.job_id, length(r.payload) AS size, (j.state = 'unknown') AS uncertain,
			COALESCE(j.completed_at_ns, j.created_at_ns) AS ordering_time
		FROM update_preparation_results r JOIN action_jobs j ON j.id = r.job_id
		WHERE `+evictableUpdateResult+`
	), ranked AS (
		SELECT job_id, SUM(size) OVER (ORDER BY uncertain, ordering_time, job_id
			ROWS UNBOUNDED PRECEDING) - size AS preceding FROM evictable
	)
	UPDATE action_jobs SET update_result_evicted = 1
	WHERE id IN (SELECT job_id FROM ranked WHERE preceding < ?)`, needed)
	if err != nil {
		return fmt.Errorf("mark evicted Update results: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify Update result eviction: %w", err)
	}
	if count == 0 {
		return ErrUpdateResultBudget
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM update_preparation_results
		WHERE job_id IN (SELECT id FROM action_jobs WHERE update_result_evicted = 1)`); err != nil {
		return fmt.Errorf("evict Update results: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(payload)), 0) FROM update_preparation_results`).Scan(&used); err != nil {
		return fmt.Errorf("verify Update result budget: %w", err)
	}
	if used+(running+1)*maxUpdatePreparationBytes > updateResultBudgetBytes {
		return ErrUpdateResultBudget
	}
	return nil
}

// UpdatePreparationResult stores preparation evidence and the bounded
// application outcome recorded for the job.
type UpdatePreparationResult struct {
	Preparation UpdatePreparation
	Reason      string
}

func makeUpdatePreparationResult(report UpdatePreparation, err error) ([]byte, error) {
	result := UpdatePreparationResult{Preparation: report}
	switch {
	case err == nil:
	case errors.Is(err, ErrUpdateResultTooLarge):
		result.Reason = "result_too_large"
	case errors.Is(err, ErrUpdateUncertain):
		result.Reason = "uncertain"
	case errors.Is(err, ErrUpdateOutcomeUncertain):
		result.Reason = "outcome_uncertain"
	case errors.Is(err, ErrUpdateContext):
		result.Reason = "context_unavailable"
	case errors.Is(err, ErrUpdateIncomplete):
		result.Reason = "preparation_incomplete"
	case errors.Is(err, ErrUpdateNotApplied):
		result.Reason = "application_unsupported"
	case errors.Is(err, runtime.ErrComposeUnsupported):
		result.Reason = "application_unsupported"
	case errors.Is(err, runtime.ErrComposeEngineUnverified):
		result.Reason = "application_context_unverified"
	case errors.Is(err, runtime.ErrComposeOutcomeUncertain):
		result.Reason = "application_uncertain"
	case errors.Is(err, runtime.ErrDockerMutationsDisabled):
		result.Reason = "docker_mutations_disabled"
	case errors.Is(err, runtime.ErrDockerPathUnverified):
		result.Reason = "docker_path_unverified"
	default:
		return nil, errors.New("unrecognized update preparation result")
	}
	payload, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return nil, fmt.Errorf("encode update preparation result: %w", marshalErr)
	}
	if len(payload) > maxUpdatePreparationBytes {
		return nil, ErrUpdateResultTooLarge
	}
	return payload, nil
}

func validatePartialUpdateResult(payload []byte) error {
	var result UpdatePreparationResult
	if err := json.Unmarshal(payload, &result); err != nil {
		return errors.New("partial Update outcome requires a valid result")
	}
	if len(result.Preparation.AppliedServices) == 0 {
		return errors.New("partial Update outcome requires at least one applied service")
	}
	return nil
}

// UpdatePreparationResult returns historical job-time preparation evidence.
func (s *Store) UpdatePreparationResult(ctx context.Context, jobID string) (UpdatePreparationResult, error) {
	var payload []byte
	var evicted bool
	err := s.db.QueryRowContext(ctx, `SELECT r.payload, j.update_result_evicted FROM action_jobs j
		LEFT JOIN update_preparation_results r ON r.job_id = j.id WHERE j.id = ?`, jobID).Scan(&payload, &evicted)
	if errors.Is(err, sql.ErrNoRows) {
		return UpdatePreparationResult{}, ErrUpdatePreparationNotFound
	}
	if err != nil {
		return UpdatePreparationResult{}, fmt.Errorf("read update preparation result: %w", err)
	}
	if evicted {
		if payload != nil {
			return UpdatePreparationResult{}, errors.New("Update result eviction marker is inconsistent")
		}
		return UpdatePreparationResult{}, ErrUpdatePreparationEvicted
	}
	if payload == nil {
		return UpdatePreparationResult{}, ErrUpdatePreparationNotFound
	}
	var result UpdatePreparationResult
	if err := json.Unmarshal(payload, &result); err != nil {
		return UpdatePreparationResult{}, fmt.Errorf("decode update preparation result: %w", err)
	}
	return result, nil
}
