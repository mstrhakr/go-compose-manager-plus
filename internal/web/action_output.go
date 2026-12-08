package web

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

type actionOutputView struct {
	Href       string
	JobID      string
	Action     string
	State      string
	Notice     string
	Resources  []actionProgressResource
	Refreshing bool
	HasOutput  bool
}

type actionProgressResource struct {
	ID          string
	Status      string
	Text        string
	Details     string
	Progress    int
	HasProgress bool
}

func actionOutputURL(path string) string {
	query := url.Values{"path": {path}}
	return "/projects/action-output?" + query.Encode()
}

func (server *authServer) latestActionOutput(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" || len(path) > 4096 || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		http.Error(w, "A valid project path is required.", http.StatusBadRequest)
		return
	}
	allowed, err := server.canViewProjectOutput(r, path)
	if err != nil {
		server.logger.WarnContext(r.Context(), "check action output project access", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify project access.", http.StatusServiceUnavailable)
		return
	}
	if !allowed {
		http.Error(w, "Project is unavailable.", http.StatusNotFound)
		return
	}
	view := actionOutputView{Href: actionOutputURL(path)}
	if server.output == nil || server.actions == nil {
		view.Notice = "Command output is temporarily unavailable."
		server.renderFragment(w, "action-output", view)
		return
	}
	output, err := server.output.LatestForPath(r.Context(), path)
	if errors.Is(err, actions.ErrOutputNotFound) {
		view.Notice = "No retained command output is available for this stack."
		server.renderFragment(w, "action-output", view)
		return
	}
	if err != nil {
		server.logger.WarnContext(r.Context(), "read latest action output", "error", err)
		http.Error(w, "Command output is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	job, err := server.actions.Job(r.Context(), output.JobID)
	if err != nil && !errors.Is(err, actions.ErrJobNotFound) {
		server.logger.WarnContext(r.Context(), "read action output job status", "error", err)
		http.Error(w, "Command status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	view, err = newActionOutputView(output, job, err == nil)
	if err != nil {
		server.logger.WarnContext(r.Context(), "decode retained action progress", "job_id", output.JobID, "error", err)
		http.Error(w, "Retained command progress could not be displayed.", http.StatusInternalServerError)
		return
	}
	view.Href = actionOutputURL(path)
	server.renderFragment(w, "action-output", view)
}

func (server *authServer) canViewProjectOutput(r *http.Request, path string) (bool, error) {
	projects, err := server.discovery.Projects(r.Context())
	if err != nil {
		return false, fmt.Errorf("read registered projects: %w", err)
	}
	for _, project := range projects {
		if project.Path == path {
			return true, nil
		}
	}
	return false, nil
}

func newActionOutputView(output actions.JobOutput, job actions.Job, hasJob bool) (actionOutputView, error) {
	view := actionOutputView{
		JobID: output.JobID, Action: string(output.Action), HasOutput: len(output.Data) > 0,
	}
	if hasJob {
		if job.ID != output.JobID || job.UserID != output.UserID || job.Path != output.Path ||
			job.EngineID != output.EngineID || job.ProjectName != output.ProjectName || job.Action != output.Action {
			return actionOutputView{}, errors.New("retained output does not match its action project")
		}
		view.State = actionStateLabel(job.State)
		view.Refreshing = job.State == actions.Running ||
			output.CompletedAt == nil && job.State != actions.Pending &&
				(job.State != actions.Unknown || job.CompletedAt != nil)
	} else {
		view.State = "Job status unavailable"
	}
	if output.Unavailable {
		view.Notice = "Output recording became unavailable; any retained progress may be incomplete."
		view.Refreshing = false
	} else if output.Truncated {
		view.Notice = "Older progress was truncated. Only retained output is shown."
	} else if hasJob && job.State == actions.Unknown && output.CompletedAt == nil {
		view.Notice = "The action outcome is unknown; retained progress may be incomplete."
	}
	resources, err := parseActionProgress(output.Data, output.Truncated)
	if err != nil {
		return actionOutputView{}, err
	}
	view.Resources = resources
	if !view.HasOutput && view.Notice == "" {
		view.Notice = "No per-resource progress was recorded for this command."
	}
	if !hasJob {
		view.Refreshing = false
	}
	return view, nil
}

func actionStateLabel(state actions.State) string {
	switch state {
	case actions.Pending:
		return "Queued"
	case actions.Running:
		return "Running"
	case actions.Succeeded:
		return "Succeeded"
	case actions.Partial:
		return "Partially completed"
	case actions.Failed:
		return "Failed"
	case actions.Canceled:
		return "Canceled"
	case actions.Unknown:
		return "Outcome unknown"
	default:
		return "Status unavailable"
	}
}

func parseActionProgress(data []byte, truncated bool) ([]actionProgressResource, error) {
	if len(data) == 0 {
		return nil, nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 1<<20+1)
	latest := make(map[string]actionProgressResource)
	for scanner.Scan() {
		var record actions.ProgressRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			if truncated {
				continue
			}
			return nil, fmt.Errorf("decode progress record: %w", err)
		}
		if record.Resource == nil || record.Resource.ID == "" {
			continue
		}
		progress := actionProgressResource{
			ID: record.Resource.ID, Status: record.Resource.StatusText(),
			Text: record.Resource.Text, Details: record.Resource.Details,
		}
		switch {
		case record.Resource.Total > 0 && record.Resource.Current >= 0:
			progress.Progress = record.Resource.Percent
			if progress.Progress == 0 && record.Resource.Current > 0 {
				progress.Progress = int(float64(record.Resource.Current) / float64(record.Resource.Total) * 100)
			}
			progress.Progress = min(max(progress.Progress, 0), 100)
			progress.HasProgress = true
		case record.Resource.Percent > 0 && record.Resource.Percent <= 100:
			progress.Progress = record.Resource.Percent
			progress.HasProgress = true
		}
		latest[progress.ID] = progress
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan progress records: %w", err)
	}
	resources := make([]actionProgressResource, 0, len(latest))
	for _, progress := range latest {
		resources = append(resources, progress)
	}
	sort.Slice(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
	return resources, nil
}
