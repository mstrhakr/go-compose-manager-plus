package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

var (
	ErrSchedulerStarted     = errors.New("action scheduler has already been started")
	ErrSchedulerStopped     = errors.New("action scheduler has stopped")
	ErrSchedulerUnavailable = errors.New("action scheduler halted after a coordination failure")
	errSchedulerPaused      = errors.New("action scheduler is paused")
)

// Executor must report an observed outcome, using Unknown when it cannot
// establish termination. Mutations receive their saved model.
// Returned errors must be safe for application logs.
type Executor func(context.Context, Job, *types.Project) (State, error)

// CheckExecutor returns observed per-copy results; errors must be safe for logs.
type CheckExecutor func(context.Context, Job, *types.Project) (State, []updates.Result, error)

// Scheduler is a single-use, internal execution owner. Application startup is unwired.
type Scheduler struct {
	store   *Store
	execute Executor
	check   CheckExecutor
	update  UpdateExecutor
	logger  *slog.Logger
	wake    chan struct{}

	mu      sync.Mutex
	started bool
	stopped bool
	paused  bool
	failure error
}

// ConfigureUpdatePreparation enables the preparation-only executor before Run.
func (s *Scheduler) ConfigureUpdatePreparation(docker UpdateRuntime) error {
	if docker == nil {
		return errors.New("update preparation requires a runtime")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return ErrSchedulerStarted
	}
	s.update = PreparationOnlyUpdateExecutor(docker)
	return nil
}

// ConfigureUpdateExecution enables the guarded SDK application executor before Run.
func (s *Scheduler) ConfigureUpdateExecution(docker UpdateRuntime, applier UpdateApplier) error {
	if docker == nil || applier == nil {
		return errors.New("update execution requires preparation and application runtimes")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return ErrSchedulerStarted
	}
	s.update = ComposeUpdateExecutor(docker, applier)
	return nil
}

func NewScheduler(store *Store, execute Executor, check CheckExecutor, logger *slog.Logger) (*Scheduler, error) {
	if store == nil || execute == nil || check == nil || logger == nil {
		return nil, errors.New("action scheduler requires a store, executors and logger")
	}
	return &Scheduler{store: store, execute: execute, check: check, logger: logger, wake: make(chan struct{}, 1)}, nil
}

// Notify must follow committed queue or eligibility changes, including admission,
// membership, settings and domain resume through any handle. Wakes coalesce
// without idle database polls.
func (s *Scheduler) Notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Pause stops new reservations without canceling already-reserved work.
// This runtime control does not select a persisted startup queue policy.
func (s *Scheduler) Pause() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return ErrSchedulerStopped
	}
	s.paused = true
	return nil
}

func (s *Scheduler) Resume() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	if s.stopped {
		return ErrSchedulerStopped
	}
	s.paused = false
	s.Notify()
	return nil
}

func (s *Scheduler) next(ctx context.Context) (Job, *types.Project, []QueueNotice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return Job{}, nil, nil, s.failure
	}
	if s.paused {
		return Job{}, nil, nil, errSchedulerPaused
	}
	job, project, blocked, err := s.store.ClaimNext(ctx)
	if err != nil && !errors.Is(err, ErrNoEligibleJob) && !errors.Is(err, ctx.Err()) {
		s.failure = errors.Join(ErrSchedulerUnavailable, err)
	}
	return job, project, blocked, err
}

func (s *Scheduler) halt(err error) {
	s.mu.Lock()
	if s.failure == nil {
		s.failure = errors.Join(ErrSchedulerUnavailable, err)
	}
	s.mu.Unlock()
	s.logger.Error("action scheduling halted; no new work will start", "error", err)
}

type executionResult struct {
	id           string
	outcome      State
	err          error
	reason       FailureReason
	observations *checkObservationRecord
	preparation  []byte
	coordination bool
}

// Run must use a server-owned context, never a request/viewer context. Cancellation
// stops reservations and drains running work without canceling or retrying it.
// A coordination failure latches the scheduler closed even if storage recovers.
func (s *Scheduler) Run(ctx context.Context) (runErr error) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return ErrSchedulerStarted
	}
	s.started = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.stopped = true
		s.mu.Unlock()
	}()

	executionContext := context.WithoutCancel(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	owner, err := acquireSchedulerOwnership(executionContext, s.store.ownerPath)
	if err != nil {
		s.halt(err)
		return errors.Join(ErrSchedulerUnavailable, err)
	}
	defer func() {
		if err := owner.close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("release action scheduler ownership: %w", err))
		}
	}()
	if _, err := s.store.RecoverInterrupted(executionContext); err != nil {
		s.halt(err)
		return errors.Join(ErrSchedulerUnavailable, err)
	}

	results := make(chan executionResult, 16)
	done := ctx.Done()
	stopping := false
	active := 0
	blockedIDs := make(map[string]bool)
	for {
		if ctx.Err() != nil {
			stopping = true
			done = nil
		}
		for !stopping {
			job, project, blocked, err := s.next(ctx)
			if !errors.Is(err, errSchedulerPaused) {
				current := make(map[string]bool, len(blocked))
				for _, item := range blocked {
					if item.State == Failed {
						s.logger.Error("image check failed before execution", "job_id", item.ID, "error", item.Reason)
						continue
					}
					current[item.ID] = true
					if !blockedIDs[item.ID] {
						s.logger.Warn("pending action blocked", "job_id", item.ID, "error", item.Reason)
					}
				}
				blockedIDs = current
			}
			if errors.Is(err, ErrNoEligibleJob) || errors.Is(err, errSchedulerPaused) {
				break
			}
			if err != nil {
				if !errors.Is(err, ctx.Err()) {
					s.halt(err)
				}
				stopping = true
				break
			}
			active++
			go func() {
				if job.Action == Check {
					var err error
					project, err = s.store.ResolveRunningCheck(executionContext, job.ID)
					if err != nil {
						if errors.Is(err, ErrCheckInputsUnavailable) || errors.Is(err, ErrCheckContextChanged) ||
							errors.Is(err, ErrCheckProjectUnavailable) {
							var reason FailureReason
							if errors.Is(err, ErrCheckInputsUnavailable) {
								reason = CheckInputsUnavailable
							}
							results <- executionResult{id: job.ID, outcome: Failed, reason: reason, err: errors.New("image check inputs or context changed; check could not start")}
						} else {
							results <- executionResult{id: job.ID, err: errors.New("could not verify reserved image check context"), coordination: true}
						}
						return
					}
					outcome, rows, err := s.check(executionContext, job, project)
					if (outcome != Succeeded && outcome != Failed) || (outcome == Succeeded && err != nil) {
						results <- executionResult{id: job.ID, outcome: Unknown, err: errors.New("image check did not report a consistent observed outcome")}
						return
					}
					observations, encodeErr := makeCheckObservationRecord(project, rows)
					if encodeErr != nil {
						results <- executionResult{id: job.ID, err: errors.New("could not record image check observations"), coordination: true}
						return
					}
					results <- executionResult{id: job.ID, outcome: outcome, observations: observations, err: err}
					return
				}
				if job.Action == Update && s.update != nil {
					outcome, report, err := s.update(executionContext, job, project)
					validOutcome := outcome == Succeeded || outcome == Partial || outcome == Failed || outcome == Unknown
					if !validOutcome || outcome == Partial && err != nil || outcome == Succeeded && err != nil ||
						outcome == Unknown && err == nil {
						outcome = Unknown
						err = ErrUpdateOutcomeUncertain
					}
					payload, encodeErr := makeUpdatePreparationResult(report, err)
					if encodeErr != nil {
						results <- executionResult{id: job.ID, err: errors.New("could not record update preparation result"), coordination: true}
						return
					}
					results <- executionResult{id: job.ID, outcome: outcome, preparation: payload, err: err}
					return
				}
				outcome, err := s.execute(executionContext, job, project)
				if (outcome != Succeeded && outcome != Failed && outcome != Unknown) ||
					(outcome == Succeeded && err != nil) {
					outcome = Unknown
					err = errors.Join(err, errors.New("executor did not report a consistent observed outcome"))
				}
				results <- executionResult{id: job.ID, outcome: outcome, err: err}
			}()
		}
		if stopping && active == 0 {
			s.mu.Lock()
			failure := s.failure
			s.mu.Unlock()
			if failure != nil {
				return failure
			}
			return ctx.Err()
		}
		select {
		case <-done:
			stopping = true
			done = nil
		case <-s.wake:
		case result := <-results:
			active--
			if result.coordination {
				s.halt(result.err)
				stopping = true
				continue
			}
			if result.err != nil {
				s.logger.Error("action executor reported an error", "job_id", result.id, "outcome", result.outcome, "error", result.err)
			}
			if err := s.store.finish(executionContext, result.id, result.outcome, result.reason, result.observations, result.preparation); err != nil {
				s.halt(fmt.Errorf("persist action %s outcome: %w", result.id, err))
				stopping = true
			} else {
				s.logger.Info("action outcome recorded", "job_id", result.id, "outcome", result.outcome)
			}
		}
	}
}
