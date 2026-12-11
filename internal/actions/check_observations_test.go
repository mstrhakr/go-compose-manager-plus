package actions

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

func TestCheckObservationTargetTracksImageAndPlatformOnly(t *testing.T) {
	target := func(image, platform, defaultPlatform, environment string) string {
		t.Helper()
		project := &types.Project{
			Environment: types.Mapping{"DOCKER_DEFAULT_PLATFORM": defaultPlatform},
			Services: types.Services{"web": {
				Image: image, Platform: platform, Environment: types.MappingWithEquals{"PRIVATE": &environment},
			}},
		}

		record, err := makeCheckObservationRecord(project, []updates.Result{{
			Service: "web", Image: image, ContainerID: "one", Status: updates.Inconclusive,
			Problem: errors.New("private fixture error"),
		}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(record.payload), image) || environment != "" && strings.Contains(string(record.payload), environment) ||
			strings.Contains(string(record.payload), "private fixture error") {
			t.Fatal("observation persisted configuration or raw error")
		}
		var decoded checkObservationPayload
		if err := json.Unmarshal(record.payload, &decoded); err != nil || len(decoded.Observations) != 1 {
			t.Fatalf("decode observations: %+v, %v", decoded, err)
		}
		return decoded.Observations[0].Target
	}
	baseline := target("example:one", "linux/amd64", "", "first-private-value")
	if baseline != target("example:one", "linux/amd64", "linux/arm64", "other-private-value") {
		t.Fatal("unrelated environment edit changed the image target")
	}
	if baseline == target("example:two", "linux/amd64", "", "first-private-value") ||
		baseline == target("example:one", "linux/arm64", "", "first-private-value") {
		t.Fatal("image or platform change did not change the target")
	}
	if target("example:one", "", "linux/amd64", "") == target("example:one", "", "linux/arm64", "") {
		t.Fatal("default platform change did not change the image target")
	}
}

func TestCheckObservationPayloadPreservesInventoryAndReadsLegacyRows(t *testing.T) {
	project := &types.Project{Services: types.Services{"web": {Image: "example:one"}}}
	inventory := &updates.CheckInventory{
		ObservedAt: time.Unix(100, 0).UTC(),
		Copies:     []updates.InventoryCopy{{Service: "web", ContainerID: "one"}},
	}

	record, err := makeCheckObservationRecord(project, []updates.Result{{
		Service: "web", Image: "example:one", ContainerID: "one", Status: updates.Available,
	}}, inventory)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeCheckObservationPayload(record.payload)
	if err != nil || len(decoded.Observations) != 1 || decoded.Inventory == nil ||
		!decoded.Inventory.ObservedAt.Equal(inventory.ObservedAt) ||
		len(decoded.Inventory.Copies) != 1 || decoded.Inventory.Copies[0] != inventory.Copies[0] {
		t.Fatalf("inventory payload = %+v, %v", decoded, err)
	}
	legacy, err := decodeCheckObservationPayload([]byte(`[{"service":"web","container_id":"one","status":"available"}]`))
	if err != nil || len(legacy.Observations) != 1 || legacy.Observations[0].ContainerID != "one" || legacy.Inventory != nil {
		t.Fatalf("legacy payload = %+v, %v", legacy, err)
	}
	if _, err := decodeCheckObservationPayload([]byte(`{}`)); err == nil {
		t.Fatal("accepted a payload without an observation list")
	}
}

func TestCheckObservationInventoryCountsTowardSizeLimit(t *testing.T) {
	project := &types.Project{Services: types.Services{"web": {Image: "example:one"}}}
	inventory := &updates.CheckInventory{
		ObservedAt: time.Now().UTC(),
		Copies:     []updates.InventoryCopy{{Service: "web", ContainerID: strings.Repeat("a", maxCheckObservationBytes)}},
	}
	_, err := makeCheckObservationRecord(project, nil, inventory)
	if !errors.Is(err, errCheckObservationsTooLarge) {
		t.Fatalf("oversized inventory error = %v", err)
	}
}
