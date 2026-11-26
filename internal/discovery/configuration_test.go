package discovery

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
