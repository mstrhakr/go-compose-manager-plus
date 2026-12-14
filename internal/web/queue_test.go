package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

func TestQueueFiltersAndJobIdentityLinks(t *testing.T) {
	values := url.Values{"action": {"update"}, "state": {"running"}, "stack": {"/projects/one & two"}}
	filter, err := queueFilter(values)
	if err != nil || filter.Action != actions.Update || filter.State != actions.Running || filter.Path != "/projects/one & two" {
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
