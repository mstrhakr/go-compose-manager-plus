package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

type UpdateOverview struct {
	Job                   *Job
	Waiting               int
	StartOrderUnavailable bool
}

// UpdateOverview selects by actual reservation order, not admission time,
// output availability or completion time. It does not acknowledge results.
func (s *Store) UpdateOverview(ctx context.Context, path string) (UpdateOverview, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4096 {
		return UpdateOverview{}, errors.New("Update overview requires a clean absolute project path")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return UpdateOverview{}, fmt.Errorf("begin Update overview: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var view UpdateOverview
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs
		WHERE path = ? AND action = 'update' AND state = 'pending'`, path).Scan(&view.Waiting); err != nil {
		return UpdateOverview{}, fmt.Errorf("count waiting Updates: %w", err)
	}
	job, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = (
		SELECT job_id FROM update_overview WHERE path = ? ORDER BY sequence DESC LIMIT 1)`, path))
	if errors.Is(err, ErrJobNotFound) {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM action_jobs
			WHERE path = ? AND action = 'update' AND state NOT IN ('pending', 'canceled'))`, path).
			Scan(&view.StartOrderUnavailable); err != nil {
			return UpdateOverview{}, fmt.Errorf("check legacy Update history: %w", err)
		}
		job, err = scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
			WHERE path = ? AND action = 'update' AND state = 'pending'
			ORDER BY queue_position, id LIMIT 1`, path))
	}
	if err != nil && !errors.Is(err, ErrJobNotFound) {
		return UpdateOverview{}, err
	}
	if err == nil {
		view.Job = &job
	}
	if err := tx.Commit(); err != nil {
		return UpdateOverview{}, fmt.Errorf("finish Update overview: %w", err)
	}
	return view, nil
}

type updateProgressReader interface {
	Read(context.Context, string) (JobOutput, error)
}

// UpdateProgress returns job-specific progress and retains the last value
// served while running. Terminal reads cannot advance that retained value.
func (s *Store) UpdateProgress(ctx context.Context, id string, output updateProgressReader, now time.Time) (UpdateProgress, error) {
	_, progress, err := s.UpdateProgressSnapshot(ctx, id, output, now)
	return progress, err
}

// UpdateProgressSnapshot returns the job state and progress from the same
// publication transaction, including completion racing with the output read.
func (s *Store) UpdateProgressSnapshot(ctx context.Context, id string, output updateProgressReader, now time.Time) (Job, UpdateProgress, error) {
	if id == "" || now.IsZero() || now.UnixNano() <= 0 {
		return Job{}, UpdateProgress{}, errors.New("Update progress requires a job and observation time")
	}
	job, err := s.Job(ctx, id)
	if err != nil {
		return Job{}, UpdateProgress{}, err
	}
	if job.Action != Update {
		return Job{}, UpdateProgress{}, errors.New("aggregate Update progress requires an Update job")
	}
	if job.State == Pending {
		return job, UpdateProgress{}, nil
	}
	var retained *JobOutput
	if output != nil {
		value, err := output.Read(ctx, id)
		if err != nil && !errors.Is(err, ErrOutputNotFound) {
			return Job{}, UpdateProgress{}, fmt.Errorf("read aggregate Update output: %w", err)
		}
		if err == nil {
			retained = &value
		}
	}
	progress, err := aggregateUpdateProgress(job, retained, nil, now)
	if err != nil {
		return Job{}, UpdateProgress{}, err
	}
	// Serialize publication with Finish/RecoverInterrupted, and reject older
	// overlapping reads even when additional discovered work lowers progress.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: job.State != Running})
	if err != nil {
		return Job{}, UpdateProgress{}, fmt.Errorf("begin Update progress publication: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if job.State == Running {
		data, err := json.Marshal(progress)
		if err != nil {
			return Job{}, UpdateProgress{}, fmt.Errorf("encode aggregate Update progress: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE update_overview SET progress = ?, displayed_at_ns = ?
		WHERE job_id = ? AND displayed_at_ns < ? AND EXISTS (
			SELECT 1 FROM action_jobs WHERE id = ? AND state = 'running')`,
			data, now.UnixNano(), id, now.UnixNano(), id); err != nil {
			return Job{}, UpdateProgress{}, fmt.Errorf("retain displayed Update progress: %w", err)
		}
	}
	current, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = ?`, id))
	if err != nil {
		return Job{}, UpdateProgress{}, err
	}
	var saved []byte
	err = tx.QueryRowContext(ctx, `SELECT progress FROM update_overview WHERE job_id = ?`, id).Scan(&saved)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Job{}, UpdateProgress{}, fmt.Errorf("read displayed Update progress: %w", err)
	}
	var previous *UpdateProgress
	if len(saved) != 0 {
		if err := json.Unmarshal(saved, &previous); err != nil {
			return Job{}, UpdateProgress{}, fmt.Errorf("decode displayed Update progress: %w", err)
		}
		if previous == nil {
			return Job{}, UpdateProgress{}, errors.New("invalid retained aggregate Update progress")
		}
		if err := validateUpdateProgress(*previous); err != nil {
			return Job{}, UpdateProgress{}, err
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		progress = UpdateProgress{Unavailable: true}
	} else if current.State == Running && previous != nil {
		progress = *previous
	} else {
		progress, err = aggregateUpdateProgress(current, retained, previous, now)
		if err != nil {
			return Job{}, UpdateProgress{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Job{}, UpdateProgress{}, fmt.Errorf("commit Update progress publication: %w", err)
	}
	return current, progress, nil
}

var ErrUpdateResultUnavailable = errors.New("completed Update result is unavailable")

func (s *Store) UpdateResultViewed(ctx context.Context, userID, jobID string) (bool, error) {
	if userID == "" || jobID == "" {
		return false, errors.New("Update result view requires an account and job")
	}
	var viewed bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM update_result_views WHERE user_id = ? AND job_id = ?)`, userID, jobID).Scan(&viewed); err != nil {
		return false, fmt.Errorf("read Update result view: %w", err)
	}
	return viewed, nil
}

// MarkUpdateResultViewed only records presentation state. It never changes
// an action, its retained history, or its recovery pause.
func (s *Store) MarkUpdateResultViewed(ctx context.Context, userID, jobID string) error {
	if userID == "" || jobID == "" {
		return errors.New("Update result view requires an account and job")
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO update_result_views(job_id, user_id)
		SELECT id, ? FROM action_jobs WHERE id = ? AND action = 'update'
			AND state IN ('succeeded', 'partial', 'failed', 'unknown')
		ON CONFLICT(job_id, user_id) DO UPDATE SET job_id = excluded.job_id`, userID, jobID)
	if err != nil {
		return fmt.Errorf("record opened Update result: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read opened Update result count: %w", err)
	}
	if count != 1 {
		return ErrUpdateResultUnavailable
	}
	return nil
}
