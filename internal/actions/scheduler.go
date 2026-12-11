package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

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

type CheckEvidence struct {
	Results   []updates.Result
	Inventory *updates.CheckInventory
}

// CheckExecutor returns observed per-copy evidence; errors must be safe for logs.
type CheckExecutor func(context.Context, Job, *types.Project) (State, *CheckEvidence, error)

// Scheduler is a single-use execution owner started by the application when Docker is configured.
type Scheduler struct {
	store   *Store
	execute Executor
	check   CheckExecutor
	update  UpdateExecutor
	output  *OutputStore
	logger  *slog.Logger
	wake    chan struct{}
	failed  chan struct{}

	mu              sync.Mutex
	started         bool
	stopped         bool
	paused          bool
	failure         error
	failureSignaled bool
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

// ConfigureOutputStore enables best-effort progress capture before Run.
func (s *Scheduler) ConfigureOutputStore(output *OutputStore) error {
	if output == nil {
		return errors.New("action output store is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return ErrSchedulerStarted
	}
	s.output = output
	return nil
}

func NewScheduler(store *Store, execute Executor, check CheckExecutor, logger *slog.Logger) (*Scheduler, error) {
	if store == nil || execute == nil || check == nil || logger == nil {
		return nil, errors.New("action scheduler requires a store, executors and logger")
	}
	return &Scheduler{store: store, execute: execute, check: check, logger: logger, wake: make(chan struct{}, 1), failed: make(chan struct{})}, nil
}

// Failed closes as soon as a coordination failure prevents further execution.
func (s *Scheduler) Failed() <-chan struct{} { return s.failed }

func (s *Scheduler) Failure() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failure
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
	if !s.failureSignaled {
		close(s.failed)
		s.failureSignaled = true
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
	checkContext *CheckExecutionContext
	check        bool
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
	var finalizers sync.WaitGroup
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
				executionCtx := executionContext
				var progress *ProgressProcessor
				if s.output != nil && job.Action != Check {
					if err := s.output.Start(executionContext, job); err != nil {
						s.logger.Warn("action output recording unavailable", "job_id", job.ID, "error", err)
					} else {
						var err error
						progress, err = NewProgressProcessor(executionContext, s.output, job.ID)
						if err == nil {
							executionCtx, err = progress.Context(executionContext)
						}
						if err != nil {
							if progress != nil {
								progress.Close()
								finalizers.Add(1)
								go func(p *ProgressProcessor) {
									defer finalizers.Done()
									if waitErr := p.Wait(context.Background()); waitErr != nil {
										s.logger.Warn("action output recording incomplete", "job_id", job.ID, "error", waitErr)
									}
								}(progress)
							}
							if markErr := s.output.MarkUnavailable(executionContext, job.ID); markErr != nil {
								err = errors.Join(err, markErr)
							}
							s.logger.Warn("action output recording unavailable", "job_id", job.ID, "error", err)
							progress = nil
						}
					}
				}
				result := s.executeClaimed(executionCtx, job, project)
				if progress != nil {
					if err := progress.Finish(time.Now().UTC()); err != nil {
						s.logger.Warn("action output finalization unavailable", "job_id", job.ID, "error", err)
						progress.Close()
					}
					finalizers.Add(1)
					go func() {
						defer finalizers.Done()
						if err := progress.Wait(context.Background()); err != nil {
							s.logger.Warn("action output recording incomplete", "job_id", job.ID, "error", err)
						}
					}()
				}
				results <- result
			}()
		}
		if stopping && active == 0 {
			finalizers.Wait()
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
			var finishErr error
			if result.check {
				finishErr = s.store.FinishCheck(executionContext, result.id, result.outcome, result.reason, result.observations, result.checkContext)
			} else {
				finishErr = s.store.finish(executionContext, result.id, result.outcome, result.reason, result.observations, result.preparation)
			}
			if finishErr != nil {
				s.halt(fmt.Errorf("persist action %s outcome: %w", result.id, finishErr))
				stopping = true
			} else if result.check {
				s.logger.Info("image check outcome recorded", "job_id", result.id)
			} else {
				s.logger.Info("action outcome recorded", "job_id", result.id, "outcome", result.outcome)
			}
		}

	}
}

func (s *Scheduler) executeClaimed(ctx context.Context, job Job, project *types.Project) executionResult {
	if job.Action == Check {
		var execution CheckExecutionContext
		var err error
		project, execution, err = s.store.ResolveRunningCheckContext(ctx, job.ID)
		if err != nil {
			if errors.Is(err, ErrCheckInputsUnavailable) || errors.Is(err, ErrCheckContextChanged) ||
				errors.Is(err, ErrCheckProjectUnavailable) {
				var reason FailureReason
				if errors.Is(err, ErrCheckInputsUnavailable) {
					reason = CheckInputsUnavailable
				}
				return executionResult{id: job.ID, outcome: Failed, reason: reason, err: errors.New("image check inputs or context changed; check could not start"), check: true}
			}
			return executionResult{id: job.ID, err: errors.New("could not verify reserved image check context"), coordination: true, check: true}
		}
		outcome, evidence, err := s.check(ctx, job, project)
		if (outcome != Succeeded && outcome != Failed) || (outcome == Succeeded && err != nil) {
			return executionResult{id: job.ID, outcome: Unknown, err: errors.New("image check did not report a consistent observed outcome"), checkContext: &execution, check: true}
		}
		_, latestExecution, verifyErr := s.store.ResolveRunningCheckContext(ctx, job.ID)
		if verifyErr != nil || latestExecution != execution {
			if errors.Is(verifyErr, ErrCheckInputsUnavailable) || errors.Is(verifyErr, ErrCheckContextChanged) ||
				errors.Is(verifyErr, ErrCheckProjectUnavailable) || verifyErr == nil {
				return executionResult{
					id: job.ID, outcome: Failed,
					err:          errors.New("image check context changed before its results could be recorded"),
					checkContext: &execution,
					check:        true,
				}
			}
			return executionResult{id: job.ID, err: errors.New("could not verify image check context after execution"), coordination: true, check: true}
		}
		var rows []updates.Result
		var inventory *updates.CheckInventory
		if evidence != nil {
			rows, inventory = evidence.Results, evidence.Inventory
		}
		observations, encodeErr := makeCheckObservationRecord(project, rows, inventory)
		if errors.Is(encodeErr, errCheckObservationsTooLarge) {
			return executionResult{id: job.ID, outcome: Failed, err: encodeErr, checkContext: &execution, check: true}
		}
		if encodeErr != nil {
			return executionResult{id: job.ID, err: errors.New("could not record image check observations"), coordination: true, check: true}
		}
		return executionResult{id: job.ID, outcome: outcome, observations: observations, err: err, checkContext: &execution, check: true}
	}
	if job.Action == Update && s.update != nil {
		outcome, report, err := s.update(ctx, job, project)
		validOutcome := outcome == Succeeded || outcome == Partial || outcome == Failed || outcome == Unknown
		if !validOutcome || outcome == Partial && err != nil || outcome == Succeeded && err != nil ||
			outcome == Unknown && err == nil {
			outcome = Unknown
			err = ErrUpdateOutcomeUncertain
		}
		payload, encodeErr := makeUpdatePreparationResult(report, err)
		if encodeErr != nil {
			return executionResult{id: job.ID, err: errors.New("could not record update preparation result"), coordination: true}
		}
		return executionResult{id: job.ID, outcome: outcome, preparation: payload, err: err}
	}
	outcome, err := s.execute(ctx, job, project)
	if (outcome != Succeeded && outcome != Failed && outcome != Unknown) ||
		(outcome == Succeeded && err != nil) {
		outcome = Unknown
		err = errors.Join(err, errors.New("executor did not report a consistent observed outcome"))
	}
	return executionResult{id: job.ID, outcome: outcome, err: err}
}
