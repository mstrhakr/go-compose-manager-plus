package web

import (
	"bytes"
	"html/template"
	"net"
	"net/http"
	"net/http/httptest"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/testutil"
)

func TestImageCheckViewDoesNotContactDockerWithoutQueue(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Unix socket integration is exercised on Unix")
	}
	socket := testutil.SocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	docker := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	_ = docker.Listener.Close()
	docker.Listener = listener
	docker.Start()
	t.Cleanup(docker.Close)
	server := authServer{docker: runtime.NewClient(socket)}
	project := projectView{Project: discovery.Project{Path: "/projects/example", Root: "/projects", Available: true}}
	check := server.imageCheckView(t.Context(), project, discovery.Settings{Root: "/projects"}, "")
	if !check.Disabled || check.Reason != "The shared image-check queue is unavailable." || calls.Load() != 0 {
		t.Fatalf("disabled queue view = %+v, Docker requests = %d", check, calls.Load())
	}
}

func TestImageCheckViewSynchronizesIdleAndActiveStatusWithoutUnchangedSwaps(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	render := func(check *imageCheckView) string {
		t.Helper()
		var output bytes.Buffer
		if err := pages.ExecuteTemplate(&output, "image-check", check); err != nil {
			t.Fatal(err)
		}

		return output.String()
	}

	idle := render(&imageCheckView{
		Path: "/stacks/example?name=one", Synchronize: true, Revision: "same-revision",
	})
	if !strings.Contains(idle, `hx-get="/projects/check-updates?path=%2Fstacks%2Fexample%3Fname%3Done&amp;revision=same-revision"`) ||
		!strings.Contains(idle, `hx-trigger="every 5s"`) ||
		!strings.Contains(idle, `data-image-check-revision="same-revision"`) ||
		strings.Contains(idle, `id="image-check-submit" class="quiet-button" type="submit" disabled`) {
		t.Fatalf("idle drawer did not expose a periodic enabled status check: %s", idle)
	}

	request := httptest.NewRequest(http.MethodGet, "/projects/check-updates?path=%2Fstacks%2Fexample&revision=same-revision.0", nil)
	if !unchangedImageCheckRevisionAt(request, &imageCheckView{BaseRevision: "same-revision"}, time.Now()) {
		t.Fatal("an unchanged status revision should avoid replacing the existing drawer")
	}
	query := request.URL.Query()
	query.Set("revision", "older-revision.0")
	request.URL.RawQuery = query.Encode()
	if unchangedImageCheckRevisionAt(request, &imageCheckView{BaseRevision: "same-revision"}, time.Now()) {
		t.Fatal("a changed status revision should render an updated drawer")
	}
	expiry := time.Now().Add(time.Minute).UTC()
	query.Set("revision", "same-revision."+strconv.FormatInt(expiry.UnixNano(), 10))
	request.URL.RawQuery = query.Encode()
	if !unchangedImageCheckRevisionAt(request, &imageCheckView{BaseRevision: "same-revision"}, expiry.Add(-time.Nanosecond)) ||
		unchangedImageCheckRevisionAt(request, &imageCheckView{BaseRevision: "same-revision"}, expiry) {
		t.Fatal("an unchanged status revision did not expire at its evidence deadline")
	}

	pending := render(&imageCheckView{
		Path: "/stacks/example?name=one", State: "Queued", Polling: true,
		Synchronize: true, Revision: "queued-revision",
	})
	if !strings.Contains(pending, `hx-get="/projects/check-updates?path=%2Fstacks%2Fexample%3Fname%3Done`) ||
		!strings.Contains(pending, `revision=queued-revision`) ||
		!strings.Contains(pending, `hx-trigger="every 5s"`) ||
		!strings.Contains(pending, "disabled") || !strings.Contains(pending, "Queued") {
		t.Fatalf("queued check did not expose a disabled, synchronized shared status: %s", pending)
	}

	completed := render(&imageCheckView{Path: "/stacks/example", State: "Succeeded", Synchronize: true, Revision: "done"})
	if !strings.Contains(completed, `hx-trigger="every 5s"`) || !strings.Contains(completed, "Succeeded") {
		t.Fatalf("idle completed drawer stopped synchronizing or lost its result status: %s", completed)
	}
	if !strings.Contains(idle, "Without JavaScript") {
		t.Fatalf("no-JavaScript refresh guidance was missing: %s", idle)
	}
}

func TestImageCheckRendersStaleCopyWithOriginalCheckTime(t *testing.T) {
	checkedAt := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	failedAt := checkedAt.Add(time.Hour)
	check := &imageCheckView{BaseRevision: "revision"}
	check.setReconciledResults([]actions.ReconciledCheckCopy{{
		Current: actions.RetainedCheckObservation{
			Observation: actions.CheckObservation{Service: "web", ContainerID: "copy-a",
				Status: "inconclusive", Problem: "registry_unavailable"},
			CheckedAt: failedAt,
		},
		Prior: []actions.RetainedCheckObservation{{
			Observation: actions.CheckObservation{Service: "web", ContainerID: "copy-a",
				ObservedImage: "sha256:old", RegistryImage: "sha256:published",
				Status: "available"},
			CheckedAt: checkedAt,
		}},
		NotReverified: true,
	}}, actions.Job{State: actions.Failed, CompletedAt: &failedAt}, time.Time{})
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "image-check", check); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Stale - Inconclusive", "Stale - Published image differs",
		"Dec 10, 2026 09:00:00 UTC", "Dec 10, 2026 10:00:00 UTC",
		"did not verify this configured image target",
	} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q from reconciled result: %s", want, output.String())
		}
	}
	empty := &imageCheckView{BaseRevision: "revision"}
	empty.setReconciledResults(nil, actions.Job{State: actions.Failed, CompletedAt: &failedAt}, time.Time{})
	output.Reset()
	if err := pages.ExecuteTemplate(&output, "image-check", empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "No image-check observations are available.") ||
		strings.Contains(output.String(), "No service definitions to check.") {
		t.Fatalf("empty failed check misrepresented missing observations: %s", output.String())
	}
}

func TestImageCheckRevisionTracksVisibleScopeAndJobState(t *testing.T) {
	settings := discovery.Settings{Root: "/projects", Revision: 4}
	project := discovery.Project{Path: "/projects/example", Root: "/projects", Available: true}
	job := &actions.Job{ID: "check-1", State: actions.Pending, CreatedAt: time.Unix(100, 0)}
	revision := imageCheckRevision(settings, project, "engine-1", "example", job)

	settings.Revision++
	if got := imageCheckRevision(settings, project, "engine-1", "example", job); got != revision {
		t.Fatal("an internal discovery revision with unchanged visible status should not reset results")
	}
	if got := imageCheckRevision(settings, project, "engine-2", "example", job); got == revision {
		t.Fatal("a Docker engine change did not invalidate the visible status")
	}
	if got := imageCheckRevision(settings, project, "engine-1", "renamed", job); got == revision {
		t.Fatal("a Compose project-name change did not invalidate the visible status")
	}
	project.Root = "/other"
	if got := imageCheckRevision(settings, project, "engine-1", "example", job); got == revision {
		t.Fatal("a project-root change did not invalidate the visible status")
	}
	project.Root = settings.Root
	job.State = actions.Running
	if got := imageCheckRevision(settings, project, "engine-1", "example", job); got == revision {
		t.Fatal("a job state change did not invalidate the visible status")
	}
}
