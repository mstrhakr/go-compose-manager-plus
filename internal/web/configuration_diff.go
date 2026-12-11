package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"go.yaml.in/yaml/v4"
)

func configurationDiff(previous, current *actions.Confirmation) (string, string, error) {
	if previous == nil || current == nil {
		return "", "", errors.New("both resolved configurations are required")
	}
	oldProject, err := previous.Configuration()
	if err != nil {
		return "", "", fmt.Errorf("restore previous resolved configuration: %w", err)
	}
	newProject, err := current.Configuration()
	if err != nil {
		return "", "", fmt.Errorf("restore current resolved configuration: %w", err)
	}
	return projectConfigurationDiff(oldProject, newProject)
}

func projectConfigurationDiff(previous, current *types.Project) (string, string, error) {
	if previous == nil || current == nil {
		return "", "", errors.New("both resolved configurations are required")
	}
	oldDocument, err := configurationDocument(previous)
	if err != nil {
		return "", "", err
	}
	newDocument, err := configurationDocument(current)
	if err != nil {
		return "", "", err
	}
	oldJSON, err := json.MarshalIndent(oldDocument, "", "  ")
	if err != nil {
		return "", "", errors.New("encode previous configuration for comparison")
	}
	newJSON, err := json.MarshalIndent(newDocument, "", "  ")
	if err != nil {
		return "", "", errors.New("encode current configuration for comparison")
	}
	return string(oldJSON), string(newJSON), nil
}

func configurationDocument(project *types.Project) (map[string]any, error) {
	if project == nil {
		return nil, errors.New("resolved configuration is missing")
	}
	model := *project
	model.Services = project.AllServices()
	model.Jobs = project.AllJobs()
	compose, err := model.MarshalYAML(types.WithSecretContent)
	if err != nil {
		return nil, errors.New("resolved configuration cannot be serialized for comparison")
	}
	var document map[string]any
	if err := yaml.Unmarshal(compose, &document); err != nil {
		return nil, errors.New("resolved configuration cannot be decoded for comparison")
	}
	environment := make(map[string]any, len(project.Environment))
	for key, value := range project.Environment {
		environment[key] = value
	}
	document["manager_context"] = map[string]any{
		"working_directory": project.WorkingDir,
		"compose_files":     project.ComposeFiles,
		"profiles":          project.Profiles,
		"enabled_services":  project.ServiceNames(),
		"enabled_jobs":      sortedKeys(project.Jobs),
		"disabled_jobs":     sortedKeys(project.DisabledJobs),
		"environment":       environment,
	}
	return document, nil
}

func sortedKeys[V any](values map[string]V) []string {
	return slices.Sorted(maps.Keys(values))
}
