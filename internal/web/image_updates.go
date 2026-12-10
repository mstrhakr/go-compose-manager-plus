package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type imageCheckView struct {
	Path         string
	projectName  string
	CSRFToken    string
	JobID        string
	State        string
	Disabled     bool
	Polling      bool
	Synchronize  bool
	Revision     string
	BaseRevision string
	WarnQueue    bool
	Reason       string
	CheckedAt    string
	Notice       string
	Sections     []resourceDetailSection
}

func newImageCheckView(project projectView, settings discovery.Settings, token string, dockerConfigured bool) *imageCheckView {
	check := &imageCheckView{Path: project.Path, CSRFToken: token}
	switch {
	case project.Root != settings.Root:
		check.Reason = "Outside the current discovery root."
	case !project.Available || project.ResolutionError != "":
		check.Reason = "Scan again and resolve the project's Compose inputs before checking."
	case !dockerConfigured:
		check.Reason = "Configure the Docker connection before checking."
	}
	check.Disabled = check.Reason != ""
	return check
}

func (check *imageCheckView) setResults(results []updates.Result, err error) {
	check.setResultsAt(results, err, time.Now().UTC())
}

func (check *imageCheckView) setResultsAt(results []updates.Result, err error, checkedAt time.Time) {
	check.CheckedAt = checkedAt.UTC().Format("Jan 2, 2006 15:04:05 UTC")
	if err != nil {
		check.Notice = "The check did not complete. Results below are partial; retry to check all services."
	}
	for _, result := range results {
		check.appendImageCheckResult(result, checkedAt, imageCheckStatusLabel(result.Status), "")
	}
}

func imageCheckStatusLabel(status updates.Status) string {
	switch status {
	case updates.Current:
		return "Current"
	case updates.Available:
		return "Published image differs"
	case updates.Unsupported:
		return "Unsupported"
	default:
		return "Inconclusive"
	}
}

func (check *imageCheckView) appendImageCheckResult(result updates.Result, checkedAt time.Time, status, note string) {
	title := result.Service
	if result.ContainerID != "" {
		id := result.ContainerID
		if len(id) > 12 {
			id = id[:12]
		}
		title += " / " + id
	}
	section := resourceDetailSection{Title: title + " - " + status, Fields: []resourceDetailField{
		{Label: "Result", Value: status},
		{Label: "Checked", Value: checkedAt.UTC().Format("Jan 2, 2006 15:04:05 UTC")},
		{Label: "Container ID", Value: detailValue(result.ContainerID)},
		{Label: "Observed image ID", Value: detailValue(result.ObservedImage)},
		{Label: "Published config ID", Value: detailValue(result.RegistryImage)},
		{Label: "Platform", Value: detailValue(result.Platform)},
	}}
	if result.Problem != nil {
		switch {
		case errors.Is(result.Problem, updates.ErrPlatformUncertain):
			section.Note = "The Docker pull target cannot be verified for this platform or manifest. Initial support is Linux/amd64 without variants."
		case errors.Is(result.Problem, updates.ErrRegistryUnavailable):
			section.Note = "Public registry metadata is unavailable. Authentication, rate limits or network access may be required. Credential management is planned but deferred."
		case result.Status == updates.Unsupported:
			section.Note = "Build-based or non-pullable services are not supported by this published-image checker."
		case result.ContainerID == "" && result.RegistryImage != "":
			section.Note = "No observed physical container image baseline. This check does not deploy missing services."
		default:
			section.Note = "Image metadata could not be verified. Check the image reference, Docker connectivity and retry."
		}
	}
	if note != "" {
		if section.Note != "" {
			section.Note += " "
		}
		section.Note += note
	}
	check.Sections = append(check.Sections, section)
}

func (server *authServer) imageCheckView(ctx context.Context, project projectView, settings discovery.Settings, token string) *imageCheckView {
	var engineID string
	var err error
	if server.actions != nil && server.scheduler != nil && server.docker != nil &&
		!newImageCheckView(project, settings, token, true).Disabled {
		engineID, err = server.currentUpdateEngineID(ctx)
	}
	check, job, found, snapshotErr := server.imageCheckSnapshot(ctx, project, settings, token, engineID, err)
	if snapshotErr != nil {
		server.logger.WarnContext(ctx, "read shared image check status", "reason", scanFailureReason(snapshotErr))
		check.Notice = "Shared check status is temporarily unavailable."
		check.Disabled = true
		return check
	}
	if found && !check.Polling {
		server.populateImageCheckResults(ctx, check, job)
	}
	return check
}

func (server *authServer) imageCheckSnapshot(
	ctx context.Context,
	project projectView,
	settings discovery.Settings,
	token string,
	engineID string,
	engineErr error,
) (*imageCheckView, actions.Job, bool, error) {
	check := newImageCheckView(project, settings, token, server.docker != nil)
	check.Synchronize = server.docker != nil && server.actions != nil && server.scheduler != nil
	if server.actions == nil || server.scheduler == nil {
		check.Disabled = true
		check.Reason = "The shared image-check queue is unavailable."
		check.setBaseRevision(imageCheckRevision(settings, project.Project, "", "", nil))
		return check, actions.Job{}, false, nil
	}
	if server.docker == nil {
		check.setBaseRevision(imageCheckRevision(settings, project.Project, "", "", nil))
		return check, actions.Job{}, false, nil
	}
	if check.Disabled {
		check.setBaseRevision(imageCheckRevision(settings, project.Project, engineID, "", nil))
		return check, actions.Job{}, false, nil
	}
	if engineErr != nil || engineID == "" {
		check.Disabled = true
		check.Reason = "Docker engine identity could not be verified. Status will refresh when it is available."
		check.setBaseRevision(imageCheckRevision(settings, project.Project, "unavailable", "", nil))
		return check, actions.Job{}, false, nil
	}
	projectName, err := discovery.ResolveProjectName(ctx, project.Root, project.Path)
	if err != nil {
		return check, actions.Job{}, false, fmt.Errorf("resolve current image check project name: %w", err)
	}
	check.projectName = projectName
	check.setBaseRevision(imageCheckRevision(settings, project.Project, engineID, projectName, nil))
	job, err := server.actions.LatestCheck(ctx, project.Path, settings.Root, engineID, projectName)
	if errors.Is(err, actions.ErrJobNotFound) {
		return check, actions.Job{}, false, nil
	}
	if err != nil {
		return check, actions.Job{}, false, err
	}
	check.JobID = job.ID
	check.State = actionStateLabel(job.State)
	check.Polling = job.State == actions.Pending || job.State == actions.Running
	check.setBaseRevision(imageCheckRevision(settings, project.Project, engineID, projectName, &job))
	if check.Polling {
		if job.State == actions.Pending {
			check.Notice = "Accepted and queued. Queueing does not mean the check has run or succeeded."
		} else {
			check.Notice = "The shared image check is running. This status is synchronized across open browsers."
		}
		return check, job, true, nil
	}
	return check, job, true, nil
}

func imageCheckRevision(settings discovery.Settings, project discovery.Project, engineID, projectName string, job *actions.Job) string {
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "%s\x00%s\x00%s\x00%s\x00%t\x00%t",
		settings.Root, project.Root, engineID, projectName, project.Available, project.ResolutionError == "")
	if job != nil {
		var completedAt int64
		if job.CompletedAt != nil {
			completedAt = job.CompletedAt.UnixNano()
		}
		_, _ = fmt.Fprintf(hash, "\x00%s\x00%s\x00%d\x00%d\x00%s",
			job.ID, job.State, job.CreatedAt.UnixNano(), completedAt, job.FailureReason)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (check *imageCheckView) setBaseRevision(revision string) {
	check.BaseRevision = revision
	check.Revision = revision + ".0"
}

func (check *imageCheckView) setExpiryRevision(expiresAt time.Time) {
	check.Revision = check.BaseRevision
	if !expiresAt.IsZero() {
		check.Revision += "." + strconv.FormatInt(expiresAt.UnixNano(), 10)
	} else {
		check.Revision += ".0"
	}
}

func (server *authServer) populateImageCheckResults(ctx context.Context, check *imageCheckView, job actions.Job) {
	now := time.Now().UTC()
	copies, expiresAt, err := server.actions.ReconciledCheckObservations(ctx, job, check.projectName, now)
	if err != nil {
		server.logger.WarnContext(ctx, "read shared image check results", "reason", scanFailureReason(err))
		check.Notice = "The check finished, but its results are temporarily unavailable."
		check.Revision = ""
		return
	}
	check.setReconciledResults(copies, job, expiresAt)
}

func (check *imageCheckView) setReconciledResults(copies []actions.ReconciledCheckCopy, job actions.Job, expiresAt time.Time) {
	var latestCheckedAt time.Time
	for _, copy := range copies {
		row := copy.Current.Observation
		latestCheckedAt = maxTime(latestCheckedAt, copy.Current.CheckedAt)
		status := imageCheckStatusLabel(row.Status)
		note := ""
		if !copy.RemovedAt.IsZero() {
			if row.Status != updates.Available && len(copy.Prior) == 0 {
				continue
			}
			status = "Stale - " + status
			note = "This container copy was absent from a later successful Docker snapshot. Its result is historical only."
		} else if copy.NotReverified {
			status = "Stale - " + status
			note = "This result was not reverified by the latest image check."
		}
		check.appendImageCheckResult(resultFromObservation(row), copy.Current.CheckedAt, status, note)
		for _, prior := range copy.Prior {
			latestCheckedAt = maxTime(latestCheckedAt, prior.CheckedAt)
			check.appendImageCheckResult(resultFromObservation(prior.Observation), prior.CheckedAt,
				"Stale - Published image differs", "A later check did not verify this configured image target.")
		}
	}
	if job.CompletedAt != nil {
		latestCheckedAt = maxTime(latestCheckedAt, *job.CompletedAt)
	}
	if !latestCheckedAt.IsZero() {
		check.CheckedAt = latestCheckedAt.Format("Jan 2, 2006 15:04:05 UTC")
	}
	check.setExpiryRevision(expiresAt)
	switch job.State {
	case actions.Succeeded:
		check.Notice = "The latest shared image check completed. Results are a snapshot, not download-readiness evidence."
	case actions.Failed:
		check.Notice = "The check did not complete. Results below retain prior evidence as stale where applicable; retry to check all services."
	case actions.Unknown:
		check.Notice = "The check outcome is unknown. Its retained observations may be incomplete."
	case actions.Canceled:
		check.Notice = "The check was canceled before it completed."
	}
}

func resultFromObservation(row actions.CheckObservation) updates.Result {
	result := updates.Result{
		Service: row.Service, ContainerID: row.ContainerID, ObservedImage: row.ObservedImage,
		RegistryImage: row.RegistryImage, Platform: row.Platform, Status: row.Status,
	}
	switch row.Problem {
	case "platform_uncertain":
		result.Problem = updates.ErrPlatformUncertain
	case "registry_unavailable":
		result.Problem = updates.ErrRegistryUnavailable
	case "unsupported":
		result.Problem = errors.New("unsupported image target")
	case "unverified":
		result.Problem = errors.New("image metadata could not be verified")
	}
	return result
}

func maxTime(current, next time.Time) time.Time {
	if next.After(current) {
		return next
	}
	return current
}

func unchangedImageCheckRevision(request *http.Request, check *imageCheckView) bool {
	return unchangedImageCheckRevisionAt(request, check, time.Now())
}

func unchangedImageCheckRevisionAt(request *http.Request, check *imageCheckView, now time.Time) bool {
	revision := request.URL.Query().Get("revision")
	base, expiry, found := strings.Cut(revision, ".")
	if !found || revision == "" {
		return false
	}
	current := check.BaseRevision
	if current == "" {
		current = check.Revision
	}
	if base != current {
		return false
	}
	expiresAt, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil {
		return false
	}
	return expiresAt == 0 || now.Before(time.Unix(0, expiresAt))
}

func (server *authServer) checkProjectUpdates(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid image check form.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	settings, err := server.discovery.Settings(ctx)
	if err != nil {
		server.logger.WarnContext(ctx, "read image check discovery settings", "reason", scanFailureReason(err))
		http.Error(w, "Unable to read discovery settings.", http.StatusServiceUnavailable)
		return
	}
	projects, err := server.discovery.Projects(ctx)
	if err != nil {
		server.logger.WarnContext(ctx, "read image check projects", "reason", scanFailureReason(err))
		http.Error(w, "Unable to read discovered projects.", http.StatusServiceUnavailable)
		return
	}
	var selected *projectView
	for _, project := range projects {
		if project.Path == r.FormValue("path") {
			selected = &projectView{Project: project}
			break
		}
	}
	if selected == nil {
		http.Error(w, "Project is not registered. Scan the current discovery root.", http.StatusNotFound)
		return
	}
	check := newImageCheckView(*selected, settings, nosurf.Token(r), server.docker != nil)
	if check.Disabled {
		http.Error(w, check.Reason, http.StatusConflict)
		return
	}
	if server.actions == nil || server.scheduler == nil {
		http.Error(w, "The shared image-check queue is unavailable.", http.StatusServiceUnavailable)
		return
	}
	user, authenticated, err := server.manager.CurrentUser(ctx)
	if err != nil {
		server.logger.WarnContext(ctx, "read manual image check actor", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
		return
	}
	if !authenticated {
		http.Error(w, "Sign in before checking published images.", http.StatusUnauthorized)
		return
	}
	engineID, err := server.currentUpdateEngineID(ctx)
	if err != nil {
		server.logger.WarnContext(ctx, "read Docker identity for manual image check", "reason", scanFailureReason(err))
		http.Error(w, "Docker identity could not be verified. No check was queued; retry after checking Docker.", http.StatusServiceUnavailable)
		return
	}
	admission, err := server.actions.EnqueueManualCheck(ctx, user.ID, user.AuthVersion, selected.Path, engineID)
	duplicate := errors.Is(err, actions.ErrCheckAlreadyRunning)
	if err != nil && !duplicate {
		server.logger.WarnContext(ctx, "admit manual image check", "reason", scanFailureReason(err))
		switch {
		case errors.Is(err, actions.ErrCheckProjectUnavailable):
			http.Error(w, "This project is no longer available in the current discovery root.", http.StatusConflict)
		case errors.Is(err, actions.ErrQueueFull):
			http.Error(w, "The shared action queue is full. No image check was queued.", http.StatusConflict)
		case errors.Is(err, actions.ErrCheckObservationBudget):
			http.Error(w, "Protected history or queued checks fill image-check storage. No check was queued.", http.StatusConflict)
		case errors.Is(err, actions.ErrActorUnavailable):
			http.Error(w, "Your account or session changed. Sign in again before checking.", http.StatusUnauthorized)
		default:
			http.Error(w, "The image check could not be queued. No check was accepted.", http.StatusServiceUnavailable)
		}
		return
	}
	if !duplicate {
		server.scheduler.Notify()
	}
	check = server.imageCheckViewWithEngine(ctx, *selected, settings, nosurf.Token(r), engineID)
	check.WarnQueue = admission.WarnPending
	if duplicate {
		check.Notice = "A regular image check is already running. This request was not duplicated."
	}
	if r.Header.Get("HX-Request") == "true" {
		server.renderFragment(w, "image-check", check)
		return
	}
	query := r.URL.Query()
	query.Set("details", selected.Path)
	r.URL.RawQuery = query.Encode()
	server.workspaceContent(w, r, "projects", check)
}

func (server *authServer) imageCheckViewWithEngine(ctx context.Context, project projectView, settings discovery.Settings, token, engineID string) *imageCheckView {
	check, job, found, err := server.imageCheckSnapshot(ctx, project, settings, token, engineID, nil)
	if err != nil {
		server.logger.WarnContext(ctx, "read shared image check status", "reason", scanFailureReason(err))
		check.Notice = "Shared check status is temporarily unavailable."
		check.Disabled = true
		return check
	}
	if found && !check.Polling {
		server.populateImageCheckResults(ctx, check, job)
	}
	return check
}

func (server *authServer) imageCheckStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	path := r.URL.Query().Get("path")
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		http.Error(w, "A clean absolute project path is required.", http.StatusBadRequest)
		return
	}
	settings, err := server.discovery.Settings(ctx)
	if err != nil {
		server.logger.WarnContext(ctx, "read image check status settings", "reason", scanFailureReason(err))
		http.Error(w, "Image check status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	project, found, err := server.discovery.Project(ctx, path)
	if err != nil {
		server.logger.WarnContext(ctx, "read image check status projects", "reason", scanFailureReason(err))
		http.Error(w, "Image check status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	if !found {
		project.Path = path
	}
	engineID, engineErr := server.currentUpdateEngineID(ctx)
	check, job, hasJob, err := server.imageCheckSnapshot(ctx, projectView{Project: project}, settings, nosurf.Token(r), engineID, engineErr)
	if err != nil {
		server.logger.WarnContext(ctx, "read shared image check status", "reason", scanFailureReason(err))
		http.Error(w, "Image check status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	if unchangedImageCheckRevision(r, check) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if hasJob && !check.Polling {
		server.populateImageCheckResults(ctx, check, job)
	}
	server.renderFragment(w, "image-check", check)
}
