package web

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/metrics"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

const maxFormBytes = 8192

type authServer struct {
	manager         *auth.Manager
	discovery       *discovery.Store
	metricsSettings *metrics.SettingsStore
	collector       dashboardMetricsCollector
	pages           *template.Template
	publicURL       *url.URL
	trustedProxies  []netip.Prefix
	logger          *slog.Logger
	docker          *runtime.Client
	mutationGate    *runtime.MutationGate
	actions         *actions.Store
	scheduler       *actions.Scheduler
	output          *actions.OutputStore
}

func (server *authServer) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", server.loginPage)
	mux.HandleFunc("POST /login", server.login)
	mux.Handle("GET /setup/password", server.requireUser(true, http.HandlerFunc(server.setupPage)))
	mux.Handle("POST /setup/password", server.requireUser(true, http.HandlerFunc(server.changePassword)))
	mux.Handle("POST /logout", server.requireUser(true, http.HandlerFunc(server.logout)))
	mux.Handle("GET /{$}", server.requireUser(false, server.loadingPage("dashboard", "Overview", http.HandlerFunc(server.dashboard))))
	mux.Handle("GET /projects", server.requireUser(false, server.loadingPage("projects", "Compose projects", http.HandlerFunc(server.projectsPage))))
	mux.Handle("GET /containers", server.requireUser(false, server.loadingPage("containers", "Containers", http.HandlerFunc(server.containersPage))))
	mux.Handle("GET /containers/observability", server.requireUser(false, server.loadingPage("observability", "Container observability", http.HandlerFunc(server.observabilityPage))))
	mux.Handle("GET /containers/observability/inventory", server.requireUser(false, http.HandlerFunc(server.observabilityInventory)))
	mux.Handle("GET /containers/observability/history", server.requireUser(false, http.HandlerFunc(server.observabilityHistory)))
	mux.Handle("GET /dashboard/history", server.requireUser(false, http.HandlerFunc(server.dashboardHistory)))
	mux.Handle("GET /activity", server.requireUser(false, server.loadingPage("activity", "Activity", http.HandlerFunc(server.activityPage))))
	mux.Handle("GET /activity/queue", server.requireUser(false, http.HandlerFunc(server.queueFragment)))
	mux.Handle("GET /settings", server.requireUser(false, server.loadingPage("settings", "Settings", http.HandlerFunc(server.metricsSettingsPage))))
	mux.Handle("GET /settings/projects", server.requireUser(false, server.loadingPage("settings", "Project settings", http.HandlerFunc(server.projectSettingsPage))))
	mux.Handle("POST /settings/metrics", server.requireUser(false, http.HandlerFunc(server.saveMetricsSettings)))
	mux.Handle("POST /discovery/root", server.requireUser(false, http.HandlerFunc(server.saveRoot)))
	mux.Handle("POST /discovery/scan", server.requireUser(false, http.HandlerFunc(server.scanProjects)))
	mux.Handle("POST /discovery/activate", server.requireUser(false, http.HandlerFunc(server.activateProject)))
	mux.Handle("POST /projects/check-updates", server.requireUser(false, http.HandlerFunc(server.checkProjectUpdates)))
	mux.Handle("GET /projects/check-updates", server.requireUser(false, http.HandlerFunc(server.imageCheckStatus)))
	mux.Handle("POST /projects/update/prepare", server.requireUser(false, http.HandlerFunc(server.prepareProjectUpdate)))
	mux.Handle("POST /projects/update/confirm", server.requireUser(false, http.HandlerFunc(server.confirmProjectUpdate)))
	mux.Handle("POST /projects/update/cancel", server.requireUser(false, http.HandlerFunc(server.cancelProjectUpdate)))
	mux.Handle("GET /projects/update/overview", server.requireUser(false, http.HandlerFunc(server.updateOverview)))
	mux.Handle("POST /projects/update/viewed", server.requireUser(false, http.HandlerFunc(server.openUpdateResult)))
	mux.Handle("GET /projects/action-output", server.requireUser(false, http.HandlerFunc(server.latestActionOutput)))
}

func (server *authServer) loadingPage(view, title string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("_content") == "1" || r.Header.Get("HX-Request") == "true" {
			next.ServeHTTP(w, r)
			return
		}
		if view == "observability" {
			if selected := r.URL.Query().Get("container"); selected != "" && !validContainerID(selected) {
				http.Error(w, "Container is unavailable in this view.", http.StatusNotFound)
				return
			}
		}
		user, _, err := server.manager.CurrentUser(r.Context())
		if err != nil {
			http.Error(w, "Unable to verify session", http.StatusInternalServerError)
			return
		}
		initial := "?"
		if runes := []rune(user.Username); len(runes) != 0 {
			initial = strings.ToUpper(string(runes[0]))
		}
		query := r.URL.Query()
		if view == "observability" {
			query.Del("runtime")
			query.Del("_content")
			filters, _, _ := filterInventory("containers", query, nil, nil)
			filters.Path = "/containers/observability"
			start, end := dashboardTimeRange()
			server.render(w, pageData{
				Title: title, View: view, Username: user.Username, Initial: initial,
				CSRFToken: nosurf.Token(r), HistoryLoading: true,
				SelectedContainer: query.Get("container"), Filters: filters,
				InventoryURL:        "/containers/observability/inventory?" + query.Encode(),
				InventoryRefreshURL: "/containers/observability?" + query.Encode(),
				LiveRefreshInterval: int(liveRefreshIntervalMilliseconds(chartBucket)),
				Charts:              emptyDashboardCharts("Loading", "Loading recorded metrics...", false),
				MetricsStatus:       "Loading", RuntimeState: "Loading",
				Timeline: dashboardTimeline{Start: start.UnixMilli(), End: end.UnixMilli(), SelectedTime: end.UnixMilli()},
				SubviewNav: viewNavigation{Label: "Container views", Tabs: []viewTab{
					{Label: "Containers", Href: "/containers"},
					{Label: "Observability", Href: "/containers/observability", Current: true},
				}},
			})
			return
		}
		query.Set("_content", "1")
		server.render(w, pageData{
			Title: title, View: view, Username: user.Username, Initial: initial,
			CSRFToken: nosurf.Token(r), LoadingShell: true,
			InitialLoadURL: r.URL.Path + "?" + query.Encode(),
		})
	})
}

func (server *authServer) loginPage(w http.ResponseWriter, r *http.Request) {
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		http.Error(w, "Unable to verify session", http.StatusInternalServerError)
		return
	}
	if authenticated {
		if user.MustChange {
			http.Redirect(w, r, "/setup/password", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
		return
	}
	server.render(w, pageData{Title: "Log in", View: "login", CSRFToken: nosurf.Token(r)})
}

func (server *authServer) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		server.render(w, pageData{Title: "Log in", View: "login", Error: "Enter a valid username and password.", CSRFToken: nosurf.Token(r)})
		return
	}
	clientKey := auth.ClientKey(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), server.trustedProxies)
	user, err := server.manager.Authenticate(r.Context(), r.FormValue("username"), r.FormValue("password"), clientKey)
	if err != nil {
		message := "Unable to log in. Check your username and password, then try again."
		if errors.Is(err, auth.ErrRateLimited) {
			message = "Too many attempts. Wait briefly, then try again."
		}
		server.render(w, pageData{Title: "Log in", View: "login", Error: message, CSRFToken: nosurf.Token(r)})
		return
	}
	if err := server.manager.StartSession(r.Context(), user); err != nil {
		http.Error(w, "Unable to start session", http.StatusInternalServerError)
		return
	}
	if user.MustChange {
		http.Redirect(w, r, "/setup/password", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (server *authServer) setupPage(w http.ResponseWriter, r *http.Request) {
	user, _, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		http.Error(w, "Unable to verify session", http.StatusInternalServerError)
		return
	}
	if !user.MustChange {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	server.render(w, pageData{Title: "Secure your account", View: "setup", Username: user.Username, CSRFToken: nosurf.Token(r)})
}

func (server *authServer) changePassword(w http.ResponseWriter, r *http.Request) {
	user, _, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		http.Error(w, "Unable to verify session", http.StatusInternalServerError)
		return
	}
	if !user.MustChange {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		server.render(w, pageData{Title: "Secure your account", View: "setup", Username: user.Username, Error: "Enter a valid new password.", CSRFToken: nosurf.Token(r)})
		return
	}
	password := r.FormValue("password")
	if password != r.FormValue("confirm_password") {
		server.render(w, pageData{Title: "Secure your account", View: "setup", Username: user.Username, Error: "The passwords do not match.", CSRFToken: nosurf.Token(r)})
		return
	}
	updated, err := server.manager.ChangePassword(r.Context(), user, password)
	if err != nil {
		message := "Unable to save that password. Choose a different password and try again."
		if errors.Is(err, auth.ErrInvalidPassword) {
			message = "Use at least 15 characters for your new password."
		} else if errors.Is(err, auth.ErrPasswordUnchanged) {
			message = "Choose a password different from the temporary password."
		}
		server.render(w, pageData{Title: "Secure your account", View: "setup", Username: user.Username, Error: message, CSRFToken: nosurf.Token(r)})
		return
	}
	if err := server.manager.StartSession(r.Context(), updated); err != nil {
		http.Error(w, "Password changed; please log in again", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (server *authServer) logout(w http.ResponseWriter, r *http.Request) {
	if err := server.manager.SessionManager().Destroy(r.Context()); err != nil {
		http.Error(w, "Unable to log out", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (server *authServer) dashboard(w http.ResponseWriter, r *http.Request) {
	server.workspace(w, r, "dashboard")
}

func (server *authServer) projectsPage(w http.ResponseWriter, r *http.Request) {
	server.workspace(w, r, "projects")
}

func (server *authServer) containersPage(w http.ResponseWriter, r *http.Request) {
	server.workspace(w, r, "containers")
}

func (server *authServer) observabilityPage(w http.ResponseWriter, r *http.Request) {
	server.workspace(w, r, "observability")
}

func (server *authServer) dashboardHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	start, end := dashboardTimeRange()
	charts, status := server.dashboardChartsForRange(ctx, start, end, true, "")
	if status == "Unavailable" {
		http.Error(w, "Dashboard history could not be refreshed.", http.StatusServiceUnavailable)
		return
	}
	server.renderFragment(w, "dashboard-live-fragment", pageData{
		Charts: charts, MetricsStatus: status,
		LiveRefreshInterval: int(liveRefreshIntervalMilliseconds(chartBucket)),
	})
}

func (server *authServer) observabilityHistory(w http.ResponseWriter, r *http.Request) {
	selected := r.URL.Query().Get("container")
	if selected != "" && !validContainerID(selected) {
		http.Error(w, "Invalid container identity.", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	start, end := dashboardTimeRange()
	charts, metricsStatus := server.dashboardChartsForRange(ctx, start, end, false, selected)
	timeline := server.dashboardTimeline(ctx, start, end, selected)
	logs := server.dashboardLogs(ctx, start, end, selected)
	if metricsStatus == "Unavailable" || timeline.Status == "Unavailable" || logs.Status == "Unavailable" {
		http.Error(w, "Container history could not be refreshed.", http.StatusServiceUnavailable)
		return
	}
	server.renderFragment(w, "observability-live-fragment", pageData{
		SelectedContainer: selected, Charts: charts, MetricsStatus: metricsStatus,
		Timeline: timeline, LogHistory: logs,
		LiveRefreshInterval: int(liveRefreshIntervalMilliseconds(chartBucket)),
	})
}

func (server *authServer) observabilityInventory(w http.ResponseWriter, r *http.Request) {
	if requested := r.URL.Query().Get("container"); requested != "" && !validContainerID(requested) {
		http.Error(w, "Invalid container identity.", http.StatusNotFound)
		return
	}
	var containers []runtime.Container
	ready := false
	runtimeState := "Unavailable"
	runtimeMessage := "Docker names and filters are unavailable. Retained IDs are historical only."
	if server.docker != nil {
		snapshot, err := server.docker.Snapshot(r.Context())
		if err != nil {
			server.logger.WarnContext(r.Context(), "Docker status snapshot failed", "reason", scanFailureReason(err))
		} else {
			containers, ready = snapshot.Containers, true
			runtimeState = "Snapshot"
			runtimeMessage = "Fresh Docker snapshot taken " + time.Now().UTC().Format("2006-01-02 15:04:05 UTC") + "."
		}
	}
	historyCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	start, end := dashboardTimeRange()
	observed, selected, filters, err := server.observabilityContainers(
		historyCtx, start, end, containers, r.URL.Query(), ready,
	)
	if errors.Is(err, errInvalidObservabilitySnapshot) {
		server.logger.ErrorContext(r.Context(), "load observability inventory", "error", err)
		ready, runtimeState = false, "Unavailable"
		runtimeMessage = "Docker names and filters are unavailable: the snapshot contains an invalid container identity. Retained IDs are historical only."
		observed, selected, filters, err = server.observabilityContainers(historyCtx, start, end, nil, r.URL.Query(), false)
	}
	notice := ""
	if err != nil {
		if !ready {
			server.logger.WarnContext(r.Context(), "load fallback observability identities", "error", err)
			http.Error(w, "Container identities could not be loaded. Retry the container list.", http.StatusServiceUnavailable)
			return
		}
		server.logger.WarnContext(r.Context(), "load observability history identities", "error", err)
		notice = "The historical container list could not be loaded. Fresh Docker names and filters are available, but history-only identities may be missing."
	}
	if requested := r.URL.Query().Get("container"); ready && requested != "" && selected != requested {
		http.Error(w, "The selected container is unavailable in this filtered view.", http.StatusNotFound)
		return
	}
	refreshQuery := r.URL.Query()
	refreshQuery.Set("runtime", "1")
	data := pageData{
		View: "observability", ObservedContainers: observed, SelectedContainer: selected,
		Filters: filters, RuntimeState: runtimeState, RuntimeMessage: runtimeMessage,
		InventoryReady: ready, InventoryRefreshURL: "/containers/observability?" + refreshQuery.Encode(),
		Notice: notice,
		SubviewNav: viewNavigation{Label: "Container views", Tabs: []viewTab{
			{Label: "Containers", Href: "/containers"},
			{Label: "Observability", Href: "/containers/observability", Current: true},
		}},
	}
	server.renderFragment(w, "observability-inventory", data)
}

func (server *authServer) workspace(w http.ResponseWriter, r *http.Request, view string) {
	server.workspaceContent(w, r, view, nil)
}

func (server *authServer) workspaceContent(w http.ResponseWriter, r *http.Request, view string, check *imageCheckView) {
	started := time.Now()
	server.logger.DebugContext(r.Context(), "workspace load started", "view", view)
	defer func() {
		server.logger.DebugContext(r.Context(), "workspace load finished",
			"view", view, "duration_ms", time.Since(started).Milliseconds())
	}()
	user, _, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		http.Error(w, "Unable to verify session", http.StatusInternalServerError)
		return
	}
	if view == "observability" {
		if selected := r.URL.Query().Get("container"); selected != "" && !validContainerID(selected) {
			http.Error(w, "Container is unavailable in this view.", http.StatusNotFound)
			return
		}
	}
	runes := []rune(user.Username)
	initial := "?"
	if len(runes) > 0 {
		initial = strings.ToUpper(string(runes[0]))
	}
	settings, err := server.discovery.Settings(r.Context())
	if err != nil {
		http.Error(w, "Unable to read discovery settings", http.StatusInternalServerError)
		return
	}
	projects, err := server.discovery.Projects(r.Context())
	if err != nil {
		http.Error(w, "Unable to read discovered projects", http.StatusInternalServerError)
		return
	}
	views := make([]projectView, 0, len(projects))
	for _, project := range projects {
		views = append(views, projectView{Project: project, DisplayName: filepath.Base(project.Path)})
	}
	detailsKey := r.URL.Query().Get("details")
	detailsFragment := r.Header.Get("HX-Request") == "true" && r.URL.Query().Get("_content") != "1" && detailsKey != "" && (view == "projects" || view == "containers")
	requested := r.URL.Query().Get("runtime") == "1" || view == "projects" || view == "containers"
	containerList := listPanel{ID: "containers-title", Title: "Containers", Customize: true, Columns: []string{"Name", "State", "Compose project", "Service"}, Empty: "No containers found in this snapshot."}
	var containers []runtime.Container
	runtimeMessage := "Docker integration pending. Container status, logs, and operations are not connected."
	runtimeState := "Not configured"
	if server.docker != nil {
		runtimeMessage = "Docker status not requested."
		runtimeState = "Not requested"
	}
	if view == "observability" && !requested && server.docker != nil {
		runtimeMessage = "Fresh Docker names and filter metadata are loading."
		runtimeState = "Loading"
	} else if view == "observability" && !requested && server.docker == nil {
		runtimeMessage = "Docker status unavailable: no socket configured."
		runtimeState = "Unavailable"
	}
	if requested && server.docker == nil {
		runtimeMessage = "Docker status unavailable: no socket configured."
		runtimeState = "Unavailable"
	} else if requested {
		snapshot, snapshotErr := server.docker.Snapshot(r.Context())
		if snapshotErr != nil {
			server.logger.WarnContext(r.Context(), "Docker status snapshot failed", "reason", scanFailureReason(snapshotErr))
			runtimeMessage = "Docker status unavailable. Check socket permissions and daemon compatibility."
			runtimeState = "Unavailable"
		} else {
			runtimeMessage = "Docker snapshot taken " + time.Now().UTC().Format("2006-01-02 15:04:05 UTC") + "."
			runtimeState = "Snapshot"
			if view == "projects" || view == "dashboard" {
				for i := range views {
					project := &views[i]
					if detailsFragment && project.Path != detailsKey {
						continue
					}
					name, resolveErr := discovery.ResolveProjectName(r.Context(), project.Root, project.Path)
					if resolveErr != nil {
						project.RuntimeError = "Runtime status unknown: unable to resolve Compose inputs."
						continue
					}
					project.RuntimeName = name
					project.Containers = snapshot.ByProject[name]
				}
			}
			containers = snapshot.Containers
		}
	}
	var details *resourceDetails
	if view == "projects" {
		for i := range views {
			views[i].DetailsHref = resourceDetailsURL(view, r.URL.Query(), views[i].Path)
			if views[i].Path == detailsKey {
				details = stackDetails(views[i], r.URL.Query(), runtimeMessage)
				details.Updates = server.imageCheckView(r.Context(), views[i], settings, nosurf.Token(r))
				mutationsAllowed, _ := server.mutationGate.Status()
				details.ManualUpdate = newManualUpdateView(views[i], settings, nosurf.Token(r),
					server.docker != nil && server.actions != nil && server.scheduler != nil,
					mutationsAllowed)
				if check != nil && check.Path == views[i].Path {
					details.Updates = check
				}
				if !views[i].Active {
					details.Activation = &resourceDetailActivation{
						Path: views[i].Path, CSRFToken: nosurf.Token(r),
						Disabled: !views[i].Available || views[i].ResolutionError != "" || views[i].Root != settings.Root,
					}
					if views[i].Root != settings.Root {
						details.Activation.Reason = "Outside the current discovery root; save its root to activate."
					}
				}
			}
		}
	} else if view == "containers" && detailsKey != "" {
		if runtimeState != "Snapshot" {
			http.Error(w, "Container details unavailable. Check the Docker connection and refresh inventory.", http.StatusServiceUnavailable)
			return
		}
		for _, container := range containers {
			if container.ID == detailsKey {
				stackPath, found, associationErr := associatedStackPath(r.Context(), projects, container.Project)
				if associationErr != nil {
					server.logger.WarnContext(r.Context(), "resolve container stack association", "reason", scanFailureReason(associationErr))
				}
				stackHref := ""
				if found && associationErr == nil {
					stackHref = resourceDetailsURL("projects", nil, stackPath)
				}
				details = containerDetails(container, r.URL.Query(), runtimeMessage, stackHref)
				break
			}
		}
	}
	if (view == "projects" || view == "containers") && detailsKey != "" {
		if details == nil {
			http.Error(w, "Selected resource is no longer available. Refresh inventory.", http.StatusNotFound)
			return
		}
		if detailsFragment {
			server.renderResourceDetails(w, r, details)
			return
		}
	}
	var filters inventoryFilters
	if view == "projects" || view == "containers" {
		filters, views, containers = filterInventory(view, r.URL.Query(), views, containers)
		if runtimeState == "Snapshot" && filters.Total > 0 && filters.Shown == 0 {
			containerList.Empty = "No containers match these filters."
		}
	}
	if view == "containers" {
		for _, container := range containers {
			name := container.Name
			if name == "" {
				name = container.ID
			}
			if name == "" {
				name = "Unknown"
			}
			project := container.Project
			if project == "" {
				project = "No Compose project label"
			}
			service := container.Service
			if service == "" {
				service = "—"
			}
			indicator := "unknown"
			switch container.State {
			case "running":
				indicator = "running"
			case "created", "exited", "dead":
				indicator = "stopped"
			}
			href := ""
			if container.ID != "" {
				href = resourceDetailsURL(view, r.URL.Query(), container.ID)
			}
			containerList.Rows = append(containerList.Rows, listRow{Cells: []string{name, container.State, project, service}, Indicator: indicator, DetailsHref: href})
		}
	}
	if runtimeState != "Snapshot" {
		containerList.Empty = runtimeMessage
	}
	containerList.Status = runtimeState
	title := "Overview"
	subviews := viewNavigation{Label: "Overview views", Tabs: []viewTab{{Label: "Dashboard", Href: "/", Current: true}}}
	if view == "projects" {
		title = "Compose projects"
		subviews = viewNavigation{Label: "Project views", Tabs: []viewTab{
			{Label: "Projects", Href: "/projects", Current: true},
			{Label: "Activity"},
		}}
	} else if view == "containers" {
		title = "Containers"
		subviews = viewNavigation{Label: "Container views", Tabs: []viewTab{
			{Label: "Containers", Href: "/containers", Current: true},
			{Label: "Observability", Href: "/containers/observability"},
		}}
	} else if view == "observability" {
		title = "Container observability"
		subviews = viewNavigation{Label: "Container views", Tabs: []viewTab{
			{Label: "Containers", Href: "/containers"},
			{Label: "Observability", Href: "/containers/observability", Current: true},
		}}
	}
	var charts []chartPanel
	var metricsStatus string
	if view == "dashboard" {
		historyCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		charts, metricsStatus = server.dashboardCharts(historyCtx)
	}
	var timeline dashboardTimeline
	var logHistory dashboardLogHistory
	var observed []observedContainer
	var selected string
	historyError := ""
	if view == "observability" {
		historyCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		historyStarted := time.Now()
		server.logger.DebugContext(r.Context(), "observability history read started", "timeout_ms", 5000)
		start, end := dashboardTimeRange()
		inventoryReady := runtimeState == "Snapshot"
		observed, selected, filters, err = server.observabilityContainers(historyCtx, start, end, containers, r.URL.Query(), inventoryReady)
		if errors.Is(err, errInvalidObservabilitySnapshot) {
			server.logger.ErrorContext(r.Context(), "load observability inventory", "error", err)
			runtimeState = "Unavailable"
			runtimeMessage = "Docker status unavailable: the snapshot contains an invalid container identity."
			observed, selected, filters, err = server.observabilityContainers(historyCtx, start, end, nil, r.URL.Query(), false)
		}
		if err != nil {
			server.logger.ErrorContext(r.Context(), "load observability containers", "error", err)
			historyError = "The historical container list could not be loaded. The identity list may be incomplete; charts and records may still be available. Try refreshing, and check collection status in Settings."
		}
		if inventoryReady && err == nil && r.URL.Query().Get("container") != "" && selected == "" {
			http.Error(w, "Container is unavailable in this filtered view", http.StatusNotFound)
			return
		}
		charts, metricsStatus = server.dashboardChartsForRange(historyCtx, start, end, false, selected)
		timeline = server.dashboardTimeline(historyCtx, start, end, selected)
		logHistory = server.dashboardLogs(historyCtx, start, end, selected)
		server.logger.DebugContext(r.Context(), "observability history read finished",
			"duration_ms", time.Since(historyStarted).Milliseconds(), "containers", len(observed),
			"charts", len(charts), "event_records", len(timeline.Events), "log_records", len(logHistory.Entries),
			"timed_out", errors.Is(historyCtx.Err(), context.DeadlineExceeded))
	}
	pageError := server.manager.SessionManager().PopString(r.Context(), "discovery_error")
	if historyError != "" {
		pageError = strings.TrimSpace(pageError + " " + historyError)
	}
	notice := server.manager.SessionManager().PopString(r.Context(), "discovery_notice")
	if details != nil && r.Method == http.MethodPost && r.URL.Path == "/discovery/activate" {
		details.ActivationNotice = notice
	}
	inventoryReady := view == "observability" && runtimeState == "Snapshot"
	inventoryURL := ""
	inventoryRefreshURL := ""
	liveRefreshInterval := int(liveRefreshIntervalMilliseconds(chartBucket))
	if view == "observability" {
		query := r.URL.Query()
		if selected != "" {
			query.Set("container", selected)
		}
		query.Del("runtime")
		if !requested {
			inventoryURL = "/containers/observability/inventory?" + query.Encode()
		}
		refreshQuery := url.Values{}
		for _, key := range []string{"container", "q", "sort", "state", "group", "project"} {
			for _, value := range r.URL.Query()[key] {
				refreshQuery.Add(key, value)
			}
		}
		if selected != "" {
			refreshQuery.Set("container", selected)
		}
		refreshQuery.Set("runtime", "1")
		inventoryRefreshURL = "/containers/observability?" + refreshQuery.Encode()
	}
	server.render(w, pageData{Title: title, View: view, Username: user.Username, Initial: initial, Containers: containerList, ProjectList: projectInventoryList(views, filters.Total, runtimeState), Filters: filters, SubviewNav: subviews,
		CSRFToken: nosurf.Token(r), Root: settings.Root, Projects: views, RuntimeMessage: runtimeMessage, RuntimeState: runtimeState,
		Charts: charts, MetricsStatus: metricsStatus, Timeline: timeline, LogHistory: logHistory, ObservedContainers: observed, SelectedContainer: selected,
		InventoryReady: inventoryReady, InventoryURL: inventoryURL, InventoryRefreshURL: inventoryRefreshURL,
		LiveRefreshInterval: liveRefreshInterval,
		Metrics: []metricPanel{
			{ID: "restart-title", Title: "Container restart & OOM rate", Status: "Unavailable", Value: "--", Detail: "No runtime data"},
			{ID: "health-title", Title: "Stack health & readiness", Status: "Unavailable", Value: "--", Detail: "No runtime data"},
		},
		ResourceDetails: details,
		Error:           pageError,
		Notice:          notice})
}

func validContainerID(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (server *authServer) requireUser(allowPasswordChange bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, authenticated, err := server.manager.CurrentUser(r.Context())
		if err != nil {
			http.Error(w, "Unable to verify session", http.StatusInternalServerError)
			return
		}
		if !authenticated {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if user.MustChange && !allowPasswordChange {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/setup/password")
				w.WriteHeader(http.StatusForbidden)
				return
			}
			http.Redirect(w, r, "/setup/password", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (server *authServer) render(w http.ResponseWriter, data pageData) {
	data.MutationWarning = server.mutationGate.Warning()
	var result bytes.Buffer
	if err := server.pages.ExecuteTemplate(&result, "page", data); err != nil {
		http.Error(w, "Unable to render page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = result.WriteTo(w)
}

func (server *authServer) renderFragment(w http.ResponseWriter, name string, data any) {
	var result bytes.Buffer
	if err := server.pages.ExecuteTemplate(&result, name, data); err != nil {
		http.Error(w, "Unable to render response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = result.WriteTo(w)
}

func canonicalHost(publicURL *url.URL, trustedProxies []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		if strings.EqualFold(r.Host, publicURL.Host) {
			next.ServeHTTP(w, r)
			return
		}
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		peerIP, parseErr := netip.ParseAddr(peer)
		forwardedHost := r.Header.Get("X-Forwarded-Host")
		if err == nil && parseErr == nil && isTrustedProxy(peerIP, trustedProxies) && !strings.Contains(forwardedHost, ",") && strings.EqualFold(forwardedHost, publicURL.Host) {
			r.Host = publicURL.Host
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "Misdirected request", http.StatusMisdirectedRequest)
	})
}

func isTrustedProxy(address netip.Addr, ranges []netip.Prefix) bool {
	address = address.Unmap()
	for _, prefix := range ranges {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
