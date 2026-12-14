package web

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

type updateOverviewView struct {
	Href                  string
	DetailsHref           string
	JobID                 string
	State                 string
	Waiting               int
	StartOrderUnavailable bool
	Viewed                bool
	Progress              actions.UpdateProgress
	Notice                string
}

func updateOverviewURL(path string, query url.Values) string {
	values := url.Values{"path": {path}}
	for _, name := range []string{"q", "sort", "state", "group", "project"} {
		values[name] = query[name]
	}
	return "/projects/update/overview?" + values.Encode()
}

func newUpdateOverviewView(path string, query url.Values, overview actions.UpdateOverview) updateOverviewView {
	view := updateOverviewView{
		Href: updateOverviewURL(path, query), Waiting: overview.Waiting,
		StartOrderUnavailable: overview.StartOrderUnavailable,
	}
	if overview.Job != nil {
		view.JobID, view.State = overview.Job.ID, actionStateLabel(overview.Job.State)
		values := maps.Clone(query)
		if values == nil {
			values = make(url.Values)
		}
		values.Set("details", path)
		values.Set("tab", "updates")
		values.Set("job_id", overview.Job.ID)
		view.DetailsHref = resourceDetailsURL("projects", values, path)
	}
	return view
}

func (server *authServer) updateOverview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	path := r.URL.Query().Get("path")
	if !server.requireOutputProject(w, r, path) {
		return
	}
	if server.actions == nil {
		server.renderFragment(w, "update-overview", updateOverviewView{
			Href: updateOverviewURL(path, r.URL.Query()), Notice: "Update status is temporarily unavailable.",
		})
		return
	}
	overview, err := server.actions.UpdateOverview(r.Context(), path)
	if err != nil {
		server.logger.WarnContext(r.Context(), "read stack Update overview", "error", err)
		http.Error(w, "Update status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	var progress actions.UpdateProgress
	if overview.Job != nil {
		var reader interface {
			Read(context.Context, string) (actions.JobOutput, error)
		}
		if server.output != nil {
			reader = server.output
		}
		job, current, err := server.actions.UpdateProgressSnapshot(r.Context(), overview.Job.ID, reader, time.Now())
		if err != nil {
			server.logger.WarnContext(r.Context(), "read stack Update progress", "error", err)
			http.Error(w, "Update progress is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		overview.Job, progress = &job, current
	}
	view := newUpdateOverviewView(path, r.URL.Query(), overview)
	view.Progress = progress
	if overview.Job != nil && completedUpdate(*overview.Job) {
		user, authenticated, err := server.manager.CurrentUser(r.Context())
		if err != nil || !authenticated {
			server.logger.WarnContext(r.Context(), "read Update result viewer", "error", err)
			http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
			return
		}
		view.Viewed, err = server.actions.UpdateResultViewed(r.Context(), user.ID, view.JobID)
		if err != nil {
			server.logger.WarnContext(r.Context(), "read account Update result status", "error", err)
			http.Error(w, "Update result status is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
	}
	server.renderFragment(w, "update-overview", view)
}

func completedUpdate(job actions.Job) bool {
	return job.Action == actions.Update && (job.State == actions.Succeeded || job.State == actions.Partial ||
		job.State == actions.Failed || job.State == actions.Unknown)
}

func (server *authServer) requireOutputProject(w http.ResponseWriter, r *http.Request, path string) bool {
	if path == "" || len(path) > 4096 || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		http.Error(w, "A valid project path is required.", http.StatusBadRequest)
		return false
	}
	allowed, err := server.canViewProjectOutput(r, path)
	if err != nil {
		server.logger.WarnContext(r.Context(), "check action output project access", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify project access.", http.StatusServiceUnavailable)
		return false
	}
	if !allowed {
		http.Error(w, "Project is unavailable.", http.StatusNotFound)
		return false
	}
	return true
}

type updateResultOpenedView struct {
	JobID     string
	Path      string
	CSRFToken string
	Opened    bool
}

func (server *authServer) openUpdateResult(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !parseManualUpdateForm(w, r) {
		return
	}
	path, jobID := r.PostForm.Get("path"), r.PostForm.Get("job_id")
	if !server.requireOutputProject(w, r, path) {
		return
	}
	if !validManualUpdateID(jobID) {
		http.Error(w, "A valid action ID is required.", http.StatusBadRequest)
		return
	}
	if server.actions == nil {
		http.Error(w, "Update result status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	job, err := server.actions.Job(r.Context(), jobID)
	if errors.Is(err, actions.ErrJobNotFound) || err == nil && job.Path != path {
		http.Error(w, "Action is unavailable.", http.StatusNotFound)
		return
	}
	if err != nil {
		server.logger.WarnContext(r.Context(), "read opened Update result", "error", err)
		http.Error(w, "Update result status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil || !authenticated {
		server.logger.WarnContext(r.Context(), "read Update result viewer", "error", err)
		http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
		return
	}
	err = server.actions.MarkUpdateResultViewed(r.Context(), user.ID, job.ID)
	if errors.Is(err, actions.ErrUpdateResultUnavailable) {
		http.Error(w, "This action has no completed Update result.", http.StatusConflict)
		return
	}
	if err != nil {
		server.logger.WarnContext(r.Context(), "record opened Update result", "error", err)
		http.Error(w, "Update result view could not be saved.", http.StatusServiceUnavailable)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		server.renderFragment(w, "update-result-opened", updateResultOpenedView{Opened: true})
		return
	}
	query := url.Values{"details": {path}, "tab": {"updates"}, "job_id": {job.ID}}
	http.Redirect(w, r, resourceDetailsURL("projects", query, path), http.StatusSeeOther)
}

func (server *authServer) prepareUpdateResultView(r *http.Request, job actions.Job) (*updateResultOpenedView, error) {
	if !completedUpdate(job) {
		return nil, nil
	}
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		return nil, err
	}
	if !authenticated {
		return nil, errors.New("Update result viewer is not signed in")
	}
	viewed, err := server.actions.UpdateResultViewed(r.Context(), user.ID, job.ID)
	if err != nil || viewed {
		return nil, err
	}
	return &updateResultOpenedView{JobID: job.ID, Path: job.Path, CSRFToken: nosurf.Token(r)}, nil
}

// Reuse the output already read for the detailed view; aggregate publication
// still validates its identity and re-reads authoritative job state.
type retainedActionOutput struct {
	output actions.JobOutput
	found  bool
}

func (output retainedActionOutput) Read(context.Context, string) (actions.JobOutput, error) {
	if !output.found {
		return actions.JobOutput{}, actions.ErrOutputNotFound
	}
	return output.output, nil
}
