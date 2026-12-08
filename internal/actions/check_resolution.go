package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

type CheckExecutionContext struct {
	Path        string
	Root        string
	EngineID    string
	ProjectName string
	Revision    int64
}

// ResolveRunningCheck requires the caller to own the running job's reservation
// and rechecks discovery membership after loading current Compose inputs.
func (s *Store) ResolveRunningCheck(ctx context.Context, id string) (*types.Project, error) {
	project, _, err := s.ResolveRunningCheckContext(ctx, id)
	return project, err
}

func (s *Store) ResolveRunningCheckContext(ctx context.Context, id string) (*types.Project, CheckExecutionContext, error) {
	job, revision, err := s.runningCheckContext(ctx, id)
	if err != nil {
		return nil, CheckExecutionContext{}, err
	}
	if job.ProjectName == "" {
		return nil, CheckExecutionContext{}, ErrCheckContextChanged
	}
	project, err := discovery.ResolveActionProject(ctx, job.Root, job.Path)
	if err != nil {
		return nil, CheckExecutionContext{}, fmt.Errorf("%w: %w", ErrCheckInputsUnavailable, err)
	}
	latest, latestRevision, err := s.runningCheckContext(ctx, id)
	if err != nil {
		return nil, CheckExecutionContext{}, err
	}
	if revision != latestRevision || job.Path != latest.Path || job.Root != latest.Root ||
		job.EngineID != latest.EngineID || job.ProjectName != latest.ProjectName || project.Name != job.ProjectName {
		return nil, CheckExecutionContext{}, ErrCheckContextChanged
	}
	return project, CheckExecutionContext{
		Path: job.Path, Root: job.Root, EngineID: job.EngineID,
		ProjectName: job.ProjectName, Revision: revision,
	}, nil
}

func (s *Store) runningCheckContext(ctx context.Context, id string) (Job, int64, error) {
	var job Job
	var revision sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT j.id, j.path, j.root, j.engine_id, j.project_name,
		j.action, j.state, d.revision
		FROM action_jobs j
		LEFT JOIN discovered_projects p ON p.path = j.path AND p.root = j.root AND p.available = 1
		LEFT JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE j.id = ?`, id).Scan(&job.ID, &job.Path, &job.Root, &job.EngineID, &job.ProjectName,
		&job.Action, &job.State, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, 0, ErrJobNotFound
	}
	if err != nil {
		return Job{}, 0, fmt.Errorf("read running image check context: %w", err)
	}
	if job.Action != Check || job.State != Running {
		return Job{}, 0, ErrJobNotRunning
	}
	if !revision.Valid {
		return Job{}, 0, ErrCheckProjectUnavailable
	}
	return job, revision.Int64, nil
}
