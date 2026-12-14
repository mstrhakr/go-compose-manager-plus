package web

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

type queueJobView struct {
	ID, Path, Action, ActionLabel, State, Created, Completed, Href string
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
	for _, job := range queue.Active {
		view.Active = append(view.Active, queueJob(job, r.URL.Query()))
	}
	for _, job := range queue.Recent {
		view.Recent = append(view.Recent, queueJob(job, r.URL.Query()))
	}
	view.Truncated = queue.Truncated
	return view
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
