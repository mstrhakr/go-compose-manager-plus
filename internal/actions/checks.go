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

// EnqueueScheduledCheck records one pending scheduled check per project and
// engine. Dispatch is intentionally separate from admission.
func (s *Store) EnqueueScheduledCheck(ctx context.Context, path, engineID string) (Admission, bool, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || engineID == "" || len(engineID) > 256 {
		return Admission{}, false, errors.New("image check requires an engine identity and clean absolute project path")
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
	var root string
	if err := tx.QueryRowContext(ctx, `SELECT p.root FROM discovered_projects p
		JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE p.path = ? AND p.available = 1`, path).Scan(&root); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Admission{}, false, ErrCheckProjectUnavailable
		}
		return Admission{}, false, fmt.Errorf("read image check project membership: %w", err)
	}
	existing, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
		WHERE action = 'check' AND user_id IS NULL AND path = ? AND engine_id = ? AND state = 'pending'
		ORDER BY queue_position, id LIMIT 1`, path, engineID))
	if err != nil && !errors.Is(err, ErrJobNotFound) {
		return Admission{}, false, err
	}
	var pending int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM action_jobs WHERE state = 'pending'`).Scan(&pending); err != nil {
		return Admission{}, false, fmt.Errorf("count pending actions: %w", err)
	}
	if err == nil {
		return Admission{Job: existing, PendingCount: pending, WarnPending: pending >= PendingWarning}, false, nil
	}
	if pending >= MaxPending {
		return Admission{}, false, ErrQueueFull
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
	job := Job{ID: id, Path: path, Root: root, EngineID: engineID, Action: Check,
		State: Pending, Position: position + 1, CreatedAt: now}
	options, err := json.Marshal(job.Options)
	if err != nil {
		return Admission{}, false, fmt.Errorf("encode image check options: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO action_jobs
		(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id, state, queue_position, created_at_ns)
		VALUES (?, NULL, ?, ?, ?, '', 'check', ?, NULL, 'pending', ?, ?)`,
		id, path, root, engineID, options, job.Position, now.UnixNano()); err != nil {
		return Admission{}, false, fmt.Errorf("save pending image check: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Admission{}, false, fmt.Errorf("commit image check admission: %w", err)
	}
	return Admission{Job: job, PendingCount: pending + 1, WarnPending: pending+1 >= PendingWarning}, true, nil
}
