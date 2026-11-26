package discovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"
)

// ConfigurationFingerprint compares resolved models, not source-file bytes.
// The serialized model can contain secrets; only the digest leaves this function.
func ConfigurationFingerprint(project *types.Project) (string, error) {
	if project == nil {
		return "", errors.New("resolved Compose project is required")
	}
	configuration := *project
	configuration.Services = maps.Clone(project.Services)
	if configuration.Services == nil {
		configuration.Services = make(types.Services)
	}
	maps.Copy(configuration.Services, project.DisabledServices)
	configuration.Jobs = maps.Clone(project.Jobs)
	if configuration.Jobs == nil {
		configuration.Jobs = make(types.Jobs)
	}
	maps.Copy(configuration.Jobs, project.DisabledJobs)
	model, err := configuration.MarshalYAML(types.WithSecretContent)
	if err != nil {
		return "", fmt.Errorf("serialize resolved Compose configuration: %w", err)
	}
	profiles := slices.Clone(project.Profiles)
	slices.Sort(profiles)
	data, err := json.Marshal(struct {
		Model           string
		WorkingDir      string
		Profiles        []string
		EnabledServices []string
		EnabledJobs     []string
	}{
		Model: string(model), WorkingDir: project.WorkingDir,
		Profiles: slices.Compact(profiles), EnabledServices: project.ServiceNames(),
		EnabledJobs: slices.Sorted(maps.Keys(project.Jobs)),
	})
	if err != nil {
		return "", fmt.Errorf("serialize Compose resolution context: %w", err)
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}
