package actions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/compose/v5/pkg/api"
)

type progressStoreFixture struct {
	mu          sync.Mutex
	active      map[string][]byte
	history     [][]byte
	unavailable bool
	writeGate   <-chan struct{}
	writeErr    error
	samples     []WorkProgress
	durations   map[string][]time.Duration
	timingErr   error
}

func (s *progressStoreFixture) WriteProgress(_ context.Context, _ string, key string, data []byte, final bool) error {
	if s.writeGate != nil {
		<-s.writeGate
	}
	if s.writeErr != nil {
		return s.writeErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == "" {
		s.history = append(s.history, append([]byte(nil), data...))
		return nil
	}
	if final {
		delete(s.active, key)
		s.history = append(s.history, append([]byte(nil), data...))
		return nil
	}
	if s.active == nil {
		s.active = make(map[string][]byte)
	}
	s.active[key] = append([]byte(nil), data...)
	return nil
}

func (s *progressStoreFixture) MarkUnavailable(context.Context, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unavailable = true
	return nil
}

func (s *progressStoreFixture) WriteWorkProgress(ctx context.Context, id string, data []byte, work *WorkProgress, sample bool) error {
	if err := s.WriteProgress(ctx, id, "", data, true); err != nil {
		return err
	}
	if sample {
		s.mu.Lock()
		s.samples = append(s.samples, *work)
		if s.durations == nil {
			s.durations = make(map[string][]time.Duration)
		}
		s.durations[work.LastFinished] = append(s.durations[work.LastFinished], time.Duration(work.DurationNS))
		s.mu.Unlock()
	}
	return nil
}

func (s *progressStoreFixture) Complete(context.Context, string, time.Time) error { return nil }

func (s *progressStoreFixture) RecentWorkDurations(_ context.Context, kind string) ([]time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.durations[kind]...), s.timingErr
}

func TestWorkTimingSamplesAreRecordedOnlyOnceOnSuccess(t *testing.T) {
	store := &progressStoreFixture{}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	processor.now = func() time.Time {
		now = now.Add(time.Second)
		return now
	}
	processor.workPlan(2)
	processor.workStart("image_pull")
	processor.workFinish(true, true)
	processor.workDiscover()
	processor.workStart("compose_apply")
	processor.workFinish(false, false)
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.samples) != 1 || store.samples[0].LastFinished != "image_pull" ||
		store.samples[0].DurationNS <= 0 {
		t.Fatalf("unexpected timing samples: %+v", store.samples)
	}
}

func TestProgressProcessorCoalescesPhasesAndPublishesPerResourceSnapshots(t *testing.T) {
	store := &progressStoreFixture{}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	processor.Start(t.Context(), "pull")
	processor.On(
		api.Resource{ID: "layer-a", Text: "Downloading", Status: api.Working, Current: 10, Total: 100, Percent: 10},
		api.Resource{ID: "layer-a", Text: "Downloading", Status: api.Working, Current: 25, Total: 100, Percent: 25},
		api.Resource{ID: "layer-b", Text: "Downloading", Status: api.Working, Current: 5, Total: 50, Percent: 10},
		api.Resource{ID: "layer-a", Text: "Extracting", Status: api.Working, Current: 25, Total: 100, Percent: 25},
		api.Resource{ID: "layer-a", Text: "Pull complete", Status: api.Done},
	)
	if got := processor.Snapshot(); len(got) != 2 || got[0].Resource.ID != "layer-a" ||
		got[0].Resource.Text != "Pull complete" || got[1].Resource.ID != "layer-b" {
		t.Fatalf("resource snapshots = %+v", got)
	}
	select {
	case <-processor.Changes():
	default:
		t.Fatal("progress snapshot did not notify its consumer")
	}
	processor.Done("pull", true)
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.active) != 1 {
		t.Fatalf("active snapshots = %d, want layer-b only", len(store.active))
	}
	var active ProgressRecord
	for _, data := range store.active {
		if err := json.Unmarshal(data, &active); err != nil {
			t.Fatal(err)
		}
	}
	if active.Resource == nil || active.Resource.ID != "layer-b" || active.Resource.Current != 5 {
		t.Fatalf("retained active progress = %+v", active)
	}
	joined := strings.Join(func() []string {
		records := make([]string, 0, len(store.history))
		for _, data := range store.history {
			records = append(records, string(data))
		}
		return records
	}(), "")
	if !strings.Contains(joined, `"Text":"Downloading"`) ||
		!strings.Contains(joined, `"Current":25`) ||
		!strings.Contains(joined, `"Text":"Extracting"`) ||
		!strings.Contains(joined, `"Text":"Pull complete"`) {
		t.Fatalf("phase history did not preserve meaningful updates: %s", joined)
	}
}

func TestProgressProcessorQueuePressureDoesNotBlockProducer(t *testing.T) {
	release := make(chan struct{})
	store := &progressStoreFixture{writeGate: release}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	processor.Start(t.Context(), "pull")
	deadline := time.Now().Add(time.Second)
	for {
		store.mu.Lock()
		started := len(store.history) > 0
		store.mu.Unlock()
		if started || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	for i := range progressQueueSize + 10 {
		processor.On(api.Resource{ID: "layer", Text: "Downloading", Status: api.Working, Current: int64(i)})
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("progress producer blocked under storage pressure: %s", elapsed)
	}
	close(release)
	processor.Close()
	if err := processor.Wait(t.Context()); !errors.Is(err, ErrOutputUnavailable) {
		t.Fatal("queue overflow was not reported")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.unavailable {
		t.Fatal("queue overflow was not marked unavailable")
	}
}

func TestProgressProcessorStorageFailureDoesNotChangeCallerOutcome(t *testing.T) {
	store := &progressStoreFixture{writeErr: errors.New("storage failed")}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	processor.On(api.Resource{ID: "layer", Text: "Downloading", Status: api.Working})
	processor.Close()
	if err := processor.Wait(t.Context()); err == nil {
		t.Fatal("storage failure was hidden")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.unavailable {
		t.Fatal("storage failure was not marked unavailable")
	}
}
