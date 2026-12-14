package web

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

func TestQueueFiltersAndJobIdentityLinks(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("projects", "one & two"))
	if err != nil {
		t.Fatal(err)
	}
	values := url.Values{"action": {"update"}, "state": {"running"}, "stack": {path}}
	filter, err := queueFilter(values)
	if err != nil || filter.Action != actions.Update || filter.State != actions.Running || filter.Path != path {
		t.Fatalf("queue filter = %+v, %v", filter, err)
	}
	for _, invalid := range []url.Values{
		{"action": {"delete"}}, {"state": {"done"}}, {"stack": {"relative"}}, {"stack": {"/projects/../other"}},
	} {
		if _, err := queueFilter(invalid); err == nil {
			t.Errorf("accepted invalid queue filter %v", invalid)
		}
	}
	job := actions.Job{ID: strings.Repeat("a", 32), Path: filter.Path, Action: actions.Update, State: actions.Unknown, CreatedAt: time.Unix(1, 0)}
	view := queueJob(job, values)
	link, err := url.Parse(view.Href)
	if err != nil || link.Query().Get("job") != job.ID || link.Query().Get("stack") != job.Path ||
		view.State != "Outcome unknown" || link.Fragment != "queue-job" {
		t.Fatalf("queue job = %+v, %v", view, err)
	}
}

func TestQueueUpdateProgressUsesExactAuthorizedJobAndCurrentState(t *testing.T) {
	now := time.Now()
	want := actions.UpdateProgress{Estimate: actions.WorkEstimate{Determinate: true, Percent: 42, Estimated: true}, Frozen: true}
	job := actions.Job{ID: "job", Path: "/projects/one", Action: actions.Update, State: actions.Running}
	var calls int
	snapshot := func(_ context.Context, id string, reader queueProgressReader, observed time.Time) (actions.Job, actions.UpdateProgress, error) {
		calls++
		if id != job.ID || reader != nil || !observed.Equal(now) {
			t.Fatalf("unexpected snapshot input: %q, %v, %v", id, reader, observed)
		}
		current := job
		current.State = actions.Failed
		return current, want, nil
	}
	current, progress, err := queueUpdateProgress(t.Context(), job, true, nil, snapshot, now)
	if err != nil || current.State != actions.Failed || progress == nil || *progress != want || calls != 1 {
		t.Fatalf("completion race = %+v, %+v, %v, calls %d", current, progress, err, calls)
	}
	current, progress, err = queueUpdateProgress(t.Context(), job, false, nil, snapshot, now)
	if err != nil || current != job || progress == nil || !progress.Unavailable || calls != 1 {
		t.Fatalf("unregistered stack exposed output = %+v, %+v, %v", current, progress, err)
	}
	job.State = actions.Pending
	_, progress, err = queueUpdateProgress(t.Context(), job, true, nil, snapshot, now)
	if err != nil || progress == nil || *progress != (actions.UpdateProgress{}) || calls != 1 {
		t.Fatalf("pending Update = %+v, %v", progress, err)
	}
	job.State, job.Action = actions.Running, actions.Check
	_, progress, err = queueUpdateProgress(t.Context(), job, true, nil, snapshot, now)
	if err != nil || progress != nil || calls != 1 {
		t.Fatalf("non-Update inherited percentage = %+v, %v", progress, err)
	}
	job.Action = actions.Update
	wantErr := errors.New("output read failed")
	_, _, err = queueUpdateProgress(t.Context(), job, true, nil, func(context.Context, string, queueProgressReader, time.Time) (actions.Job, actions.UpdateProgress, error) {
		return actions.Job{}, actions.UpdateProgress{}, wantErr
	}, now)
	if !errors.Is(err, wantErr) {
		t.Fatalf("progress error was hidden: %v", err)
	}
}

func TestQueueProgressRendersPerJobEvidence(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	view := queuePageView{Active: []queueJobView{
		{ID: "one", Path: "/projects/<one>", ActionLabel: "Update", State: "Running", Progress: &actions.UpdateProgress{
			Estimate: actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true},
		}},
		{ID: "two", Path: "/projects/two", ActionLabel: "Update", State: "Queued", Progress: &actions.UpdateProgress{}},
		{ID: "three", Path: "/projects/three", ActionLabel: "Update", State: "Failed", Progress: &actions.UpdateProgress{
			Estimate: actions.WorkEstimate{Determinate: true, Percent: 100}, Frozen: true,
		}},
		{ID: "four", ActionLabel: "Update", State: "Outcome unknown", Progress: &actions.UpdateProgress{Unavailable: true}},
		{ID: "five", ActionLabel: "Check for updates", State: "Running"},
	}}
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "queue-list", view); err != nil {
		t.Fatal(err)
	}
	rendered := output.String()
	for _, expected := range []string{
		"48% estimated", `aria-label="Overall Update progress for /projects/&lt;one&gt; (job one)"`,
		"Update progress indeterminate", "100%", "Held at last served value", "Update progress unavailable",
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("missing %q: %s", expected, rendered)
		}
	}
	if strings.Count(rendered, "<progress ") != 2 || strings.Contains(rendered, "/projects/<one>") {
		t.Fatalf("incorrect progress evidence or unescaped path: %s", rendered)
	}
}

func TestQueueRowsRegroupAndFilterAJobThatFinishesDuringRefresh(t *testing.T) {
	job := actions.Job{ID: "one", Action: actions.Update, State: actions.Running, CreatedAt: time.Unix(1, 0)}
	resolve := func(job actions.Job) (actions.Job, *actions.UpdateProgress) {
		job.State = actions.Failed
		completed := time.Unix(2, 0)
		job.CompletedAt = &completed
		return job, &actions.UpdateProgress{Estimate: actions.WorkEstimate{Determinate: true, Percent: 50}, Frozen: true}
	}
	active, recent, truncated := queueRows([]actions.Job{job}, false, actions.QueueFilter{}, nil, resolve)
	if len(active) != 0 || len(recent) != 1 || truncated || recent[0].State != "Failed" ||
		recent[0].Progress == nil || !recent[0].Progress.Frozen || recent[0].Progress.Estimate.Percent != 50 {
		t.Fatalf("completion race rendered mismatched row: %+v %+v", active, recent)
	}
	active, recent, _ = queueRows([]actions.Job{job}, false, actions.QueueFilter{State: actions.Running}, nil, resolve)
	if len(active) != 0 || len(recent) != 0 {
		t.Fatalf("completed job remained in running filter: %+v %+v", active, recent)
	}
}

func TestQueueRowsBoundsRecentOutcomesAfterRunningJobFinishes(t *testing.T) {
	jobs := make([]actions.Job, 0, actions.QueueRecentLimit+1)
	jobs = append(jobs, actions.Job{ID: "new", Action: actions.Update, State: actions.Running, CreatedAt: time.Unix(1, 0)})
	for i := 0; i < actions.QueueRecentLimit; i++ {
		when := time.Unix(int64(i+2), 0)
		jobs = append(jobs, actions.Job{ID: strconv.Itoa(i), Action: actions.Check, State: actions.Succeeded, CompletedAt: &when})
	}
	resolve := func(job actions.Job) (actions.Job, *actions.UpdateProgress) {
		if job.ID == "new" {
			job.State = actions.Failed
			when := time.Unix(1000, 0)
			job.CompletedAt = &when
		}
		return job, nil
	}
	active, recent, truncated := queueRows(jobs, false, actions.QueueFilter{}, nil, resolve)
	if len(active) != 0 || len(recent) != actions.QueueRecentLimit || !truncated || recent[0].ID != "new" {
		t.Fatalf("completion race lost bounded recent ordering: active=%d recent=%d truncated=%v", len(active), len(recent), truncated)
	}
}

func TestQueueTemplateEscapesJobValues(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	view := queuePageView{
		RefreshURL: "/activity/queue?",
		Active: []queueJobView{{
			ID: "job", ActionLabel: "Update", Path: "/projects/<example>", State: "Running",
			Href: "/activity?job=job",
		}},
	}

	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "queue-list", view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "/projects/&lt;example&gt;") ||
		strings.Contains(output.String(), "/projects/<example>") ||
		!strings.Contains(output.String(), `data-queue-job="job"`) {
		t.Fatalf("unsafe or missing queue job: %s", output.String())
	}
}

func TestQueueRoutesRequireAuthentication(t *testing.T) {
	handler := testHandler(t, nil)
	for _, path := range []string{"/activity", "/activity/queue"} {
		response := perform(handler, http.MethodGet, path, nil, make(map[string]*http.Cookie), "")
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("anonymous request to %s = %d, location %q, cache %q", path, response.Code,
				response.Header().Get("Location"), response.Header().Get("Cache-Control"))
		}
	}
}
