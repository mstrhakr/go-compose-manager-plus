package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

func TestConfigurationFingerprintRetainsLegacyFormatWithoutDefaultPlatform(t *testing.T) {
	project := &types.Project{Name: "example", Services: types.Services{"web": {Image: "example:one"}}}
	model, err := configurationModel(project)
	if err != nil {
		t.Fatal(err)
	}
	oldJSON, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	oldDigest := sha256.Sum256(oldJSON)
	current, err := ConfigurationFingerprint(project)
	if err != nil || current != hex.EncodeToString(oldDigest[:]) {
		t.Fatalf("default-free fingerprint changed from legacy format: %v", err)
	}
}

func TestResolvedConfigurationChanges(t *testing.T) {
	const initial = "name: example\nservices:\n  web:\n    image: example:${TAG:-one}\n  worker:\n    image: worker:one\n    profiles: [extra]\n"
	tests := []struct {
		name    string
		compose string
		files   map[string]string
		changed bool
	}{
		{name: "comment only", compose: "# changed source, same model\n" + initial},
		{name: "application data", files: map[string]string{"application.log": "new output\n"}},
		{name: "unused interpolation variable", files: map[string]string{".env": "UNUSED=changed\n"}},
		{name: "Compose default platform", files: map[string]string{".env": "DOCKER_DEFAULT_PLATFORM=linux/arm64\n"}, changed: true},
		{name: "image", compose: strings.Replace(initial, "${TAG:-one}", "two", 1), changed: true},
		{name: "interpolation", files: map[string]string{".env": "TAG=two\n"}, changed: true},
		{name: "override", files: map[string]string{"compose.override.yaml": "services:\n  web:\n    image: example:two\n"}, changed: true},
		{name: "service environment", compose: strings.Replace(initial, "image: example:${TAG:-one}", "image: example:${TAG:-one}\n    environment:\n      APP_MODE: changed", 1), changed: true},
		{name: "resolved extension", compose: initial + "x-purpose: changed\n", changed: true},
		{name: "disabled service", compose: strings.Replace(initial, "worker:one", "worker:two", 1), changed: true},
		{name: "enabled profile", files: map[string]string{".env": "COMPOSE_PROFILES=extra\n"}, changed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "project")
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			write := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(path, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("compose.yaml", initial)
			resolve := func() string {
				t.Helper()
				project, err := ResolveProject(context.Background(), root, path)
				if err != nil {
					t.Fatal(err)
				}
				if project.Name != "example" || project.WorkingDir != path {
					t.Fatalf("unexpected project identity: %q %q", project.Name, project.WorkingDir)
				}
				name, err := ResolveProjectName(context.Background(), root, path)
				if err != nil || name != project.Name {
					t.Fatalf("name resolver disagrees: name=%q err=%v", name, err)
				}
				enabled, disabled := len(project.Services), len(project.DisabledServices)
				fingerprint, err := ConfigurationFingerprint(project)
				if err != nil {
					t.Fatal(err)
				}
				if len(project.Services) != enabled || len(project.DisabledServices) != disabled {
					t.Fatal("fingerprinting changed the executable profile scope")
				}
				return fingerprint
			}
			before := resolve()
			compose := initial
			if test.compose != "" {
				compose = test.compose
				write("compose.yaml", compose)
			}
			for name, content := range test.files {
				write(name, content)
			}
			after := resolve()
			if changed := before != after; changed != test.changed {
				t.Fatalf("configuration changed=%v, want %v", changed, test.changed)
			}
			if resolve() != after {
				t.Fatal("repeated resolution changed the fingerprint")
			}
			data, err := os.ReadFile(filepath.Join(path, "compose.yaml"))
			if err != nil || string(data) != compose {
				t.Fatalf("resolution modified Compose inputs: %v", err)
			}
		})
	}
}

func TestResolveProjectRejectsInvalidActionInputs(t *testing.T) {
	t.Setenv("ACTION_TEST_VALUE", "manager-value-must-not-be-used")
	root := t.TempDir()
	path := filepath.Join(root, "project")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, contents := range []string{
		"services: [\n",
		"services:\n  web:\n    image: example:${ACTION_TEST_VALUE}\n",
	} {
		if err := os.WriteFile(filepath.Join(path, "compose.yaml"), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		project, err := ResolveProject(context.Background(), root, path)
		if err == nil || project != nil {
			t.Fatal("invalid inputs returned an actionable project")
		}
		if strings.Contains(err.Error(), "manager-value-must-not-be-used") {
			t.Fatal("resolution error exposed process environment")
		}
	}
	if _, err := ResolveProject(context.Background(), root, t.TempDir()); err == nil {
		t.Fatal("resolved a path outside the saved discovery root")
	}
	if _, err := ConfigurationFingerprint(nil); err == nil {
		t.Fatal("accepted an unresolved configuration")
	}
}

func TestConfigurationSnapshotRestoresWithoutReadingSources(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "project")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"compose.yaml": `name: snapshot
x-purpose: {count: 1}
services:
  web:
    image: example:${TAG}
    command: [sh, -c, "echo $$RUNTIME"]
    env_file: service.env
    label_file: service.labels
    healthcheck:
      test: [CMD, "true"]
      interval: 2s
    extra_hosts: ["local=127.0.0.1"]
    build:
      context: .
      args: {TOKEN: "${TOKEN}"}
    configs: [banner]
    secrets: [credential]
    x-purpose: {count: 2}
  worker:
    image: worker:one
    profiles: [extra]
    env_file: worker.env
    label_file: worker.labels
configs:
  banner:
    environment: CONFIG_DATA
secrets:
  credential:
    environment: SECRET_DATA
`,
		".env":           "TAG=one\nTOKEN=fixture-token\nCONFIG_DATA=fixture-config\nSECRET_DATA=fixture-secret\n",
		"service.env":    "SERVICE_DATA=fixture-environment\n",
		"service.labels": "example.role=web\n",
		"worker.env":     "WORKER_DATA=inactive-environment\n",
		"worker.labels":  "example.role=worker\n",
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(path, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	project, err := ResolveActionProject(context.Background(), root, path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := ConfigurationFingerprint(project)
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalConfiguration(project)
	if err != nil {
		t.Fatal(err)
	}
	for name := range files {
		if err := os.Remove(filepath.Join(path, name)); err != nil {
			t.Fatal(err)
		}
	}
	restored, err := UnmarshalConfiguration(data)
	if err != nil {
		t.Fatal(err)
	}
	after, err := ConfigurationFingerprint(restored)
	if err != nil || before != after {
		t.Fatalf("snapshot changed resolved configuration: %v", err)
	}
	if restored.WorkingDir != path || len(restored.ComposeFiles) != len(project.ComposeFiles) ||
		len(restored.Services) != 1 || len(restored.DisabledServices) != 1 {
		t.Fatal("snapshot lost context or profile selection")
	}
	if restored.Services["web"].Environment["SERVICE_DATA"] == nil ||
		*restored.Services["web"].Environment["SERVICE_DATA"] != "fixture-environment" ||
		restored.Configs["banner"].Content != "fixture-config" ||
		restored.Secrets["credential"].Content != "fixture-secret" {
		t.Fatal("snapshot lost resolved environment/config/secret content")
	}
	worker := restored.DisabledServices["worker"]
	if worker.Environment["WORKER_DATA"] == nil || *worker.Environment["WORKER_DATA"] != "inactive-environment" ||
		restored.Services["web"].Labels["example.role"] != "web" || worker.Labels["example.role"] != "worker" {
		t.Fatal("snapshot lost inactive environment or resolved service labels")
	}
	if _, err := UnmarshalConfiguration(append(data, []byte(`{}`)...)); err == nil {
		t.Fatal("accepted trailing snapshot data")
	}
	if _, err := UnmarshalConfiguration([]byte(`{"Version":99}`)); err == nil {
		t.Fatal("accepted an unsupported snapshot version")
	}
}

func TestFingerprintIncludesResolvedEnvironmentConfigContent(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "project")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "compose.yaml"), []byte("services:\n  web:\n    image: example:one\n    configs: [banner]\nconfigs:\n  banner:\n    environment: CONFIG_DATA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fingerprint := func(value string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(path, ".env"), []byte("CONFIG_DATA="+value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		project, err := ResolveProject(context.Background(), root, path)
		if err != nil {
			t.Fatal(err)
		}
		result, err := ConfigurationFingerprint(project)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if fingerprint("one") == fingerprint("two") {
		t.Fatal("resolved config content changed without changing its fingerprint")
	}
}
