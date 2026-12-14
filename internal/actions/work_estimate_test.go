package actions

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestEstimateUpdateWorkUsesKnownItems(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 20, 0, time.UTC)
	known, uncertain := true, false
	tests := []struct {
		name  string
		work  *WorkProgress
		state State
		want  WorkEstimate
	}{
		{"not planned", nil, Running, WorkEstimate{}},
		{"zero work", &WorkProgress{}, Running, WorkEstimate{}},
		{"active halfway", &WorkProgress{Known: 2, Completed: 1, Active: "image_pull",
			ActiveSince: now.Add(-10 * time.Second), EstimateNS: int64(20 * time.Second)}, Running,
			WorkEstimate{Determinate: true, Percent: 72, Estimated: true}},
		{"active capped", &WorkProgress{Known: 1, Active: "image_pull",
			ActiveSince: now.Add(-time.Hour), EstimateNS: int64(20 * time.Second)}, Running,
			WorkEstimate{Determinate: true, Percent: 90, Estimated: true}},
		{"known failed", &WorkProgress{Known: 2, Completed: 1, Failed: 1, LastFinished: "compose_apply",
			FinishedKnown: &known, DurationNS: int64(10 * time.Second), EstimateNS: int64(20 * time.Second)}, Running,
			WorkEstimate{Determinate: true, Percent: 72, Estimated: true}},
		{"uncertain after earlier failure", &WorkProgress{Known: 3, Completed: 1, Failed: 1, LastFinished: "compose_apply",
			FinishedKnown: &uncertain, DurationNS: int64(10 * time.Second), EstimateNS: int64(20 * time.Second)}, Running,
			WorkEstimate{Determinate: true, Percent: 81, Estimated: true}},
		{"finished is not outcome", &WorkProgress{Known: 2, Completed: 1, Failed: 1,
			LastFinished: "compose_apply", Succeeded: true}, Partial,
			WorkEstimate{Determinate: true, Percent: 100}},
		{"discovery can lower progress", &WorkProgress{Known: 3, Completed: 1}, Running,
			WorkEstimate{Determinate: true, Percent: 33}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := EstimateUpdateWork(tt.work, tt.state, now)
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestEstimateUpdateWorkDoesNotInventMissingEvidence(t *testing.T) {
	now := time.Now()
	for _, work := range []*WorkProgress{
		{Known: 1, Active: "image_pull", ActiveSince: now.Add(-time.Second)},
		{Known: 1, Active: "image_pull", ActiveSince: now.Add(time.Second), EstimateNS: int64(time.Second)},
		{Known: 1, Failed: 1, LastFinished: "image_pull", EstimateNS: int64(time.Second)},
	} {
		if _, err := EstimateUpdateWork(work, Running, now); !errors.Is(err, ErrWorkEstimateUnavailable) {
			t.Errorf("missing evidence was not reported: %+v, %v", work, err)
		}
	}
	active := &WorkProgress{Known: 1, Active: "image_pull", ActiveSince: now, EstimateNS: int64(time.Second)}
	if _, err := EstimateUpdateWork(active, Unknown, now.Add(time.Hour)); !errors.Is(err, ErrWorkEstimateUnavailable) {
		t.Fatalf("interrupted active work continued estimating: %v", err)
	}
}

func TestFailedWorkEstimateIsUnavailableWithoutLastDisplayedValue(t *testing.T) {
	now := time.Now()
	known := true
	work := &WorkProgress{Known: 2, Completed: 1, Failed: 1, LastFinished: "image_pull",
		FinishedKnown: &known, DurationNS: int64(5 * time.Second), EstimateNS: int64(20 * time.Second)}
	for _, state := range []State{Failed, Unknown} {
		if _, err := EstimateUpdateWork(work, state, now); !errors.Is(err, ErrWorkEstimateUnavailable) {
			t.Fatalf("missing last displayed value for %s was not reported: %v", state, err)
		}
	}
}

func TestWorkDurationEstimateUsesTypeHistoryAndFallback(t *testing.T) {
	tests := []struct {
		kind    string
		samples []time.Duration
		want    time.Duration
	}{
		{"image_local", nil, 2 * time.Second},
		{"image_pull", nil, time.Minute},
		{"compose_apply", nil, 30 * time.Second},
		{"image_pull", []time.Duration{30 * time.Second, 10 * time.Second, 100 * time.Second}, 30 * time.Second},
		{"compose_apply", []time.Duration{30 * time.Second, 10 * time.Second}, 20 * time.Second},
	}
	for _, tt := range tests {
		got, err := workDurationEstimate(tt.kind, tt.samples)
		if err != nil || got != tt.want {
			t.Errorf("%s %v: got %v, %v; want %v", tt.kind, tt.samples, got, err, tt.want)
		}
	}
	for _, tt := range []struct {
		kind    string
		samples []time.Duration
	}{
		{"unknown", nil},
		{"image_pull", []time.Duration{0}},
		{"image_pull", make([]time.Duration, 21)},
	} {
		if _, err := workDurationEstimate(tt.kind, tt.samples); err == nil {
			t.Errorf("accepted invalid %s history %v", tt.kind, tt.samples)
		}
	}
}

func TestWorkEstimateStaysFixedForEachWorkItem(t *testing.T) {
	store := &progressStoreFixture{durations: map[string][]time.Duration{
		"image_pull": {10 * time.Second, 30 * time.Second},
	}}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	times := []time.Time{start, start.Add(10 * time.Second), start, start.Add(time.Second)}
	processor.now = func() time.Time {
		now := times[0]
		times = times[1:]
		return now
	}
	processor.workPlan(2)
	processor.workStart("image_pull")
	processor.workFinish(true, true)
	processor.workStart("image_pull")
	processor.workFinish(false, false)
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	var records []WorkProgress
	for _, data := range store.history {
		var record ProgressRecord
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		if record.Work != nil {
			records = append(records, *record.Work)
		}
	}
	if len(records) != 5 || time.Duration(records[1].EstimateNS) != 20*time.Second ||
		time.Duration(records[2].EstimateNS) != 20*time.Second ||
		time.Duration(records[3].EstimateNS) != 10*time.Second ||
		time.Duration(records[4].EstimateNS) != 10*time.Second {
		t.Fatalf("work estimates were not fixed at each start: %+v", records)
	}
}

func TestWorkEstimateHistoryFailureMarksOutputUnavailable(t *testing.T) {
	timingErr := errors.New("timing history read failed")
	store := &progressStoreFixture{timingErr: timingErr}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	processor.workPlan(1)
	processor.workStart("image_pull")
	processor.Close()
	if err := processor.Wait(t.Context()); !errors.Is(err, timingErr) {
		t.Fatalf("timing history failure was not reported: %v", err)
	}
	if !store.unavailable {
		t.Fatal("timing history failure did not mark output unavailable")
	}
}

func TestWorkDiscoveryCountsEarlierFailedWork(t *testing.T) {
	store := &progressStoreFixture{}
	processor, err := NewProgressProcessor(t.Context(), store, "job")
	if err != nil {
		t.Fatal(err)
	}
	processor.workPlan(1)
	processor.workStart("image_pull")
	processor.workFinish(false, true)
	processor.workDiscover()
	processor.Close()
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	var last ProgressRecord
	if err := json.Unmarshal(store.history[len(store.history)-1], &last); err != nil {
		t.Fatal(err)
	}
	estimate, err := EstimateUpdateWork(last.Work, Running, time.Now())
	if err != nil || estimate != (WorkEstimate{Determinate: true, Percent: 50}) {
		t.Fatalf("newly discovered work = %+v, snapshot %+v, error %v", estimate, last.Work, err)
	}
}
