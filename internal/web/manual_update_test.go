package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

func TestManualUpdateReconfirmationRequiresInitializedEscapedDiff(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	view := manualConfirmationView(&actions.Confirmation{}, "csrf-token", "reconfirm")
	view.Fingerprint = "reviewed-fingerprint"
	view.Previous = `{"environment":{"API_TOKEN":"before</textarea><script>alert(1)</script>"}}`
	view.Current = `{"environment":{"API_TOKEN":"synthetic-new"}}`
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "manual-update", view); err != nil {
		t.Fatal(err)
	}
	rendered := output.String()
	if !strings.Contains(rendered, `data-configuration-diff`) ||
		!strings.Contains(rendered, `data-confirm-updated-configuration disabled`) ||
		!strings.Contains(rendered, `name="fingerprint" value="reviewed-fingerprint"`) ||
		!strings.Contains(rendered, "synthetic-new") ||
		strings.Contains(rendered, "<script>alert(1)</script>") ||
		!strings.Contains(rendered, "&lt;/textarea&gt;&lt;script&gt;") {
		t.Fatalf("reconfirmation did not require a safe initialized comparison: %s", rendered)
	}
}

func TestManualUpdateIsDisabledWhenDockerMutationGateIsClosed(t *testing.T) {
	project := projectView{Project: discovery.Project{
		Path: "/projects/example", Root: "/projects", Available: true, Active: true,
	}}
	view := newManualUpdateView(project, discovery.Settings{Root: "/projects"}, "csrf-token", true, false)
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "manual-update", view); err != nil {
		t.Fatal(err)
	}
	rendered := output.String()
	if view.Reason == "" || !strings.Contains(rendered, `disabled>Update</button>`) ||
		!strings.Contains(rendered, "Docker mutations are disabled") {
		t.Fatalf("read-only Update control was not visibly disabled: %s", rendered)
	}
}

func TestManualUpdateConfirmationExplainsScopeAndEscapesStackPath(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	view := &manualUpdateView{Path: "/projects/<example>", Stage: "confirm", ConfirmationID: "confirmation", Fingerprint: "fingerprint"}
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "manual-update", view); err != nil {
		t.Fatal(err)
	}
	rendered := output.String()
	for _, want := range []string{
		"/projects/&lt;example&gt;", "Images will be prepared", "eligible running services",
		"Stopped services remain stopped", "Eligibility is determined when the Update starts",
		"without another confirmation", `name="confirmation_id" value="confirmation"`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("confirmation missing %q: %s", want, rendered)
		}
	}
}

func TestReadOnlyWarningPersistsAcrossAuthenticatedShellViews(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/*.html", "templates/partials/*.html"))
	server := authServer{pages: pages, mutationGate: runtime.NewMutationGate()}
	for _, view := range []string{"dashboard", "projects", "containers", "observability", "settings"} {
		response := httptest.NewRecorder()
		server.render(response, pageData{Title: "Test", View: view, Username: "operator", Initial: "O"})
		body := response.Body.String()
		if response.Code != http.StatusOK || strings.Count(body, `class="mutation-warning"`) != 1 ||
			!strings.Contains(body, `role="alert"`) ||
			!strings.Contains(body, "Docker mutations disabled") {
			t.Errorf("%s shell missing persistent read-only warning: %d %s", view, response.Code, body)
		}
	}
}

func TestManualUpdateRoutesRequireAuthenticationAndCSRF(t *testing.T) {
	handler := testHandler(t, nil)
	cookies := make(map[string]*http.Cookie)
	response := perform(handler, http.MethodGet, "/login", nil, cookies, "")
	token := tokenFromBody(t, response.Body.String())
	response = perform(handler, http.MethodGet, "/projects/update/overview?path=%2Fprojects%2Fexample", nil, cookies, "")
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("anonymous Overview request = %d, %v", response.Code, response.Header())
	}
	for _, path := range []string{
		"/projects/update/prepare",
		"/projects/update/confirm",
		"/projects/update/cancel",
		"/projects/update/viewed",
	} {
		response = perform(handler, http.MethodPost, path, url.Values{"path": {"/projects/example"}}, cookies, token)
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("anonymous request to %s Cache-Control = %q", path, got)
		}
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
			t.Errorf("anonymous request to %s = %d, %q", path, response.Code, response.Header().Get("Location"))
		}
	}
	perform(handler, http.MethodPost, "/login", url.Values{
		"username": {"operator"}, "password": {"bootstrap-password-123"},
	}, cookies, token)
	for _, path := range []string{
		"/projects/update/prepare",
		"/projects/update/confirm",
		"/projects/update/cancel",
		"/projects/update/viewed",
	} {
		response = perform(handler, http.MethodPost, path, url.Values{"path": {"/projects/example"}}, cookies, "")
		if response.Code != http.StatusForbidden {
			t.Errorf("request without CSRF token to %s = %d", path, response.Code)
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("request without CSRF token to %s Cache-Control = %q", path, got)
		}
	}
}
