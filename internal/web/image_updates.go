package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

type imageCheckView struct {
	Path      string
	CSRFToken string
	Disabled  bool
	Reason    string
	CheckedAt string
	Notice    string
	Sections  []resourceDetailSection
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
	check.CheckedAt = time.Now().UTC().Format("Jan 2, 2006 15:04:05 UTC")
	if err != nil {
		check.Notice = "The check did not complete. Results below are partial; retry to check all services."
	}
	for _, result := range results {
		status := "Inconclusive"
		switch result.Status {
		case updates.Current:
			status = "Current"
		case updates.Available:
			status = "Published image differs"
		case updates.Unsupported:
			status = "Unsupported"
		}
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
		check.Sections = append(check.Sections, section)
	}
}

func (server *authServer) checkProjectUpdates(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid image check form.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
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
	project, err := discovery.ResolveActionProject(ctx, settings.Root, selected.Path)
	if err != nil {
		server.logger.WarnContext(ctx, "resolve image check project", "reason", scanFailureReason(err))
		http.Error(w, "Project inputs are unavailable or invalid. Scan again before checking.", http.StatusConflict)
		return
	}
	results, checkErr := updates.Check(ctx, project, server.docker, server.registry)
	if checkErr != nil {
		server.logger.WarnContext(ctx, "published image check incomplete", "reason", scanFailureReason(checkErr))
		if len(results) == 0 {
			http.Error(w, "Image check could not be completed. Check Docker and registry connectivity, then retry.", http.StatusServiceUnavailable)
			return
		}
	}
	latest, err := server.discovery.Settings(ctx)
	if err != nil || latest != settings {
		server.logger.WarnContext(ctx, "image check discovery context changed", "reason", scanFailureReason(err))
		http.Error(w, "Discovery changed or could not be verified. Refresh projects and retry.", http.StatusConflict)
		return
	}
	check.setResults(results, checkErr)
	if r.Header.Get("HX-Request") == "true" {
		server.renderFragment(w, "image-check", check)
		return
	}
	query := r.URL.Query()
	query.Set("details", selected.Path)
	r.URL.RawQuery = query.Encode()
	server.workspaceContent(w, r, "projects", check)
}
