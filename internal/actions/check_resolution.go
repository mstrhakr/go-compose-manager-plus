package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

// ResolveRunningCheck requires a reserved runtime identity and rechecks
// discovery membership after loading current Compose inputs.
func (s *Store) ResolveRunningCheck(ctx context.Context, id string) (*types.Project, error) {
	job, revision, err := s.runningCheckContext(ctx, id)
	if err != nil {
		return nil, err
	}
	if job.ProjectName == "" {
		return nil, ErrCheckContextChanged
	}
	project, err := discovery.ResolveActionProject(ctx, job.Root, job.Path)
	if err != nil {
		return nil, fmt.Errorf("resolve current image check inputs: %w", err)
	}
	latest, latestRevision, err := s.runningCheckContext(ctx, id)
	if err != nil {
		return nil, err
	}
	if revision != latestRevision || job.Path != latest.Path || job.Root != latest.Root ||
		job.EngineID != latest.EngineID || job.ProjectName != latest.ProjectName || project.Name != job.ProjectName {
		return nil, ErrCheckContextChanged
	}
	return project, nil
}

func (s *Store) runningCheckContext(ctx context.Context, id string) (Job, int64, error) {
	job, err := s.Job(ctx, id)
	if err != nil {
		return Job{}, 0, err
	}
	if job.Action != Check || job.State != Running {
		return Job{}, 0, ErrJobNotRunning
	}
	var revision int64
	err = s.db.QueryRowContext(ctx, `SELECT d.revision FROM discovered_projects p
		JOIN discovery_settings d ON d.id = 1 AND d.root = p.root
		WHERE p.path = ? AND p.root = ? AND p.available = 1`, job.Path, job.Root).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, 0, ErrCheckProjectUnavailable
	}
	if err != nil {
		return Job{}, 0, fmt.Errorf("read running image check context: %w", err)
	}
	return job, revision, nil
}
