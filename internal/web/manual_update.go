package web

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/justinas/nosurf"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type manualUpdateView struct {
	Path           string
	CSRFToken      string
	Stage          string
	Reason         string
	Notice         string
	Error          bool
	ConfirmationID string
	Fingerprint    string
	Rebuild        bool
	Previous       string
	Current        string
	QueueState     string
	OutputHref     string
	WarnPending    bool
	Replacements   []manualUpdateReplacement
}

type manualUpdateReplacement struct {
	ID        string
	Action    string
	CreatedAt string
}

func newManualUpdateView(project projectView, settings discovery.Settings, token string, available, mutationsAllowed bool) *manualUpdateView {
	view := &manualUpdateView{Path: project.Path, CSRFToken: token, Stage: "ready"}
	switch {
	case project.Root != settings.Root:
		view.Reason = "Outside the current discovery root."
	case !project.Active:
		view.Reason = "Activate this stack before preparing an Update."
	case !project.Available || project.ResolutionError != "":
		view.Reason = "Scan again and resolve the project's Compose inputs before preparing an Update."
	case !available:
		view.Reason = "Docker actions are unavailable. Configure Docker and refresh project details."
	case !mutationsAllowed:
		view.Reason = "Docker mutations are disabled until the manager's discovery-root host mapping is verified and the manager is restarted."
	}
	return view
}

func (server *authServer) prepareProjectUpdate(w http.ResponseWriter, r *http.Request) {
	if !parseManualUpdateForm(w, r) {
		return
	}
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read manual Update actor", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
		return
	}
	if !authenticated {
		http.Error(w, "Sign in before preparing an Update.", http.StatusUnauthorized)
		return
	}
	settings, err := server.discovery.Settings(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read manual Update discovery settings", "reason", scanFailureReason(err))
		http.Error(w, "Unable to read project settings.", http.StatusServiceUnavailable)
		return
	}
	projects, err := server.discovery.Projects(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read manual Update projects", "reason", scanFailureReason(err))
		http.Error(w, "Unable to read registered projects.", http.StatusServiceUnavailable)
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
	mutationsAllowed, _ := server.mutationGate.Status()
	view := newManualUpdateView(*selected, settings, nosurf.Token(r),
		server.docker != nil && server.actions != nil && server.scheduler != nil, mutationsAllowed)
	if view.Reason != "" {
		server.renderFragment(w, "manual-update", view)
		return
	}
	engineID, err := server.currentUpdateEngineID(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read Docker identity for manual Update", "reason", scanFailureReason(err))
		view.Notice = "Docker identity could not be verified. No Update was prepared; check Docker and retry."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	confirmation, err := server.actions.Prepare(r.Context(), actions.Request{
		UserID: user.ID, AuthVersion: user.AuthVersion, Path: selected.Path,
		EngineID: engineID, Action: actions.Update,
	})
	if err != nil {
		server.logger.WarnContext(r.Context(), "prepare manual Update", "reason", scanFailureReason(err))
		view.Notice = manualUpdateErrorMessage(err)
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	if err := server.actions.SaveConfirmation(r.Context(), confirmation); err != nil {
		server.logger.WarnContext(r.Context(), "save manual Update confirmation", "reason", scanFailureReason(err))
		view.Notice = manualUpdateErrorMessage(err)
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	server.renderFragment(w, "manual-update", manualConfirmationView(confirmation, nosurf.Token(r), "confirm"))
}

func (server *authServer) confirmProjectUpdate(w http.ResponseWriter, r *http.Request) {
	if !parseManualUpdateForm(w, r) {
		return
	}
	id := r.FormValue("confirmation_id")
	if !validManualUpdateID(id) {
		http.Error(w, "A valid Update confirmation is required.", http.StatusBadRequest)
		return
	}
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read manual Update actor", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
		return
	}
	if !authenticated {
		http.Error(w, "Sign in before confirming an Update.", http.StatusUnauthorized)
		return
	}
	if job, found, err := server.admittedManualUpdate(r.Context(), id, user.ID); err != nil {
		server.logger.WarnContext(r.Context(), "read accepted manual Update retry", "reason", scanFailureReason(err))
		http.Error(w, "Update status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	} else if found {
		server.renderAcceptedManualUpdate(w, r, job, false)
		if job.State == actions.Pending && server.scheduler != nil {
			server.scheduler.Notify()
		}
		return
	}
	confirmation, err := server.actions.LoadConfirmation(r.Context(), id, user.ID, user.AuthVersion)
	if err != nil {
		view := &manualUpdateView{
			Path: r.FormValue("path"), CSRFToken: nosurf.Token(r), Stage: "error",
			Notice: manualUpdateErrorMessage(err), Error: true,
		}
		server.renderFragment(w, "manual-update", view)
		return
	}
	if r.FormValue("fingerprint") != confirmation.Fingerprint() {
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = "This confirmation changed in another request. Cancel it and prepare the Update again before continuing."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	if server.scheduler == nil {
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = "The action scheduler is unavailable. The Update was not queued; retry or cancel this preparation."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	mutationsAllowed, warning := server.mutationGate.Status()
	if !mutationsAllowed {
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = warning
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	engineID, err := server.currentUpdateEngineID(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "verify Docker identity for manual Update", "reason", scanFailureReason(err))
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = "Docker identity could not be verified. The Update was not queued; retry or cancel this preparation."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	if engineID != confirmation.EngineID() {
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = "The Docker engine changed after preparation. Cancel this confirmation and prepare the Update again."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	replaceID := r.FormValue("replace_id")
	if replaceID != "" && !validManualUpdateID(replaceID) {
		http.Error(w, "A valid pending action must be selected for replacement.", http.StatusBadRequest)
		return
	}
	var admission actions.Admission
	err = server.mutationGate.WithMutation("", nil, func(string, []runtime.ContainerMount) error {
		var confirmErr error
		admission, confirmErr = server.actions.Confirm(r.Context(), confirmation, replaceID)
		return confirmErr
	})
	if err != nil {
		var changed *actions.ConfigurationChangedError
		if errors.As(err, &changed) {
			view := manualConfirmationView(changed.Confirmation, nosurf.Token(r), "reconfirm")
			view.Previous, view.Current, err = configurationDiff(confirmation, changed.Confirmation)
			if err != nil {
				server.logger.WarnContext(r.Context(), "build Update configuration diff", "reason", "configuration comparison failed")
				view.Notice = "The changed configuration could not be compared. Cancel this preparation and start again."
				view.Stage = "error"
				view.Error = true
			} else {
				view.Notice = "The resolved configuration changed. Review the comparison and confirm the updated version."
			}
			server.renderFragment(w, "manual-update", view)
			return
		}
		if errors.Is(err, actions.ErrPendingLimit) {
			server.renderManualUpdateReplacement(w, r, confirmation)
			return
		}
		server.logger.WarnContext(r.Context(), "confirm manual Update", "reason", scanFailureReason(err))
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = manualUpdateErrorMessage(err)
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	if admission.Job.ID != confirmation.ID() || admission.Job.Path != confirmation.ProjectPath() ||
		admission.Job.UserID != user.ID || admission.Job.Action != actions.Update {
		server.logger.ErrorContext(r.Context(), "manual Update admission returned inconsistent job identity")
		http.Error(w, "Update status could not be verified.", http.StatusInternalServerError)
		return
	}
	server.scheduler.Notify()
	server.renderAcceptedManualUpdate(w, r, admission.Job, admission.WarnPending)
}

func (server *authServer) renderManualUpdateReplacement(w http.ResponseWriter, r *http.Request, confirmation *actions.Confirmation) {
	pending, err := server.actions.Pending(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read same-stack pending actions for Update replacement", "reason", scanFailureReason(err))
		view := manualConfirmationView(confirmation, nosurf.Token(r), "error")
		view.Notice = "Pending actions could not be listed. The existing action was not replaced; retry or cancel this preparation."
		view.Error = true
		server.renderFragment(w, "manual-update", view)
		return
	}
	view := manualConfirmationView(confirmation, nosurf.Token(r), "replace")
	for _, job := range pending {
		if job.Path != confirmation.ProjectPath() || job.UserID == "" || job.Action == actions.Check {
			continue
		}
		actionName := string(job.Action)
		if actionName != "" {
			actionName = strings.ToUpper(actionName[:1]) + actionName[1:]
		}
		view.Replacements = append(view.Replacements, manualUpdateReplacement{
			ID: job.ID, Action: actionName,
			CreatedAt: job.CreatedAt.UTC().Format("Jan 2, 2006 15:04 UTC"),
		})
	}
	if len(view.Replacements) == 0 {
		view.Stage = "confirm"
		view.Notice = "The pending action changed before replacement. Retry confirming this Update; no existing action was replaced."
	} else {
		view.Notice = "This stack's pending manual-action limit is full. Choose the pending action to replace; it remains unchanged until you confirm."
	}
	server.renderFragment(w, "manual-update", view)
}

func (server *authServer) cancelProjectUpdate(w http.ResponseWriter, r *http.Request) {
	if !parseManualUpdateForm(w, r) {
		return
	}
	if server.actions == nil {
		http.Error(w, "Update confirmations are temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	id := r.FormValue("confirmation_id")
	if !validManualUpdateID(id) {
		http.Error(w, "A valid Update confirmation is required.", http.StatusBadRequest)
		return
	}
	user, authenticated, err := server.manager.CurrentUser(r.Context())
	if err != nil {
		server.logger.WarnContext(r.Context(), "read manual Update actor", "reason", scanFailureReason(err))
		http.Error(w, "Unable to verify your account.", http.StatusServiceUnavailable)
		return
	}
	if !authenticated {
		http.Error(w, "Sign in before canceling an Update.", http.StatusUnauthorized)
		return
	}
	err = server.actions.CancelConfirmation(r.Context(), id, user.ID, user.AuthVersion)
	if err != nil && !errors.Is(err, actions.ErrConfirmationNotFound) {
		server.logger.WarnContext(r.Context(), "cancel manual Update confirmation", "reason", scanFailureReason(err))
		view := &manualUpdateView{
			CSRFToken: nosurf.Token(r), Stage: "error",
			ConfirmationID: id, Notice: manualUpdateErrorMessage(err), Error: true,
		}
		server.renderFragment(w, "manual-update", view)
		return
	}
	if job, found, jobErr := server.admittedManualUpdate(r.Context(), id, user.ID); jobErr != nil {
		server.logger.WarnContext(r.Context(), "check Update after cancellation race", "reason", scanFailureReason(jobErr))
		http.Error(w, "Update status is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	} else if found {
		server.renderAcceptedManualUpdate(w, r, job, false)
		return
	}
	notice := "Update preparation canceled. No action was queued."
	if errors.Is(err, actions.ErrConfirmationNotFound) {
		notice = "This confirmation is no longer active. No queued Update was found."
	}
	server.renderFragment(w, "manual-update", &manualUpdateView{
		Path: r.FormValue("path"), CSRFToken: nosurf.Token(r), Stage: "canceled",
		Notice: notice,
	})
}

func (server *authServer) currentUpdateEngineID(ctx context.Context) (string, error) {
	if server.docker == nil {
		return "", errors.New("Docker is not configured")
	}
	identityContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return server.docker.EngineID(identityContext)
}

func (server *authServer) admittedManualUpdate(ctx context.Context, id, userID string) (actions.Job, bool, error) {
	if server.actions == nil {
		return actions.Job{}, false, errors.New("action storage is unavailable")
	}
	job, err := server.actions.Job(ctx, id)
	if errors.Is(err, actions.ErrJobNotFound) {
		return actions.Job{}, false, nil
	}
	if err != nil {
		return actions.Job{}, false, err
	}
	if job.UserID != userID || job.Action != actions.Update {
		return actions.Job{}, false, nil
	}
	return job, true, nil
}

func (server *authServer) renderAcceptedManualUpdate(w http.ResponseWriter, r *http.Request, job actions.Job, warnPending bool) {
	notice := "The accepted Update is " + strings.ToLower(actionStateLabel(job.State)) + "."
	switch job.State {
	case actions.Pending:
		notice = "Accepted and queued. Queueing does not mean the Update has run or succeeded."
	case actions.Canceled:
		notice = "This accepted Update was canceled before it ran."
	case actions.Unknown:
		notice = "The Update outcome is unknown. Review the retained progress and result."
	}
	if warnPending {
		notice += " The global pending queue is approaching its limit."
	}
	server.renderFragment(w, "manual-update", &manualUpdateView{
		Path: job.Path, CSRFToken: nosurf.Token(r), Stage: "queued",
		ConfirmationID: job.ID, QueueState: actionStateLabel(job.State), Notice: notice,
		OutputHref:  actionOutputJobURL(job.Path, job.ID),
		WarnPending: warnPending,
	})
}

func manualConfirmationView(confirmation *actions.Confirmation, token, stage string) *manualUpdateView {
	return &manualUpdateView{
		Path: confirmation.ProjectPath(), CSRFToken: token, Stage: stage,
		ConfirmationID: confirmation.ID(), Fingerprint: confirmation.Fingerprint(), Rebuild: confirmation.Options().Rebuild,
	}
}

func parseManualUpdateForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid Update form.", http.StatusBadRequest)
		return false
	}
	return true
}

func validManualUpdateID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func manualUpdateErrorMessage(err error) string {
	switch {
	case errors.Is(err, actions.ErrActorUnavailable):
		return "Your account or session changed. Sign in again before preparing or confirming an Update."
	case errors.Is(err, actions.ErrProjectUnavailable):
		return "This stack is no longer active in the current discovery root. Refresh project details before retrying."
	case errors.Is(err, actions.ErrConfirmationExpired):
		return "This Update confirmation expired. Prepare a new confirmation to continue."
	case errors.Is(err, actions.ErrConfirmationNotFound):
		return "This Update confirmation is no longer available. Prepare a new confirmation to continue."
	case errors.Is(err, actions.ErrSnapshotTooLarge):
		return "The resolved Compose configuration exceeds the supported snapshot size. No Update was queued."
	case errors.Is(err, actions.ErrSnapshotBudget):
		return "Saved configuration storage is full. No Update was queued and existing work was not replaced."
	case errors.Is(err, actions.ErrQueueFull):
		return "The global pending action queue is full. No Update was queued."
	case errors.Is(err, actions.ErrReplacementUnavailable):
		return "The selected action is no longer pending. The existing work was not replaced; review the queue and retry."
	case errors.Is(err, actions.ErrAdmissionHistoryFull):
		return "Protected action history is full. No Update was queued and existing work was not replaced."
	case errors.Is(err, actions.ErrUpdateResultBudget):
		return "Update result storage is temporarily full. No Update was queued."
	case errors.Is(err, runtime.ErrDockerMutationsDisabled), errors.Is(err, runtime.ErrDockerPathUnverified):
		return "Docker mutations are disabled because the discovery-root host mapping could not be verified. No Update was queued."
	default:
		return "The Update could not be prepared or queued. No action was reported as accepted; refresh project details and retry."
	}
}
