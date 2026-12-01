package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

// ClaimNext reserves one normal job and returns its verified saved model.
// This internal primitive is not an executor or an authorization to start one.
func (s *Store) ClaimNext(ctx context.Context) (Job, *types.Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, nil, fmt.Errorf("begin action reservation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return Job{}, nil, fmt.Errorf("serialize action reservation: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return Job{}, nil, err
	}
	settings, err := readSettings(ctx, tx)
	if err != nil {
		return Job{}, nil, err
	}
	var running int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'running'`).Scan(&running); err != nil {
		return Job{}, nil, fmt.Errorf("count running actions: %w", err)
	}
	if running >= settings.Workers {
		return Job{}, nil, ErrNoEligibleJob
	}
	job, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs j
		WHERE j.state = 'pending'
		AND NOT EXISTS (
			SELECT 1 FROM action_jobs p
			WHERE p.state = 'pending' AND (p.queue_position < j.queue_position OR
				(p.queue_position = j.queue_position AND p.id < j.id))
			AND (p.path = j.path OR (p.engine_id = j.engine_id AND p.project_name = j.project_name))
		)
		AND NOT EXISTS (
			SELECT 1 FROM action_jobs r
			WHERE (r.state = 'running' AND
				(r.path = j.path OR (r.engine_id = j.engine_id AND r.project_name = j.project_name)))
			OR (r.state = 'unknown' AND
				(r.path = j.path OR (r.engine_id = j.engine_id AND r.project_name = j.project_name)))
			OR (r.state = 'failed' AND r.engine_id = j.engine_id AND r.project_name = j.project_name)
		)
		ORDER BY j.queue_position, j.id LIMIT 1`))
	if errors.Is(err, ErrJobNotFound) {
		return Job{}, nil, ErrNoEligibleJob
	}
	if err != nil {
		return Job{}, nil, err
	}
	root, err := projectRoot(ctx, tx, job.Path)
	if err != nil {
		return Job{}, nil, err
	}
	if root != job.Root {
		return Job{}, nil, ErrProjectUnavailable
	}
	project, err := configuration(ctx, tx, job.ID)
	if err != nil {
		return Job{}, nil, err
	}
	result, err = tx.ExecContext(ctx, `UPDATE action_jobs SET state = 'running' WHERE id = ? AND state = 'pending'`, job.ID)
	if err != nil {
		return Job{}, nil, fmt.Errorf("reserve action job: %w", err)
	}
	if err := requireUpdated(result, "pending action is no longer available"); err != nil {
		return Job{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Job{}, nil, fmt.Errorf("commit action reservation: %w", err)
	}
	job.State = Running
	return job, project, nil
}

// Finish records only an observed result. Unknown does not assert termination.
func (s *Store) Finish(ctx context.Context, id string, outcome State) error {
	if outcome != Succeeded && outcome != Failed && outcome != Unknown {
		return errors.New("invalid action outcome")
	}
	var completed any
	if outcome != Unknown {
		completed = time.Now().UTC().UnixNano()
	}
	result, err := s.db.ExecContext(ctx, `UPDATE action_jobs SET state = ?, completed_at_ns = ?
		WHERE id = ? AND state = 'running'`, outcome, completed, id)
	if err != nil {
		return fmt.Errorf("record action outcome: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify action outcome: %w", err)
	}
	if count != 1 {
		return ErrJobNotRunning
	}
	return nil
}

// RecoverInterrupted requires exclusive manager startup, after all prior
// manager instances have stopped; it cannot establish that Docker work stopped.
func (s *Store) RecoverInterrupted(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE action_jobs SET state = 'unknown', completed_at_ns = NULL WHERE state = 'running'`)
	if err != nil {
		return 0, fmt.Errorf("recover interrupted action jobs: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("verify interrupted action recovery: %w", err)
	}
	return count, nil
}
