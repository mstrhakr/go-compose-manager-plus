package actions

import (
	"errors"
	"fmt"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

const (
	MaxPending           = 1024
	PendingWarning       = 64
	MaxSnapshotBytes     = 1 << 20
	confirmationLifetime = time.Hour
	maxCanceledHistory   = 10000
)

type Action string

const (
	Up     Action = "up"
	Down   Action = "down"
	Update Action = "update"
	Check  Action = "check"
)

type Placement string

const (
	Top    Placement = "top"
	Bottom Placement = "bottom"
)

type State string

const (
	Pending   State = "pending"
	Running   State = "running"
	Succeeded State = "succeeded"
	Partial   State = "partial"
	Failed    State = "failed"
	Canceled  State = "canceled"
	Unknown   State = "unknown"
)

type FailureReason string

const CheckInputsUnavailable FailureReason = "check_inputs_unavailable"

var (
	ErrActorUnavailable           = errors.New("action requires a current administrator identity with setup complete")
	ErrProjectUnavailable         = errors.New("action requires an activated project in the current discovery root")
	ErrConfigurationChanged       = errors.New("resolved configuration changed; review and confirm again")
	ErrPendingLimit               = errors.New("pending action limit reached; choose a pending action to replace")
	ErrQueueFull                  = errors.New("global pending action queue is full")
	ErrReplacementUnavailable     = errors.New("replacement action is no longer pending for this folder")
	ErrSnapshotTooLarge           = errors.New("resolved configuration snapshot exceeds the per-snapshot limit")
	ErrSnapshotBudget             = errors.New("saved configuration snapshot budget is exhausted")
	ErrJobNotFound                = errors.New("action job was not found")
	ErrConfirmationNotFound       = errors.New("action confirmation was not found")
	ErrNoEligibleJob              = errors.New("no action job is eligible to start")
	ErrJobNotRunning              = errors.New("action job is not running")
	ErrPauseNotFound              = errors.New("action pause was not found")
	ErrUncertaintyNotAcknowledged = errors.New("resuming an uncertain action requires explicit acknowledgement")
	ErrConfirmationExpired        = errors.New("action confirmation expired; prepare and review a new confirmation")
	ErrAdmissionHistoryFull       = errors.New("protected canceled action history is full; wait for confirmation expiry")
	ErrCheckContextChanged        = errors.New("image check project or runtime identity changed; retry the check")
	ErrUpdateResultBudget         = errors.New("Update is waiting for result storage capacity")
)

type Options struct {
	ForceRecreate bool
	Wait          bool
	Rebuild       bool
}

type OptionOverrides struct {
	ForceRecreate *bool
	Wait          *bool
	Rebuild       *bool
}

type Settings struct {
	Workers             int
	Placement           Placement
	PendingLimit        int
	SnapshotBudgetBytes int64
	ForceStartWait      time.Duration
	Defaults            Options
}

type ProjectPolicy struct {
	Placement    *Placement
	PendingLimit *int
}

// Request identities must come from the authenticated caller and verified engine,
// not from untrusted form fields. No public action route exists yet.
type Request struct {
	UserID      string
	AuthVersion int64
	Path        string
	EngineID    string
	Action      Action
	Options     OptionOverrides
}

type Confirmation struct {
	id          string
	userID      string
	authVersion int64
	path        string
	root        string
	engineID    string
	action      Action
	options     Options
	fingerprint string
	payload     []byte
	projectName string
	expiresAt   time.Time
	stored      bool
}

func (c *Confirmation) checkExpiry(now time.Time) error {
	if !now.Before(c.expiresAt) {
		return ErrConfirmationExpired
	}
	return nil
}

func (c *Confirmation) String() string {
	return fmt.Sprintf("action confirmation (%s, %s)", c.action, c.fingerprint)
}

func (c *Confirmation) Fingerprint() string { return c.fingerprint }
func (c *Confirmation) ID() string          { return c.id }
func (c *Confirmation) Options() Options    { return c.options }
func (c *Confirmation) ProjectPath() string { return c.path }
func (c *Confirmation) EngineID() string    { return c.engineID }

// Configuration returns a fresh copy that may contain sensitive values.
func (c *Confirmation) Configuration() (*types.Project, error) {
	return discovery.UnmarshalConfiguration(c.payload)
}

type ConfigurationChangedError struct {
	Confirmation *Confirmation
}

func (e *ConfigurationChangedError) Error() string { return ErrConfigurationChanged.Error() }
func (e *ConfigurationChangedError) Unwrap() error { return ErrConfigurationChanged }

type Job struct {
	ID            string
	UserID        string
	Path          string
	Root          string
	EngineID      string
	ProjectName   string
	Action        Action
	Options       Options
	SnapshotID    string
	State         State
	Position      int64
	CreatedAt     time.Time
	CompletedAt   *time.Time
	FailureReason FailureReason
}

type QueueNotice struct {
	ID     string
	State  State
	Reason error
}

type Pause struct {
	JobID       string
	Path        string
	EngineID    string
	ProjectName string
	Reason      State
}

type Admission struct {
	Job          Job
	PendingCount int
	WarnPending  bool
}
