package actions

import (
	"context"
	"errors"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type composeUpFixture struct {
	calls   int
	engine  string
	project *types.Project
	force   bool
	wait    bool
	err     error
}

func (c *composeUpFixture) Up(_ context.Context, engine string, project *types.Project, force, wait bool) error {
	c.calls++
	c.engine, c.project, c.force, c.wait = engine, project, force, wait
	return c.err
}

func TestComposeUpExecutorUsesSavedJobAndDoesNotExecuteUpdate(t *testing.T) {
	compose := &composeUpFixture{}
	execute := ComposeUpExecutor(compose)
	project := &types.Project{Name: "saved-project"}
	job := Job{Action: Up, EngineID: "saved-engine", ProjectName: project.Name, Options: Options{ForceRecreate: true, Wait: true}}
	state, err := execute(context.Background(), job, project)
	if state != Succeeded || err != nil || compose.calls != 1 || compose.project != project ||
		compose.engine != job.EngineID || !compose.force || !compose.wait {
		t.Fatalf("state=%s err=%v calls=%d", state, err, compose.calls)
	}
	job.Action = Update
	state, err = execute(context.Background(), job, project)
	if state != Failed || err == nil || compose.calls != 1 {
		t.Fatalf("Update must not invoke Up: state=%s err=%v calls=%d", state, err, compose.calls)
	}
	job.Action = Up
	job.ProjectName = "different"
	state, err = execute(context.Background(), job, project)
	if state != Failed || err == nil || compose.calls != 1 {
		t.Fatalf("mismatched project must not execute: state=%s err=%v calls=%d", state, err, compose.calls)
	}
}

func TestComposeUpExecutorPreservesUncertainty(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want State
	}{
		{"unsupported", runtime.ErrComposeUnsupported, Failed},
		{"wrong engine", runtime.ErrComposeEngineUnverified, Failed},
		{"unconfirmed outcome", runtime.ErrComposeOutcomeUncertain, Unknown},
		{"unclassified failure", errors.New("private output"), Unknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			compose := &composeUpFixture{err: tt.err}
			execute := ComposeUpExecutor(compose)
			state, err := execute(context.Background(), Job{Action: Up, EngineID: "engine", ProjectName: "project"}, &types.Project{Name: "project"})
			if state != tt.want || err == nil || (state == Unknown && !errors.Is(err, runtime.ErrComposeOutcomeUncertain)) {
				t.Fatalf("state=%s err=%v", state, err)
			}
		})
	}
}
