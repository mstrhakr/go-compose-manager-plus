package actions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

const maxCheckObservationBytes = 8 << 20

var ErrCheckObservationsNotFound = errors.New("image check observations were not found")
var errCheckObservationsTooLarge = errors.New("image check observations exceed the per-check size limit")

// CheckObservation is historical evidence from one job, not proof that its
// configuration, container or engine is still current.
type CheckObservation struct {
	Service       string         `json:"service"`
	Target        string         `json:"target"`
	ContainerID   string         `json:"container_id"`
	ObservedImage string         `json:"observed_image"`
	RegistryImage string         `json:"registry_image"`
	Platform      string         `json:"platform"`
	Status        updates.Status `json:"status"`
	Problem       string         `json:"problem,omitempty"`
}

type checkObservationRecord struct {
	checkedAt time.Time
	payload   []byte
}

type checkObservationPayload struct {
	Observations []CheckObservation      `json:"observations"`
	Inventory    *updates.CheckInventory `json:"inventory,omitempty"`
}

func makeCheckObservationRecord(project *types.Project, results []updates.Result, inventory *updates.CheckInventory) (*checkObservationRecord, error) {
	if project == nil || len(results) > 4224 {
		return nil, errors.New("invalid image check observation count or project")
	}
	rows := make([]CheckObservation, 0, len(results))
	type copyKey struct{ service, container string }
	seen := make(map[copyKey]bool, len(results))
	for _, result := range results {
		service, ok := project.Services[result.Service]
		if !ok {
			service, ok = project.DisabledServices[result.Service]
		}
		if !ok || service.Image != result.Image {
			return nil, errors.New("image check observation does not match the resolved project")
		}
		key := copyKey{result.Service, result.ContainerID}
		if seen[key] {
			return nil, errors.New("duplicate image check observation")
		}
		seen[key] = true
		switch result.Status {
		case updates.Current, updates.Available, updates.Inconclusive, updates.Unsupported:
		default:
			return nil, errors.New("invalid image check observation status")
		}
		target, err := json.Marshal([]string{service.Image, updates.ConfiguredPlatform(service, project.Environment)})
		if err != nil {
			return nil, fmt.Errorf("encode image check target: %w", err)
		}
		hash := sha256.Sum256(target)
		row := CheckObservation{
			Service: result.Service, Target: hex.EncodeToString(hash[:]), ContainerID: result.ContainerID,
			ObservedImage: result.ObservedImage, RegistryImage: result.RegistryImage,
			Platform: result.Platform, Status: result.Status,
		}
		if result.Problem != nil {
			switch {
			case errors.Is(result.Problem, updates.ErrPlatformUncertain):
				row.Problem = "platform_uncertain"
			case errors.Is(result.Problem, updates.ErrRegistryUnavailable):
				row.Problem = "registry_unavailable"
			case result.Status == updates.Unsupported:
				row.Problem = "unsupported"
			default:
				row.Problem = "unverified"
			}
		}
		rows = append(rows, row)
	}
	payload, err := json.Marshal(checkObservationPayload{Observations: rows, Inventory: inventory})
	if err != nil {
		return nil, fmt.Errorf("encode image check observations: %w", err)
	}
	if len(payload) > maxCheckObservationBytes {
		return nil, errCheckObservationsTooLarge
	}
	return &checkObservationRecord{checkedAt: time.Now().UTC(), payload: payload}, nil
}

// CheckObservations returns job-time observations without asserting freshness.
func (s *Store) CheckObservations(ctx context.Context, jobID string) (time.Time, []CheckObservation, error) {
	var checkedAt int64
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT checked_at_ns, payload FROM image_check_observations WHERE job_id = ?`,
		jobID).Scan(&checkedAt, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil, ErrCheckObservationsNotFound
	}
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("read image check observations: %w", err)
	}
	decoded, err := decodeCheckObservationPayload(payload)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("decode image check observations: %w", err)
	}
	return time.Unix(0, checkedAt).UTC(), decoded.Observations, nil
}

func decodeCheckObservationPayload(payload []byte) (checkObservationPayload, error) {
	var decoded checkObservationPayload
	var err error
	if bytes.HasPrefix(bytes.TrimSpace(payload), []byte("[")) {
		err = json.Unmarshal(payload, &decoded.Observations)
	} else {
		err = json.Unmarshal(payload, &decoded)
	}
	if err != nil {
		return checkObservationPayload{}, err
	}
	if decoded.Observations == nil {
		return checkObservationPayload{}, errors.New("image check observation list is missing")
	}
	return decoded, nil
}
