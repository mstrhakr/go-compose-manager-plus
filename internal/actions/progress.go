package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/docker/compose/v5/pkg/api"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

const (
	progressQueueSize     = 256
	progressFieldSize     = 4096
	progressResourceLimit = 4096
)

type progressWriter interface {
	WriteProgress(context.Context, string, string, []byte, bool) error
	WriteWorkProgress(context.Context, string, []byte, *WorkProgress, bool) error
	RecentWorkDurations(context.Context, string) ([]time.Duration, error)
	MarkUnavailable(context.Context, string) error
	Complete(context.Context, string, time.Time) error
}

type ProgressRecord struct {
	Kind       string        `json:"kind"`
	Operation  string        `json:"operation,omitempty"`
	Resource   *api.Resource `json:"resource,omitempty"`
	Work       *WorkProgress `json:"work,omitempty"`
	WorkSample bool          `json:"work_sample,omitempty"`
	Success    *bool         `json:"success,omitempty"`
	At         time.Time     `json:"at"`
	workID     uint64
}

// WorkProgress describes the known Update work without identifying images or
// exposing Compose configuration. Terminal job state remains authoritative.
type WorkProgress struct {
	Known         int       `json:"known"`
	Completed     int       `json:"completed"`
	Failed        int       `json:"failed"`
	Active        string    `json:"active,omitempty"`
	ActiveSince   time.Time `json:"active_since,omitempty"`
	LastFinished  string    `json:"last_finished,omitempty"`
	FinishedKnown *bool     `json:"finished_known,omitempty"`
	DurationNS    int64     `json:"duration_ns,omitempty"`
	Succeeded     bool      `json:"succeeded,omitempty"`
	EstimateNS    int64     `json:"estimate_ns,omitempty"`
}

var _ api.EventProcessor = (*ProgressProcessor)(nil)

// ProgressProcessor bounds asynchronous persistence so Compose never waits on
// SQLite. Snapshots expose the latest resource states to a live consumer.
type ProgressProcessor struct {
	store  progressWriter
	jobID  string
	ctx    context.Context
	queue  chan ProgressRecord
	done   chan struct{}
	notify chan struct{}

	mu        sync.RWMutex
	closed    bool
	failed    bool
	current   map[string]ProgressRecord
	result    error
	completed *time.Time
	work      WorkProgress
	workID    uint64
	now       func() time.Time
	closeOnce sync.Once

	estimateKind string
	estimateID   uint64
	estimate     time.Duration
}

type progressContextKey struct{}

func NewProgressProcessor(ctx context.Context, store progressWriter, jobID string) (*ProgressProcessor, error) {
	if ctx == nil || store == nil || jobID == "" {
		return nil, errors.New("progress recording requires a context, store and job identity")
	}
	processor := &ProgressProcessor{
		store: store, jobID: jobID, ctx: context.WithoutCancel(ctx),
		queue: make(chan ProgressRecord, progressQueueSize), done: make(chan struct{}),
		notify: make(chan struct{}, 1), current: make(map[string]ProgressRecord), now: time.Now,
	}
	go processor.run()
	return processor, nil
}

func (p *ProgressProcessor) Context(ctx context.Context) (context.Context, error) {
	if p == nil {
		return nil, errors.New("action progress processor is required")
	}
	if ctx == nil {
		return nil, errors.New("action progress context is required")
	}
	ctx = context.WithValue(ctx, progressContextKey{}, p)
	ctx, err := runtime.WithComposeProgress(ctx, p)
	if err != nil {
		return nil, err
	}
	return runtime.WithPullProgress(ctx, p)
}

func progressFromContext(ctx context.Context) (*ProgressProcessor, bool) {
	processor, ok := ctx.Value(progressContextKey{}).(*ProgressProcessor)
	return processor, ok
}

func (p *ProgressProcessor) workPlan(known int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.work.Known = known
	p.recordWorkLocked(time.Now().UTC(), false)
}

func (p *ProgressProcessor) workDiscover() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.work.Known++
	p.work.LastFinished, p.work.FinishedKnown, p.work.DurationNS, p.work.Succeeded = "", nil, 0, false
	p.recordWorkLocked(time.Now().UTC(), false)
}

func (p *ProgressProcessor) workStart(kind string) {
	now := p.now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.workID++
	p.work.Active, p.work.ActiveSince = kind, now
	p.work.LastFinished, p.work.FinishedKnown, p.work.DurationNS, p.work.Succeeded = "", nil, 0, false
	p.recordWorkLocked(now, false)
}

func (p *ProgressProcessor) workFinish(success, finished bool) {
	now := p.now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.work.LastFinished = p.work.Active
	p.work.FinishedKnown = &finished
	p.work.DurationNS = now.Sub(p.work.ActiveSince).Nanoseconds()
	p.work.Succeeded = success
	if success {
		p.work.Completed++
	} else if finished {
		p.work.Failed++
	}
	p.work.Active, p.work.ActiveSince = "", time.Time{}
	p.recordWorkLocked(now, success && p.work.DurationNS > 0)
}

func (p *ProgressProcessor) recordWorkLocked(now time.Time, sample bool) {
	if p.closed || p.failed {
		return
	}
	work := p.work
	select {
	case p.queue <- ProgressRecord{Kind: "work", Work: &work, WorkSample: sample, At: now, workID: p.workID}:
	default:
		p.failed = true
		p.result = errors.Join(p.result, fmt.Errorf("%w: progress queue is full", ErrOutputUnavailable))
	}
}

func (p *ProgressProcessor) Start(_ context.Context, operation string) {
	p.enqueue(ProgressRecord{Kind: "operation_started", Operation: boundedProgressText(operation), At: time.Now().UTC()})
}

func (p *ProgressProcessor) On(events ...api.Resource) {
	for _, event := range events {
		resource := event
		resource.ID = boundedProgressText(resource.ID)
		resource.ParentID = boundedProgressText(resource.ParentID)
		resource.Text = boundedProgressText(resource.Text)
		resource.Details = boundedProgressText(resource.Details)
		record := ProgressRecord{Kind: "resource", Resource: &resource, At: time.Now().UTC()}
		p.mu.Lock()
		if !p.closed {
			_, known := p.current[resource.ID]
			if !known && len(p.current) >= progressResourceLimit {
				p.failed = true
				p.result = errors.Join(p.result, fmt.Errorf("%w: resource limit reached", ErrOutputUnavailable))
				p.mu.Unlock()
				continue
			}
			p.current[resource.ID] = record
			select {
			case p.notify <- struct{}{}:
			default:
			}
			if !p.failed {
				select {
				case p.queue <- record:
				default:
					p.failed = true
					p.result = errors.Join(p.result, fmt.Errorf("%w: progress queue is full", ErrOutputUnavailable))
				}
			}
		}
		p.mu.Unlock()
	}
}

func (p *ProgressProcessor) Done(operation string, success bool) {
	p.enqueue(ProgressRecord{
		Kind: "operation_completed", Operation: boundedProgressText(operation),
		Success: &success, At: time.Now().UTC(),
	})
}

func (p *ProgressProcessor) enqueue(record ProgressRecord) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if p.failed {
		return
	}
	select {
	case p.queue <- record:
	default:
		p.failed = true
		p.result = errors.Join(p.result, fmt.Errorf("%w: progress queue is full", ErrOutputUnavailable))
	}
}

func (p *ProgressProcessor) Snapshot() []ProgressRecord {
	p.mu.RLock()
	defer p.mu.RUnlock()
	records := make([]ProgressRecord, 0, len(p.current))
	for _, record := range p.current {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].Resource.ID < records[j].Resource.ID
	})
	return records
}

func (p *ProgressProcessor) Changes() <-chan struct{} { return p.notify }

// Close signals the worker to flush. It does not wait on storage I/O.
func (p *ProgressProcessor) Close() {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		close(p.queue)
		p.mu.Unlock()
	})
}

func (p *ProgressProcessor) Finish(completed time.Time) error {
	if completed.IsZero() {
		return errors.New("progress completion time is required")
	}
	finished := false
	p.closeOnce.Do(func() {
		p.mu.Lock()
		completed = completed.UTC()
		p.completed = &completed
		p.closed = true
		close(p.queue)
		finished = true
		p.mu.Unlock()
	})
	if !finished {
		return errors.New("progress processor is already closed")
	}
	return nil
}

// Wait reports persistence failures without requiring action execution to
// block on a slow output database.
func (p *ProgressProcessor) Wait(ctx context.Context) error {
	if ctx == nil {
		return errors.New("progress wait requires a context")
	}
	select {
	case <-p.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.result
}

func (p *ProgressProcessor) run() {
	defer close(p.done)
	pending := make(map[string]ProgressRecord)
	dirty := make(map[string]bool)
	failed := false
	for {
		record, ok := <-p.queue
		if !ok {
			break
		}
		batch := []ProgressRecord{record}
		closed := false
	drain:
		for {
			select {
			case next, open := <-p.queue:
				if !open {
					closed = true
					break drain
				}
				batch = append(batch, next)
			default:
				break drain
			}
		}
		for _, record := range batch {
			if failed || p.recordingFailed() {
				failed = true
				continue
			}
			if record.Resource == nil {
				if err := p.write("", record, true); err != nil {
					p.fail(err)
					failed = true
				}
				continue
			}
			resource := record.Resource
			if resource.Status == api.Working {
				if previous, exists := pending[resource.ID]; exists && progressPhase(previous) != progressPhase(record) {
					if err := p.write(progressKey(previous), previous, true); err != nil {
						p.fail(err)
						failed = true
						continue
					}
				}
				pending[resource.ID] = record
				dirty[resource.ID] = true
				continue
			}
			if previous, exists := pending[resource.ID]; exists {
				if err := p.write(progressKey(previous), previous, true); err != nil {
					p.fail(err)
					failed = true
					continue
				}
				delete(pending, resource.ID)
			}
			delete(dirty, resource.ID)
			if err := p.write("", record, true); err != nil {
				p.fail(err)
				failed = true
			}
		}
		if !failed {
			for id := range dirty {
				record, exists := pending[id]
				if !exists {
					delete(dirty, id)
					continue
				}
				if err := p.write(progressKey(record), record, false); err != nil {
					p.fail(err)
					failed = true
					break
				}
				delete(dirty, id)
			}
		}
		if closed {
			break
		}
	}
	if !failed {
		for _, record := range pending {
			if err := p.write(progressKey(record), record, false); err != nil {
				p.fail(err)
				failed = true
				break
			}
		}
	}
	if !failed {
		p.mu.RLock()
		completed := p.completed
		p.mu.RUnlock()
		if completed != nil {
			if err := p.store.Complete(p.ctx, p.jobID, *completed); err != nil {
				p.fail(err)
				failed = true
			}
		}
	}
	if failed || p.recordingFailed() {
		if err := p.store.MarkUnavailable(p.ctx, p.jobID); err != nil {
			p.fail(fmt.Errorf("mark action progress unavailable: %w", err))
		}

	}
}

func (p *ProgressProcessor) write(key string, record ProgressRecord, final bool) error {
	if record.Work != nil {
		work := *record.Work
		if work.Active != "" && record.workID != p.estimateID {
			durations, err := p.store.RecentWorkDurations(p.ctx, work.Active)
			if err != nil {
				return fmt.Errorf("read Update work timing history: %w", err)
			}
			estimate, err := workDurationEstimate(work.Active, durations)
			if err != nil {
				return err
			}
			p.estimateKind, p.estimateID, p.estimate = work.Active, record.workID, estimate
		}
		if work.Active == p.estimateKind && work.Active != "" ||
			work.Active == "" && work.LastFinished != "" && work.LastFinished == p.estimateKind {
			work.EstimateNS = int64(p.estimate)
		}
		record.Work = &work
	}
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode action progress: %w", err)
	}
	data = append(data, '\n')
	if len(data) > maxJobOutputBytes {
		return errors.New("action progress record exceeds the per-job output limit")
	}
	if record.Work != nil {
		return p.store.WriteWorkProgress(p.ctx, p.jobID, data, record.Work, record.WorkSample)
	}
	return p.store.WriteProgress(p.ctx, p.jobID, key, data, final)
}

func (p *ProgressProcessor) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed = true
	p.result = errors.Join(p.result, err)
}

func (p *ProgressProcessor) recordingFailed() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.failed
}

func progressPhase(record ProgressRecord) string {
	resource := record.Resource
	return fmt.Sprintf("%d\x00%s", resource.Status, resource.Text)
}

func progressKey(record ProgressRecord) string {
	resource := record.Resource
	sum := sha256.Sum256([]byte(resource.ID + "\x00" + progressPhase(record)))
	return hex.EncodeToString(sum[:])
}

func boundedProgressText(value string) string {
	value = strings.ToValidUTF8(value, "?")
	if len(value) <= progressFieldSize {
		return value
	}
	value = value[:progressFieldSize]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}
