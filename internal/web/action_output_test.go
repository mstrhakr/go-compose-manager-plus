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
