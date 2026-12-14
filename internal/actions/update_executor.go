package actions

import (
	"context"
	"errors"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

var (
	ErrUpdateNotApplied = errors.New("prepared images were not applied: safe running-copy application is unavailable")
	ErrUpdateIncomplete = errors.New("image preparation or target selection was incomplete; no containers were updated")
)

type UpdateExecutor func(context.Context, Job, *types.Project) (State, UpdatePreparation, error)

type UpdateApplier interface {
	ApplyUpdate(context.Context, string, *types.Project, []runtime.UpdateService) error
}

func ComposeUpdateExecutor(docker UpdateRuntime, applier UpdateApplier) UpdateExecutor {
	return func(ctx context.Context, job Job, project *types.Project) (outcome State, report UpdatePreparation, resultErr error) {
		attempted := false
		defer func() {
			boundUpdateResult(&outcome, &report, &resultErr, attempted)
		}()
		report, err := PrepareUpdate(ctx, job, project, docker)
		if err != nil {
			if errors.Is(err, ErrUpdateUncertain) {
				return Unknown, report, err
			}
			return Failed, report, err
		}
		if report.ApplicationBlocked {
			return Failed, report, ErrUpdateIncomplete
		}
		if len(report.ApplicationTargets) == 0 {
			if updatePreparationIncomplete(report) {
				return Failed, report, ErrUpdateIncomplete
			}
			return Succeeded, report, nil
		}
		if applier == nil {
			return Failed, report, ErrUpdateNotApplied
		}
		progress, tracking := progressFromContext(ctx)
		if tracking {
			progress.workDiscover()
		}
		targets := make([]runtime.UpdateService, 0, len(report.ApplicationTargets))
		for _, target := range report.ApplicationTargets {
			targets = append(targets, runtime.UpdateService{Name: target.Service, Replicas: target.Replicas})
		}
		largestResult := report
		largestResult.AppliedServices = make([]string, 0, len(report.ApplicationTargets))
		for _, target := range report.ApplicationTargets {
			largestResult.AppliedServices = append(largestResult.AppliedServices, target.Service)
		}
		if _, err := makeUpdatePreparationResult(largestResult, runtime.ErrComposeEngineUnverified); errors.Is(err, ErrUpdateResultTooLarge) {
			return Failed, UpdatePreparation{ApplicationBlocked: true}, ErrUpdateResultTooLarge
		} else if err != nil {
			return Failed, report, err
		}
		attempted = true
		if tracking {
			progress.workStart("compose_apply")
		}
		err = applier.ApplyUpdate(ctx, job.EngineID, project, targets)
		if tracking {
			progress.workFinish(err == nil, err == nil || errors.Is(err, runtime.ErrComposeUnsupported) ||
				errors.Is(err, runtime.ErrComposeEngineUnverified) || errors.Is(err, runtime.ErrDockerMutationsDisabled) ||
				errors.Is(err, runtime.ErrDockerPathUnverified))
		}
		if err != nil {
			if errors.Is(err, runtime.ErrComposeOutcomeUncertain) {
				return Unknown, report, err
			}
			if errors.Is(err, runtime.ErrComposeUnsupported) || errors.Is(err, runtime.ErrComposeEngineUnverified) ||
				errors.Is(err, runtime.ErrDockerMutationsDisabled) || errors.Is(err, runtime.ErrDockerPathUnverified) {
				return Failed, report, err
			}
			return Unknown, report, runtime.ErrComposeOutcomeUncertain
		}
		for _, target := range report.ApplicationTargets {
			report.AppliedServices = append(report.AppliedServices, target.Service)
		}
		if updatePreparationIncomplete(report) || len(report.SkippedServices) != 0 {
			return Partial, report, nil
		}
		return Succeeded, report, nil
	}
}

func updatePreparationIncomplete(report UpdatePreparation) bool {
	for _, service := range report.Services {
		if service.Status != ImagePrepared {
			return true
		}
	}
	return false
}

// PreparationOnlyUpdateExecutor preserves the no-application behavior for
// schedulers that are configured without a Compose application boundary.
func PreparationOnlyUpdateExecutor(docker UpdateRuntime) UpdateExecutor {
	return func(ctx context.Context, job Job, project *types.Project) (outcome State, report UpdatePreparation, resultErr error) {
		defer func() {
			boundUpdateResult(&outcome, &report, &resultErr, false)
		}()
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

func boundUpdateResult(outcome *State, report *UpdatePreparation, err *error, attempted bool) {
	if _, encodeErr := makeUpdatePreparationResult(*report, *err); !errors.Is(encodeErr, ErrUpdateResultTooLarge) {
		return
	}
	if *outcome == Unknown || attempted {
		*outcome = Unknown
	} else {
		*outcome = Failed
	}
	*report = UpdatePreparation{ApplicationBlocked: !attempted}
	*err = errors.Join(ErrUpdateResultTooLarge, *err)
}
