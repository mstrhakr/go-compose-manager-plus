package web

import (
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

func TestConfigurationDiffShowsResolvedSensitiveChanges(t *testing.T) {
	project := func(image, token, command string) *types.Project {
		return &types.Project{
			Name:       "example",
			WorkingDir: "/projects/example",
			Services: types.Services{
				"api": {
					ContainerSpec: types.ContainerSpec{
						Image:       image,
						Command:     types.ShellCommand{command},
						Environment: types.MappingWithEquals{"API_TOKEN": &token},
					},
				},
			},
			Environment: types.Mapping{"SESSION_SECRET": token},
		}
	}
	oldJSON, newJSON, err := projectConfigurationDiff(
		project("registry.example/api:one", "synthetic-before", "login before"),
		project("registry.example/api:two", "synthetic-after", "login after"),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"registry.example/api:one", "synthetic-before", "login before"} {
		if !strings.Contains(oldJSON, value) || strings.Contains(newJSON, value) {
			t.Fatalf("previous value %q was not restricted to the previous comparison", value)
		}
	}
	for _, value := range []string{"registry.example/api:two", "synthetic-after", "login after"} {
		if !strings.Contains(newJSON, value) || strings.Contains(oldJSON, value) {
			t.Fatalf("current value %q was not restricted to the current comparison", value)
		}
	}
}
