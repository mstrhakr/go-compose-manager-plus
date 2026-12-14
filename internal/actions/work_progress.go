package actions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type UpdateProgress struct {
	Estimate    WorkEstimate
	Unavailable bool
	Frozen      bool
}

func validateUpdateProgress(progress UpdateProgress) error {
	if progress.Estimate.Percent < 0 || progress.Estimate.Percent > 100 ||
		!progress.Estimate.Determinate && (progress.Estimate.Percent != 0 || progress.Estimate.Estimated) ||
		progress.Unavailable && (progress.Estimate != (WorkEstimate{}) || progress.Frozen) {
		return errors.New("invalid aggregate Update progress")
	}
	return nil
}

// DecodeWorkProgress reads the newest retained milestone, allowing only an
// evicted first-line prefix when output was truncated.
func DecodeWorkProgress(data []byte, truncated bool) (*WorkProgress, error) {
	if len(data) > maxJobOutputBytes {
		return nil, errors.New("retained work progress exceeds its limit")
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), maxJobOutputBytes+1)
	var latest *WorkProgress
	first := true
	for scanner.Scan() {
		var record ProgressRecord
		err := json.Unmarshal(scanner.Bytes(), &record)
		if err != nil {
			if truncated && first {
				first = false
				continue
			}
			return nil, fmt.Errorf("decode work progress: %w", err)
		}
		first = false
		if record.Kind != "work" {
			continue
		}
		if err := validateWorkProgress(record.Work); err != nil {
			return nil, err
		}
		latest = record.Work
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan work progress: %w", err)
	}
	return latest, nil
}

func validateWorkProgress(work *WorkProgress) error {
	if work == nil || work.Known < 0 || work.Completed < 0 || work.Failed < 0 ||
		work.Failed > work.Known || work.Completed > work.Known-work.Failed ||
		work.DurationNS < 0 || work.EstimateNS < 0 ||
		work.Active != "" && (!validWorkKind(work.Active) || work.Completed+work.Failed >= work.Known) ||
		work.LastFinished != "" && !validWorkKind(work.LastFinished) {
		return errors.New("invalid retained work progress")
	}
	return nil
}

func aggregateUpdateProgress(job Job, output *JobOutput, previous *UpdateProgress, now time.Time) (UpdateProgress, error) {
	if job.Action != Update {
		return UpdateProgress{}, errors.New("aggregate progress requires an Update job")
	}
	switch job.State {
	case Pending, Running, Succeeded, Partial, Failed, Unknown, Canceled:
	default:
		return UpdateProgress{}, errors.New("invalid aggregate Update state")
	}
	if output != nil && (output.JobID != job.ID || output.UserID != job.UserID ||
		output.Path != job.Path || output.EngineID != job.EngineID ||
		output.ProjectName != job.ProjectName || output.Action != job.Action) {
		return UpdateProgress{}, errors.New("aggregate output does not match its Update job")
	}
	if job.State == Pending {
		return UpdateProgress{}, nil
	}
	if output == nil || output.Unavailable {
		return UpdateProgress{Unavailable: true}, nil
	}
	if job.State == Failed || job.State == Unknown {
		if previous == nil {
			return UpdateProgress{Unavailable: true}, nil
		}
		progress := *previous
		if err := validateUpdateProgress(progress); err != nil {
			return UpdateProgress{}, err
		}
		progress.Frozen = !progress.Unavailable
		return progress, nil
	}
	work, err := DecodeWorkProgress(output.Data, output.Truncated)
	if err != nil {
		return UpdateProgress{}, err
	}
	if work == nil && job.State != Running {
		return UpdateProgress{Unavailable: true}, nil
	}
	estimate, err := EstimateUpdateWork(work, job.State, now)
	if errors.Is(err, ErrWorkEstimateUnavailable) {
		return UpdateProgress{Unavailable: true}, nil
	}
	if err != nil {
		return UpdateProgress{}, err
	}
	return UpdateProgress{Estimate: estimate}, nil
}
