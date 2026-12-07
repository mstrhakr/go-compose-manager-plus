package actions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

func TestSchedulerRecordsPreparationWithoutApplyingContainers(t *testing.T) {
	for _, tt := range []struct {
		name       string
		running    bool
		pullErr    error
		wantState  State
		wantReason string
		policy     string
	}{
		{"running copy explicitly refused", true, nil, Failed, "application_unsupported", ""},
		{"nothing running", false, nil, Succeeded, "", ""},
		{"preparation failed", true, runtime.ErrImagePullFailed, Failed, "preparation_incomplete", ""},
		{"pull outcome uncertain", true, runtime.ErrImagePullUncertain, Unknown, "uncertain", ""},
		{"never policy missing locally", true, nil, Failed, "preparation_incomplete", "never"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			compose := "name: example\nservices:\n  web:\n    image: private-fixture-image:v1\n"
			if tt.policy != "" {
				compose += "    pull_policy: " + tt.policy + "\n"
			}
			if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"),
				[]byte(compose), 0o600); err != nil {
				t.Fatal(err)
			}
			job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
			snapshot := &runtime.Snapshot{ByProject: map[string][]runtime.Container{}}
			if tt.running {
				copy := updateCopy("one", "web", "running")
				copy.Project = "example"
				snapshot.ByProject["example"] = []runtime.Container{copy}
			}
			docker := &updateRuntimeFixture{
				engine: "fixture-engine", snapshots: []*runtime.Snapshot{snapshot, snapshot},
				pullErr: map[string]error{"private-fixture-image:v1": tt.pullErr},
			}
			scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
				return Unknown, errors.New("unexpected generic executor")
			}, func(context.Context, Job, *types.Project) (State, []updates.Result, error) {
				return Failed, nil, errors.New("unexpected check")
			}, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			if err := scheduler.ConfigureUpdatePreparation(docker); err != nil {
				t.Fatal(err)
			}
			cancel, done := runScheduler(t, scheduler)
			waitSchedulerJob(t, f, job.ID, tt.wantState)
			reopened := openTestStore(t, f.db.SQL)
			result, err := reopened.UpdatePreparationResult(f.ctx, job.ID)
			if err != nil || result.Reason != tt.wantReason || len(result.Preparation.Services) != 1 {
				t.Fatalf("stored result = %+v, %v", result, err)
			}
			if result.Preparation.Services[0].Service != "web" {
				t.Fatalf("wrong preparation service: %+v", result)
			}
			var payload string
			if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT payload FROM update_preparation_results WHERE job_id = ?`, job.ID).Scan(&payload); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(payload, "private-fixture-image") {
				t.Fatal("result persisted image configuration")
			}
			if tt.running && tt.pullErr == nil && len(result.Preparation.EligibleTargets) != 1 {
				t.Fatalf("eligible target missing: %+v", result)
			}
			if tt.policy == "never" && (result.Preparation.Services[0].Problem != "local_image_unavailable" || len(docker.pulls) != 0) {
				t.Fatalf("never policy result or effects = %+v pulls=%v", result, docker.pulls)
			}
			if err := scheduler.ConfigureUpdatePreparation(docker); !errors.Is(err, ErrSchedulerStarted) {
				t.Fatalf("changed running scheduler: %v", err)
			}
			cancel()
			if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
				t.Fatalf("scheduler stop = %v", err)
			}
		})
	}
}

func TestUpdatePreparationOutcomeAndResultAreAtomic(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}

	if err := f.store.finish(f.ctx, job.ID, Failed, "", nil, make([]byte, maxUpdatePreparationBytes+1)); err == nil {
		t.Fatal("oversized result was accepted")
	}
	saved, err := f.store.Job(f.ctx, job.ID)
	if err != nil || saved.State != Running {
		t.Fatalf("failed result insert committed an outcome: %+v, %v", saved, err)
	}
	if _, err := f.store.UpdatePreparationResult(f.ctx, job.ID); !errors.Is(err, ErrUpdatePreparationNotFound) {
		t.Fatalf("failed result insert left a result: %v", err)
	}
}

func TestPreparationOnlyExecutorReportsNonTargetFailure(t *testing.T) {
	web := updateCopy("one", "web", "running")
	project := &types.Project{
		Name:     "stack",
		Services: types.Services{"web": updateService("web:v1"), "worker": updateService("worker:v1")},
	}
	docker := &updateRuntimeFixture{
		engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)},
		pullErr: map[string]error{"worker:v1": runtime.ErrImagePullFailed},
	}
	state, report, err := PreparationOnlyUpdateExecutor(docker)(t.Context(), updateJob(), project)
	if state != Failed || !errors.Is(err, ErrUpdateIncomplete) || report.ApplicationBlocked ||
		len(report.EligibleTargets) != 1 || len(report.Services) != 2 || report.Services[1].Status != ImageFailed {
		t.Fatalf("partial preparation was not preserved: state=%s report=%+v err=%v", state, report, err)
	}
}

func TestUpdatePreparationResultRejectedForCheck(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.store.finish(f.ctx, check.Job.ID, Failed, "", nil, []byte("{}")); err == nil {
		t.Fatal("update preparation result accepted for a check")
	}
	saved, err := f.store.Job(f.ctx, check.Job.ID)
	if err != nil || saved.State != Running {
		t.Fatalf("wrong action outcome committed: %+v, %v", saved, err)
	}
}
