package web

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

func TestUpdateOverviewLinksExactJobAndKeepsNavigationScoped(t *testing.T) {
	path, jobID := "/projects/media & photos", strings.Repeat("a", 32)
	query := url.Values{"q": {"media"}, "state": {"running"}, "password": {"excluded"}}
	view := newUpdateOverviewView(path, query, actions.UpdateOverview{
		Job: &actions.Job{ID: jobID, State: actions.Failed}, Waiting: 2,
	})
	link, err := url.Parse(view.DetailsHref)
	if err != nil {
		t.Fatal(err)
	}
	values := link.Query()
	if values.Get("details") != path || values.Get("tab") != "updates" || values.Get("job_id") != jobID ||
		values.Get("q") != "media" || values.Get("state") != "running" || values.Has("password") {
		t.Fatalf("Overview did not link the exact job with safe filters: %s", view.DetailsHref)
	}
	details := stackDetails(projectView{Project: discovery.Project{Path: path}}, values, "")
	output, err := url.Parse(details.OutputHref)
	if err != nil {
		t.Fatal(err)
	}
	if details.SelectedTab != "updates" || output.Query().Get("job_id") != jobID || output.Query().Get("path") != path {
		t.Fatalf("Updates lost the selected job: %+v", details)
	}
	for _, href := range []string{details.CloseHref, resourceDetailsURL("projects", values, "/projects/other")} {
		link, err := url.Parse(href)
		if err != nil || link.Query().Has("tab") || link.Query().Has("job_id") {
			t.Fatalf("another selection inherited job navigation: %q, %v", href, err)
		}
	}
	values.Set("job_id", "invalid")
	details = stackDetails(projectView{Project: discovery.Project{Path: path}}, values, "")
	if !strings.Contains(details.OutputHref, "job_id=invalid") {
		t.Fatal("invalid explicit selection silently fell back to latest output")
	}
}

func TestUpdateOverviewRendersExplicitProgressAndOutcomes(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	for _, tc := range []struct {
		name    string
		view    updateOverviewView
		want    []string
		notWant string
	}{
		{name: "empty", want: []string{"No retained Update has started"}},
		{name: "legacy", view: updateOverviewView{StartOrderUnavailable: true},
			want: []string{"cannot be identified from older history"}, notWant: "No retained Update"},
		{name: "waiting", view: updateOverviewView{JobID: "job", State: "Queued", Waiting: 2},
			want: []string{"Queued", "indeterminate", "2 Updates waiting"}},
		{name: "running", view: updateOverviewView{JobID: "job", State: "Running", Progress: actions.UpdateProgress{
			Estimate: actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true},
		}}, want: []string{"Running", "48% estimated"}},
		{name: "failed", view: updateOverviewView{JobID: "job", State: "Failed", Progress: actions.UpdateProgress{
			Estimate: actions.WorkEstimate{Determinate: true, Percent: 100}, Frozen: true,
		}}, want: []string{"Failed", "100%", "held at the last served value"}, notWant: "Succeeded"},
		{name: "unknown", view: updateOverviewView{JobID: "job", State: "Outcome unknown", Progress: actions.UpdateProgress{Unavailable: true}},
			want: []string{"Outcome unknown", "progress is unavailable"}, notWant: "<progress"},
		{name: "partial", view: updateOverviewView{JobID: "job", State: "Partially completed"},
			want: []string{"Partially completed", "Open Update details"}, notWant: "Succeeded"},
		{name: "succeeded", view: updateOverviewView{JobID: "job", State: "Succeeded"},
			want: []string{"Succeeded", "Open Update details"}, notWant: "opened for your account"},
		{name: "opened", view: updateOverviewView{JobID: "job", State: "Failed", Viewed: true, Waiting: 1},
			want: []string{"opened for your account", "1 Update waiting"}, notWant: "Failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := pages.ExecuteTemplate(&output, "update-overview", tc.view); err != nil {
				t.Fatal(err)
			}
			for _, text := range tc.want {
				if !strings.Contains(output.String(), text) {
					t.Errorf("missing %q in %s", text, output.String())
				}
			}
			if tc.notWant != "" && strings.Contains(output.String(), tc.notWant) {
				t.Errorf("misleading %q in %s", tc.notWant, output.String())
			}
		})
	}
}

func TestUpdateOverviewRejectsInvalidPathsBeforeReadingStores(t *testing.T) {
	server := authServer{}
	for _, path := range []string{"", "relative", "/projects/../other", strings.Repeat("a", 4097)} {
		response := httptest.NewRecorder()
		server.updateOverview(response, httptest.NewRequest(http.MethodGet, "/projects/update/overview?path="+url.QueryEscape(path), nil))
		if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid path response = %d, %s", response.Code, response.Body.String())
		}
	}
	reader := retainedActionOutput{}
	if _, err := reader.Read(t.Context(), "job"); !errors.Is(err, actions.ErrOutputNotFound) {
		t.Fatalf("missing output snapshot was presented as recorded: %v", err)
	}
}
