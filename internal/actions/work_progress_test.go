package actions

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAggregateUpdateProgressEvidenceAndFallbacks(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	job := Job{ID: "one", Path: "/projects/stack", EngineID: "engine", ProjectName: "stack", Action: Update}
	output := JobOutput{JobID: job.ID, Path: job.Path, EngineID: job.EngineID, ProjectName: job.ProjectName, Action: Update}
	data, err := json.Marshal(ProgressRecord{Kind: "work", Work: &WorkProgress{
		Known: 2, Completed: 1, Active: "image_pull",
		ActiveSince: now.Add(-10 * time.Second), EstimateNS: int64(20 * time.Second),
	}})
	if err != nil {
		t.Fatal(err)
	}
	output.Data = append(data, '\n')
	last := &UpdateProgress{Estimate: WorkEstimate{Determinate: true, Percent: 64, Estimated: true}}
	tests := []struct {
		name     string
		state    State
		output   *JobOutput
		previous *UpdateProgress
		want     UpdateProgress
	}{
		{"queued", Pending, nil, nil, UpdateProgress{}},
		{"missing output", Running, nil, nil, UpdateProgress{Unavailable: true}},
		{"before work plan", Running, &JobOutput{JobID: job.ID, Path: job.Path, EngineID: job.EngineID,
			ProjectName: job.ProjectName, Action: Update}, nil, UpdateProgress{}},
		{"active estimate", Running, &output, nil, UpdateProgress{Estimate: WorkEstimate{Determinate: true, Percent: 72, Estimated: true}}},
		{"failed freezes served value not elapsed", Failed, &output, last,
			UpdateProgress{Estimate: last.Estimate, Frozen: true}},
		{"unknown freezes served value", Unknown, &output, last,
			UpdateProgress{Estimate: last.Estimate, Frozen: true}},
		{"failed without viewer", Failed, &output, nil, UpdateProgress{Unavailable: true}},
		{"unknown without viewer", Unknown, &output, nil, UpdateProgress{Unavailable: true}},
		{"lost output is not fabricated", Failed, nil, last, UpdateProgress{Unavailable: true}},
		{"unavailable remains unavailable", Failed, &output, &UpdateProgress{Unavailable: true}, UpdateProgress{Unavailable: true}},
		{"indeterminate remains indeterminate", Failed, &output, &UpdateProgress{}, UpdateProgress{Frozen: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job.State = tt.state
			got, err := aggregateUpdateProgress(job, tt.output, tt.previous, now)
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
	job.State = Running
	unavailable := output
	unavailable.Unavailable = true
	got, err := aggregateUpdateProgress(job, &unavailable, last, now)
	if err != nil || got != (UpdateProgress{Unavailable: true}) {
		t.Fatalf("recording failure = %+v, %v", got, err)
	}
	mismatched := output
	mismatched.JobID = "another"
	if _, err := aggregateUpdateProgress(job, &mismatched, nil, now); err == nil {
		t.Fatal("another job's output was accepted")
	}
	job.State = Failed
	if _, err := aggregateUpdateProgress(job, &output, &UpdateProgress{
		Estimate: WorkEstimate{Determinate: true, Percent: 101},
	}, now); err == nil {
		t.Fatal("corrupt retained aggregate was accepted")
	}
}

func TestDecodeWorkProgressBoundsCorruptionAndLatestMilestone(t *testing.T) {
	first := `{"kind":"work","work":{"known":1}}` + "\n"
	last := `{"kind":"work","work":{"known":2,"completed":1}}` + "\n"
	got, err := DecodeWorkProgress([]byte("evicted-prefix\n"+first+last), true)
	if err != nil || !reflect.DeepEqual(got, &WorkProgress{Known: 2, Completed: 1}) {
		t.Fatalf("truncated latest work = %+v, %v", got, err)
	}
	for _, data := range []string{
		first + "corrupt-middle\n" + last,
		`{"kind":"work"}`,
		`{"kind":"work","work":{"known":1,"completed":2}}`,
		`{"kind":"work","work":{"known":1,"estimate_ns":-1}}`,
		`{"kind":"work","work":{"known":1,"last_finished":"build"}}`,
		strings.Repeat("x", maxJobOutputBytes+1),
	} {
		if _, err := DecodeWorkProgress([]byte(data), true); err == nil {
			t.Errorf("accepted corrupt/oversized work record (length %d)", len(data))
		}
	}
}

func TestAggregateCompletedWorkDoesNotInventSuccessOrProgress(t *testing.T) {
	job := Job{ID: "one", Action: Update, State: Partial}
	output := JobOutput{JobID: job.ID, Action: Update,
		Data: []byte("{\"kind\":\"work\",\"work\":{\"known\":3,\"completed\":2,\"failed\":1,\"succeeded\":true}}\n")}
	got, err := aggregateUpdateProgress(job, &output, nil, time.Now())
	if err != nil || got.Estimate.Percent != 100 || !got.Estimate.Determinate || got.Estimate.Estimated {
		t.Fatalf("partial result with finished work = %+v, %v", got, err)
	}
	output.Data = nil
	got, err = aggregateUpdateProgress(job, &output, nil, time.Now())
	if err != nil || !got.Unavailable {
		t.Fatalf("missing final work data = %+v, %v", got, err)
	}
}
