package web

import (
	"bytes"
	"html/template"
	"net"
	"net/http"
	"net/http/httptest"
	goruntime "runtime"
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

	request := httptest.NewRequest(http.MethodGet, "/projects/check-updates?path=%2Fstacks%2Fexample&revision=same-revision", nil)
	if !unchangedImageCheckRevision(request, &imageCheckView{Revision: "same-revision"}) {
		t.Fatal("an unchanged status revision should avoid replacing the existing drawer")
	}
	query := request.URL.Query()
	query.Set("revision", "older-revision")
	request.URL.RawQuery = query.Encode()
	if unchangedImageCheckRevision(request, &imageCheckView{Revision: "same-revision"}) {
		t.Fatal("a changed status revision should render an updated drawer")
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

func TestImageCheckRevisionTracksVisibleScopeAndJobState(t *testing.T) {
	settings := discovery.Settings{Root: "/projects", Revision: 4}
	project := discovery.Project{Path: "/projects/example", Root: "/projects", Available: true}
	job := &actions.Job{ID: "check-1", State: actions.Pending, CreatedAt: time.Unix(100, 0)}
	revision := imageCheckRevision(settings, project, "engine-1", job)

	settings.Revision++
	if got := imageCheckRevision(settings, project, "engine-1", job); got != revision {
		t.Fatal("an internal discovery revision with unchanged visible status should not reset results")
	}
	if got := imageCheckRevision(settings, project, "engine-2", job); got == revision {
		t.Fatal("a Docker engine change did not invalidate the visible status")
	}
	project.Root = "/other"
	if got := imageCheckRevision(settings, project, "engine-1", job); got == revision {
		t.Fatal("a project-root change did not invalidate the visible status")
	}
	project.Root = settings.Root
	job.State = actions.Running
	if got := imageCheckRevision(settings, project, "engine-1", job); got == revision {
		t.Fatal("a job state change did not invalidate the visible status")
	}
}
