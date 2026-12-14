package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type updateApplierFixture struct {
	targets []runtime.UpdateService
	err     error
	calls   int
}

func (a *updateApplierFixture) ApplyUpdate(_ context.Context, _ string, _ *types.Project, targets []runtime.UpdateService) error {
	a.calls++
	a.targets = append([]runtime.UpdateService(nil), targets...)
	return a.err
}

func TestUpdateProgressTracksDistinctPreparationAndApplication(t *testing.T) {
	copy := updateCopy("one", "web", "running")
	project := &types.Project{Name: "stack", Services: types.Services{
		"alias": updateService("shared:v1"), "web": updateService("shared:v1"),
		"worker": updateService("broken:v1"),
	}}
	docker := &updateRuntimeFixture{
		engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(copy), updateSnapshot(copy)},
		pullErr: map[string]error{"broken:v1": runtime.ErrImagePullFailed},
	}
	output := &progressStoreFixture{}
	processor, err := NewProgressProcessor(t.Context(), output, "job")
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := processor.Context(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	state, _, err := ComposeUpdateExecutor(docker, &updateApplierFixture{})(ctx, updateJob(), project)
	if state != Partial || err != nil {
		t.Fatalf("update outcome = %s, %v", state, err)
	}
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	var records []WorkProgress
	for _, line := range output.history {
		var record ProgressRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if record.Work != nil {
			records = append(records, *record.Work)
		}
		if strings.Contains(string(line), "shared:v1") || strings.Contains(string(line), "broken:v1") {
			t.Fatal("work progress exposed image configuration")
		}
	}
	if len(records) != 8 || records[0].Known != 2 || records[0].Completed != 0 ||
		records[1].Active != "image_pull" || records[2].Completed != 1 || !records[2].Succeeded ||
		records[3].Active != "image_pull" || records[4].Completed != 1 || records[4].Failed != 1 || records[4].Succeeded ||
		records[5].Known != 3 || records[6].Active != "compose_apply" ||
		records[7].Completed != 2 || records[7].Failed != 1 || !records[7].Succeeded {
		t.Fatalf("unexpected Update work records: %+v", records)
	}
	if len(docker.pulls) != 2 {
		t.Fatalf("shared image was prepared more than once: %v", docker.pulls)
	}
}

func TestUpdateProgressDoesNotCompleteUncertainApplication(t *testing.T) {
	copy := updateCopy("one", "web", "running")
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(copy), updateSnapshot(copy)}}
	output := &progressStoreFixture{}
	processor, err := NewProgressProcessor(t.Context(), output, "job")
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := processor.Context(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	state, _, err := ComposeUpdateExecutor(docker, &updateApplierFixture{err: runtime.ErrComposeOutcomeUncertain})(ctx, updateJob(), project)
	if state != Unknown || err == nil {
		t.Fatalf("uncertain application outcome = %s, %v", state, err)
	}
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	var last ProgressRecord
	if err := json.Unmarshal(output.history[len(output.history)-1], &last); err != nil {
		t.Fatal(err)
	}
	if last.Work == nil || last.Work.Known != 2 || last.Work.Completed != 1 || last.Work.Failed != 0 ||
		last.Work.LastFinished != "compose_apply" || last.Work.Succeeded {
		t.Fatalf("uncertain work was reported complete: %+v", last.Work)
	}
}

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
			}, func(context.Context, Job, *types.Project) (State, *CheckEvidence, error) {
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

func TestComposeUpdateExecutorAppliesEligibleServiceAndReportsPartialPreparation(t *testing.T) {
	web := updateCopy("one", "web", "running")
	project := &types.Project{
		Name: "stack", Services: types.Services{
			"web": updateService("web:v1"), "worker": updateService("worker:v1"),
		},
	}
	docker := &updateRuntimeFixture{
		engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)},
		pullErr: map[string]error{"worker:v1": runtime.ErrImagePullFailed},
	}
	applier := &updateApplierFixture{}

	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Partial || err != nil || applier.calls != 1 ||
		!reflect.DeepEqual(applier.targets, []runtime.UpdateService{{Name: "web", Replicas: 1}}) ||
		!reflect.DeepEqual(report.AppliedServices, []string{"web"}) ||
		len(report.Services) != 2 || report.Services[1].Status != ImageFailed {
		t.Fatalf("partial application outcome: state=%s report=%+v targets=%+v err=%v", state, report, applier.targets, err)
	}
}

func TestComposeUpdateExecutorBlocksTargetPreparationFailure(t *testing.T) {
	web := updateCopy("one", "web", "running")
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1")}}
	docker := &updateRuntimeFixture{
		engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)},
		pullErr: map[string]error{"web:v1": runtime.ErrImagePullFailed},
	}
	applier := &updateApplierFixture{}

	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Failed || !errors.Is(err, ErrUpdateIncomplete) || applier.calls != 0 ||
		len(report.ApplicationTargets) != 1 || !report.ApplicationBlocked {
		t.Fatalf("target preparation failure was not a barrier: state=%s report=%+v calls=%d err=%v", state, report, applier.calls, err)
	}
}

func TestComposeUpdateExecutorRefusesApplicationWhenResultCannotFit(t *testing.T) {
	serviceName := strings.Repeat("a", 400)
	copies := make([]runtime.Container, 1800)
	for i := range copies {
		copies[i] = updateCopy(fmt.Sprintf("container-%04d", i), serviceName, "running")
	}
	project := &types.Project{Name: "stack", Services: types.Services{serviceName: updateService("web:v1")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(copies...), updateSnapshot(copies...),
	}}
	applier := &updateApplierFixture{}

	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Failed || !errors.Is(err, ErrUpdateResultTooLarge) || applier.calls != 0 || !report.ApplicationBlocked {
		t.Fatalf("oversized result did not block application: state=%s report=%+v calls=%d err=%v", state, report, applier.calls, err)
	}
	if _, err := makeUpdatePreparationResult(report, err); err != nil {
		t.Fatalf("refusal result cannot be persisted: %v", err)
	}
}

func TestOversizedUncertainPreparationRemainsUnknown(t *testing.T) {
	serviceName := strings.Repeat("a", 400)
	copies := make([]runtime.Container, 3000)
	for i := range copies {
		copies[i] = updateCopy(fmt.Sprintf("container-%04d", i), serviceName, "running")
	}
	project := &types.Project{Name: "stack", Services: types.Services{serviceName: updateService("web:v1")}}
	docker := &updateRuntimeFixture{
		engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(copies...)},
		pullErr: map[string]error{"web:v1": errors.New("connection lost")},
	}
	applier := &updateApplierFixture{}
	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Unknown || !errors.Is(err, ErrUpdateResultTooLarge) || !errors.Is(err, ErrUpdateUncertain) || applier.calls != 0 {
		t.Fatalf("uncertain oversized preparation: state=%s calls=%d err=%v", state, applier.calls, err)
	}
	payload, err := makeUpdatePreparationResult(report, err)
	if err != nil {
		t.Fatalf("uncertain outcome cannot be persisted: %v", err)
	}
	var result UpdatePreparationResult
	if err := json.Unmarshal(payload, &result); err != nil || result.Reason != "result_too_large" {
		t.Fatalf("oversized result reason was not recorded: %+v, %v", result, err)
	}
}

func TestComposeUpdateExecutorSkipsMixedServiceAndAppliesIndependentTarget(t *testing.T) {
	webRunning := updateCopy("web-1", "web", "running")
	webStopped := updateCopy("web-2", "web", "exited")
	api := updateCopy("api-1", "api", "running")
	project := &types.Project{Name: "stack", Services: types.Services{
		"api": updateService("api:v1"), "web": updateService("web:v1"),
	}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(webRunning, webStopped, api), updateSnapshot(webRunning, webStopped, api),
	}}
	applier := &updateApplierFixture{}

	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Partial || err != nil || applier.calls != 1 ||
		!reflect.DeepEqual(applier.targets, []runtime.UpdateService{{Name: "api", Replicas: 1}}) ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{{Service: "web", Reason: "mixed_replicas"}}) ||
		!reflect.DeepEqual(report.AppliedServices, []string{"api"}) {
		t.Fatalf("mixed service was applied or hidden: state=%s report=%+v targets=%+v err=%v", state, report, applier.targets, err)
	}
}

func TestComposeUpdateExecutorMarksUncertainApplication(t *testing.T) {
	web := updateCopy("one", "web", "running")
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)}}
	applier := &updateApplierFixture{err: runtime.ErrComposeOutcomeUncertain}

	state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
	if state != Unknown || !errors.Is(err, runtime.ErrComposeOutcomeUncertain) ||
		len(report.AppliedServices) != 0 || applier.calls != 1 {
		t.Fatalf("uncertain application was reported as complete: state=%s report=%+v err=%v", state, report, err)
	}
}

func TestComposeUpdateExecutorRecordsMutationGateFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		err    error
		reason string
		pull   bool
	}{
		{"pull gate closed", runtime.ErrDockerMutationsDisabled, "docker_mutations_disabled", true},
		{"pull path unverified", runtime.ErrDockerPathUnverified, "docker_path_unverified", true},
		{"apply gate closed", runtime.ErrDockerMutationsDisabled, "docker_mutations_disabled", false},
		{"apply path unverified", runtime.ErrDockerPathUnverified, "docker_path_unverified", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			web := updateCopy("one", "web", "running")
			project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1")}}
			docker := &updateRuntimeFixture{
				engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)},
				pullErr: map[string]error{},
			}
			applier := &updateApplierFixture{}
			if tt.pull {
				docker.pullErr["web:v1"] = tt.err
			} else {
				applier.err = tt.err
			}
			state, report, err := ComposeUpdateExecutor(docker, applier)(t.Context(), updateJob(), project)
			if state != Failed || !errors.Is(err, tt.err) {
				t.Fatalf("gate failure = %s, %v", state, err)
			}
			payload, err := makeUpdatePreparationResult(report, err)
			if err != nil {
				t.Fatal(err)
			}
			var result UpdatePreparationResult
			if err := json.Unmarshal(payload, &result); err != nil || result.Reason != tt.reason {
				t.Fatalf("failure result = %+v, %v", result, err)
			}
		})
	}
}

func TestSchedulerPersistsPartialUpdateWithoutPausingLane(t *testing.T) {
	f := newFixture(t)
	compose := "name: example\nservices:\n  web:\n    image: web:v1\n  worker:\n    image: worker:v1\n"
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	web := updateCopy("one", "web", "running")
	web.Project = "example"
	snapshot := &runtime.Snapshot{ByProject: map[string][]runtime.Container{"example": {web}}}
	docker := &updateRuntimeFixture{
		engine:    "fixture-engine",
		snapshots: []*runtime.Snapshot{snapshot, snapshot},
		pullErr:   map[string]error{"worker:v1": runtime.ErrImagePullFailed},
	}
	applier := &updateApplierFixture{}
	scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
		return Unknown, errors.New("unexpected generic executor")
	}, func(context.Context, Job, *types.Project) (State, *CheckEvidence, error) {
		return Failed, nil, errors.New("unexpected check")
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := scheduler.ConfigureUpdateExecution(docker, applier); err != nil {
		t.Fatal(err)
	}
	cancel, done := runScheduler(t, scheduler)
	waitSchedulerJob(t, f, job.ID, Partial)
	result, err := f.store.UpdatePreparationResult(f.ctx, job.ID)
	if err != nil || result.Reason != "" ||
		!reflect.DeepEqual(result.Preparation.AppliedServices, []string{"web"}) ||
		len(result.Preparation.Services) != 2 || result.Preparation.Services[1].Status != ImageFailed {
		t.Fatalf("stored partial result=%+v err=%v", result, err)
	}
	var pauses int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM action_pauses WHERE job_id = ?`, job.ID).Scan(&pauses); err != nil || pauses != 0 {
		t.Fatalf("partial scheduler outcome paused its lane: pauses=%d err=%v", pauses, err)
	}
	cancel()
	if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("scheduler stop = %v", err)
	}
}

func TestUpdateResultPreservesApplicationFailureClassWithoutRawError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{ErrUpdateOutcomeUncertain, "outcome_uncertain"},
		{runtime.ErrComposeUnsupported, "application_unsupported"},
		{runtime.ErrComposeEngineUnverified, "application_context_unverified"},
		{runtime.ErrComposeOutcomeUncertain, "application_uncertain"},
		{fmt.Errorf("private path: %w", runtime.ErrDockerMutationsDisabled), "docker_mutations_disabled"},
		{fmt.Errorf("private path: %w", runtime.ErrDockerPathUnverified), "docker_path_unverified"},
	} {
		payload, err := makeUpdatePreparationResult(UpdatePreparation{}, tt.err)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(payload), "private path") {
			t.Fatal("result persisted raw error")
		}
		var result UpdatePreparationResult
		if err := json.Unmarshal(payload, &result); err != nil || result.Reason != tt.want {
			t.Fatalf("application error reason=%q, want %q; err=%v", result.Reason, tt.want, err)
		}
	}
}

func TestSchedulerPersistsMutationGateFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		err    error
		reason string
		pull   bool
	}{
		{"pull gate closed", runtime.ErrDockerMutationsDisabled, "docker_mutations_disabled", true},
		{"pull path unverified", runtime.ErrDockerPathUnverified, "docker_path_unverified", true},
		{"apply gate closed", runtime.ErrDockerMutationsDisabled, "docker_mutations_disabled", false},
		{"apply path unverified", runtime.ErrDockerPathUnverified, "docker_path_unverified", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("name: example\nservices:\n  web:\n    image: web:v1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
			web := updateCopy("one", "web", "running")
			web.Project = "example"
			snapshot := &runtime.Snapshot{ByProject: map[string][]runtime.Container{"example": {web}}}
			docker := &updateRuntimeFixture{
				engine: "fixture-engine", snapshots: []*runtime.Snapshot{snapshot, snapshot},
				pullErr: map[string]error{},
			}
			applier := &updateApplierFixture{}
			if tt.pull {
				docker.pullErr["web:v1"] = tt.err
			} else {
				applier.err = tt.err
			}
			scheduler, err := NewScheduler(f.store, func(context.Context, Job, *types.Project) (State, error) {
				return Unknown, errors.New("unexpected generic executor")
			}, func(context.Context, Job, *types.Project) (State, *CheckEvidence, error) {
				return Failed, nil, errors.New("unexpected check")
			}, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			if err := scheduler.ConfigureUpdateExecution(docker, applier); err != nil {
				t.Fatal(err)
			}
			cancel, done := runScheduler(t, scheduler)
			waitSchedulerJob(t, f, job.ID, Failed)
			result, err := f.store.UpdatePreparationResult(f.ctx, job.ID)
			if err != nil || result.Reason != tt.reason {
				t.Fatalf("stored failure = %+v, %v", result, err)
			}
			if tt.pull && applier.calls != 0 {
				t.Fatal("failed pull reached application")
			}
			cancel()
			if err := receiveScheduler(t, done); !errors.Is(err, context.Canceled) {
				t.Fatalf("scheduler stopped before cancellation: %v", err)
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

	emptyPartial, err := makeUpdatePreparationResult(UpdatePreparation{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.finish(f.ctx, job.ID, Partial, "", nil, emptyPartial); err == nil {
		t.Fatal("partial result without an applied service was accepted")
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

func TestPartialUpdateOutcomePersistsWithoutPausingActionLane(t *testing.T) {
	f := newFixture(t)
	settings, err := f.store.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.PendingLimit = 2
	if err := f.store.SetSettings(f.ctx, settings); err != nil {
		t.Fatal(err)
	}
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	second := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	claimed, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || claimed.ID != first.ID {
		t.Fatalf("first update claim = %+v, %v", claimed, err)
	}
	payload, err := makeUpdatePreparationResult(UpdatePreparation{AppliedServices: []string{"web"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.finish(f.ctx, first.ID, Partial, "", nil, payload); err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Job(f.ctx, first.ID)
	if err != nil || job.State != Partial || job.CompletedAt == nil {
		t.Fatalf("partial update outcome = %+v, %v", job, err)
	}
	var pauses int
	if err := f.db.SQL.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM action_pauses WHERE job_id = ?`, first.ID).Scan(&pauses); err != nil || pauses != 0 {
		t.Fatalf("partial update paused its lane: pauses=%d err=%v", pauses, err)
	}
	next, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || next.ID != second.ID {
		t.Fatalf("next update did not proceed after partial outcome: %+v, %v", next, err)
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
