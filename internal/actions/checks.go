package actions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"time"
)

var ErrCheckProjectUnavailable = errors.New("image check requires an available project in the current discovery root")

var ErrCheckAlreadyRunning = errors.New("a regular image check is already running for this project")

// EnqueueScheduledCheck records one pending scheduled check per project and
// engine. Dispatch is intentionally separate from admission.
func (s *Store) EnqueueScheduledCheck(ctx context.Context, path, engineID string) (Admission, bool, error) {
	return s.enqueueCheck(ctx, "", 0, path, engineID, true)
}

// EnqueueManualCheck records an authenticated manual check in the shared action
// queue. Checks are allowed for available inactive projects.
func (s *Store) EnqueueManualCheck(ctx context.Context, userID string, authVersion int64, path, engineID string) (Admission, error) {
	admission, _, err := s.enqueueCheck(ctx, userID, authVersion, path, engineID, false)
	return admission, err
}

func (s *Store) enqueueCheck(ctx context.Context, userID string, authVersion int64, path, engineID string, scheduled bool) (Admission, bool, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || engineID == "" || len(engineID) > 256 {
		return Admission{}, false, errors.New("image check requires an engine identity and clean absolute project path")
	}
	if scheduled != (userID == "") || !scheduled && authVersion < 1 {
		return Admission{}, false, errors.New("image check identity does not match its admission type")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Admission{}, false, fmt.Errorf("begin image check admission: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE action_settings SET id = id WHERE id = 1`)
	if err != nil {
		return Admission{}, false, fmt.Errorf("serialize image check admission: %w", err)
	}
	if err := requireUpdated(result, "action settings are unavailable"); err != nil {
		return Admission{}, false, err
	}
	if !scheduled {
		if err := validateActor(ctx, tx, userID, authVersion); err != nil {
			return Admission{}, false, err
		}
	}
	var root string
	if err := tx.QueryRowContext(ctx, `SELECT p.root FROM discovered_projects p
		JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE p.path = ? AND p.available = 1`, path).Scan(&root); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Admission{}, false, ErrCheckProjectUnavailable
		}
		return Admission{}, false, fmt.Errorf("read image check project membership: %w", err)
	}
	if !scheduled {
		existing, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
			WHERE action = 'check' AND user_id IS NULL AND path = ? AND state = 'running'
			ORDER BY created_at_ns, id LIMIT 1`, path))
		if err == nil {
			return Admission{Job: existing}, false, ErrCheckAlreadyRunning
		}
		if !errors.Is(err, ErrJobNotFound) {
			return Admission{}, false, err
		}
	}
	var existing Job
	if scheduled {
		existing, err = scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
			WHERE action = 'check' AND user_id IS NULL AND path = ? AND engine_id = ? AND state = 'pending'
			ORDER BY queue_position, id LIMIT 1`, path, engineID))
		if err != nil && !errors.Is(err, ErrJobNotFound) {
			return Admission{}, false, err
		}
	}
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'pending'`).Scan(&pending); err != nil {
		return Admission{}, false, fmt.Errorf("count pending actions: %w", err)
	}
	if scheduled && existing.ID != "" {
		return Admission{Job: existing, PendingCount: pending, WarnPending: pending >= PendingWarning}, false, nil
	}
	if pending >= MaxPending {
		return Admission{}, false, ErrQueueFull
	}
	if err := reserveCheckObservationCapacity(ctx, tx, true); err != nil {
		return Admission{}, false, err
	}
	var position int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(queue_position), 0) FROM action_jobs
		WHERE state = 'pending'`).Scan(&position); err != nil {
		return Admission{}, false, fmt.Errorf("locate pending queue end: %w", err)
	}
	if position == math.MaxInt64 {
		return Admission{}, false, errors.New("pending queue position range is exhausted")
	}
	id, err := newJobID()
	if err != nil {
		return Admission{}, false, err
	}
	now := time.Now().UTC()
	job := Job{ID: id, UserID: userID, Path: path, Root: root, EngineID: engineID, Action: Check,
		State: Pending, Position: position + 1, CreatedAt: now}
	options, err := json.Marshal(job.Options)
	if err != nil {
		return Admission{}, false, fmt.Errorf("encode image check options: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
		VALUES (?, ?, ?, ?, ?, '', 'check', ?, NULL, 'pending', ?, ?)`,
		id, nullableUserID(userID), path, root, engineID, options, job.Position, now.UnixNano()); err != nil {
		return Admission{}, false, fmt.Errorf("save pending image check: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Admission{}, false, fmt.Errorf("commit image check admission: %w", err)
	}
	return Admission{Job: job, PendingCount: pending + 1, WarnPending: pending+1 >= PendingWarning}, true, nil
}

func nullableUserID(userID string) any {
	if userID == "" {
		return nil
	}
	return userID
}

// LatestCheck returns the active check for a project, or its most recent
// completed check when none is queued or running, scoped to current membership
// and Docker engine identity.
func (s *Store) LatestCheck(ctx context.Context, path, root, engineID string) (Job, error) {
	return scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
		WHERE action = 'check' AND path = ? AND root = ? AND engine_id = ?
		AND EXISTS (SELECT 1 FROM discovery_settings d
			JOIN discovered_projects p ON p.root = d.root AND p.path = action_jobs.path AND p.available = 1
			WHERE d.id = 1 AND d.root = ?)
		ORDER BY CASE state WHEN 'running' THEN 0 WHEN 'pending' THEN 1 ELSE 2 END,
			CASE WHEN state = 'pending' THEN queue_position END,
			COALESCE(completed_at_ns, created_at_ns) DESC, id DESC
		LIMIT 1`, path, root, engineID, root))
}
