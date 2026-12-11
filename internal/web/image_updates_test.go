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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/testutil"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type webRegistryStub struct {
	mu      sync.Mutex
	calls   atomic.Int32
	err     error
	onCheck func()
}

func (registry *webRegistryStub) ConfigDigest(context.Context, string, v1.Platform) (string, error) {
	registry.calls.Add(1)
	registry.mu.Lock()
	err, onCheck := registry.err, registry.onCheck
	registry.mu.Unlock()
	if onCheck != nil {
		onCheck()
	}
	return "sha256:" + strings.Repeat("b", 64), err
}

func (registry *webRegistryStub) setError(err error) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.err = err
}

func (registry *webRegistryStub) setOnCheck(onCheck func()) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.onCheck = onCheck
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
			_, _ = io.WriteString(w, `{"ID":"fixture-engine","OSType":"linux","Architecture":"x86_64"}`)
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
	actionStore, err := actions.OpenStore(t.Context(), database.SQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = actionStore.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	scheduler, err := actions.NewScheduler(actionStore, func(context.Context, actions.Job, *types.Project) (actions.State, error) {
		return actions.Failed, errors.New("unexpected mutation")
	}, actions.ImageCheckExecutor(runtime.NewClient(socket), registry), logger)
	if err != nil {
		t.Fatal(err)
	}
	schedulerContext, cancelScheduler := context.WithCancel(t.Context())
	schedulerDone := make(chan error, 1)
	go func() { schedulerDone <- scheduler.Run(schedulerContext) }()
	t.Cleanup(func() {
		cancelScheduler()
		select {
		case <-schedulerDone:
		case <-time.After(time.Minute):
			t.Error("image-check scheduler did not stop")
		}
	})
	server := authServer{
		manager: manager, discovery: store, docker: runtime.NewClient(socket),
		actions: actionStore, scheduler: scheduler,
		pages:  template.Must(template.ParseFS(content, "templates/*.html", "templates/partials/*.html")),
		logger: logger,
	}
	check := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/projects/check-updates", strings.NewReader(url.Values{"path": {path}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("HX-Request", "true")
		response := httptest.NewRecorder()
		handler := manager.SessionManager().LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := manager.StartSession(r.Context(), user); err != nil {
				t.Fatal(err)
			}
			server.checkProjectUpdates(w, r)
		}))
		handler.ServeHTTP(response, request)
		return response
	}
	response := check(path)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Check status:") {
		t.Fatalf("manual check status was not rendered: %d, %s", response.Code, response.Body.String())
	}
	waitForCheckResult(t, actionStore, path, root, "example", "fixture-engine")
	status := httptest.NewRecorder()
	server.imageCheckStatus(status, httptest.NewRequest(http.MethodGet, "/projects/check-updates?path="+url.QueryEscape(path), nil))
	for _, want := range []string{"Published image differs", "hidden", "No observed physical container", "sha256:" + strings.Repeat("a", 64)} {
		if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), want) {
			t.Fatalf("missing %q in %d: %s", want, status.Code, status.Body.String())
		}
	}
	currentProject, found, err := store.Project(t.Context(), path)
	if err != nil || !found {
		t.Fatalf("read current project for status poll: found=%t err=%v", found, err)
	}
	settings, err = store.Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	statusView := server.imageCheckViewWithEngine(t.Context(), projectView{Project: currentProject}, settings, "", "fixture-engine")
	pollQuery := url.Values{"path": {path}, "revision": {statusView.Revision}}
	unchanged := httptest.NewRecorder()
	server.imageCheckStatus(unchanged, httptest.NewRequest(http.MethodGet, "/projects/check-updates?"+pollQuery.Encode(), nil))
	if unchanged.Code != http.StatusNoContent || unchanged.Body.Len() != 0 {
		t.Fatalf("unchanged status poll replaced the existing results: %d, %s", unchanged.Code, unchanged.Body.String())
	}
	renamedSource := []byte(strings.Replace(string(source), "name: example\n", "name: renamed\n", 1))
	if err := os.WriteFile(compose, renamedSource, 0o600); err != nil {
		t.Fatal(err)
	}
	renamedPoll := httptest.NewRecorder()
	server.imageCheckStatus(renamedPoll, httptest.NewRequest(http.MethodGet,
		"/projects/check-updates?"+pollQuery.Encode(), nil))
	if renamedPoll.Code != http.StatusOK ||
		strings.Contains(renamedPoll.Body.String(), "Published image differs") ||
		strings.Contains(renamedPoll.Body.String(), "sha256:"+strings.Repeat("a", 64)) {
		t.Fatalf("poll after Compose rename retained old-name results: %d, %s",
			renamedPoll.Code, renamedPoll.Body.String())
	}
	if err := os.WriteFile(compose, source, 0o600); err != nil {
		t.Fatal(err)
	}
	if registry.calls.Load() != 1 || dockerCalls.Load() < 3 {
		t.Fatalf("unexpected read count: registry %d, Docker %d", registry.calls.Load(), dockerCalls.Load())
	}
	registry.setError(updates.ErrRegistryUnavailable)
	response = check(path)
	waitForCheckResult(t, actionStore, path, root, "example", "fixture-engine")
	status = httptest.NewRecorder()
	server.imageCheckStatus(status, httptest.NewRequest(http.MethodGet, "/projects/check-updates?path="+url.QueryEscape(path), nil))
	if !strings.Contains(status.Body.String(), "Authentication, rate limits or network") ||
		strings.Contains(status.Body.String(), ">Current<") ||
		!strings.Contains(status.Body.String(), "Stale - Published image differs") ||
		!strings.Contains(status.Body.String(), "A later check did not verify this configured image target.") {
		t.Fatalf("registry failure did not preserve stale per-copy evidence: %s", status.Body.String())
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
	if response := check(path); response.Code != http.StatusOK {
		t.Fatalf("invalid check was not admitted for execution-time validation = %d", response.Code)
	}
	failed := waitForCheckResult(t, actionStore, path, root, "example", "fixture-engine")
	if failed.State != actions.Failed {
		t.Fatalf("invalid inputs check outcome = %s", failed.State)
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
	if dockerCalls.Load() != calls+1 {
		t.Fatal("execution-time validation performed Docker inspection for invalid inputs")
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
	registry.setError(nil)
	rootChanged := make(chan error, 1)
	registry.setOnCheck(func() {
		rootChanged <- store.SetRoot(t.Context(), filepath.Join(root, "other-root"))
	})
	response = check(path)
	if response.Code != http.StatusOK {
		t.Fatalf("manual check admission failed: %d, %s", response.Code, response.Body.String())
	}
	var jobID string
	if err := database.SQL.QueryRowContext(t.Context(), `SELECT id FROM action_jobs
		WHERE path = ? AND action = 'check' ORDER BY created_at_ns DESC, id DESC LIMIT 1`, path).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-rootChanged:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("image check did not reach the registry")
	}
	job := waitForImageCheckJob(t, actionStore, jobID)
	if job.State != actions.Failed {
		t.Fatalf("changed discovery context produced %s outcome", job.State)
	}
	status = httptest.NewRecorder()
	server.imageCheckStatus(status, httptest.NewRequest(http.MethodGet, "/projects/check-updates?path="+url.QueryEscape(path), nil))
	if status.Code != http.StatusOK || strings.Contains(status.Body.String(), "Published image differs") {
		t.Fatalf("changed discovery context published successful evidence: %d, %s", status.Code, status.Body.String())
	}
}

func waitForImageCheckJob(t *testing.T, store *actions.Store, id string) actions.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := store.Job(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if job.State != actions.Pending && job.State != actions.Running {
			return job
		}
		select {
		case <-ctx.Done():
			t.Fatalf("image check did not finish: %+v", job)
		case <-ticker.C:
		}
	}
}

func waitForCheckResult(t *testing.T, store *actions.Store, path, root, projectName, engineID string) actions.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := store.LatestCheck(ctx, path, root, engineID, projectName)
		if err != nil {
			t.Fatal(err)
		}
		if job.State != actions.Pending && job.State != actions.Running {
			return job
		}
		select {
		case <-ctx.Done():
			t.Fatalf("image check did not finish: %+v", job)
		case <-ticker.C:
		}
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
