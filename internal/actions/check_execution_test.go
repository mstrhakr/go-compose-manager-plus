package actions

import (
	"bytes"
	"context"
	"errors"
	"io"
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

func (queuedCheckRuntime) EngineID(context.Context) (string, error) { return "fixture-engine", nil }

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

type mixedCheckRuntime struct{ queuedCheckRuntime }

type changingEngineRuntime struct {
	queuedCheckRuntime
	ids []string
}

func (r *changingEngineRuntime) EngineID(context.Context) (string, error) {
	id := r.ids[0]
	r.ids = r.ids[1:]
	return id, nil
}

func (mixedCheckRuntime) Snapshot(context.Context) (*runtime.Snapshot, error) {
	return &runtime.Snapshot{ByProject: map[string][]runtime.Container{
		"example": {
			{ID: "one", Service: "web", OneOff: "False", ImageID: "old"},
			{ID: "two", Service: "web", OneOff: "False", ImageID: "unreadable"},
		},
	}}, nil
}

func (mixedCheckRuntime) InspectImage(_ context.Context, id string) (runtime.ImageIdentity, error) {
	if id == "unreadable" {
		return runtime.ImageIdentity{}, errors.New("private fixture error")
	}
	return runtime.ImageIdentity{ID: id, ImagePlatform: runtime.ImagePlatform{OS: "linux", Architecture: "amd64"}}, nil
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
	scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
		return Unknown, errors.New("unexpected mutation")
	}, ImageCheckExecutor(queuedCheckRuntime{}, queuedCheckRegistry{called: registryCalls}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	if image := receiveScheduler(t, registryCalls); image != "example:new" {
		t.Fatalf("registry image = %q", image)
	}
	waitSchedulerJob(t, f, check.Job.ID, Succeeded)
	reopened := openTestStore(t, f.db.SQL)
	checkedAt, rows, err := reopened.CheckObservations(f.ctx, check.Job.ID)
	if err != nil || checkedAt.IsZero() {
		t.Fatalf("stored check observations: %v", err)
	}
	if len(rows) != 1 || rows[0].Status != updates.Available || rows[0].ObservedImage != "old" ||
		rows[0].RegistryImage != "new" || rows[0].ContainerID != "container" {
		t.Fatalf("checker results = %+v", rows)
	}
	var payload []byte
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT payload FROM image_check_observations WHERE job_id = ?`,
		check.Job.ID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	evidence, err := decodeCheckObservationPayload(payload)
	if err != nil || evidence.Inventory == nil || evidence.Inventory.ObservedAt.IsZero() ||
		len(evidence.Inventory.Copies) != 1 || evidence.Inventory.Copies[0].ContainerID != "container" {
		t.Fatalf("stored check inventory = %+v, %v", evidence.Inventory, err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DELETE FROM action_jobs WHERE id = ?`, check.Job.ID); err == nil {
		t.Fatal("job history cleanup discarded protected check observations")
	}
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
	execute := func(_ context.Context, job Job, project *types.Project) (State, error) {
		started <- execution{job, project}
		return Succeeded, nil
	}
	scheduler, err := NewScheduler(f.store, execute, testCheckExecutor(execute), slog.New(slog.NewTextHandler(&log, nil)))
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
	execute := func(_ context.Context, job Job, _ *types.Project) (State, error) {
		calls <- job
		return Succeeded, nil
	}
	scheduler, err := NewScheduler(f.store, execute, testCheckExecutor(execute), slog.New(slog.NewTextHandler(&log, nil)))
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

func TestSchedulerStoresMixedCopyObservations(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
		return Unknown, errors.New("unexpected mutation")
	}, ImageCheckExecutor(mixedCheckRuntime{}, queuedCheckRegistry{called: make(chan string, 1)}),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	waitSchedulerJob(t, f, check.Job.ID, Failed)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	_, rows, err := f.store.CheckObservations(f.ctx, check.Job.ID)
	if err != nil || len(rows) != 2 || rows[0].ContainerID != "one" || rows[0].Status != updates.Available ||
		rows[1].ContainerID != "two" || rows[1].Status != updates.Inconclusive || rows[1].Problem != "unverified" {
		t.Fatalf("mixed observations = %+v, %v", rows, err)
	}
	var payload string
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT payload FROM image_check_observations WHERE job_id = ?`,
		check.Job.ID).Scan(&payload); err != nil || strings.Contains(payload, "private fixture error") {
		t.Fatalf("observation payload contains raw error or is unreadable: %v", err)
	}
	pauses, err := f.store.Pauses(f.ctx)
	if err != nil || len(pauses) != 0 {
		t.Fatalf("mixed check paused lane: %+v, %v", pauses, err)
	}
}

func TestSchedulerRollsBackOutcomeWhenObservationWriteFails(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_observations BEFORE INSERT ON image_check_observations
			BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
		return Unknown, errors.New("unexpected mutation")
	}, ImageCheckExecutor(queuedCheckRuntime{}, queuedCheckRegistry{called: make(chan string, 1)}),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, done := runScheduler(t, scheduler)
	if err := receiveScheduler(t, done); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("observation write failure = %v", err)
	}
	job, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || job.State != Running {
		t.Fatalf("outcome was not rolled back: %+v, %v", job, err)
	}
	if _, _, err := f.store.CheckObservations(f.ctx, check.Job.ID); !errors.Is(err, ErrCheckObservationsNotFound) {
		t.Fatalf("unexpected observations after rollback: %v", err)
	}
}

func TestImageCheckExecutorRejectsChangedEngine(t *testing.T) {
	for _, ids := range [][]string{{"other"}, {"fixture-engine", "other"}} {
		docker := &changingEngineRuntime{ids: ids}
		registry := queuedCheckRegistry{called: make(chan string, 1)}
		project := &types.Project{Name: "example", Services: types.Services{"web": {Image: "example:one"}}}
		outcome, evidence, err := ImageCheckExecutor(docker, registry)(t.Context(), Job{Action: Check, EngineID: "fixture-engine"}, project)
		if outcome != Failed || evidence != nil || err == nil {
			t.Fatalf("changed engine: outcome=%s evidence=%+v error=%v", outcome, evidence, err)
		}
	}
}

func TestSchedulerKeepsEarlierObservationsAfterFailedCheck(t *testing.T) {
	f := newFixture(t)
	first, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	docker := &changingEngineRuntime{ids: []string{"fixture-engine", "fixture-engine", "other"}}
	scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
		return Unknown, errors.New("unexpected mutation")
	}, ImageCheckExecutor(docker, queuedCheckRegistry{called: make(chan string, 1)}),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	waitSchedulerJob(t, f, first.Job.ID, Succeeded)
	checkedAt, before, err := f.store.CheckObservations(f.ctx, first.Job.ID)
	if err != nil || len(before) != 1 || before[0].Status != updates.Available {
		t.Fatalf("first observations = %+v, %v", before, err)
	}
	second, created, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil || !created {
		t.Fatalf("second check admission = %+v, %v, %v", second, created, err)
	}
	scheduler.Notify()
	waitSchedulerJob(t, f, second.Job.ID, Failed)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	afterAt, after, err := f.store.CheckObservations(f.ctx, first.Job.ID)
	if err != nil || !afterAt.Equal(checkedAt) || len(after) != 1 || after[0] != before[0] {
		t.Fatalf("earlier observations changed = %+v, %v", after, err)
	}
	_, failedRows, err := f.store.CheckObservations(f.ctx, second.Job.ID)
	if err != nil || len(failedRows) != 0 {
		t.Fatalf("failed check produced evidence = %+v, %v", failedRows, err)
	}
}
