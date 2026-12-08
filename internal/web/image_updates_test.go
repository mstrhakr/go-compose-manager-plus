package web

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/testutil"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type webRegistryStub struct {
	calls   int
	err     error
	onCheck func()
}

func (registry *webRegistryStub) ConfigDigest(context.Context, string, v1.Platform) (string, error) {
	registry.calls++
	if registry.onCheck != nil {
		registry.onCheck()
	}
	return "sha256:" + strings.Repeat("b", 64), registry.err
}

func TestImageCheckRegisteredProjectReadOnlyPipeline(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Unix Docker socket fixture")
	}
	socket := testutil.SocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var dockerCalls atomic.Int32
	dockerServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dockerCalls.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("image check attempted Docker write: %s", r.Method)
		}
		switch r.URL.Path {
		case "/v1.40/containers/json":
			_, _ = io.WriteString(w, `[{"Id":"`+strings.Repeat("a", 64)+`","ImageID":"sha256:`+strings.Repeat("a", 64)+`","State":"exited","Labels":{"com.docker.compose.project":"example","com.docker.compose.service":"web","com.docker.compose.oneoff":"False"}}]`)
		case "/v1.40/info":
			_, _ = io.WriteString(w, `{"OSType":"linux","Architecture":"x86_64"}`)
		case "/v1.40/images/sha256:" + strings.Repeat("a", 64) + "/json":
			_, _ = io.WriteString(w, `{"Id":"sha256:`+strings.Repeat("a", 64)+`","Os":"linux","Architecture":"amd64"}`)
		default:
			t.Errorf("unexpected Docker endpoint: %s", r.URL)
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	}))
	_ = dockerServer.Listener.Close()
	dockerServer.Listener = listener
	dockerServer.Start()
	t.Cleanup(dockerServer.Close)
	database, err := auth.OpenDatabase(t.Context(), filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.SQL.Close() })
	store := discovery.NewStore(database.SQL)
	root := t.TempDir()
	path := filepath.Join(root, "example")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	source := []byte("name: example\nservices:\n  web:\n    image: registry.example/app:latest\n  hidden:\n    image: registry.example/app:latest\n    profiles: [optional]\n")
	compose := filepath.Join(path, "compose.yaml")
	if err := os.WriteFile(compose, source, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	settings, err := store.Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ApplyScan(t.Context(), settings, []discovery.Project{{Path: path, Root: root}}); err != nil {
		t.Fatal(err)
	}
	registry := &webRegistryStub{}
	server := authServer{
		discovery: store, docker: runtime.NewClient(socket), registry: registry,
		pages:  template.Must(template.ParseFS(content, "templates/*.html", "templates/partials/*.html")),
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	check := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/projects/check-updates", strings.NewReader(url.Values{"path": {path}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("HX-Request", "true")
		response := httptest.NewRecorder()
		server.checkProjectUpdates(response, request)
		return response
	}
	response := check(path)
	for _, want := range []string{"Published image differs", "hidden", "No observed physical container", "sha256:" + strings.Repeat("a", 64)} {
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Fatalf("missing %q in %d: %s", want, response.Code, response.Body.String())
		}
	}
	if registry.calls != 1 || dockerCalls.Load() != 3 {
		t.Fatalf("unexpected read count: registry %d, Docker %d", registry.calls, dockerCalls.Load())
	}
	manager, err := auth.NewManager(t.Context(), database, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Bootstrap(t.Context(), "operator", "bootstrap-password-123"); err != nil {
		t.Fatal(err)
	}
	user, err := manager.Authenticate(t.Context(), "operator", "bootstrap-password-123", "native-check-test")
	if err != nil {
		t.Fatal(err)
	}
	user, err = manager.ChangePassword(t.Context(), user, "new-local-password-456")
	if err != nil {
		t.Fatal(err)
	}
	server.manager = manager
	native := manager.SessionManager().LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := manager.StartSession(r.Context(), user); err != nil {
			t.Fatal(err)
		}
		server.checkProjectUpdates(w, r)
	}))
	request := httptest.NewRequest(http.MethodPost, "/projects/check-updates", strings.NewReader(url.Values{"path": {path}}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response = httptest.NewRecorder()
	native.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `id="workspace-content"`) ||
		!strings.Contains(response.Body.String(), "Published image differs") {
		t.Fatalf("native check did not render the workspace and actual results: %d, %s", response.Code, response.Body.String())
	}
	registry.err = updates.ErrRegistryUnavailable
	response = check(path)
	if !strings.Contains(response.Body.String(), "Authentication, rate limits or network") ||
		strings.Contains(response.Body.String(), ">Current<") || strings.Contains(response.Body.String(), "Published image differs") {
		t.Fatalf("registry failure was not explicit: %s", response.Body.String())
	}
	calls := dockerCalls.Load()
	for _, invalid := range []string{"", filepath.Join(root, "unregistered"), root} {
		if response := check(invalid); response.Code != http.StatusNotFound {
			t.Fatalf("unregistered %q = %d", invalid, response.Code)
		}
	}
	if err := os.WriteFile(compose, []byte("services: [invalid]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if response := check(path); response.Code != http.StatusConflict {
		t.Fatalf("changed invalid inputs = %d", response.Code)
	}
	if err := os.WriteFile(compose, source, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRoot(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if response := check(path); response.Code != http.StatusConflict {
		t.Fatalf("old-root project = %d", response.Code)
	}
	if dockerCalls.Load() != calls {
		t.Fatal("rejected check reached Docker")
	}
	projects, err := store.Projects(t.Context())
	if err != nil || len(projects) != 1 || projects[0].Active {
		t.Fatalf("read-only check changed activation: %v, %v", projects, err)
	}
	after, err := os.ReadFile(compose)
	if err != nil || !bytes.Equal(after, source) {
		t.Fatalf("image check changed Compose inputs: %v", err)
	}
	if err := store.SetRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	registry.err = nil
	registry.onCheck = func() {
		if err := store.SetRoot(t.Context(), filepath.Join(root, "other-root")); err != nil {
			t.Fatal(err)
		}
	}
	response = check(path)
	if response.Code != http.StatusConflict || strings.Contains(response.Body.String(), "Published image differs") {
		t.Fatalf("changed discovery context published successful evidence: %d, %s", response.Code, response.Body.String())
	}
}

func TestImageCheckAuthenticationAndCSRF(t *testing.T) {
	handler := testHandler(t, nil)
	cookies := make(map[string]*http.Cookie)
	response := perform(handler, http.MethodGet, "/login", nil, cookies, "")
	token := tokenFromBody(t, response.Body.String())
	response = perform(handler, http.MethodPost, "/projects/check-updates", url.Values{"path": {"/projects/example"}}, cookies, token)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Fatalf("anonymous check = %d, %q", response.Code, response.Header().Get("Location"))
	}
	perform(handler, http.MethodPost, "/login", url.Values{"username": {"operator"}, "password": {"bootstrap-password-123"}}, cookies, token)
	response = perform(handler, http.MethodPost, "/projects/check-updates", url.Values{"path": {"/projects/example"}}, cookies, token)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/setup/password" {
		t.Fatalf("password-change gate = %d, %q", response.Code, response.Header().Get("Location"))
	}
	response = perform(handler, http.MethodPost, "/projects/check-updates", url.Values{"path": {"/projects/example"}}, cookies, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF token = %d", response.Code)
	}
}

func TestImageCheckPartialResultsDoNotExposeRawErrors(t *testing.T) {
	check := &imageCheckView{Path: "/projects/example"}
	check.setResults([]updates.Result{{Service: "web", Status: updates.Inconclusive, Problem: errors.New("private-source-value")}}, context.DeadlineExceeded)
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "image-check", check); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Results below are partial") || strings.Contains(output.String(), "private-source-value") {
		t.Fatalf("unsafe/inaccurate partial results: %s", output.String())
	}
}
