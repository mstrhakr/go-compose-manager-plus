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
	if id == "" || now.IsZero() || now.UnixNano() <= 0 {
		return UpdateProgress{}, errors.New("Update progress requires a job and observation time")
	}
	job, err := s.Job(ctx, id)
	if err != nil {
		return UpdateProgress{}, err
	}
	if job.Action != Update {
		return UpdateProgress{}, errors.New("aggregate Update progress requires an Update job")
	}
	if job.State == Pending {
		return UpdateProgress{}, nil
	}
	var retained *JobOutput
	if output != nil {
		value, err := output.Read(ctx, id)
		if err != nil && !errors.Is(err, ErrOutputNotFound) {
			return UpdateProgress{}, fmt.Errorf("read aggregate Update output: %w", err)
		}
		if err == nil {
			retained = &value
		}
	}
	progress, err := aggregateUpdateProgress(job, retained, nil, now)
	if err != nil {
		return UpdateProgress{}, err
	}
	// Serialize publication with Finish/RecoverInterrupted, and reject older
	// overlapping reads even when additional discovered work lowers progress.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UpdateProgress{}, fmt.Errorf("begin Update progress publication: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	data, err := json.Marshal(progress)
	if err != nil {
		return UpdateProgress{}, fmt.Errorf("encode aggregate Update progress: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE update_overview SET progress = ?, displayed_at_ns = ?
		WHERE job_id = ? AND displayed_at_ns < ? AND EXISTS (
			SELECT 1 FROM action_jobs WHERE id = ? AND state = 'running')`,
		data, now.UnixNano(), id, now.UnixNano(), id); err != nil {
		return UpdateProgress{}, fmt.Errorf("retain displayed Update progress: %w", err)
	}
	current, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = ?`, id))
	if err != nil {
		return UpdateProgress{}, err
	}
	var saved []byte
	err = tx.QueryRowContext(ctx, `SELECT progress FROM update_overview WHERE job_id = ?`, id).Scan(&saved)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UpdateProgress{}, fmt.Errorf("read displayed Update progress: %w", err)
	}
	var previous *UpdateProgress
	if len(saved) != 0 {
		if err := json.Unmarshal(saved, &previous); err != nil {
			return UpdateProgress{}, fmt.Errorf("decode displayed Update progress: %w", err)
		}
		if previous == nil {
			return UpdateProgress{}, errors.New("invalid retained aggregate Update progress")
		}
		if err := validateUpdateProgress(*previous); err != nil {
			return UpdateProgress{}, err
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		progress = UpdateProgress{Unavailable: true}
	} else if current.State == Running && previous != nil {
		progress = *previous
	} else {
		progress, err = aggregateUpdateProgress(current, retained, previous, now)
		if err != nil {
			return UpdateProgress{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return UpdateProgress{}, fmt.Errorf("commit Update progress publication: %w", err)
	}
	return progress, nil
}
