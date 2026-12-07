package actions

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type queuedCheckRuntime struct{}

func (queuedCheckRuntime) Snapshot(context.Context) (*runtime.Snapshot, error) {
	return &runtime.Snapshot{ByProject: map[string][]runtime.Container{
		"example": {{ID: "container", Service: "web", OneOff: "False", ImageID: "old"}},
	}}, nil
}

func (queuedCheckRuntime) EnginePlatform(context.Context) (runtime.ImagePlatform, error) {
	return runtime.ImagePlatform{OS: "linux", Architecture: "amd64"}, nil
}

func (queuedCheckRuntime) InspectImage(context.Context, string) (runtime.ImageIdentity, error) {
	return runtime.ImageIdentity{ID: "old", ImagePlatform: runtime.ImagePlatform{OS: "linux", Architecture: "amd64"}}, nil
}

type queuedCheckRegistry struct {
	called chan string
}

func (r queuedCheckRegistry) ConfigDigest(_ context.Context, image string, _ v1.Platform) (string, error) {
	r.called <- image
	return "new", nil
}

func TestSchedulerExecutesRealCheckerWithCurrentInputs(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("name: example\nservices:\n  web:\n    image: example:new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	registryCalls := make(chan string, 1)
	results := make(chan []updates.Result, 1)
	scheduler := testScheduler(t, f, func(ctx context.Context, job Job, project *types.Project) (State, error) {
		if job.Action != Check {
			return Unknown, errors.New("unexpected mutation")
		}
		rows, err := updates.Check(ctx, project, queuedCheckRuntime{}, queuedCheckRegistry{called: registryCalls})
		if err != nil {
			return Failed, err
		}
		results <- rows
		return Succeeded, nil
	})
	cancel, done := runScheduler(t, scheduler)
	rows := receiveScheduler(t, results)
	if image := receiveScheduler(t, registryCalls); image != "example:new" {
		t.Fatalf("registry image = %q", image)
	}
	if len(rows) != 1 || rows[0].Status != updates.Available || rows[0].ObservedImage != "old" ||
		rows[0].RegistryImage != "new" || rows[0].ContainerID != "container" {
		t.Fatalf("checker results = %+v", rows)
	}
	waitSchedulerJob(t, f, check.Job.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}

func TestSchedulerContinuesConfirmedUpdateAfterInputFailure(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	update := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"),
		[]byte("services: [invalid]\n# private-fixture-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	type execution struct {
		job     Job
		project *types.Project
	}
	started := make(chan execution, 1)
	var log bytes.Buffer
	scheduler, err := NewScheduler(f.store, func(_ context.Context, job Job, project *types.Project) (State, error) {
		started <- execution{job, project}
		return Succeeded, nil
	}, slog.New(slog.NewTextHandler(&log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	call := receiveScheduler(t, started)
	if call.job.ID != update.ID || call.project.Services["web"].Image != "example:one" {
		t.Fatalf("unexpected execution: %+v", call.job)
	}
	failed, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || failed.State != Failed || failed.FailureReason != CheckInputsUnavailable {
		t.Fatalf("check failure = %+v, %v", failed, err)
	}
	waitSchedulerJob(t, f, update.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	if text := log.String(); !strings.Contains(text, "image check failed before execution") ||
		!strings.Contains(text, check.Job.ID) || !strings.Contains(text, ErrCheckInputsUnavailable.Error()) ||
		strings.Contains(text, "private-fixture-value") {
		t.Fatalf("missing check failure log: %s", text)
	}
}

func TestSchedulerReportsInputFailureWithoutQueuedUpdate(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	calls := make(chan Job, 1)
	var log bytes.Buffer
	scheduler, err := NewScheduler(f.store, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		calls <- job
		return Succeeded, nil
	}, slog.New(slog.NewTextHandler(&log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	waitSchedulerJob(t, f, check.Job.ID, Failed)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	select {
	case job := <-calls:
		t.Fatalf("unresolvable check executed: %+v", job)
	default:
	}
	failed, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || failed.FailureReason != CheckInputsUnavailable {
		t.Fatalf("check failure = %+v, %v", failed, err)
	}
	if text := log.String(); !strings.Contains(text, "image check failed before execution") ||
		!strings.Contains(text, check.Job.ID) || !strings.Contains(text, ErrCheckInputsUnavailable.Error()) {
		t.Fatalf("missing check failure log: %s", text)
	}
}
