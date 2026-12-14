package actions

import (
	"errors"
	"math"
	"sort"
	"time"
)

var ErrWorkEstimateUnavailable = errors.New("work estimate is unavailable")

type WorkEstimate struct {
	Determinate bool
	Percent     int
	Estimated   bool
}

// EstimateUpdateWork calculates progress from a retained work snapshot. The
// job's state remains the authority for its outcome.
func EstimateUpdateWork(work *WorkProgress, state State, now time.Time) (WorkEstimate, error) {
	if work == nil || work.Known == 0 && work.Completed == 0 && work.Failed == 0 && work.Active == "" {
		return WorkEstimate{}, nil
	}
	if state == Failed || state == Unknown {
		return WorkEstimate{}, ErrWorkEstimateUnavailable
	}
	if work.Known < 1 || work.Completed < 0 || work.Failed < 0 ||
		work.Failed > work.Known || work.Completed > work.Known-work.Failed {
		return WorkEstimate{}, errors.New("invalid Update work counts")
	}
	finished := work.Completed + work.Failed
	fraction := 0.0
	estimated := false
	switch {
	case work.Active != "":
		if !validWorkKind(work.Active) || finished >= work.Known {
			return WorkEstimate{}, errors.New("invalid active Update work")
		}
		if state != Running || work.ActiveSince.IsZero() || now.Before(work.ActiveSince) || work.EstimateNS <= 0 {
			return WorkEstimate{}, ErrWorkEstimateUnavailable
		}
		fraction = math.Min(float64(now.Sub(work.ActiveSince))/float64(work.EstimateNS), 1) * 0.9
		estimated = true
	case work.LastFinished != "" && !work.Succeeded:
		if !validWorkKind(work.LastFinished) || work.FinishedKnown == nil || work.DurationNS < 0 || work.EstimateNS <= 0 {
			return WorkEstimate{}, ErrWorkEstimateUnavailable
		}
		if *work.FinishedKnown {
			if work.Failed == 0 {
				return WorkEstimate{}, errors.New("invalid finished Update work")
			}
			finished--
		} else if finished >= work.Known {
			return WorkEstimate{}, errors.New("invalid uncertain Update work")
		}
		fraction = math.Min(float64(work.DurationNS)/float64(work.EstimateNS), 1) * 0.9
		estimated = true
	}
	return WorkEstimate{
		Determinate: true,
		Percent:     int((float64(finished) + fraction) / float64(work.Known) * 100),
		Estimated:   estimated,
	}, nil
}

func workDurationEstimate(kind string, samples []time.Duration) (time.Duration, error) {
	var fallback time.Duration
	switch kind {
	case "image_local":
		fallback = 2 * time.Second
	case "image_pull":
		fallback = time.Minute
	case "compose_apply":
		fallback = 30 * time.Second
	default:
		return 0, errors.New("invalid work duration type")
	}
	if len(samples) > 20 {
		return 0, errors.New("work duration history exceeds its limit")
	}
	if len(samples) == 0 {
		return fallback, nil
	}
	ordered := append([]time.Duration(nil), samples...)
	for _, sample := range ordered {
		if sample <= 0 {
			return 0, errors.New("invalid work duration sample")
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	middle := len(ordered) / 2
	if len(ordered)%2 == 1 {
		return ordered[middle], nil
	}
	return ordered[middle-1] + (ordered[middle]-ordered[middle-1])/2, nil
}
