package actions

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
)

const (
	QueueRecentLimit = 100
	queueActiveLimit = MaxPending + 16
)

type QueueFilter struct {
	Action Action
	State  State
	Path   string
}

type QueueView struct {
	Active    []Job
	Recent    []Job
	Truncated bool
}

// Queue returns all matching active jobs and a bounded set of recent outcomes
// from one consistent snapshot. It does not change queue state or retention.
func (s *Store) Queue(ctx context.Context, filter QueueFilter) (QueueView, error) {
	if filter.Action != "" && filter.Action != Up && filter.Action != Down &&
		filter.Action != Update && filter.Action != Check {
		return QueueView{}, errors.New("invalid queue action filter")
	}
	if filter.State != "" && filter.State != Pending && filter.State != Running &&
		filter.State != Succeeded && filter.State != Partial && filter.State != Failed &&
		filter.State != Canceled && filter.State != Unknown {
		return QueueView{}, errors.New("invalid queue state filter")
	}
	if filter.Path != "" && (len(filter.Path) > 4096 || !filepath.IsAbs(filter.Path) || filepath.Clean(filter.Path) != filter.Path) {
		return QueueView{}, errors.New("invalid queue project path")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QueueView{}, fmt.Errorf("begin queue view: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	query := func(active bool) ([]Job, error) {
		clause := `state IN ('pending', 'running')
			ORDER BY CASE state WHEN 'running' THEN 0 ELSE 1 END, queue_position, id LIMIT ?`
		limit := queueActiveLimit + 1
		if !active {
			clause = `state NOT IN ('pending', 'running')
				ORDER BY COALESCE(completed_at_ns, created_at_ns) DESC, id DESC
				LIMIT ?`
			limit = QueueRecentLimit + 1
		}
		args := []any{filter.Action, filter.Action, filter.State, filter.State, filter.Path, filter.Path}
		args = append(args, limit)
		rows, err := tx.QueryContext(ctx, `SELECT `+jobColumns+` FROM action_jobs
			WHERE (? = '' OR action = ?) AND (? = '' OR state = ?)
			AND (? = '' OR path = ?) AND `+clause, args...)
		if err != nil {
			return nil, fmt.Errorf("read queue view: %w", err)
		}
		defer rows.Close()
		var jobs []Job
		for rows.Next() {
			job, err := scanJob(rows)
			if err != nil {
				return nil, err
			}
			jobs = append(jobs, job)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("read queue view: %w", err)
		}
		return jobs, nil
	}
	active, err := query(true)
	if err != nil {
		return QueueView{}, err
	}
	if len(active) > queueActiveLimit {
		return QueueView{}, errors.New("active action queue exceeds its supported limit")
	}
	recent, err := query(false)
	if err != nil {
		return QueueView{}, err
	}
	if err := tx.Commit(); err != nil {
		return QueueView{}, fmt.Errorf("finish queue view: %w", err)
	}
	view := QueueView{Active: active, Recent: recent}
	if len(view.Recent) > QueueRecentLimit {
		view.Truncated = true
		view.Recent = view.Recent[:QueueRecentLimit]
	}
	return view, nil
}
