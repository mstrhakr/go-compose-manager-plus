package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

const eligibleManualJobs = `SELECT ` + jobColumns + ` FROM action_jobs j
	WHERE j.state = 'pending' AND j.action != 'check'
	AND (j.action != 'update' OR ? = 1)
	AND (? = 0 OR j.action = 'update')
	AND EXISTS (
		SELECT 1 FROM discovered_projects p JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE p.path = j.path AND p.root = j.root AND p.active = 1
	)
	AND NOT EXISTS (
		SELECT 1 FROM action_jobs p
		WHERE p.state = 'pending' AND (p.queue_position < j.queue_position OR
			(p.queue_position = j.queue_position AND p.id < j.id))
		AND (p.path = j.path OR (p.engine_id = j.engine_id AND p.project_name = j.project_name))
	)
	AND NOT EXISTS (
		SELECT 1 FROM action_jobs r
		WHERE r.state = 'running' AND
			(r.path = j.path OR (r.engine_id = j.engine_id AND r.project_name = j.project_name))
	)
	AND NOT EXISTS (
		SELECT 1 FROM action_pauses p
		WHERE (p.reason = 'unknown' AND p.path = j.path)
			OR (p.engine_id = j.engine_id AND p.project_name = j.project_name)
	)
	ORDER BY j.queue_position, j.id`

const eligibleManualJob = eligibleManualJobs + ` LIMIT 1`

// ClaimNext reserves an eligible job and reports pending or newly failed jobs.
// Check jobs have no saved configuration; their reservation owner must call
// ResolveRunningCheck before execution.
func (s *Store) ClaimNext(ctx context.Context) (Job, *types.Project, []QueueNotice, error) {
	var failed []QueueNotice
	for {
		job, project, blocked, err := s.claimManual(ctx)
		if !errors.Is(err, ErrNoEligibleJob) {
			return job, project, append(failed, blocked...), err
		}
		job, checkBlocked, err := s.claimScheduledCheck(ctx)
		if errors.Is(err, errManualReady) {
			for _, notice := range checkBlocked {
				if notice.State == Failed {
					failed = append(failed, notice)
				}
			}
			continue
		}
		notices := append(failed, blocked...)
		return job, nil, append(notices, checkBlocked...), err
	}
}

func (s *Store) claimManual(ctx context.Context) (Job, *types.Project, []QueueNotice, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, nil, nil, fmt.Errorf("begin action reservation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return Job{}, nil, nil, fmt.Errorf("serialize action reservation: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return Job{}, nil, nil, err
	}
	settings, err := readSettings(ctx, tx)
	if err != nil {
		return Job{}, nil, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT j.id, j.action FROM action_jobs j
		WHERE j.state = 'pending' AND ((j.action != 'check' AND NOT EXISTS (
			SELECT 1 FROM discovered_projects p JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
			WHERE p.path = j.path AND p.root = j.root AND p.active = 1
		)) OR (j.action = 'check' AND NOT EXISTS (
			SELECT 1 FROM discovered_projects p JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
			WHERE p.path = j.path AND p.root = j.root AND p.available = 1
		))) ORDER BY j.queue_position, j.id`)
	if err != nil {
		return Job{}, nil, nil, fmt.Errorf("read actions blocked by project membership: %w", err)
	}
	var blocked []QueueNotice
	for rows.Next() {
		var id string
		var action Action
		if err := rows.Scan(&id, &action); err != nil {
			_ = rows.Close()
			return Job{}, nil, nil, fmt.Errorf("read action blocked by project membership: %w", err)
		}
		reason := ErrProjectUnavailable
		if action == Check {
			reason = ErrCheckProjectUnavailable
		}
		blocked = append(blocked, QueueNotice{ID: id, State: Pending, Reason: reason})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Job{}, nil, nil, fmt.Errorf("read actions blocked by project membership: %w", err)
	}
	if err := rows.Close(); err != nil {
		return Job{}, nil, nil, fmt.Errorf("close blocked action query: %w", err)
	}
	var running int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'running'`).Scan(&running); err != nil {
		return Job{}, nil, nil, fmt.Errorf("count running actions: %w", err)
	}
	if running >= settings.Workers {
		return Job{}, nil, blocked, ErrNoEligibleJob
	}
	available, err := updateResultCapacityAvailable(ctx, tx)
	if err != nil {
		return Job{}, nil, blocked, err
	}
	if !available {
		rows, err := tx.QueryContext(ctx, eligibleManualJobs, true, true)
		if err != nil {
			return Job{}, nil, blocked, fmt.Errorf("read Updates waiting for result capacity: %w", err)
		}
		for rows.Next() {
			waiting, err := scanJob(rows)
			if err != nil {
				_ = rows.Close()
				return Job{}, nil, blocked, err
			}
			blocked = append(blocked, QueueNotice{ID: waiting.ID, State: Pending, Reason: ErrUpdateResultBudget})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return Job{}, nil, blocked, fmt.Errorf("read Updates waiting for result capacity: %w", err)
		}
		if err := rows.Close(); err != nil {
			return Job{}, nil, blocked, fmt.Errorf("close Updates waiting for result capacity: %w", err)
		}
	}
	job, err := scanJob(tx.QueryRowContext(ctx, eligibleManualJob, available, false))
	if errors.Is(err, ErrJobNotFound) {
		return Job{}, nil, blocked, ErrNoEligibleJob
	}
	if err != nil {
		return Job{}, nil, blocked, err
	}
	project, err := configuration(ctx, tx, job.ID)
	if err != nil {
		return Job{}, nil, blocked, err
	}
	if job.Action == Update {
		if err := reserveUpdateResultCapacity(ctx, tx); err != nil {
			return Job{}, nil, blocked, err
		}
	}
	result, err = tx.ExecContext(ctx, `UPDATE action_jobs SET state = 'running' WHERE id = ? AND state = 'pending'`, job.ID)
	if err != nil {
		return Job{}, nil, blocked, fmt.Errorf("reserve action job: %w", err)
	}
	if err := requireUpdated(result, "pending action is no longer available"); err != nil {
		return Job{}, nil, blocked, err
	}
	if job.Action == Update {
		if _, err := tx.ExecContext(ctx, `INSERT INTO update_overview(job_id, path) VALUES (?, ?)`, job.ID, job.Path); err != nil {
			return Job{}, nil, blocked, fmt.Errorf("record Update start order: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Job{}, nil, blocked, fmt.Errorf("commit action reservation: %w", err)
	}
	job.State = Running
	return job, project, blocked, nil
}

// Finish records only an observed result. Unknown does not assert termination.
func (s *Store) Finish(ctx context.Context, id string, outcome State) error {
	return s.finish(ctx, id, outcome, "", nil, nil)
}

func (s *Store) finish(ctx context.Context, id string, outcome State, reason FailureReason, observations *checkObservationRecord, preparation []byte) error {
	if err := validateActionFinish(outcome, reason, observations, preparation); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin action outcome: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := finishActionTx(ctx, tx, id, outcome, reason, observations, preparation); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action outcome: %w", err)
	}
	return nil
}

func (s *Store) FinishCheck(ctx context.Context, id string, outcome State, reason FailureReason, observations *checkObservationRecord, execution *CheckExecutionContext) error {
	if outcome != Succeeded && outcome != Failed && outcome != Unknown {
		return errors.New("invalid image check outcome")
	}
	if execution == nil && observations != nil {
		return errors.New("image check observations require a validated execution context")
	}
	if execution == nil && outcome == Succeeded {
		return errors.New("a successful image check requires a validated execution context")
	}
	if err := validateActionFinish(outcome, reason, observations, nil); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin image check outcome: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("serialize image check outcome: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return err
	}
	var runningCheck bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM action_jobs
		WHERE id = ? AND action = 'check' AND state = 'running')`, id).Scan(&runningCheck); err != nil {
		return fmt.Errorf("verify running image check: %w", err)
	}
	if !runningCheck {
		return ErrJobNotRunning
	}
	if execution != nil && outcome != Unknown {
		var current bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM action_jobs j
			JOIN discovery_settings d ON d.id = 1 AND d.root = j.root AND d.revision = ?
			JOIN discovered_projects p ON p.path = j.path AND p.root = d.root
				AND p.available = 1 AND p.resolution_error = ''
			WHERE j.id = ? AND j.action = 'check' AND j.state = 'running'
				AND j.path = ? AND j.root = ? AND j.engine_id = ? AND j.project_name = ?
		)`, execution.Revision, id, execution.Path, execution.Root, execution.EngineID, execution.ProjectName).Scan(&current)
		if err != nil {
			return fmt.Errorf("validate image check context before recording: %w", err)
		}
		if !current {
			outcome = Failed
			reason = CheckInputsUnavailable
			observations = nil
		}
	}
	if err := finishActionTx(ctx, tx, id, outcome, reason, observations, nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit image check outcome: %w", err)
	}
	return nil
}

func validateActionFinish(outcome State, reason FailureReason, observations *checkObservationRecord, preparation []byte) error {
	if outcome != Succeeded && outcome != Partial && outcome != Failed && outcome != Unknown {
		return errors.New("invalid action outcome")
	}
	if reason != "" && (outcome != Failed || reason != CheckInputsUnavailable) {
		return errors.New("invalid action failure reason")
	}
	if outcome == Partial && len(preparation) == 0 {
		return errors.New("partial outcome requires an update result")
	}
	if outcome == Partial {
		if err := validatePartialUpdateResult(preparation); err != nil {
			return err
		}
	}
	if observations != nil && outcome == Unknown {
		return errors.New("cannot record observations for an unknown outcome")
	}
	return nil
}

func finishActionTx(ctx context.Context, tx *sql.Tx, id string, outcome State, reason FailureReason, observations *checkObservationRecord, preparation []byte) error {
	var completed any
	if outcome != Unknown {
		completed = time.Now().UTC().UnixNano()
	}
	result, err := tx.ExecContext(ctx, `UPDATE action_jobs SET state = ?, completed_at_ns = ?, failure_reason = ?
		WHERE id = ? AND state = 'running' AND (? = '' OR action = 'check')
		AND (? = 0 OR action = 'check')
		AND (? = 0 OR action = 'update')`, outcome, completed, reason, id, reason, observations != nil, preparation != nil)
	if err != nil {
		return fmt.Errorf("record action outcome: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify action outcome: %w", err)
	}
	if count != 1 {
		if reason != "" || observations != nil || preparation != nil {
			var runningMutation bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM action_jobs
				WHERE id = ? AND state = 'running' AND
				((? = 1 AND action != 'check') OR (? = 1 AND action != 'update')))`,
				id, reason != "" || observations != nil, preparation != nil).Scan(&runningMutation); err != nil {
				return fmt.Errorf("verify action failure reason: %w", err)
			}
			if runningMutation {
				return errors.New("outcome data does not match the action")
			}
		}
		return ErrJobNotRunning
	}
	if observations != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO image_check_observations(job_id, checked_at_ns, payload)
			VALUES (?, ?, ?)`, id, observations.checkedAt.UnixNano(), observations.payload); err != nil {
			return fmt.Errorf("record image check observations: %w", err)
		}
	}
	if preparation != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO update_preparation_results(job_id, payload) VALUES (?, ?)`, id, preparation); err != nil {
			return fmt.Errorf("record update preparation result: %w", err)
		}
	}
	if outcome == Failed || outcome == Unknown {
		_, err := tx.ExecContext(ctx, `INSERT INTO action_pauses(job_id, path, engine_id, project_name, reason)
			SELECT id, path, engine_id, project_name, state FROM action_jobs
			WHERE id = ? AND (action != 'check' OR state = 'unknown')`, id)
		if err != nil {
			return fmt.Errorf("pause action domain: %w", err)
		}
	}
	return nil
}

// RecoverInterrupted requires exclusive manager startup, after all prior
// manager instances have stopped; it cannot establish that Docker work stopped.
func (s *Store) RecoverInterrupted(ctx context.Context) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin interrupted action recovery: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO action_pauses(job_id, path, engine_id, project_name, reason)
		SELECT id, path, engine_id, project_name, 'unknown' FROM action_jobs WHERE state = 'running'`)
	if err != nil {
		return 0, fmt.Errorf("pause interrupted action domains: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE action_jobs SET state = 'unknown', completed_at_ns = NULL WHERE state = 'running'`)
	if err != nil {
		return 0, fmt.Errorf("recover interrupted action jobs: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("verify interrupted action recovery: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit interrupted action recovery: %w", err)
	}
	return count, nil
}

func (s *Store) Pauses(ctx context.Context) ([]Pause, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT job_id, path, engine_id, project_name, reason
		FROM action_pauses ORDER BY job_id`)
	if err != nil {
		return nil, fmt.Errorf("read action pauses: %w", err)
	}
	defer rows.Close()
	pauses := []Pause{}
	for rows.Next() {
		var pause Pause
		if err := rows.Scan(&pause.JobID, &pause.Path, &pause.EngineID, &pause.ProjectName, &pause.Reason); err != nil {
			return nil, fmt.Errorf("read action pause: %w", err)
		}
		pauses = append(pauses, pause)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read action pauses: %w", err)
	}
	return pauses, nil
}

// ResumePause releases only the specified pause; other pauses remain in force.
// Callers must authenticate and present the uncertainty warning before consent.
func (s *Store) ResumePause(ctx context.Context, id string, acknowledgeUnknown bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin action resume: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("serialize action resume: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return err
	}
	var reason State
	err = tx.QueryRowContext(ctx, `SELECT reason FROM action_pauses WHERE job_id = ?`, id).Scan(&reason)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPauseNotFound
	}
	if err != nil {
		return fmt.Errorf("read action pause for resume: %w", err)
	}
	if reason == Unknown && !acknowledgeUnknown {
		return ErrUncertaintyNotAcknowledged
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM action_pauses WHERE job_id = ?`, id); err != nil {
		return fmt.Errorf("resume action domain: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit action resume: %w", err)
	}
	return nil
}
