package actions

import (
	"errors"
	"sort"
	"time"
)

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
