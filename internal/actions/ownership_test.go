package actions

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

func TestSchedulerOwnershipProcessProbe(t *testing.T) {
	path := os.Getenv("CMP_ACTION_OWNER_PROBE")
	if path == "" {
		t.Skip("subprocess helper")
	}
	owner, err := acquireSchedulerOwnership(t.Context(), path)
	if os.Getenv("CMP_ACTION_OWNER_EXPECT") == "blocked" {
		if err == nil {
			_ = owner.close()
			t.Fatal("second scheduler acquired ownership")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.close(); err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerOwnershipAcrossProcessesAndDrain(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	started := make(chan string, 1)
	release := make(chan struct{})
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job.ID
		<-release
		return Succeeded, nil
	})
	cancel, done := runScheduler(t, scheduler)
	if got := receiveScheduler(t, started); got != job.ID {
		t.Fatalf("started %q, want %q", got, job.ID)
	}
	probe := func(expect string) {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), 15*time.Second)
		defer stop()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSchedulerOwnershipProcessProbe$")
		cmd.Env = append(os.Environ(), "CMP_ACTION_OWNER_PROBE="+f.store.ownerPath, "CMP_ACTION_OWNER_EXPECT="+expect)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ownership probe %s: %v: %s", expect, err, output)
		}
	}
	probe("blocked")
	cancel()
	probe("blocked")
	close(release)
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler drain = %v", err)
	}
	probe("allowed")
	waitSchedulerJob(t, f, job.ID, Succeeded)
}

func TestSchedulerRecoversInterruptedBeforeDispatch(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	interrupted := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	blocked := f.confirm(t, f.prepare(t, alias, Update), "").Job
	independent := f.confirm(t, f.prepare(t, other, Update), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	started := make(chan Job, 1)
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job
		return Succeeded, nil
	})
	cancel, done := runScheduler(t, scheduler)
	if got := receiveScheduler(t, started); got.ID != independent.ID {
		t.Fatalf("dispatched %q, want independent job %q", got.ID, independent.ID)
	}
	waitSchedulerJob(t, f, interrupted.ID, Unknown)
	waitSchedulerJob(t, f, blocked.ID, Pending)
	waitSchedulerJob(t, f, independent.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}

func TestSecondSchedulerCannotRecoverOrDispatchWhileOwnerRuns(t *testing.T) {
	f := newFixture(t)
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	other := f.addProject(t, "other", "other")
	started := make(chan string, 2)
	release := make(chan struct{})
	execute := func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job.ID
		<-release
		return Succeeded, nil
	}
	owner := testScheduler(t, f, execute)
	cancel, done := runScheduler(t, owner)
	if got := receiveScheduler(t, started); got != first.ID {
		t.Fatalf("started %q, want %q", got, first.ID)
	}
	pending := f.confirm(t, f.prepare(t, other, Update), "").Job
	otherStore := openTestStore(t, f.db.SQL)
	competitor, err := NewScheduler(otherStore, execute, testCheckExecutor(execute), owner.logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := competitor.Run(t.Context()); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("second scheduler = %v", err)
	}
	waitSchedulerJob(t, f, first.ID, Running)
	waitSchedulerJob(t, f, pending.ID, Pending)
	select {
	case got := <-started:
		t.Fatalf("competing scheduler dispatched %q", got)
	default:
	}
	cancel()
	close(release)
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler drain = %v", err)
	}
}

func TestSchedulerDoesNotDispatchWhenRecoveryFails(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `DROP TABLE action_pauses`); err != nil {
		t.Fatal(err)
	}
	started := make(chan Job, 1)
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job
		return Succeeded, nil
	})
	_, done := runScheduler(t, scheduler)
	if err := receiveScheduler(t, done); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("recovery failure = %v", err)
	}
	waitSchedulerJob(t, f, job.ID, Pending)
	select {
	case got := <-started:
		t.Fatalf("executed after recovery failure: %s", got.ID)
	default:
	}
}

func TestSchedulerOwnershipRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "owner")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if owner, err := acquireSchedulerOwnership(t.Context(), link); err == nil {
		_ = owner.close()
		t.Fatal("ownership database accepted symlink")
	}
}
