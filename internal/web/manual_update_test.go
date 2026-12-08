package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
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

func TestManualUpdateRoutesRequireAuthenticationAndCSRF(t *testing.T) {
	handler := testHandler(t, nil)
	cookies := make(map[string]*http.Cookie)
	response := perform(handler, http.MethodGet, "/login", nil, cookies, "")
	token := tokenFromBody(t, response.Body.String())
	for _, path := range []string{
		"/projects/update/prepare",
		"/projects/update/confirm",
		"/projects/update/cancel",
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
