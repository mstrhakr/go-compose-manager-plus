package actions

import (
	"context"
	"errors"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type ImageCheckRuntime interface {
	updates.Runtime
	EngineID(context.Context) (string, error)
}

// ImageCheckExecutor reads only Docker and registry metadata. Its results are
// observations at check time; later publication must revalidate their context.
func ImageCheckExecutor(docker ImageCheckRuntime, registry updates.ImageRegistry) CheckExecutor {
	return func(ctx context.Context, job Job, project *types.Project) (State, *CheckEvidence, error) {
		if docker == nil || registry == nil || job.Action != Check || job.EngineID == "" {
			return Failed, nil, errors.New("image check runtime is unavailable")
		}
		id, err := docker.EngineID(ctx)
		if err != nil || id != job.EngineID {
			return Failed, nil, errors.New("image check engine identity could not be verified")
		}
		rows, inventory, checkErr := updates.CheckWithInventory(ctx, project, docker, registry)
		id, err = docker.EngineID(ctx)
		if err != nil || id != job.EngineID {
			return Failed, nil, errors.New("image check engine identity changed or could not be verified")
		}
		evidence := &CheckEvidence{Results: rows, Inventory: inventory}
		if checkErr != nil {
			return Failed, evidence, errors.New("image check did not complete")
		}
		for _, row := range rows {
			if row.Status == updates.Inconclusive {
				return Failed, evidence, errors.New("image check has inconclusive results")
			}
		}
		return Succeeded, evidence, nil
	}
}
