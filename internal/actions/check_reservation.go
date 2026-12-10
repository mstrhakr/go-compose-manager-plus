package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

var (
	ErrCheckInputsUnavailable = errors.New("image check inputs are unavailable or invalid")
	errManualReady            = errors.New("a manual action became eligible")
)

type checkCandidate struct {
	id       string
	path     string
	root     string
	engine   string
	position int64
	revision int64
}

// claimScheduledCheck resolves candidates outside the write transaction, then
// atomically rechecks eligibility and binds the runtime lane. Its caller must
// resolve the running check again before execution.
func (s *Store) claimScheduledCheck(ctx context.Context) (Job, []QueueNotice, error) {
	var free bool
	if err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM action_jobs WHERE state = 'running') < workers
		FROM action_settings WHERE id = 1`).Scan(&free); err != nil {
		return Job{}, nil, fmt.Errorf("read image check worker availability: %w", err)
	}
	if !free {
		return Job{}, nil, ErrNoEligibleJob
	}
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.path, j.root, j.engine_id, j.queue_position, d.revision
		FROM action_jobs j
		JOIN discovered_projects p ON p.path = j.path AND p.root = j.root AND p.available = 1
		JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE j.action = 'check' AND j.state = 'pending'
		AND NOT EXISTS (SELECT 1 FROM action_jobs p WHERE p.state = 'pending' AND p.path = j.path
			AND (p.queue_position < j.queue_position OR (p.queue_position = j.queue_position AND p.id < j.id)))
		AND NOT EXISTS (SELECT 1 FROM action_jobs r WHERE r.state = 'running' AND r.path = j.path)
		AND NOT EXISTS (SELECT 1 FROM action_pauses p WHERE p.reason = 'unknown' AND p.path = j.path)
		ORDER BY j.queue_position, j.id`)
	if err != nil {
		return Job{}, nil, fmt.Errorf("read pending image checks: %w", err)
	}
	var candidates []checkCandidate
	for rows.Next() {
		var c checkCandidate
		if err := rows.Scan(&c.id, &c.path, &c.root, &c.engine, &c.position, &c.revision); err != nil {
			_ = rows.Close()
			return Job{}, nil, fmt.Errorf("read pending image check: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Job{}, nil, fmt.Errorf("read pending image checks: %w", err)
	}
	if err := rows.Close(); err != nil {
		return Job{}, nil, fmt.Errorf("close pending image checks: %w", err)
	}
	var blocked []QueueNotice
	for _, c := range candidates {
		project, err := discovery.ResolveActionProject(ctx, c.root, c.path)
		if err != nil || project.Name == "" {
			if ctx.Err() != nil {
				return Job{}, blocked, ctx.Err()
			}
			failed, err := s.failUnresolvableCheck(ctx, c)
			if err != nil {
				return Job{}, blocked, err
			}
			if failed {
				blocked = append(blocked, QueueNotice{ID: c.id, State: Failed, Reason: ErrCheckInputsUnavailable})
				return Job{}, blocked, errManualReady
			}
			blocked = append(blocked, QueueNotice{ID: c.id, State: Pending, Reason: ErrCheckInputsUnavailable})
			continue
		}
		job, err := s.reserveCheck(ctx, c, project.Name)
		if errors.Is(err, ErrCheckObservationBudget) {
			blocked = append(blocked, QueueNotice{ID: c.id, State: Pending, Reason: err})
			continue
		}
		if errors.Is(err, ErrNoEligibleJob) {
			continue
		}
		if err != nil {
			return Job{}, blocked, err
		}
		return job, blocked, nil
	}
	return Job{}, blocked, ErrNoEligibleJob
}

func (s *Store) failUnresolvableCheck(ctx context.Context, c checkCandidate) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE action_jobs AS j
		SET state = 'failed', completed_at_ns = ?, failure_reason = ?
		WHERE j.id = ? AND j.action = 'check' AND j.state = 'pending'
		AND j.path = ? AND j.root = ? AND j.engine_id = ? AND j.queue_position = ?
		AND EXISTS (SELECT 1 FROM discovered_projects p
			JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
			WHERE p.path = j.path AND p.root = j.root AND p.available = 1 AND d.revision = ?)
		AND NOT EXISTS (SELECT 1 FROM action_jobs p WHERE p.state = 'pending' AND p.path = j.path
			AND (p.queue_position < j.queue_position OR (p.queue_position = j.queue_position AND p.id < j.id)))
		AND NOT EXISTS (SELECT 1 FROM action_jobs r WHERE r.state = 'running' AND r.path = j.path)
		AND NOT EXISTS (SELECT 1 FROM action_pauses p WHERE p.reason = 'unknown' AND p.path = j.path)`,
		time.Now().UTC().UnixNano(), CheckInputsUnavailable, c.id, c.path, c.root, c.engine, c.position, c.revision)
	if err != nil {
		return false, fmt.Errorf("record image check input failure: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("verify image check input failure: %w", err)
	}
	return count == 1, nil
}

func (s *Store) reserveCheck(ctx context.Context, c checkCandidate, name string) (Job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, fmt.Errorf("begin image check reservation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return Job{}, fmt.Errorf("serialize image check reservation: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return Job{}, err
	}
	settings, err := readSettings(ctx, tx)
	if err != nil {
		return Job{}, err
	}
	var running int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'running'`).Scan(&running); err != nil {
		return Job{}, fmt.Errorf("count running actions: %w", err)
	}
	if running >= settings.Workers {
		return Job{}, ErrNoEligibleJob
	}
	available, err := updateResultCapacityAvailable(ctx, tx)
	if err != nil {
		return Job{}, err
	}
	if _, err := scanJob(tx.QueryRowContext(ctx, eligibleManualJob, available, false)); err == nil {
		return Job{}, errManualReady
	} else if !errors.Is(err, ErrJobNotFound) {
		return Job{}, err
	}
	if err := reserveCheckObservationCapacity(ctx, tx, false); err != nil {
		return Job{}, err
	}
	result, err = tx.ExecContext(ctx, `UPDATE action_jobs AS j SET state = 'running', project_name = ?
		WHERE j.id = ? AND j.action = 'check' AND j.state = 'pending'
		AND j.path = ? AND j.root = ? AND j.engine_id = ? AND j.queue_position = ?
		AND EXISTS (SELECT 1 FROM discovered_projects p
			JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
			WHERE p.path = j.path AND p.root = j.root AND p.available = 1 AND d.revision = ?)
		AND NOT EXISTS (SELECT 1 FROM action_jobs p
			WHERE p.state = 'pending' AND (p.queue_position < j.queue_position OR
				(p.queue_position = j.queue_position AND p.id < j.id))
			AND (p.path = j.path OR (p.engine_id = j.engine_id AND p.project_name = ?)))
		AND NOT EXISTS (SELECT 1 FROM action_jobs r WHERE r.state = 'running'
			AND (r.path = j.path OR (r.engine_id = j.engine_id AND r.project_name = ?)))
		AND NOT EXISTS (SELECT 1 FROM action_pauses p
			WHERE (p.reason = 'unknown' AND p.path = j.path)
				OR (p.engine_id = j.engine_id AND p.project_name = ?))`,
		name, c.id, c.path, c.root, c.engine, c.position, c.revision, name, name, name)
	if err != nil {
		return Job{}, fmt.Errorf("reserve image check: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return Job{}, fmt.Errorf("verify image check reservation: %w", err)
	}
	if count != 1 {
		return Job{}, ErrNoEligibleJob
	}
	job, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs WHERE id = ?`, c.id))
	if err != nil {
		return Job{}, err
	}
	if err := tx.Commit(); err != nil {
		return Job{}, fmt.Errorf("commit image check reservation: %w", err)
	}
	return job, nil
}
