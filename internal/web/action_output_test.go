package web

import (
	"bytes"
	"encoding/json"
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/docker/compose/v5/pkg/api"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

func TestUpdateResultViewShowsAppliedSkippedAndPreparation(t *testing.T) {
	result := newUpdateResultView(actions.UpdatePreparationResult{
		Reason: "preparation_incomplete",
		Preparation: actions.UpdatePreparation{
			AppliedServices: []string{"api"},
			SkippedServices: []actions.UpdateServiceSkip{{Service: "worker", Reason: "mixed_replicas"}},
			Services: []actions.UpdateServicePreparation{
				{Service: "api", Status: actions.ImagePrepared},
				{Service: "worker", Status: actions.ImageFailed, Problem: "local_image_unavailable"},
			},
		},
	})
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "action-output", actionOutputView{
		JobID: "job", State: "Partially completed", UpdateResult: result,
	}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Applied services: api", "worker: mixed replicas", "api: prepared", "worker: failed (local image unavailable)", "preparation incomplete"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("rendered Update result omitted %q", expected)
		}
	}
}

func TestParseActionProgressKeepsLatestResourceSnapshots(t *testing.T) {
	first, err := json.Marshal(actions.ProgressRecord{
		Kind: "resource", Resource: &api.Resource{ID: "web", Status: api.Working, Current: 20, Total: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	latest, err := json.Marshal(actions.ProgressRecord{
		Kind: "resource", Resource: &api.Resource{ID: "web", Status: api.Working, Current: 75, Total: 100, Percent: 75},
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := json.Marshal(actions.ProgressRecord{
		Kind: "resource", Resource: &api.Resource{ID: "database", Status: api.Done},
	})
	if err != nil {
		t.Fatal(err)
	}
	data := append(append(append(first, '\n'), latest...), '\n')
	data = append(append(data, other...), '\n')

	resources, err := parseActionProgress(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(resources) != 2 || resources[0].ID != "database" || resources[1].ID != "web" ||
		resources[1].Progress != 75 || !resources[1].HasProgress {
		t.Fatalf("progress snapshots = %+v", resources)
	}
}

func TestActionOutputDisplaysPullUncertaintyDiagnostic(t *testing.T) {
	record, err := json.Marshal(actions.ProgressRecord{Kind: "resource", Resource: &api.Resource{
		ID: "example/app:stable", Status: api.Warning, Text: "Image pull outcome uncertain",
		Details: "The request timed out before Docker returned response headers.",
	}})
	if err != nil {
		t.Fatal(err)
	}
	resources, err := parseActionProgress(record, false)
	if err != nil {
		t.Fatal(err)
	}
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "action-output", actionOutputView{
		JobID: "job", State: "Outcome unknown", HasOutput: true, Resources: resources,
	}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Outcome unknown", "Image pull outcome uncertain", "The request timed out before Docker returned response headers."} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("rendered output omitted %q", expected)
		}
	}
}

func TestParseActionProgressReportsCorruptionUnlessTruncated(t *testing.T) {
	if _, err := parseActionProgress([]byte("not-json\n"), false); err == nil {
		t.Fatal("corrupt complete output was accepted")
	}
	resources, err := parseActionProgress([]byte("partial-prefix\n"), true)
	if err != nil || len(resources) != 0 {
		t.Fatalf("truncated output = %+v, %v", resources, err)
	}
	if _, err := parseActionProgress(make([]byte, 1<<20+2), true); err == nil {
		t.Fatal("oversized progress record was accepted")
	}
}

func TestActionOutputViewPollsFinalizingJobsButNotInterruptedJobs(t *testing.T) {
	output := actions.JobOutput{
		JobID: "job", UserID: "user", Path: "/projects/stack",
		EngineID: "engine", ProjectName: "stack", Action: actions.Update,
	}
	liveJob := actions.Job{
		ID: output.JobID, UserID: output.UserID, Path: output.Path,
		EngineID: output.EngineID, ProjectName: output.ProjectName,
		Action: output.Action, State: actions.Unknown,
	}
	finished := time.Now().UTC()
	liveJob.CompletedAt = &finished
	view, err := newActionOutputView(output, liveJob, true)
	if err != nil || !view.Refreshing || !strings.Contains(view.Notice, "outcome is unknown") {
		t.Fatalf("finalizing unknown action = %+v, %v", view, err)
	}

	liveJob.CompletedAt = nil
	view, err = newActionOutputView(output, liveJob, true)
	if err != nil || view.Refreshing || !strings.Contains(view.Notice, "may be incomplete") {
		t.Fatalf("interrupted unknown action = %+v, %v", view, err)
	}
}

func TestActionOutputViewShowsQueuedJobBeforeOutputExists(t *testing.T) {
	output := actions.JobOutput{
		JobID: "job", UserID: "user", Path: "/projects/stack",
		EngineID: "engine", ProjectName: "stack", Action: actions.Update,
	}
	job := actions.Job{
		ID: output.JobID, UserID: output.UserID, Path: output.Path,
		EngineID: output.EngineID, ProjectName: output.ProjectName,
		Action: output.Action, State: actions.Pending,
	}
	view, err := newActionOutputView(output, job, true)
	if err != nil || !view.Refreshing || view.State != "Queued" ||
		view.Href != actionOutputJobURL(output.Path, output.JobID) ||
		!strings.Contains(view.Notice, "waiting for a worker") {
		t.Fatalf("queued action without output = %+v, %v", view, err)
	}
}

func TestActionOutputShowsLatestUpdateWorkAndUnavailableState(t *testing.T) {
	output := actions.JobOutput{
		JobID: "job", UserID: "user", Path: "/projects/stack",
		EngineID: "engine", ProjectName: "stack", Action: actions.Update,
	}
	job := actions.Job{
		ID: output.JobID, UserID: output.UserID, Path: output.Path,
		EngineID: output.EngineID, ProjectName: output.ProjectName,
		Action: output.Action, State: actions.Running,
	}
	for _, work := range []actions.WorkProgress{
		{Known: 200, Active: "image_local"},
		{Known: 200, Completed: 1, Failed: 1, Active: "image_pull"},
	} {
		data, err := json.Marshal(actions.ProgressRecord{Kind: "work", Work: &work})
		if err != nil {
			t.Fatal(err)
		}
		output.Data = append(append(output.Data, data...), '\n')
	}
	view, err := newActionOutputView(output, job, true)
	if err != nil || view.Work == nil || view.Work.Known != 200 || view.Work.Completed != 1 ||
		view.Work.Failed != 1 || view.Work.Active != "image_pull" || !view.WorkActive {
		t.Fatalf("running Update work = %+v, %v", view, err)
	}
	job.State = actions.Unknown
	view, err = newActionOutputView(output, job, true)
	if err != nil || view.Work == nil || view.WorkActive {
		t.Fatalf("interrupted Update work = %+v, %v", view, err)
	}
	output.Unavailable = true
	view, err = newActionOutputView(output, job, true)
	if err != nil || view.Work != nil || !strings.Contains(view.WorkNotice, "unavailable") {
		t.Fatalf("unavailable Update work = %+v, %v", view, err)
	}
}

func TestParseWorkProgressRejectsInvalidCounts(t *testing.T) {
	for _, data := range []string{
		`{"kind":"work"}`,
		`{"kind":"work","work":{"known":1,"completed":1,"failed":1}}`,
		`{"kind":"work","work":{"known":1,"active":"unexpected"}}`,
	} {
		if _, err := actions.DecodeWorkProgress([]byte(data), false); err == nil {
			t.Errorf("accepted invalid work record %s", data)
		}
	}
}

func TestUpdateWorkRendersLastRecordedPhaseForInterruptedJob(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "action-output", actionOutputView{
		JobID: "job", State: "Outcome unknown",
		Work: &actions.WorkProgress{Known: 2, Failed: 1, Active: "compose_apply"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"0 succeeded, 1 failed of 2", "Last recorded work: applying eligible services"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("rendered Update work omitted %q", expected)
		}
	}
	if strings.Contains(output.String(), "Current work:") {
		t.Fatal("interrupted work was presented as current")
	}
}

func TestActionOutputShowsUnavailableEstimateWithoutGuessing(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	for _, progress := range []actions.UpdateProgress{
		{Unavailable: true},
		{Estimate: actions.WorkEstimate{Determinate: true, Percent: 42, Estimated: true}, Frozen: true},
	} {
		view := actionOutputView{JobID: "job", State: "Failed"}
		view.setUpdateProgress(progress)
		var output bytes.Buffer
		if err := pages.ExecuteTemplate(&output, "action-output", view); err != nil {
			t.Fatal(err)
		}
		if progress.Unavailable {
			if view.WorkEstimate != nil || !strings.Contains(output.String(), "Overall Update progress is unavailable") {
				t.Fatalf("unavailable progress was guessed: %s", output.String())
			}
		} else if !strings.Contains(output.String(), "42% estimated") ||
			!strings.Contains(output.String(), "held at the last served value") {
			t.Fatalf("frozen aggregate omitted without a work breakdown: %s", output.String())
		}
	}
}
