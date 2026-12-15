package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

type scanFailure struct {
	stage   string
	message string
	cause   error
}

func (failure *scanFailure) Error() string { return failure.message }
func (failure *scanFailure) Unwrap() error { return failure.cause }

func scanFailureReason(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "not_found"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "other"
	}
}

func (server *authServer) discoveryMessage(w http.ResponseWriter, r *http.Request, key, message string) {
	server.manager.SessionManager().Put(r.Context(), key, message)
	destination := "/"
	if target := r.FormValue("return_to"); target == "/projects" || target == "/containers" || target == "/settings/projects" {
		destination = target
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func (server *authServer) projectSettingsPage(w http.ResponseWriter, r *http.Request) {
	settings, err := server.discovery.Settings(r.Context())
	if err != nil {
		server.logger.ErrorContext(r.Context(), "read project settings", "reason", scanFailureReason(err))
		http.Error(w, "Unable to read discovery settings", http.StatusInternalServerError)
		return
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
	server.render(w, pageData{
		Title: "Project settings", View: "settings", SettingsCategory: "projects",
		Username: user.Username, Initial: initial, CSRFToken: nosurf.Token(r),
		Root: settings.Root, Error: server.manager.SessionManager().PopString(r.Context(), "discovery_error"),
		Notice: server.manager.SessionManager().PopString(r.Context(), "discovery_notice"),
	})
}

func (server *authServer) saveRoot(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid discovery form", http.StatusBadRequest)
		return
	}
	root := r.FormValue("root")
	err := server.mutationGate.ChangeRoot(func() (bool, error) {
		current, err := server.discovery.Settings(r.Context())
		if err != nil {
			return false, err
		}
		if err := server.discovery.SetRoot(r.Context(), root); err != nil {
			return false, err
		}
		return current.Root != filepath.Clean(root), nil
	})
	if err != nil {
		message := "Unable to save discovery root due to a storage error."
		if errors.Is(err, discovery.ErrInvalidRoot) {
			message = "Enter an absolute application-visible discovery root."
		}
		server.discoveryMessage(w, r, "discovery_error", message)
		return
	}
	if server.scheduler != nil {
		server.scheduler.Notify()
	}
	server.discoveryMessage(w, r, "discovery_notice", "Discovery root saved. Request a scan to find projects.")
}

func (server *authServer) runScan(r *http.Request) (discovery.Settings, discovery.ScanResult, error) {
	settings, err := server.discovery.Settings(r.Context())
	if err != nil {
		return discovery.Settings{}, discovery.ScanResult{}, &scanFailure{stage: "read_settings", message: "Unable to read discovery settings.", cause: err}
	}
	if settings.Root == "" {
		return discovery.Settings{}, discovery.ScanResult{}, &scanFailure{stage: "configuration", message: "save a discovery root before scanning"}
	}
	result, err := discovery.Scan(r.Context(), settings.Root)
	if err != nil {
		return discovery.Settings{}, discovery.ScanResult{}, &scanFailure{stage: "scan_filesystem", message: "unable to scan the discovery root; check its path and permissions", cause: err}
	}
	if err := server.discovery.ApplyScan(r.Context(), settings, result.Projects); err != nil {
		return discovery.Settings{}, discovery.ScanResult{}, &scanFailure{stage: "save_results", message: err.Error(), cause: err}
	}
	if server.scheduler != nil {
		server.scheduler.Notify()
	}
	settings.Revision++
	return settings, result, nil
}

func (server *authServer) scanProjects(w http.ResponseWriter, r *http.Request) {
	_, result, err := server.runScan(r)
	if err != nil {
		var failure *scanFailure
		if errors.As(err, &failure) {
			server.logger.WarnContext(r.Context(), "discovery scan failed", "stage", failure.stage, "reason", scanFailureReason(failure.cause))
		}
		server.discoveryMessage(w, r, "discovery_error", err.Error())
		return
	}
	message := fmt.Sprintf("Scan complete: %d project(s) found.", len(result.Projects))
	if len(result.SkippedSymlink) > 0 {
		message += " Skipped symlinks: " + strings.Join(result.SkippedSymlink, ", ") + "."
	}
	server.discoveryMessage(w, r, "discovery_notice", message)
}

func (server *authServer) activateProject(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid activation form", http.StatusBadRequest)
		return
	}
	settings, err := server.discovery.Settings(r.Context())
	path := r.FormValue("path")
	if err == nil {
		err = discovery.ValidateProject(r.Context(), settings.Root, path)
	}
	if err == nil {
		err = server.discovery.Activate(r.Context(), settings, path)
	}
	if err != nil {
		if r.Header.Get("HX-Request") == "true" {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		server.discoveryMessage(w, r, "discovery_error", err.Error())
		return
	}
	if server.scheduler != nil {
		server.scheduler.Notify()
	}
	if r.Header.Get("HX-Request") == "true" {
		server.manager.SessionManager().Put(r.Context(), "discovery_notice", "Project activated. No Compose operation was performed.")
		query := url.Values{"_content": {"1"}, "details": {path}}
		if previous, parseErr := url.ParseRequestURI(r.FormValue("inventory_context")); parseErr == nil && previous.Path == "/projects" && previous.Host == "" {
			for _, name := range []string{"q", "sort", "state", "group", "project"} {
				query[name] = previous.Query()[name]
			}
		}
		switch tab := r.FormValue("tab"); tab {
		case "overview", "configuration", "updates":
			query.Set("tab", tab)
		}
		request := r.Clone(r.Context())
		request.URL.RawQuery = query.Encode()
		server.workspaceContent(w, request, "projects", nil)
		return
	}
	server.discoveryMessage(w, r, "discovery_notice", "Project activated. No Compose operation was performed.")
}
