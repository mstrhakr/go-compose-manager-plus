package actions

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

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
