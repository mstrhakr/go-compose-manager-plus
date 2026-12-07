package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

const maxUpdatePreparationBytes = 1 << 20

var ErrUpdatePreparationNotFound = errors.New("update preparation result was not found")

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
	default:
		return nil, errors.New("unrecognized update preparation result")
	}
	payload, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return nil, fmt.Errorf("encode update preparation result: %w", marshalErr)
	}
	if len(payload) > maxUpdatePreparationBytes {
		return nil, errors.New("update preparation result exceeds the size limit")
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
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM update_preparation_results WHERE job_id = ?`, jobID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return UpdatePreparationResult{}, ErrUpdatePreparationNotFound
	}
	if err != nil {
		return UpdatePreparationResult{}, fmt.Errorf("read update preparation result: %w", err)
	}
	var result UpdatePreparationResult
	if err := json.Unmarshal(payload, &result); err != nil {
		return UpdatePreparationResult{}, fmt.Errorf("decode update preparation result: %w", err)
	}
	return result, nil
}
