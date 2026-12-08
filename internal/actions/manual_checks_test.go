package actions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	v1 "github.com/google/go-containerregistry/pkg/v1"
)

type blockingManualCheckRegistry struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (registry *blockingManualCheckRegistry) ConfigDigest(ctx context.Context, _ string, _ v1.Platform) (string, error) {
	registry.once.Do(func() { close(registry.started) })
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-registry.release:
		return "new", nil
	}
}

func TestManualCheckAdmissionAllowsInactiveProjectsAndSharesQueue(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET active = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	admission, err := f.store.EnqueueManualCheck(f.ctx, f.user.ID, f.user.AuthVersion, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if admission.Job.Action != Check || admission.Job.UserID != f.user.ID ||
		admission.Job.State != Pending || admission.PendingCount != 1 {
		t.Fatalf("manual check admission = %+v", admission)
	}
	job, project, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != admission.Job.ID || project != nil {
		t.Fatalf("manual check did not use shared reservation: %+v, project=%v, err=%v", job, project, err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, job.ID); err != nil {
		t.Fatalf("inactive project check inputs = %v", err)
	}
}

func TestManualCheckRefusesStaleDuplicateOfRunningRegularCheck(t *testing.T) {
	f := newFixture(t)
	regular, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	admission, err := f.store.EnqueueManualCheck(f.ctx, f.user.ID, f.user.AuthVersion, f.path, "fixture-engine")
	if !errors.Is(err, ErrCheckAlreadyRunning) || admission.Job.ID != regular.Job.ID ||
		admission.Job.State != Running {
		t.Fatalf("stale manual duplicate = %+v, %v", admission, err)
	}
}

func TestManualCheckDoesNotConsumeOrBecomePendingManualSlot(t *testing.T) {
	f := newFixture(t)
	limit := 1
	if err := f.store.SetProjectPolicy(f.ctx, f.path, ProjectPolicy{PendingLimit: &limit}); err != nil {
		t.Fatal(err)
	}
	check, err := f.store.EnqueueManualCheck(f.ctx, f.user.ID, f.user.AuthVersion, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Confirm(f.ctx, f.prepare(t, f.path, Update), check.Job.ID); !errors.Is(err, ErrReplacementUnavailable) {
		t.Fatalf("manual check replaced as a manual mutation: %v", err)
	}
	update := f.confirm(t, f.prepare(t, f.path, Update), "")
	if update.Job.Action != Update || update.PendingCount != 2 {
		t.Fatalf("manual check consumed the per-stack slot: %+v", update)
	}
}

func TestLatestCheckPrefersSharedActiveStatusThenNewestResult(t *testing.T) {
	f := newFixture(t)
	first, err := f.store.EnqueueManualCheck(f.ctx, f.user.ID, f.user.AuthVersion, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	latest, err := f.store.LatestCheck(f.ctx, f.path, f.root, "fixture-engine")
	if err != nil || latest.ID != first.Job.ID || latest.State != Pending {
		t.Fatalf("latest pending check = %+v, %v", latest, err)
	}
	running, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	latest, err = f.store.LatestCheck(f.ctx, f.path, f.root, "fixture-engine")
	if err != nil || latest.ID != running.ID || latest.State != Running {
		t.Fatalf("latest running check = %+v, %v", latest, err)
	}
	if err := f.store.Finish(f.ctx, running.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	latest, err = f.store.LatestCheck(f.ctx, f.path, f.root, "fixture-engine")
	if err != nil || latest.ID != first.Job.ID || latest.State != Succeeded {
		t.Fatalf("latest completed check = %+v, %v", latest, err)
	}
	if _, err := f.store.LatestCheck(f.ctx, f.path, f.root, "other-engine"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("check from a different Docker engine was visible: %v", err)
	}
	if _, err := f.store.LatestCheck(f.ctx, f.path, f.root+"-other", "fixture-engine"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("check outside the current discovery root was visible: %v", err)
	}
}

func TestManualCheckQueuesAheadOfSameStackUpdate(t *testing.T) {
	f := newFixture(t)
	check, err := f.store.EnqueueManualCheck(f.ctx, f.user.ID, f.user.AuthVersion, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	update := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	registry := &blockingManualCheckRegistry{started: make(chan struct{}), release: make(chan struct{})}
	updateStarted := make(chan Job, 1)
	scheduler, err := NewScheduler(f.store, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		updateStarted <- job
		return Succeeded, nil
	}, ImageCheckExecutor(queuedCheckRuntime{}, registry), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	receiveScheduler(t, registry.started)
	select {
	case job := <-updateStarted:
		t.Fatalf("same-stack Update bypassed manual image check: %+v", job)
	default:
	}
	close(registry.release)
	if job := receiveScheduler(t, updateStarted); job.ID != update.ID {
		t.Fatalf("queued Update = %+v, want %s", job, update.ID)
	}
	waitSchedulerJob(t, f, check.Job.ID, Succeeded)
	waitSchedulerJob(t, f, update.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}
