package actions

import (
	"context"
	"errors"

	"github.com/compose-spec/compose-go/v2/types"
)

var (
	ErrUpdateNotApplied = errors.New("prepared images were not applied: safe running-copy application is unavailable")
	ErrUpdateIncomplete = errors.New("image preparation or target selection was incomplete; no containers were updated")
)

type UpdateExecutor func(context.Context, Job, *types.Project) (State, UpdatePreparation, error)

// PreparationOnlyUpdateExecutor explicitly refuses container application until
// an executor can preserve the running-copy boundary.
func PreparationOnlyUpdateExecutor(docker UpdateRuntime) UpdateExecutor {
	return func(ctx context.Context, job Job, project *types.Project) (State, UpdatePreparation, error) {
		report, err := PrepareUpdate(ctx, job, project, docker)
		if err != nil {
			if errors.Is(err, ErrUpdateUncertain) {
				return Unknown, report, err
			}
			return Failed, report, err
		}
		for _, service := range report.Services {
			if service.Status != ImagePrepared {
				return Failed, report, ErrUpdateIncomplete
			}
		}
		if report.ApplicationBlocked || len(report.ExcludedTargets) > 0 {
			return Failed, report, ErrUpdateIncomplete
		}
		if len(report.EligibleTargets) > 0 {
			return Failed, report, ErrUpdateNotApplied
		}
		return Succeeded, report, nil
	}
}
