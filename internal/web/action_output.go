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
	"strings"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
)

type actionOutputView struct {
	Href               string
	JobID              string
	Action             string
	State              string
	Notice             string
	Resources          []actionProgressResource
	Refreshing         bool
	HasOutput          bool
	UpdateResult       *updateResultView
	UpdateResultNotice string
	Work               *actions.WorkProgress
	WorkNotice         string
	WorkActive         bool
	WorkEstimate       *actions.WorkEstimate
	WorkEstimateNotice string
}

type updateResultView struct {
	Applied  []string
	Skipped  []updateResultService
	Prepared []updateResultService
	Reason   string
}

type updateResultService struct {
	Name   string
	Status string
	Detail string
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

func actionOutputJobURL(path, jobID string) string {
	query := url.Values{"job_id": {jobID}, "path": {path}}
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
	if server.actions == nil {
		view.Notice = "Command output is temporarily unavailable."
		server.renderFragment(w, "action-output", view)
		return
	}
	var output actions.JobOutput
	var job actions.Job
	hasJob := false
	jobID := r.URL.Query().Get("job_id")
	if jobID != "" {
		if !validManualUpdateID(jobID) {
			http.Error(w, "A valid action ID is required.", http.StatusBadRequest)
			return
		}
		job, err = server.actions.Job(r.Context(), jobID)
		if errors.Is(err, actions.ErrJobNotFound) {
			http.Error(w, "Action is unavailable.", http.StatusNotFound)
			return
		}
		if err != nil {
			server.logger.WarnContext(r.Context(), "read requested action status", "error", err)
			http.Error(w, "Command status is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		if job.Path != path {
			http.Error(w, "Action is unavailable.", http.StatusNotFound)
			return
		}
		hasJob = true
		if server.output != nil {
			output, err = server.output.Read(r.Context(), jobID)
			if err != nil && !errors.Is(err, actions.ErrOutputNotFound) {
				server.logger.WarnContext(r.Context(), "read requested action output", "error", err)
				http.Error(w, "Command output is temporarily unavailable.", http.StatusServiceUnavailable)
				return
			}
		}
		if server.output == nil || errors.Is(err, actions.ErrOutputNotFound) {
			output = actions.JobOutput{
				JobID: job.ID, UserID: job.UserID, Path: job.Path, EngineID: job.EngineID,
				ProjectName: job.ProjectName, Action: job.Action, CompletedAt: job.CompletedAt,
			}
		}
	} else {
		if server.output == nil {
			view.Notice = "Command output is temporarily unavailable."
			server.renderFragment(w, "action-output", view)
			return
		}
		output, err = server.output.LatestForPath(r.Context(), path)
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
		job, err = server.actions.Job(r.Context(), output.JobID)
		if err != nil && !errors.Is(err, actions.ErrJobNotFound) {
			server.logger.WarnContext(r.Context(), "read action output job status", "error", err)
			http.Error(w, "Command status is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		hasJob = err == nil
	}
	view, err = newActionOutputView(output, job, hasJob)
	if err != nil {
		server.logger.WarnContext(r.Context(), "decode retained action progress", "job_id", output.JobID, "error", err)
		http.Error(w, "Retained command progress could not be displayed.", http.StatusInternalServerError)
		return
	}
	if jobID == "" {
		view.Href = actionOutputURL(path)
	}
	if hasJob && job.Action == actions.Update && job.State != actions.Pending &&
		job.State != actions.Running && job.State != actions.Canceled {
		result, resultErr := server.actions.UpdatePreparationResult(r.Context(), job.ID)
		switch {
		case errors.Is(resultErr, actions.ErrUpdatePreparationEvicted):
			view.UpdateResultNotice = "Update details were removed to make room for newer results; the outcome above is retained."
		case errors.Is(resultErr, actions.ErrUpdatePreparationNotFound):
			view.UpdateResultNotice = "Detailed Update results are unavailable."
		case resultErr != nil:
			server.logger.WarnContext(r.Context(), "read Update result", "reason", scanFailureReason(resultErr))
			http.Error(w, "Update result is temporarily unavailable.", http.StatusServiceUnavailable)
			return
		default:
			view.UpdateResult = newUpdateResultView(result)
		}
	}
	server.renderFragment(w, "action-output", view)
}

func newUpdateResultView(result actions.UpdatePreparationResult) *updateResultView {
	view := &updateResultView{
		Applied: result.Preparation.AppliedServices,
		Reason:  strings.ReplaceAll(result.Reason, "_", " "),
	}
	for _, service := range result.Preparation.SkippedServices {
		view.Skipped = append(view.Skipped, updateResultService{
			Name: service.Service, Detail: strings.ReplaceAll(service.Reason, "_", " "),
		})
	}
	for _, service := range result.Preparation.Services {
		view.Prepared = append(view.Prepared, updateResultService{
			Name: service.Service, Status: string(service.Status),
			Detail: strings.ReplaceAll(service.Problem, "_", " "),
		})
	}
	return view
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
		Href: actionOutputJobURL(output.Path, output.JobID), JobID: output.JobID,
		Action: string(output.Action), HasOutput: len(output.Data) > 0,
	}
	if hasJob {
		if job.ID != output.JobID || job.UserID != output.UserID || job.Path != output.Path ||
			job.EngineID != output.EngineID || job.ProjectName != output.ProjectName || job.Action != output.Action {
			return actionOutputView{}, errors.New("retained output does not match its action project")
		}
		view.State = actionStateLabel(job.State)
		view.Refreshing = job.State == actions.Pending || job.State == actions.Running ||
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
	if hasJob && job.Action == actions.Update {
		if output.Unavailable {
			view.WorkNotice = "Update work breakdown is unavailable."
		} else {
			view.Work, err = parseWorkProgress(output.Data, output.Truncated)
			if err != nil {
				return actionOutputView{}, err
			}
			if view.Work == nil && job.State != actions.Pending {
				view.WorkNotice = "Update work breakdown has not been recorded or is no longer available."
			}
			view.WorkActive = job.State == actions.Running
			if view.Work != nil {
				estimate, estimateErr := actions.EstimateUpdateWork(view.Work, job.State, time.Now())
				switch {
				case errors.Is(estimateErr, actions.ErrWorkEstimateUnavailable):
					view.WorkEstimateNotice = "Overall Update progress is unavailable."
				case estimateErr != nil:
					return actionOutputView{}, fmt.Errorf("calculate Update progress: %w", estimateErr)
				default:
					view.WorkEstimate = &estimate
				}
			}
		}
	}
	if !view.HasOutput && view.Notice == "" {
		switch {
		case hasJob && job.State == actions.Pending:
			view.Notice = "Queued and waiting for a worker to start this action."
		case hasJob && job.State == actions.Running:
			view.Notice = "The action is running; waiting for its first progress snapshot."
		default:
			view.Notice = "No per-resource progress was recorded for this command."
		}
	}
	if !hasJob {
		view.Refreshing = false
	}
	return view, nil
}

func parseWorkProgress(data []byte, truncated bool) (*actions.WorkProgress, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 1<<20+1)
	var latest *actions.WorkProgress
	for scanner.Scan() {
		var record actions.ProgressRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			if truncated {
				continue
			}
			return nil, fmt.Errorf("decode work progress: %w", err)
		}
		if record.Kind != "work" {
			continue
		}
		work := record.Work
		if work == nil || work.Known < 0 || work.Completed < 0 || work.Failed < 0 ||
			work.Failed > work.Known || work.Completed > work.Known-work.Failed ||
			(work.Active != "" && work.Active != "image_local" && work.Active != "image_pull" && work.Active != "compose_apply") {
			return nil, errors.New("invalid retained work progress")
		}
		latest = work
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan work progress: %w", err)
	}
	return latest, nil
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
