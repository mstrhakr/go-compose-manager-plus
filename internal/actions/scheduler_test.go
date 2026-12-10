package actions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

func testScheduler(t *testing.T, f *fixture, execute Executor) *Scheduler {
	t.Helper()
	scheduler, err := NewScheduler(f.store, execute, testCheckExecutor(execute), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return scheduler
}

func testCheckExecutor(execute Executor) CheckExecutor {
	return func(ctx context.Context, job Job, project *types.Project) (State, *CheckEvidence, error) {
		state, err := execute(ctx, job, project)
		return state, nil, err
	}
}

func runScheduler(t *testing.T, scheduler *Scheduler) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- scheduler.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Error("scheduler did not drain")
		}
	})
	return cancel, done
}

func receiveScheduler[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(time.Minute):
		t.Fatal("scheduler did not make expected progress")
		var zero T
		return zero
	}
}

func waitSchedulerJob(t *testing.T, f *fixture, id string, state State) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := f.store.Job(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if job.State == state {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("job %s state = %s, want %s", id, job.State, state)
		case <-ticker.C:
		}
	}
}

func TestSchedulerSignalsCoordinationFailure(t *testing.T) {
	execute := func(context.Context, Job, *types.Project) (State, error) { return Failed, nil }
	scheduler, err := NewScheduler(&Store{}, execute, testCheckExecutor(execute), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-scheduler.Failed():
		t.Fatal("scheduler signaled failure before halting")
	default:
	}
	cause := errors.New("coordination failed")
	scheduler.halt(cause)
	scheduler.halt(cause)
	receiveScheduler(t, scheduler.Failed())
	if !errors.Is(scheduler.Failure(), ErrSchedulerUnavailable) || !errors.Is(scheduler.Failure(), cause) {
		t.Fatalf("reported failure = %v", scheduler.Failure())
	}
}

func TestOversizedCheckDoesNotHaltScheduler(t *testing.T) {
	f := newFixture(t)
	first, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	execute := func(context.Context, Job, *types.Project) (State, error) { return Succeeded, nil }
	check := func(context.Context, Job, *types.Project) (State, *CheckEvidence, error) {
		if calls.Add(1) == 1 {
			return Succeeded, &CheckEvidence{Inventory: &updates.CheckInventory{
				ObservedAt: time.Now().UTC(),
				Copies:     []updates.InventoryCopy{{ContainerID: strings.Repeat("a", maxCheckObservationBytes)}},
			}}, nil
		}
		return Succeeded, nil, nil
	}
	scheduler, err := NewScheduler(f.store, execute, check, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	runScheduler(t, scheduler)
	waitSchedulerJob(t, f, first.Job.ID, Failed)
	second, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	scheduler.Notify()
	waitSchedulerJob(t, f, second.Job.ID, Succeeded)
	if err := scheduler.Failure(); err != nil {
		t.Fatalf("oversized check halted scheduler: %v", err)
	}
}

func TestSchedulerUsesSavedModelsAndDrainsWhilePausedOrStopping(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	shared := f.confirm(t, f.prepare(t, alias, Down), "").Job
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
	if err := os.Remove(filepath.Join(f.path, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	release := make(map[string]chan State)
	for _, job := range []Job{first, shared, unrelated} {
		release[job.ID] = make(chan State, 1)
	}
	type execution struct {
		job     Job
		project *types.Project
		ctx     context.Context
	}
	started := make(chan execution, 3)
	scheduler := testScheduler(t, f, func(ctx context.Context, job Job, project *types.Project) (State, error) {
		started <- execution{job, project, ctx}
		select {
		case outcome := <-release[job.ID]:
			return outcome, nil
		case <-t.Context().Done():
			return Unknown, nil
		}
	})
	cancel, done := runScheduler(t, scheduler)
	for range 2 {
		call := receiveScheduler(t, started)
		if call.job.ID != first.ID && call.job.ID != unrelated.ID {
			t.Fatalf("shared domain dispatched early: %s", call.job.ID)
		}
		if call.project.Name != call.job.ProjectName || call.project.Services["web"].Image != "example:one" {
			t.Fatalf("executor did not receive saved model: %s", call.job.ID)
		}
	}
	if err := scheduler.Pause(); err != nil {
		t.Fatal(err)
	}
	release[first.ID] <- Succeeded
	release[unrelated.ID] <- Succeeded
	waitSchedulerJob(t, f, first.ID, Succeeded)
	waitSchedulerJob(t, f, unrelated.ID, Succeeded)
	job, err := f.store.Job(f.ctx, shared.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("paused successor = %s, %v", job.State, err)
	}
	if err := scheduler.Resume(); err != nil {
		t.Fatal(err)
	}
	call := receiveScheduler(t, started)
	if call.job.ID != shared.ID {
		t.Fatalf("resumed job = %s, want %s", call.job.ID, shared.ID)
	}
	cancel()
	if call.ctx.Err() != nil {
		t.Fatal("stopping scheduling canceled running execution")
	}
	release[shared.ID] <- Succeeded
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	waitSchedulerJob(t, f, shared.ID, Succeeded)
}

func TestSchedulerRunsChecksWithCurrentInputsAndSerializesMutations(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("name: example\nservices:\n  web:\n    image: example:new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	type execution struct {
		job     Job
		project *types.Project
	}
	started := make(chan execution, 3)
	release := make(chan struct{})
	scheduler := testScheduler(t, f, func(ctx context.Context, job Job, project *types.Project) (State, error) {
		started <- execution{job, project}
		if job.Action == Check {
			select {
			case <-release:
			case <-t.Context().Done():
				return Unknown, nil
			}
			return Failed, errors.New("registry unavailable")
		}
		return Succeeded, nil
	})
	cancel, done := runScheduler(t, scheduler)
	first := receiveScheduler(t, started)
	if first.job.ID != check.Job.ID || first.project.Services["web"].Image != "example:new" {
		t.Fatalf("check did not receive current inputs: %+v", first)
	}
	shared := f.confirm(t, f.prepare(t, alias, Update), "").Job
	independent := f.confirm(t, f.prepare(t, other, Up), "").Job
	scheduler.Notify()
	second := receiveScheduler(t, started)
	if second.job.ID != independent.ID {
		t.Fatalf("independent action did not run while check held shared lane: %+v", second.job)
	}
	waitSchedulerJob(t, f, independent.ID, Succeeded)
	job, err := f.store.Job(f.ctx, shared.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("shared mutation = %+v, %v", job, err)
	}
	close(release)
	third := receiveScheduler(t, started)
	if third.job.ID != shared.ID {
		t.Fatalf("shared mutation did not follow check: %+v", third.job)
	}
	waitSchedulerJob(t, f, check.Job.ID, Failed)
	waitSchedulerJob(t, f, shared.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}

func TestSchedulerCapturesProgressWithoutChangingActionOutcome(t *testing.T) {
	for _, failStorage := range []bool{false, true} {
		t.Run(map[bool]string{false: "stored", true: "storage failure"}[failStorage], func(t *testing.T) {
			f := newFixture(t)
			job := f.confirm(t, f.prepare(t, f.path, Up), "").Job
			output, err := OpenOutputStore(t.Context(), filepath.Join(f.dir, "outputs"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = output.Close() })
			if failStorage {
				if _, err := output.db.ExecContext(t.Context(), `CREATE TRIGGER reject_progress
					BEFORE INSERT ON output_chunks BEGIN SELECT RAISE(ABORT, 'fixture output failure'); END`); err != nil {
					t.Fatal(err)
				}
			}
			seen := make(chan bool, 1)
			scheduler := testScheduler(t, f, func(ctx context.Context, _ Job, _ *types.Project) (State, error) {
				progress, ok := progressFromContext(ctx)
				seen <- ok
				if ok {
					progress.On(api.Resource{ID: "service", Text: "Creating", Status: api.Working, Percent: 50})
					progress.On(api.Resource{ID: "service", Text: "Created", Status: api.Done, Percent: 100})
				}
				return Succeeded, nil
			})
			if err := scheduler.ConfigureOutputStore(output); err != nil {
				t.Fatal(err)
			}
			cancel, done := runScheduler(t, scheduler)
			if !receiveScheduler(t, seen) {
				t.Fatal("scheduler did not attach per-job progress")
			}
			waitSchedulerJob(t, f, job.ID, Succeeded)
			deadline := time.Now().Add(time.Minute)
			for {
				record, err := output.Read(t.Context(), job.ID)
				if err != nil {
					t.Fatal(err)
				}
				if failStorage && record.Unavailable {
					break
				}
				if !failStorage && record.CompletedAt != nil {
					if !strings.Contains(string(record.Data), `"Text":"Created"`) {
						t.Fatalf("terminal progress missing: %s", record.Data)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("progress output did not finalize: %+v", record)
				}
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
			if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
				t.Fatalf("scheduler stop = %v", err)
			}
			waitSchedulerJob(t, f, job.ID, Succeeded)
		})
	}
}

func TestSchedulerDrainsProgressOnShutdown(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	output, err := OpenOutputStore(t.Context(), filepath.Join(f.dir, "outputs"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = output.Close() })
	locked := make(chan struct{})
	var unlock sync.Once
	release := func() { unlock.Do(output.mu.Unlock) }
	scheduler := testScheduler(t, f, func(ctx context.Context, _ Job, _ *types.Project) (State, error) {
		output.mu.Lock()
		close(locked)
		progress, ok := progressFromContext(ctx)
		if !ok {
			return Failed, errors.New("missing progress processor")
		}
		progress.On(api.Resource{ID: "service", Text: "Created", Status: api.Done})
		return Succeeded, nil
	})
	if err := scheduler.ConfigureOutputStore(output); err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	receiveScheduler(t, locked)
	t.Cleanup(release)
	waitSchedulerJob(t, f, job.ID, Succeeded)
	cancel()
	select {
	case err := <-done:
		t.Fatalf("scheduler returned before progress was persisted: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
	record, err := output.Read(t.Context(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if record.CompletedAt == nil || !strings.Contains(string(record.Data), `"Text":"Created"`) {
		t.Fatalf("progress was not finalized: %+v", record)
	}
}

func TestSchedulerReservationFailureLatchesWithoutExecution(t *testing.T) {
	f := newFixture(t)
	pending := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_running BEFORE UPDATE OF state ON action_jobs
		WHEN NEW.state = 'running' BEGIN SELECT RAISE(ABORT, 'fixture reservation failure'); END`); err != nil {
		t.Fatal(err)
	}
	calls := make(chan Job, 1)
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		calls <- job
		return Succeeded, nil
	})
	_, done := runScheduler(t, scheduler)
	if err := receiveScheduler(t, done); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("reservation failure = %v", err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DROP TRIGGER reject_running`); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Resume(); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("storage recovery silently resumed scheduler: %v", err)
	}
	if err := scheduler.Run(f.ctx); !errors.Is(err, ErrSchedulerStarted) {
		t.Fatalf("scheduler was restarted: %v", err)
	}
	waitSchedulerJob(t, f, pending.ID, Pending)
	select {
	case call := <-calls:
		t.Fatalf("executor ran without durable reservation: %s", call.ID)
	default:
	}
}

func TestSchedulerWakesForCommittedAdmissionAndInitialResume(t *testing.T) {
	f := newFixture(t)
	started := make(chan Job, 2)
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job
		return Succeeded, nil
	})
	if err := scheduler.Pause(); err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	scheduler.Notify()
	if err := scheduler.Resume(); err != nil {
		t.Fatal(err)
	}
	if job := receiveScheduler(t, started); job.ID != first.ID {
		t.Fatalf("initial resume dispatched %s", job.ID)
	}
	waitSchedulerJob(t, f, first.ID, Succeeded)
	second := f.confirm(t, f.prepare(t, f.path, Down), "").Job
	scheduler.Notify()
	if job := receiveScheduler(t, started); job.ID != second.ID {
		t.Fatalf("admission wake dispatched %s", job.ID)
	}
	waitSchedulerJob(t, f, second.ID, Succeeded)
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}

func TestSchedulerOutcomeFailureStopsStartsButDrainsOtherWork(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	thirdPath := f.addProject(t, "third", "third")
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	second := f.confirm(t, f.prepare(t, other, Up), "").Job
	third := f.confirm(t, f.prepare(t, thirdPath, Up), "").Job
	release := make(map[string]chan State)
	for _, job := range []Job{first, second, third} {
		release[job.ID] = make(chan State, 1)
	}
	started := make(chan Job, 3)
	scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
		started <- job
		select {
		case outcome := <-release[job.ID]:
			return outcome, nil
		case <-t.Context().Done():
			return Unknown, nil
		}
	})
	_, done := runScheduler(t, scheduler)
	for range 2 {
		job := receiveScheduler(t, started)
		if job.ID == third.ID {
			t.Fatal("worker ceiling was exceeded")
		}
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_outcome BEFORE UPDATE OF state ON action_jobs
		WHEN OLD.id = '`+first.ID+`' AND NEW.state = 'succeeded'
		BEGIN SELECT RAISE(ABORT, 'fixture outcome failure'); END`); err != nil {
		t.Fatal(err)
	}
	release[first.ID] <- Succeeded
	deadline := time.NewTimer(time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for !errors.Is(scheduler.Resume(), ErrSchedulerUnavailable) {
		select {
		case <-deadline.C:
			t.Fatal("outcome failure did not latch")
		case <-ticker.C:
		}
	}
	receiveScheduler(t, scheduler.Failed())
	if !errors.Is(scheduler.Failure(), ErrSchedulerUnavailable) {
		t.Fatalf("failure notification = %v", scheduler.Failure())
	}
	select {
	case err := <-done:
		t.Fatalf("scheduler stopped before the other job drained: %v", err)
	default:
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DROP TRIGGER reject_outcome`); err != nil {
		t.Fatal(err)
	}
	scheduler.Notify()
	if err := scheduler.Resume(); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("recovered storage cleared latch: %v", err)
	}
	release[second.ID] <- Succeeded
	if err := receiveScheduler(t, done); !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("outcome failure = %v", err)
	}
	waitSchedulerJob(t, f, first.ID, Running)
	waitSchedulerJob(t, f, second.ID, Succeeded)
	waitSchedulerJob(t, f, third.ID, Pending)
	select {
	case call := <-started:
		t.Fatalf("new work started after authoritative failure: %s", call.ID)
	default:
	}
}

func TestSchedulerPersistsFailureAndUncertaintyPauses(t *testing.T) {
	for _, test := range []struct {
		name    string
		outcome State
		err     error
		want    State
	}{
		{"failed", Failed, nil, Failed},
		{"contradictory success", Succeeded, errors.New("fixture lost observation"), Unknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			alias := f.addProject(t, "alias", "example")
			other := f.addProject(t, "other", "other")
			first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
			shared := f.confirm(t, f.prepare(t, alias, Down), "").Job
			unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
			started := make(chan Job, 3)
			scheduler := testScheduler(t, f, func(_ context.Context, job Job, _ *types.Project) (State, error) {
				started <- job
				if job.ID == first.ID {
					return test.outcome, test.err
				}
				return Succeeded, nil
			})
			cancel, done := runScheduler(t, scheduler)
			for range 2 {
				if job := receiveScheduler(t, started); job.ID == shared.ID {
					t.Fatal("failed runtime lane was not paused")
				}
			}
			waitSchedulerJob(t, f, first.ID, test.want)
			waitSchedulerJob(t, f, unrelated.ID, Succeeded)
			if err := scheduler.Pause(); err != nil {
				t.Fatal(err)
			}
			pauses, err := f.store.Pauses(f.ctx)
			if err != nil || len(pauses) != 1 || pauses[0].JobID != first.ID || pauses[0].Reason != test.want {
				t.Fatalf("outcome pause = %v, %v", pauses, err)
			}
			waitSchedulerJob(t, f, shared.ID, Pending)
			if err := f.store.ResumePause(f.ctx, first.ID, true); err != nil {
				t.Fatal(err)
			}
			if err := scheduler.Resume(); err != nil {
				t.Fatal(err)
			}
			if job := receiveScheduler(t, started); job.ID != shared.ID {
				t.Fatalf("domain resume dispatched %s", job.ID)
			}
			waitSchedulerJob(t, f, shared.ID, Succeeded)
			cancel()
			if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
				t.Fatalf("scheduler stop = %v", err)
			}
		})
	}
}
