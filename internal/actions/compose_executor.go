package actions

import (
	"context"
	"errors"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type ComposeUpRuntime interface {
	Up(context.Context, string, *types.Project, bool, bool) error
}

// ComposeUpExecutor handles native Up only; Update needs its own guarded executor.
func ComposeUpExecutor(compose ComposeUpRuntime) Executor {
	return func(ctx context.Context, job Job, project *types.Project) (State, error) {
		if compose == nil || job.Action != Up {
			return Failed, errors.New("native Compose Up is unavailable for this action")
		}
		if project == nil || job.ProjectName == "" || project.Name != job.ProjectName || job.EngineID == "" {
			return Failed, errors.New("confirmed Compose project or engine identity is unavailable")
		}
		err := compose.Up(ctx, job.EngineID, project, job.Options.ForceRecreate, job.Options.Wait)
		switch {
		case err == nil:
			return Succeeded, nil
		case errors.Is(err, runtime.ErrComposeUnsupported), errors.Is(err, runtime.ErrComposeEngineUnverified):
			return Failed, err
		default:
			return Unknown, runtime.ErrComposeOutcomeUncertain
		}
	}
}
