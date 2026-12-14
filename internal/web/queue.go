package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

type queueJobView struct {
	ID, Path, Action, ActionLabel, State, Created, Completed, Href string
	Progress                                                       *actions.UpdateProgress
}

type queuePageView struct {
	Filter     actions.QueueFilter
	RefreshURL string
	Active     []queueJobView
	Recent     []queueJobView
	Truncated  bool
	Selected   *queueJobView
	OutputHref string
	CheckRows  []queueCheckRow
	CheckAt    string
	CheckNote  string
	Notice     string
}

type queueCheckRow struct {
	Service, Container, Status, Problem string
}

func queueFilter(values url.Values) (actions.QueueFilter, error) {
	filter := actions.QueueFilter{
		Action: actions.Action(values.Get("action")), State: actions.State(values.Get("state")),
		Path: values.Get("stack"),
	}
	switch filter.Action {
	case "", actions.Up, actions.Down, actions.Update, actions.Check:
	default:
		return filter, errors.New("invalid action")
	}
	switch filter.State {
	case "", actions.Pending, actions.Running, actions.Succeeded, actions.Partial, actions.Failed, actions.Canceled, actions.Unknown:
	default:
		return filter, errors.New("invalid state")
	}
	if filter.Path != "" && (len(filter.Path) > 4096 || !filepath.IsAbs(filter.Path) || filepath.Clean(filter.Path) != filter.Path) {
		return filter, errors.New("invalid stack path")
	}
	return filter, nil
}

func queueJob(job actions.Job, values url.Values) queueJobView {
	query := url.Values{}
	for _, key := range []string{"action", "state", "stack"} {
		if value := values.Get(key); value != "" {
			query.Set(key, value)
		}
	}
	query.Set("job", job.ID)
	label := string(job.Action)
	switch job.Action {
	case actions.Check:
		label = "Check for updates"
	case actions.Update:
		label = "Update"
	case actions.Up:
		label = "Up"
	case actions.Down:
		label = "Down"
	}
	view := queueJobView{
		ID: job.ID, Path: job.Path, Action: string(job.Action), State: actionStateLabel(job.State),
		ActionLabel: label,
		Created:     job.CreatedAt.UTC().Format("Jan 2, 2006 15:04:05 UTC"),
		Href:        "/activity?" + query.Encode() + "#queue-job",
	}
	if job.CompletedAt != nil {
		view.Completed = job.CompletedAt.UTC().Format("Jan 2, 2006 15:04:05 UTC")
	}
	return view
}

type queueProgressReader interface {
	Read(context.Context, string) (actions.JobOutput, error)
}

func queueUpdateProgress(ctx context.Context, job actions.Job, registered bool, reader queueProgressReader,
	snapshot func(context.Context, string, queueProgressReader, time.Time) (actions.Job, actions.UpdateProgress, error),
	now time.Time) (actions.Job, *actions.UpdateProgress, error) {
	if job.Action != actions.Update || job.State == actions.Canceled {
		return job, nil, nil
	}
	if job.State == actions.Pending {
		return job, &actions.UpdateProgress{}, nil
	}
	if !registered {
		return job, &actions.UpdateProgress{Unavailable: true}, nil
	}
	current, progress, err := snapshot(ctx, job.ID, reader, now)
	if err != nil {
		return job, nil, err
	}
	return current, &progress, nil
}

func (server *authServer) loadQueue(w http.ResponseWriter, r *http.Request) *queuePageView {
	filter, err := queueFilter(r.URL.Query())
	if err != nil {
		http.Error(w, "Invalid queue filter.", http.StatusBadRequest)
		return nil
	}
	view := &queuePageView{Filter: filter}
	query := url.Values{}
	for _, key := range []string{"action", "state", "stack"} {
		if value := r.URL.Query().Get(key); value != "" {
			query.Set(key, value)
		}
	}
	view.RefreshURL = "/activity/queue?" + query.Encode()
	if server.actions == nil {
		view.Notice = "The action queue is temporarily unavailable."
		return view
	}
	queue, err := server.actions.Queue(r.Context(), filter)
	if err != nil {
		server.logger.WarnContext(r.Context(), "read shared action queue", "error", err)
		http.Error(w, "The action queue is temporarily unavailable.", http.StatusServiceUnavailable)
		return nil
	}
	var reader queueProgressReader
	if server.output != nil {
		reader = server.output
	}
	registered := make(map[string]bool)
	needsProjects := false
	jobs := append(append(make([]actions.Job, 0, len(queue.Active)+len(queue.Recent)), queue.Active...), queue.Recent...)
	for _, job := range jobs {
		if job.Action == actions.Update && job.State != actions.Pending && job.State != actions.Canceled {
			needsProjects = true
			break
		}
	}
	if needsProjects {
		projects, err := server.discovery.Projects(r.Context())
		if err != nil {
			server.logger.WarnContext(r.Context(), "check queue progress project access", "error", err)
			http.Error(w, "Unable to verify project access.", http.StatusServiceUnavailable)
			return nil
		}
		for _, project := range projects {
			registered[project.Path] = true
		}
	}
	snapshot := func(ctx context.Context, id string, reader queueProgressReader, now time.Time) (actions.Job, actions.UpdateProgress, error) {
		return server.actions.UpdateProgressSnapshot(ctx, id, reader, now)
	}
	view.Active, view.Recent, view.Truncated = queueRows(jobs, queue.Truncated, filter, r.URL.Query(), func(job actions.Job) (actions.Job, *actions.UpdateProgress) {
		current, progress, progressErr := queueUpdateProgress(r.Context(), job, registered[job.Path], reader, snapshot, time.Now())
		if progressErr != nil {
			server.logger.WarnContext(r.Context(), "read queued Update progress", "job_id", job.ID, "error", progressErr)
			progress = &actions.UpdateProgress{Unavailable: true}
		}
		return current, progress
	})
	return view
}

func queueRows(jobs []actions.Job, truncated bool, filter actions.QueueFilter, values url.Values,
	resolve func(actions.Job) (actions.Job, *actions.UpdateProgress)) ([]queueJobView, []queueJobView, bool) {
	var active, recent []actions.Job
	progressByID := make(map[string]*actions.UpdateProgress)
	for _, job := range jobs {
		current, progress := resolve(job)
		if filter.State != "" && current.State != filter.State {
			continue
		}
		progressByID[current.ID] = progress
		if current.State == actions.Pending || current.State == actions.Running {
			active = append(active, current)
		} else {
			recent = append(recent, current)
		}
	}
	sort.SliceStable(recent, func(i, j int) bool {
		end := func(job actions.Job) time.Time {
			if job.CompletedAt != nil {
				return *job.CompletedAt
			}
			return job.CreatedAt
		}
		left, right := end(recent[i]), end(recent[j])
		if left.Equal(right) {
			return recent[i].ID > recent[j].ID
		}
		return left.After(right)
	})
	truncated = truncated || len(recent) > actions.QueueRecentLimit
	if len(recent) > actions.QueueRecentLimit {
		recent = recent[:actions.QueueRecentLimit]
	}
	var activeRows, recentRows []queueJobView
	for _, job := range active {
		row := queueJob(job, values)
		row.Progress = progressByID[job.ID]
		activeRows = append(activeRows, row)
	}
	for _, job := range recent {
		row := queueJob(job, values)
		row.Progress = progressByID[job.ID]
		recentRows = append(recentRows, row)
	}
	return activeRows, recentRows, truncated
}

func (server *authServer) activityPage(w http.ResponseWriter, r *http.Request) {
	view := server.loadQueue(w, r)
	if view == nil {
		return
	}
	if id := r.URL.Query().Get("job"); id != "" {
		if !validManualUpdateID(id) {
			http.Error(w, "A valid action ID is required.", http.StatusBadRequest)
			return
		}
		if server.actions == nil {
			http.Error(w, "Action status is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		job, err := server.actions.Job(r.Context(), id)
		if errors.Is(err, actions.ErrJobNotFound) {
			http.Error(w, "This action is no longer available.", http.StatusNotFound)
			return
		}
		if err != nil {
			server.logger.WarnContext(r.Context(), "read queue job", "error", err)
			http.Error(w, "Action status is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		selected := queueJob(job, r.URL.Query())
		view.Selected = &selected
		allowed, err := server.canViewProjectOutput(r, job.Path)
		if err != nil {
			server.logger.WarnContext(r.Context(), "check queue job output access", "error", err)
			http.Error(w, "Unable to verify project access.", http.StatusServiceUnavailable)
			return
		}
		if job.Action == actions.Check {
			if !allowed {
				view.CheckNote = "Detailed observations are unavailable because this stack is no longer registered."
			} else {
				checked, observations, checkErr := server.actions.CheckObservations(r.Context(), job.ID)
				switch {
				case errors.Is(checkErr, actions.ErrCheckObservationsNotFound):
					view.CheckNote = "Detailed observations for this check are unavailable or have expired."
				case checkErr != nil:
					server.logger.WarnContext(r.Context(), "read queue check observations", "error", checkErr)
					http.Error(w, "Check details are temporarily unavailable.", http.StatusServiceUnavailable)
					return
				default:
					view.CheckAt = checked.UTC().Format("Jan 2, 2006 15:04:05 UTC")
					for _, observation := range observations {
						problem := ""
						switch observation.Problem {
						case "platform_uncertain", "registry_unavailable", "unsupported", "unverified":
							problem = strings.ReplaceAll(observation.Problem, "_", " ")
						case "":
						default:
							problem = "details unavailable"
						}
						view.CheckRows = append(view.CheckRows, queueCheckRow{
							Service: observation.Service, Container: observation.ContainerID,
							Status: string(observation.Status), Problem: problem,
						})
					}
				}
			}
		} else if allowed {
			view.OutputHref = actionOutputJobURL(job.Path, job.ID)
		}
	}
	user, _, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		http.Error(w, "Unable to verify session.", http.StatusServiceUnavailable)
		return
	}
	initial := "?"
	if runes := []rune(user.Username); len(runes) != 0 {
		initial = strings.ToUpper(string(runes[0]))
	}
	server.render(w, pageData{Title: "Activity", View: "activity", Username: user.Username,
		Initial: initial, CSRFToken: nosurf.Token(r), Queue: view})
}

func (server *authServer) queueFragment(w http.ResponseWriter, r *http.Request) {
	if view := server.loadQueue(w, r); view != nil {
		server.renderFragment(w, "queue-list", view)
	}
}
