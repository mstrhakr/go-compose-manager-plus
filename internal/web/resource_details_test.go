package web

import (
	"bytes"
	"errors"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

func TestResourceDetailsPreserveFiltersAndFormatSnapshotMetadata(t *testing.T) {
	query := url.Values{"q": {"media & photos"}, "state": {"running", "exited"}, "sort": {"name-desc"}, "details": {"old"}, "password": {"excluded"}}
	container := runtime.Container{
		ID: strings.Repeat("a", 64), Image: "example/app:1", State: "running",
		Ports: []runtime.ContainerPort{
			{IP: "::", PrivatePort: 80, PublicPort: 8080, Type: "tcp"},
			{PrivatePort: 443, Type: "tcp"},
		},
	}
	details := containerDetails(container, query, "Snapshot taken.", "")
	pages := template.Must(template.ParseFS(content, "templates/partials/*.html"))
	var output bytes.Buffer
	if err := pages.ExecuteTemplate(&output, "resource-details", details); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[::]:8080 -&gt; 80/tcp", "443/tcp (not published)", "Not available", container.ID} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q in snapshot details: %s", want, output.String())
		}
	}
	for _, href := range []string{details.Href, details.CloseHref} {
		link, err := url.Parse(href)
		if err != nil {
			t.Fatal(err)
		}
		values := link.Query()
		if values.Get("q") != "media & photos" || len(values["state"]) != 2 || values.Get("sort") != "name-desc" || values.Has("password") {
			t.Fatalf("filters not preserved safely: %s", href)
		}
	}
	if strings.Contains(details.CloseHref, "details=") || query.Get("details") != "old" {
		t.Fatalf("close link retained selection or mutated the caller's query: %s, %v", details.CloseHref, query)
	}
	linked := containerDetails(container, nil, "Snapshot taken.", resourceDetailsURL("projects", nil, "/projects/stack"))
	var linkedOutput bytes.Buffer
	if err := template.Must(template.ParseFS(content, "templates/partials/*.html")).ExecuteTemplate(&linkedOutput, "resource-details", linked); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(linkedOutput.String(), `href="/projects?details=%2Fprojects%2Fstack#resource-details"`) ||
		strings.Contains(linkedOutput.String(), "action-output") {
		t.Fatalf("container stack link or output boundary is incorrect: %s", linkedOutput.String())
	}
	stack := stackDetails(projectView{
		Project:     discovery.Project{Path: "/projects/stack"},
		DisplayName: "stack",
	}, nil, "Snapshot taken.")
	var stackOutput bytes.Buffer
	if err := template.Must(template.ParseFS(content, "templates/partials/*.html")).ExecuteTemplate(&stackOutput, "resource-details", stack); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stackOutput.String(), `hx-get="/projects/action-output?path=%2Fprojects%2Fstack" hx-trigger="load"`) ||
		!strings.Contains(stackOutput.String(), "data-action-output-feedback") {
		t.Fatalf("stack output viewer is not loaded with visible request feedback: %s", stackOutput.String())
	}
}

func TestAssociatedStackPathRequiresOneResolvedComposeName(t *testing.T) {
	root := t.TempDir()
	makeProject := func(folder string) discovery.Project {
		t.Helper()
		path := filepath.Join(root, folder)
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		content := []byte("name: shared-name\nservices:\n  web:\n    image: nginx\n")
		if err := os.WriteFile(filepath.Join(path, "compose.yaml"), content, 0o600); err != nil {
			t.Fatal(err)
		}
		return discovery.Project{Path: path, Root: root}
	}
	first := makeProject("first")
	path, found, err := associatedStackPath(t.Context(), []discovery.Project{first}, "shared-name")
	if err != nil || !found || path != first.Path {
		t.Fatalf("unique association = %q, %v, %v", path, found, err)
	}
	second := makeProject("second")
	if path, found, err := associatedStackPath(t.Context(), []discovery.Project{first, second}, "shared-name"); err != nil || found || path != "" {
		t.Fatalf("ambiguous association = %q, %v, %v", path, found, err)
	}
}

func TestSyntheticResourceDetailsPreview(t *testing.T) {
	pages := template.Must(template.ParseFS(content, "templates/*.html", "templates/partials/*.html"))
	server := authServer{pages: pages}
	containers := []runtime.Container{
		{ID: strings.Repeat("a", 64), Name: "media-services-web-1", Project: "media-services", Service: "web",
			State: "running", Status: "Up 2 hours (healthy)", Image: "registry.example/media/web:2026.11", Created: 1795500000,
			Ports: []runtime.ContainerPort{
				{IP: "0.0.0.0", PrivatePort: 8080, PublicPort: 18080, Type: "tcp"},
				{IP: "::", PrivatePort: 8080, PublicPort: 18080, Type: "tcp"},
				{PrivatePort: 8443, Type: "tcp"},
			}},
		{ID: strings.Repeat("b", 64), Name: "media-services-database-1", Project: "media-services", Service: "database",
			State: "exited", Status: "Exited (0) 4 minutes ago", Image: "postgres:17", Created: 1795500000},
	}
	project := projectView{
		Project:     discovery.Project{Path: "/projects/media-services", Root: "/projects", Active: true, Available: true},
		DisplayName: "media-services", RuntimeName: "media-services", Containers: containers,
		DetailsHref: resourceDetailsURL("projects", nil, "/projects/media-services"),
	}
	notice := "Synthetic preview only. No Docker connection or production data."
	stack := stackDetails(project, nil, notice)
	stack.Updates = newImageCheckView(project, discovery.Settings{Root: "/projects"}, "synthetic-csrf-token", true)
	stack.Updates.Synchronize = true
	stack.Updates.Revision = "synthetic-initial"
	stack.ManualUpdate = newManualUpdateView(project, discovery.Settings{Root: "/projects"}, "synthetic-csrf-token", true, true)
	first, second := containerDetails(containers[0], nil, notice, ""), containerDetails(containers[1], nil, notice, "")
	long := containers[0]
	long.Name = strings.Repeat("very-long-container-name-", 8)
	long.Image = strings.Repeat("registry.example/deeply-nested/image/", 6) + ":latest"
	for i := 0; i < 16; i++ {
		long.Ports = append(long.Ports, runtime.ContainerPort{PrivatePort: uint16(9000 + i), Type: "tcp"})
	}
	list := listPanel{ID: "containers-title", Title: "Containers", Status: "Snapshot", Customize: true,
		Columns: []string{"Name", "State", "Compose project", "Service"}}
	for _, container := range containers {
		indicator := "stopped"
		if container.State == "running" {
			indicator = "running"
		}
		list.Rows = append(list.Rows, listRow{Cells: []string{container.Name, container.State, container.Project, container.Service},
			Indicator: indicator, DetailsHref: resourceDetailsURL("containers", nil, container.ID)})
	}
	directory := os.Getenv("CMP_UI_PREVIEW_DIR")
	save := func(name, templateName string, data any) {
		t.Helper()
		var output bytes.Buffer
		if err := server.pages.ExecuteTemplate(&output, templateName, data); err != nil {
			t.Fatal(err)
		}
		if directory != "" {
			if err := os.WriteFile(filepath.Join(directory, name+".html"), output.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, detail := range map[string]*resourceDetails{"stack": stack, "container-a": first, "container-b": second, "container-long": containerDetails(long, nil, notice, "")} {
		save(name, "resource-details", detail)
	}
	output := actionOutputView{
		Href: actionOutputURL(project.Path), JobID: strings.Repeat("a", 32), Action: "update",
		State: "Running", Notice: "Synthetic progress preview only.",
		Resources:  []actionProgressResource{{ID: "media-services-web-1", Status: "Pulling", Progress: 42, HasProgress: true}},
		Refreshing: true, HasOutput: true, Work: &actions.WorkProgress{Known: 3, Completed: 1, Active: "image_pull"}, WorkActive: true,
		WorkEstimate: &actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true},
	}
	save("action-output-active", "action-output", output)
	overview := newUpdateOverviewView(project.Path, nil, actions.UpdateOverview{
		Job: &actions.Job{ID: output.JobID, State: actions.Running}, Waiting: 1,
	})
	overview.Progress = actions.UpdateProgress{Estimate: *output.WorkEstimate}
	save("update-overview-active", "update-overview", overview)
	successor := newUpdateOverviewView(project.Path, nil, actions.UpdateOverview{
		Job: &actions.Job{ID: strings.Repeat("c", 32), State: actions.Running},
	})
	successor.Progress = overview.Progress
	save("update-overview-successor", "update-overview", successor)
	overview.State, overview.Progress.Frozen = "Failed", true
	save("update-overview-failed", "update-overview", overview)
	overview.State = "Outcome unknown"
	save("update-overview-unknown", "update-overview", overview)
	overview.Progress = actions.UpdateProgress{Unavailable: true}
	save("update-overview-unavailable", "update-overview", overview)
	overview.Viewed = true
	save("update-overview-viewed", "update-overview", overview)
	save("update-overview-empty", "update-overview", newUpdateOverviewView(project.Path, nil, actions.UpdateOverview{}))
	save("update-overview-legacy", "update-overview", newUpdateOverviewView(project.Path, nil, actions.UpdateOverview{StartOrderUnavailable: true}))
	output.State, output.Notice, output.Refreshing = "Succeeded", "Synthetic completed preview only.", false
	output.Work, output.WorkActive = &actions.WorkProgress{Known: 3, Completed: 3}, false
	output.WorkEstimate = &actions.WorkEstimate{Determinate: true, Percent: 100}
	output.Resources[0].Status, output.Resources[0].Progress = "Done", 100
	output.UpdateResult = newUpdateResultView(actions.UpdatePreparationResult{
		Preparation: actions.UpdatePreparation{
			AppliedServices: []string{"web"},
			SkippedServices: []actions.UpdateServiceSkip{{Service: "worker", Reason: "mixed_replicas"}},
		},
	})
	output.ResultOpened = &updateResultOpenedView{JobID: output.JobID, Path: project.Path, CSRFToken: "synthetic-csrf-token"}
	save("action-output-done", "action-output", output)
	output.State, output.Notice = "Outcome unknown", "Synthetic interrupted preview only."
	output.Work = nil
	output.setUpdateProgress(actions.UpdateProgress{Estimate: actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true}, Frozen: true})
	save("action-output-unknown", "action-output", output)
	save("update-result-opened", "update-result-opened", updateResultOpenedView{Opened: true})
	selectedQuery := url.Values{"details": {project.Path}, "tab": {"updates"}, "job_id": {output.JobID}}
	selectedStack := stackDetails(project, selectedQuery, notice)
	selectedStack.Updates, selectedStack.ManualUpdate = stack.Updates, stack.ManualUpdate
	save("stack-update-job", "resource-details", selectedStack)
	save("image-check-initial", "image-check", stack.Updates)
	queued := *stack.Updates
	queued.State, queued.Polling, queued.Notice = "Queued", true, "Accepted and queued. Queueing does not mean the check has run or succeeded."
	queued.Revision = "synthetic-queued"
	save("image-check-queued", "image-check", &queued)
	failed := *stack.Updates
	failed.State, failed.Notice = "Failed", "The check did not complete. Retry to check all services."
	failed.Revision = "synthetic-failed"
	save("image-check-failed", "image-check", &failed)
	save("manual-update-confirm", "manual-update", &manualUpdateView{
		Path: project.Path, CSRFToken: "synthetic-csrf-token", Stage: "confirm",
		ConfirmationID: strings.Repeat("a", 32), Fingerprint: "synthetic-fingerprint",
	})
	save("manual-update-reconfirm", "manual-update", &manualUpdateView{
		Path: project.Path, CSRFToken: "synthetic-csrf-token", Stage: "reconfirm",
		ConfirmationID: strings.Repeat("a", 32), Fingerprint: "synthetic-fingerprint",
		Previous: "{\n  \"image\": \"example:old\",\n  \"environment\": {\"API_TOKEN\": \"synthetic-old\"}\n}",
		Current:  "{\n  \"image\": \"example:new\",\n  \"environment\": {\"API_TOKEN\": \"synthetic-new\"}\n}",
	})
	checked := newImageCheckView(project, discovery.Settings{Root: "/projects"}, "synthetic-csrf-token", true)
	checked.setResults([]updates.Result{
		{Service: "web", ContainerID: containers[0].ID, ObservedImage: "sha256:" + strings.Repeat("a", 64), RegistryImage: "sha256:" + strings.Repeat("b", 64), Platform: "linux/amd64", Status: updates.Available},
		{Service: "database", ContainerID: containers[1].ID, ObservedImage: "sha256:" + strings.Repeat("c", 64), RegistryImage: "sha256:" + strings.Repeat("c", 64), Platform: "linux/amd64", Status: updates.Current},
		{Service: "private", Status: updates.Inconclusive, Problem: updates.ErrRegistryUnavailable},
		{Service: "builder", Status: updates.Unsupported, Problem: errors.New("build-based service")},
	}, nil)
	checked.CheckedAt = "Dec 4, 2026 12:00:00 UTC"
	checked.Synchronize, checked.Revision = true, "synthetic-results"
	save("image-check-results", "image-check", checked)
	base := pageData{Title: "Resource details preview", Username: "Preview", Initial: "P", Notice: notice, RuntimeState: "Snapshot", RuntimeMessage: notice, Root: "/projects"}
	base.View = "projects"
	base.Filters, base.Projects, _ = filterInventory("projects", nil, []projectView{project}, nil)
	base.ProjectList = projectInventoryList(base.Projects, base.Filters.Total, base.RuntimeState)
	save("projects", "page", base)
	loading := base
	loading.Title, loading.LoadingShell, loading.InitialLoadURL = "Compose projects", true, "/projects?_content=1"
	save("workspace-loading", "page", loading)
	for _, entry := range []struct{ view, title, path string }{
		{"dashboard", "Overview", "/"},
		{"containers", "Containers", "/containers"},
		{"settings", "Settings", "/settings"},
		{"settings", "Project settings", "/settings/projects"},
		{"activity", "Activity", "/activity"},
	} {
		shell := loading
		shell.View, shell.Title, shell.InitialLoadURL = entry.view, entry.title, entry.path+"?_content=1"
		save("navigation-shell-"+strings.ReplaceAll(entry.path, "/", "_"), "page", shell)
	}
	inactive := project
	inactive.Active = false
	inactiveDetails := stackDetails(inactive, nil, notice)
	inactiveDetails.Activation = &resourceDetailActivation{Path: inactive.Path, CSRFToken: "synthetic-csrf-token"}
	inactiveDetails.Updates, inactiveDetails.ManualUpdate = stack.Updates, stack.ManualUpdate
	save("stack-inactive", "resource-details", inactiveDetails)
	base.Filters, base.Projects, _ = filterInventory("projects", nil, []projectView{inactive}, nil)
	base.ProjectList = projectInventoryList(base.Projects, base.Filters.Total, base.RuntimeState)
	save("projects-inactive", "page", base)
	base.Filters, base.Projects, _ = filterInventory("projects", nil, []projectView{project}, nil)
	base.ProjectList = projectInventoryList(base.Projects, base.Filters.Total, base.RuntimeState)
	activeDetails := *stack
	activeDetails.ActivationNotice = "Project activated. No Compose operation was performed."
	activeDetails.SelectedTab = "configuration"
	base.ResourceDetails = &activeDetails
	base.Notice = activeDetails.ActivationNotice
	save("projects-activated", "page", base)
	base.Notice = notice
	base.ResourceDetails = stack
	save("projects-selected", "page", base)
	base.ResourceDetails = selectedStack
	save("projects-update-job", "page", base)
	checkedStack := *stack
	checkedStack.Updates = &queued
	base.ResourceDetails = &checkedStack
	save("projects-queued", "page", base)
	checkedStack.Updates = checked
	save("projects-checked", "page", base)
	base.View, base.Projects, base.Containers, base.ResourceDetails = "containers", nil, list, nil
	base.SubviewNav = viewNavigation{Label: "Container views", Tabs: []viewTab{
		{Label: "Containers", Href: "/containers", Current: true},
		{Label: "Observability", Href: "/containers/observability"},
	}}
	base.Filters, _, _ = filterInventory("containers", nil, nil, containers)
	save("containers", "page", base)
	base.ResourceDetails = first
	save("containers-selected", "page", base)
	firstJob := queueJobView{
		ID: strings.Repeat("a", 32), Path: project.Path, Action: "update", ActionLabel: "Update", State: "Running",
		Created: "Dec 14, 2026 10:00:00 UTC", Href: "/activity?job=" + strings.Repeat("a", 32) + "#queue-job",
		Progress: &actions.UpdateProgress{Estimate: actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true}},
	}
	secondJob := queueJobView{
		ID: strings.Repeat("b", 32), Path: project.Path, Action: "check", ActionLabel: "Check for updates", State: "Succeeded",
		Created: "Dec 14, 2026 09:00:00 UTC", Href: "/activity?job=" + strings.Repeat("b", 32) + "#queue-job",
	}
	queue := &queuePageView{RefreshURL: "/activity/queue?", Active: []queueJobView{firstJob}, Recent: []queueJobView{secondJob}}
	base.View, base.ResourceDetails, base.Queue = "activity", nil, queue
	save("activity", "page", base)
	queue.Selected, queue.OutputHref = &firstJob, actionOutputJobURL(firstJob.Path, firstJob.ID)
	save("activity-selected", "page", base)
	save("activity-list", "queue-list", queue)
	queue.Active[0].Progress = &actions.UpdateProgress{Unavailable: true}
	save("activity-list-unavailable", "queue-list", queue)
	queue.Active[0].State = "Failed"
	queue.Active[0].Progress = &actions.UpdateProgress{Estimate: actions.WorkEstimate{Determinate: true, Percent: 48, Estimated: true}, Frozen: true}
	queue.Recent = append([]queueJobView{queue.Active[0]}, queue.Recent...)
	queue.Active = nil
	save("activity-list-failed", "queue-list", queue)
	queue.Recent[0].State = "Outcome unknown"
	save("activity-list-unknown", "queue-list", queue)
	queue.Recent[0].Progress = &actions.UpdateProgress{Unavailable: true}
	save("activity-list-unknown-unavailable", "queue-list", queue)
	queue.Active = []queueJobView{{ID: strings.Repeat("c", 32), Action: "update", ActionLabel: "Update", State: "Queued",
		Path: project.Path, Href: "/activity?job=" + strings.Repeat("c", 32) + "#queue-job", Progress: &actions.UpdateProgress{}}}
	save("activity-list-queued", "queue-list", queue)
}
