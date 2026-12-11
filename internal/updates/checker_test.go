package updates

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type runtimeStub struct {
	containers []runtime.Container
	failure    error
}

func (r runtimeStub) Snapshot(context.Context) (*runtime.Snapshot, error) {
	return &runtime.Snapshot{ByProject: map[string][]runtime.Container{"demo": r.containers}}, r.failure
}

func (r runtimeStub) EnginePlatform(context.Context) (runtime.ImagePlatform, error) {
	return runtime.ImagePlatform{OS: "linux", Architecture: "amd64"}, r.failure
}

func (r runtimeStub) InspectImage(_ context.Context, id string) (runtime.ImageIdentity, error) {
	return runtime.ImageIdentity{ID: id, ImagePlatform: runtime.ImagePlatform{OS: "linux", Architecture: "amd64"}}, r.failure
}

type registryStub struct {
	calls *[]string
	err   error
}

type platformFailureRuntime struct{ runtimeStub }

func (platformFailureRuntime) EnginePlatform(context.Context) (runtime.ImagePlatform, error) {
	return runtime.ImagePlatform{}, errors.New("platform unavailable")
}

func (r registryStub) ConfigDigest(_ context.Context, image string, platform v1.Platform) (string, error) {
	*r.calls = append(*r.calls, image)
	if platform.OS != "linux" || platform.Architecture != "amd64" {
		return "", ErrPlatformUncertain
	}
	return "sha256:" + strings.Repeat("a", 64), r.err
}

func TestCheckPreservesEachPhysicalBaselineAndDoesNotDeploy(t *testing.T) {
	current := "sha256:" + strings.Repeat("a", 64)
	old := "sha256:" + strings.Repeat("b", 64)
	project := &types.Project{Name: "demo",
		Services: types.Services{
			"api":   {Name: "api", Image: "example/api:latest"},
			"build": {Name: "build", Image: "example/build:latest", Build: &types.BuildConfig{}},
			"local": {Name: "local", Image: "example/local:latest", PullPolicy: "never"},
		},
		DisabledServices: types.Services{"worker": {Name: "worker", Image: "example/worker:latest"}},
	}
	docker := runtimeStub{containers: []runtime.Container{
		{ID: "api-current", Service: "api", ImageID: current, State: "running", OneOff: "False"},
		{ID: "api-old-stopped", Service: "api", ImageID: old, State: "exited", OneOff: "False"},
		{ID: "ignored-oneoff", Service: "api", ImageID: old, State: "running", OneOff: "True"},
		{ID: "ignored-undefined", Service: "other", ImageID: old, State: "running", OneOff: "False"},
	}}
	var calls []string
	got, err := Check(t.Context(), project, docker, registryStub{calls: &calls})
	if err != nil || len(got) != 5 {
		t.Fatalf("check results = %#v, %v", got, err)
	}
	if got[0].Status != Current || got[0].ObservedImage != current ||
		got[1].Status != Available || got[1].ObservedImage != old {
		t.Fatalf("physical baselines were combined: %#v", got[:2])
	}
	if got[2].Status != Unsupported || got[3].Status != Unsupported ||
		got[4].Service != "worker" || got[4].Status != Inconclusive || got[4].Problem == nil {
		t.Fatalf("unsupported/missing baseline was reported as current: %#v", got)
	}
	if len(calls) != 2 {
		t.Fatalf("non-pullable services were checked: %#v", calls)
	}
}

func TestCheckRegistryFailuresCannotBecomeCurrent(t *testing.T) {
	project := &types.Project{Name: "demo", Services: types.Services{"api": {Image: "example/api:latest"}}}
	docker := runtimeStub{containers: []runtime.Container{
		{ID: "api", Service: "api", OneOff: "False", ImageID: "sha256:" + strings.Repeat("a", 64)},
	}}
	for _, failure := range []error{ErrRegistryUnavailable, ErrPlatformUncertain} {
		var calls []string
		got, err := Check(t.Context(), project, docker, registryStub{calls: &calls, err: failure})
		if err != nil || len(got) != 1 || got[0].Status != Inconclusive || !errors.Is(got[0].Problem, failure) {
			t.Fatalf("registry failure hidden: %#v, %v", got, err)
		}

	}
	docker.failure = errors.New("Docker unavailable")
	var calls []string
	if _, err := Check(t.Context(), project, docker, registryStub{calls: &calls}); !errors.Is(err, docker.failure) || len(calls) != 0 {
		t.Fatalf("Docker failure became a registry check: %v, %#v", err, calls)
	}
}

func TestCheckInventoryRequiresAnIdentifiableSnapshot(t *testing.T) {
	project := &types.Project{Name: "demo", Services: types.Services{"api": {Image: "example/api:latest"}}}
	var calls []string
	docker := runtimeStub{containers: []runtime.Container{
		{ID: "regular", Service: "api", OneOff: "False"},
		{ID: "one-off", Service: "api", OneOff: "True"},
	}}
	_, inventory, err := CheckWithInventory(t.Context(), project, platformFailureRuntime{docker}, registryStub{calls: &calls})
	if err == nil || inventory == nil || inventory.ObservedAt.IsZero() || len(inventory.Copies) != 2 ||
		inventory.Copies[0].ContainerID != "regular" || inventory.Copies[1].ContainerID != "one-off" {
		t.Fatalf("snapshot before later failure = %+v, %v", inventory, err)
	}

	docker.failure = errors.New("Docker unavailable")
	_, inventory, err = CheckWithInventory(t.Context(), project, docker, registryStub{calls: &calls})
	if !errors.Is(err, docker.failure) || inventory != nil {
		t.Fatalf("failed snapshot produced inventory = %+v, %v", inventory, err)
	}

	docker.failure = nil
	docker.containers = []runtime.Container{{Service: "api", OneOff: "False"}}
	_, inventory, _ = CheckWithInventory(t.Context(), project, docker, registryStub{calls: &calls})
	if inventory != nil {
		t.Fatalf("unidentified copy produced removal evidence: %+v", inventory)
	}

	docker.containers = []runtime.Container{{ID: "duplicate"}, {ID: "duplicate"}}
	_, inventory, _ = CheckWithInventory(t.Context(), project, docker, registryStub{calls: &calls})
	if inventory != nil {
		t.Fatalf("duplicate copy produced removal evidence: %+v", inventory)
	}

	docker.containers = nil
	_, inventory, err = CheckWithInventory(t.Context(), project, docker, registryStub{calls: &calls})
	if err != nil || inventory == nil || inventory.ObservedAt.IsZero() || len(inventory.Copies) != 0 {
		t.Fatalf("empty successful snapshot = %+v, %v", inventory, err)
	}
}

func TestCheckHonorsComposeDefaultPlatform(t *testing.T) {
	tests := []struct {
		name, servicePlatform, defaultPlatform string
		status                                 Status
		registryCalls                          int
	}{
		{name: "engine default", status: Current, registryCalls: 1},
		{name: "different configured default", defaultPlatform: "linux/arm64", status: Inconclusive, registryCalls: 1},
		{name: "service overrides default", servicePlatform: "linux/amd64", defaultPlatform: "linux/arm64", status: Current, registryCalls: 1},
		{name: "unsupported default variant", defaultPlatform: "linux/amd64/v3", status: Inconclusive},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			imageID := "sha256:" + strings.Repeat("a", 64)
			project := &types.Project{
				Name: "demo", Environment: types.Mapping{"DOCKER_DEFAULT_PLATFORM": test.defaultPlatform},
				Services: types.Services{"api": {Image: "example/api:latest", Platform: test.servicePlatform}},
			}
			docker := runtimeStub{containers: []runtime.Container{
				{ID: "api", Service: "api", OneOff: "False", ImageID: imageID},
			}}
			var calls []string
			got, err := Check(t.Context(), project, docker, registryStub{calls: &calls})
			if err != nil || len(got) != 1 || got[0].Status != test.status || len(calls) != test.registryCalls {
				t.Fatalf("check = %#v, %v; registry calls = %#v", got, err, calls)
			}
			if test.status == Inconclusive && !errors.Is(got[0].Problem, ErrPlatformUncertain) {
				t.Fatalf("platform uncertainty was not reported: %#v", got[0])
			}
		})
	}
}
