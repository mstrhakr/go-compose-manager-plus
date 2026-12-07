package discovery

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/transform"
	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v4"
)

type resolvedConfiguration struct {
	Model           string
	WorkingDir      string
	Profiles        []string
	EnabledServices []string
	EnabledJobs     []string
	ConfigContents  map[string]string
}

type savedConfiguration struct {
	Version       int
	Configuration resolvedConfiguration
	ComposeFiles  []string
	Environment   types.Mapping
}

// ResolveActionProject captures inactive service inputs without enabling them
// or changing ordinary discovery's native profile selection.
func ResolveActionProject(ctx context.Context, root, path string) (*types.Project, error) {
	project, err := ResolveProject(ctx, root, path)
	if err != nil || len(project.DisabledServices) == 0 {
		return project, err
	}
	inactive := *project
	inactive.Services = project.DisabledServices
	inactive.DisabledServices = nil
	resolved, err := inactive.WithServicesEnvironmentResolved(false)
	if err != nil {
		return nil, errors.New("unable to resolve inactive Compose service environment files")
	}
	resolved, err = resolved.WithServicesLabelsResolved(false)
	if err != nil {
		return nil, errors.New("unable to resolve inactive Compose service label files")
	}
	project.DisabledServices = resolved.Services
	return project, nil
}

func configurationModel(project *types.Project) (resolvedConfiguration, error) {
	if project == nil {
		return resolvedConfiguration{}, errors.New("resolved Compose project is required")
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
		return resolvedConfiguration{}, errors.New("unable to serialize resolved Compose configuration")
	}
	profiles := slices.Clone(project.Profiles)
	slices.Sort(profiles)
	contents := make(map[string]string, len(project.Configs))
	for name, config := range project.Configs {
		contents[name] = config.Content
	}
	return resolvedConfiguration{
		Model: string(model), WorkingDir: project.WorkingDir,
		Profiles: slices.Compact(profiles), EnabledServices: project.ServiceNames(),
		EnabledJobs:    slices.Sorted(maps.Keys(project.Jobs)),
		ConfigContents: contents,
	}, nil
}

// ConfigurationFingerprint compares resolved values, not source-file bytes.
// Serialized configuration can contain secrets; only the digest leaves this function.
func ConfigurationFingerprint(project *types.Project) (string, error) {
	return configurationFingerprint(project, true)
}

func configurationFingerprint(project *types.Project, includeDefaultPlatform bool) (string, error) {
	model, err := configurationModel(project)
	if err != nil {
		return "", err
	}
	var defaultPlatform string
	if includeDefaultPlatform {
		defaultPlatform = project.Environment["DOCKER_DEFAULT_PLATFORM"]
	}
	data, err := json.Marshal(struct {
		resolvedConfiguration
		DefaultPlatform string `json:",omitempty"`
	}{model, defaultPlatform})
	if err != nil {
		return "", fmt.Errorf("serialize Compose resolution context: %w", err)
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

// MatchesSavedConfigurationFingerprint recognizes previously accepted snapshots.
func MatchesSavedConfigurationFingerprint(project *types.Project, fingerprint string) (bool, error) {
	current, err := ConfigurationFingerprint(project)
	if err != nil || current == fingerprint {
		return current == fingerprint && err == nil, err
	}
	legacy, err := configurationFingerprint(project, false)
	return legacy == fingerprint && err == nil, err
}

// MarshalConfiguration returns secret-bearing data for protected job storage only.
func MarshalConfiguration(project *types.Project) ([]byte, error) {
	model, err := configurationModel(project)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(savedConfiguration{
		Version: 1, Configuration: model,
		ComposeFiles: project.ComposeFiles, Environment: project.Environment,
	})
	if err != nil {
		return nil, errors.New("unable to encode resolved configuration snapshot")
	}
	return data, nil
}

// UnmarshalConfiguration restores resolved values without reading source files.
func UnmarshalConfiguration(data []byte) (*types.Project, error) {
	var saved savedConfiguration
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&saved); err != nil || saved.Version != 1 {
		return nil, errors.New("invalid or unsupported configuration snapshot")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("configuration snapshot contains trailing data")
	}
	model := saved.Configuration
	if !filepath.IsAbs(model.WorkingDir) {
		return nil, errors.New("configuration snapshot lacks an absolute working directory")
	}
	var document map[string]any
	if err := yaml.Unmarshal([]byte(model.Model), &document); err != nil {
		return nil, errors.New("configuration snapshot model cannot be decoded")
	}
	name, ok := document["name"].(string)
	if !ok || name == "" || loader.NormalizeProjectName(name) != name {
		return nil, errors.New("configuration snapshot has an invalid project name")
	}
	document, err := transform.Canonical(document, false)
	if err != nil {
		return nil, errors.New("configuration snapshot model has invalid canonical values")
	}
	document, err = transform.SetDefaultValues(document)
	if err != nil {
		return nil, errors.New("configuration snapshot model has invalid defaults")
	}
	options := &loader.Options{SkipConsistencyCheck: true, SkipResolveEnvironment: true, SkipResolveLabels: true}
	options.SetProjectName(name, true)
	project, err := loader.ModelToProject(document, options, types.ConfigDetails{
		WorkingDir: model.WorkingDir, Environment: saved.Environment,
	})
	if err != nil {
		return nil, errors.New("configuration snapshot model cannot be restored")
	}
	allServices := maps.Clone(project.Services)
	if allServices == nil {
		allServices = make(types.Services)
	}
	maps.Copy(allServices, project.DisabledServices)
	project.Services = make(types.Services, len(model.EnabledServices))
	for _, name := range model.EnabledServices {
		service, exists := allServices[name]
		if !exists {
			return nil, errors.New("configuration snapshot has an invalid service selection")
		}
		project.Services[name] = service
		delete(allServices, name)
	}
	project.DisabledServices = allServices
	allJobs := maps.Clone(project.Jobs)
	if allJobs == nil {
		allJobs = make(types.Jobs)
	}
	maps.Copy(allJobs, project.DisabledJobs)
	project.Jobs = make(types.Jobs, len(model.EnabledJobs))
	for _, name := range model.EnabledJobs {
		job, exists := allJobs[name]
		if !exists {
			return nil, errors.New("configuration snapshot has an invalid job selection")
		}
		project.Jobs[name] = job
		delete(allJobs, name)
	}
	project.DisabledJobs = allJobs
	for name, content := range model.ConfigContents {
		config, exists := project.Configs[name]
		if !exists {
			return nil, errors.New("configuration snapshot has an invalid config selection")
		}
		config.Content = content
		project.Configs[name] = config
	}
	project.Profiles = model.Profiles
	project.ComposeFiles = saved.ComposeFiles
	return project, nil
}
