package actions

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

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
		}})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(record.payload), image) || environment != "" && strings.Contains(string(record.payload), environment) ||
			strings.Contains(string(record.payload), "private fixture error") {
			t.Fatal("observation persisted configuration or raw error")
		}
		var rows []CheckObservation
		if err := json.Unmarshal(record.payload, &rows); err != nil || len(rows) != 1 {
			t.Fatalf("decode observations: %+v, %v", rows, err)
		}
		return rows[0].Target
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
