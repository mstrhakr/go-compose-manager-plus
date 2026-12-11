package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/testutil"
)

type testComposeUp struct {
	calls   int
	project *types.Project
	options api.UpOptions
	err     error
	mutate  func(*types.Project)
}

func (u *testComposeUp) Up(_ context.Context, project *types.Project, options api.UpOptions) error {
	u.calls++
	u.project, u.options = project, options
	if u.mutate != nil {
		u.mutate(project)
	}
	return u.err
}

type testComposeIdentity struct {
	ids []string
	err error
}

type fixedComposeIdentity string

func (i fixedComposeIdentity) EngineID(context.Context) (string, error) { return string(i), nil }

type testVolumeInspector struct {
	result client.VolumeInspectResult
	err    error
}

type testContainerLister struct {
	result client.ContainerListResult
	err    error
}

func (l testContainerLister) ContainerList(context.Context, client.ContainerListOptions) (client.ContainerListResult, error) {
	if l.result.Items == nil && l.err == nil {
		return client.ContainerListResult{Items: []container.Summary{}}, nil
	}
	return l.result, l.err
}

func (i testVolumeInspector) VolumeInspect(context.Context, string, client.VolumeInspectOptions) (client.VolumeInspectResult, error) {
	return i.result, i.err
}

type testComposeProgress struct {
	mu        sync.Mutex
	resources []api.Resource
	starts    []string
	finished  []bool
}

func (p *testComposeProgress) Start(_ context.Context, operation string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.starts = append(p.starts, operation)
}

func (p *testComposeProgress) On(events ...api.Resource) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resources = append(p.resources, events...)
}

func (p *testComposeProgress) Done(_ string, success bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.finished = append(p.finished, success)
}

type progressComposeUp struct {
	processor api.EventProcessor
	ready     chan<- struct{}
	release   <-chan struct{}
}

func (u progressComposeUp) Up(_ context.Context, project *types.Project, _ api.UpOptions) error {
	u.ready <- struct{}{}
	<-u.release
	u.processor.On(api.Resource{ID: project.Name})
	return nil
}

func (i *testComposeIdentity) EngineID(context.Context) (string, error) {
	if i.err != nil || len(i.ids) == 0 {
		return "", i.err
	}
	id := i.ids[0]
	i.ids = i.ids[1:]
	return id, nil
}

func localComposeProject() *types.Project {
	workingDir := filepath.Join(filepath.VolumeName(os.TempDir())+string(os.PathSeparator), "fixture")
	return &types.Project{
		Name: "example", WorkingDir: workingDir, ComposeFiles: []string{filepath.Join(workingDir, "compose.yaml")},
		Services: types.Services{"web": {
			Name: "web",
			ContainerSpec: types.ContainerSpec{
				Image: "example/web:v1", PullPolicy: types.PullPolicyNever,
			},
		}},
	}
}

func TestComposeProgressIsIsolatedPerConcurrentInvocation(t *testing.T) {
	ready := make(chan struct{}, 2)
	release := make(chan struct{})
	executor := &ComposeExecutor{
		up:           &testComposeUp{},
		identity:     fixedComposeIdentity("engine"),
		containers:   testContainerLister{},
		mutationGate: testMutationGate(t),
		newUp: func(processor api.EventProcessor) (composeUpAPI, error) {
			return progressComposeUp{processor: processor, ready: ready, release: release}, nil
		},
	}
	processors := []*testComposeProgress{{}, {}}
	results := make(chan error, len(processors))
	for i, processor := range processors {
		ctx, err := WithComposeProgress(context.Background(), processor)
		if err != nil {
			t.Fatal(err)
		}
		project := localComposeProject()
		project.Name = []string{"first", "second"}[i]
		go func() {
			results <- executor.ApplyUpdate(ctx, "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
		}()
	}
	<-ready
	<-ready
	close(release)
	for range processors {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	for i, expected := range []string{"first", "second"} {
		if got := processors[i].resources; len(got) != 1 || got[0].ID != expected {
			t.Fatalf("processor %d received wrong events: %+v", i, got)
		}
	}
}

func TestComposeProgressInitializationFailureDoesNotExecute(t *testing.T) {
	if _, err := WithComposeProgress(context.Background(), nil); err == nil {
		t.Fatal("nil progress processor accepted")
	}
	up := &testComposeUp{}
	executor := &ComposeExecutor{
		up:           up,
		identity:     fixedComposeIdentity("engine"),
		mutationGate: testMutationGate(t),
		newUp: func(api.EventProcessor) (composeUpAPI, error) {
			return nil, errors.New("private initialization detail")
		},
	}
	ctx, err := WithComposeProgress(context.Background(), &testComposeProgress{})
	if err != nil {
		t.Fatal(err)
	}
	err = executor.Up(ctx, "engine", localComposeProject(), false, false)
	if !errors.Is(err, ErrComposeUnsupported) || strings.Contains(err.Error(), "private") || up.calls != 0 {
		t.Fatalf("progress initialization: err=%v calls=%d", err, up.calls)
	}
}

func TestComposeUpUsesConfirmedProjectAndNativeOptions(t *testing.T) {
	up := &testComposeUp{mutate: func(p *types.Project) {
		p.Services["other"] = types.ServiceConfig{Name: "other"}
	}}
	identity := &testComposeIdentity{ids: []string{"engine", "engine"}}
	executor := &ComposeExecutor{up: up, identity: identity, mutationGate: testMutationGate(t)}
	project := localComposeProject()
	service := project.Services["web"]
	service.CustomLabels = types.Labels{api.ProjectLabel: "incorrect"}
	project.Services["web"] = service
	if err := executor.Up(context.Background(), "engine", project, true, true); err != nil {
		t.Fatal(err)
	}
	if up.calls != 1 || up.project == project || up.project.Services["web"].Image != project.Services["web"].Image ||
		up.options.Create.Recreate != api.RecreateForce ||
		!up.options.Create.Inherit || !up.options.Create.IgnoreOrphans ||
		up.options.Create.RemoveOrphans || up.options.Start.Attach != nil || !up.options.Start.Wait {
		t.Fatalf("unexpected Compose invocation: %#v", up.options)
	}
	labels := up.project.Services["web"].CustomLabels
	if labels[api.ProjectLabel] != "example" || labels[api.ServiceLabel] != "web" ||
		labels[api.OneoffLabel] != "False" || labels[api.VersionLabel] != api.ComposeVersion ||
		labels[api.WorkingDirLabel] != project.WorkingDir || labels[api.ConfigFilesLabel] != strings.Join(project.ComposeFiles, ",") {
		t.Fatalf("Compose identity labels are missing or inconsistent: %#v", labels)
	}
	if project.Services["web"].CustomLabels[api.ProjectLabel] != "incorrect" {
		t.Fatal("SDK identity labels changed the saved project")
	}
	if _, changed := project.Services["other"]; changed {
		t.Fatal("SDK mutated the saved project")
	}
}

func TestComposeMutationsAreBlockedWhenMountVerificationIsUnavailable(t *testing.T) {
	for _, action := range []string{"up", "update"} {
		t.Run(action, func(t *testing.T) {
			up := &testComposeUp{}
			executor := &ComposeExecutor{
				up: up, identity: fixedComposeIdentity("engine"), mutationGate: NewMutationGate(),
			}
			var err error
			if action == "up" {
				err = executor.Up(context.Background(), "engine", localComposeProject(), false, false)
			} else {
				err = executor.ApplyUpdate(context.Background(), "engine", localComposeProject(), []UpdateService{{Name: "web", Replicas: 1}})
			}
			if !errors.Is(err, ErrDockerMutationsDisabled) || up.calls != 0 {
				t.Fatalf("unverified Docker mutation was not blocked: err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeUpRejectsUnsupportedConfigurationsBeforeDocker(t *testing.T) {
	tests := map[string]func(*types.Project){
		"default pull": func(p *types.Project) {
			s := p.Services["web"]
			s.PullPolicy = ""
			p.Services["web"] = s
		},
		"build": func(p *types.Project) {
			s := p.Services["web"]
			s.Build = &types.BuildConfig{}
			p.Services["web"] = s
		},
		"provider": func(p *types.Project) {
			s := p.Services["web"]
			s.Provider = &types.ServiceProviderConfig{}
			p.Services["web"] = s
		},
		"socket access": func(p *types.Project) {
			s := p.Services["web"]
			s.UseAPISocket = true
			p.Services["web"] = s
		},
		"image volume": func(p *types.Project) {
			s := p.Services["web"]
			s.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeImage}}
			p.Services["web"] = s
		},
		"models":      func(p *types.Project) { p.Models = types.Models{"model": {}} },
		"jobs":        func(p *types.Project) { p.Jobs = types.Jobs{"job": {}} },
		"no services": func(p *types.Project) { p.Services = nil },
		"wrong service identity": func(p *types.Project) {
			service := p.Services["web"]
			service.Name = "other"
			p.Services["web"] = service
		},
	}
	for name, modify := range tests {
		t.Run(name, func(t *testing.T) {
			project := localComposeProject()
			modify(project)
			up := &testComposeUp{}
			identity := &testComposeIdentity{}
			executor := &ComposeExecutor{up: up, identity: identity, mutationGate: testMutationGate(t)}
			if err := executor.Up(context.Background(), "engine", project, false, false); !errors.Is(err, ErrComposeUnsupported) || up.calls != 0 {
				t.Fatalf("unsupported project: err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeUpReportsEngineAndExecutionUncertainty(t *testing.T) {
	tests := []struct {
		name        string
		ids         []string
		identityErr error
		upErr       error
		want        error
		calls       int
	}{
		{"wrong engine", []string{"other"}, nil, nil, ErrComposeEngineUnverified, 0},
		{"identity unavailable", nil, errors.New("private identity"), nil, ErrComposeEngineUnverified, 0},
		{"engine changed", []string{"engine", "other"}, nil, nil, ErrComposeOutcomeUncertain, 1},
		{"execution failed", []string{"engine"}, nil, errors.New("private compose output"), ErrComposeOutcomeUncertain, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := &testComposeUp{err: tt.upErr}
			executor := &ComposeExecutor{
				up: up, identity: &testComposeIdentity{ids: tt.ids, err: tt.identityErr},
				mutationGate: testMutationGate(t),
			}
			err := executor.Up(context.Background(), "engine", localComposeProject(), false, false)
			if !errors.Is(err, tt.want) || strings.Contains(err.Error(), "private") || up.calls != tt.calls {
				t.Fatalf("err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeApplyUpdateNarrowsServicesResourcesAndScale(t *testing.T) {
	project := localComposeProject()
	web := project.Services["web"]
	web.PullPolicy = types.PullPolicyAlways
	web.Profiles = []string{"inactive"}
	web.DependsOn = types.DependsOnConfig{"db": {Required: true}}
	web.Networks = map[string]*types.ServiceNetworkConfig{"selected": {}}
	web.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Source: "selected-data", Target: "/data"}}
	delete(project.Services, "web")
	project.DisabledServices = types.Services{"web": web}
	db := types.ServiceConfig{Name: "db", ContainerSpec: types.ContainerSpec{Image: "example/db:v1"}}
	db.Networks = map[string]*types.ServiceNetworkConfig{"other": {}}
	project.Services["db"] = db
	worker := types.ServiceConfig{Name: "worker", ContainerSpec: types.ContainerSpec{Image: "example/worker:v1"}}
	worker.Networks = map[string]*types.ServiceNetworkConfig{"other": {}}
	project.DisabledServices["worker"] = worker
	project.Networks = types.Networks{"selected": {}, "other": {}}
	project.Volumes = types.Volumes{"selected-data": {Name: "selected-data"}, "other-data": {}}
	up := &testComposeUp{}
	identity := &testComposeIdentity{ids: []string{"engine", "engine"}}
	executor := &ComposeExecutor{
		up: up, identity: identity, mutationGate: testMutationGate(t),
		containers: testContainerLister{},
		volumes:    testVolumeInspector{result: client.VolumeInspectResult{Volume: volume.Volume{Name: "selected-data", Driver: "local"}}},
	}

	if err := executor.ApplyUpdate(context.Background(), "engine", project, []UpdateService{{Name: "web", Replicas: 2}}); err != nil {
		t.Fatal(err)
	}
	service := up.project.Services["web"]
	_, selectedNetwork := up.project.Networks["selected"]
	_, unrelatedNetwork := up.project.Networks["other"]
	_, selectedVolume := up.project.Volumes["selected-data"]
	_, unrelatedVolume := up.project.Volumes["other-data"]
	if up.calls != 1 || len(up.project.Services) != 1 || len(up.project.DisabledServices) != 0 ||
		len(up.project.Networks) != 1 || !selectedNetwork || unrelatedNetwork ||
		len(up.project.Volumes) != 1 || !selectedVolume || unrelatedVolume ||
		len(service.DependsOn) != 0 || service.PullPolicy != types.PullPolicyNever ||
		service.Scale == nil || *service.Scale != 2 {
		t.Fatalf("update project was not bounded: project=%+v service=%+v", up.project, service)
	}
	if len(up.options.Create.Services) != 1 || up.options.Create.Services[0] != "web" ||
		!up.options.Create.Inherit || !up.options.Create.IgnoreOrphans ||
		up.options.Create.RemoveOrphans || up.options.Create.Services == nil {
		t.Fatalf("unexpected Update SDK options: %+v", up.options.Create)
	}
	if len(project.Services) != 1 || len(project.DisabledServices) != 2 ||
		project.DisabledServices["web"].PullPolicy != types.PullPolicyAlways {
		t.Fatal("Update changed the saved Compose model")
	}
}

func TestComposeApplyUpdateRejectsInvalidTargetsBeforeDocker(t *testing.T) {
	for _, tt := range []struct {
		name    string
		targets []UpdateService
		modify  func(*types.Project)
	}{
		{"empty targets", nil, nil},
		{"unknown target", []UpdateService{{Name: "missing", Replicas: 1}}, nil},
		{"zero scale", []UpdateService{{Name: "web", Replicas: 0}}, nil},
		{"duplicate target", []UpdateService{{Name: "web", Replicas: 1}, {Name: "web", Replicas: 2}}, nil},
		{"build target", []UpdateService{{Name: "web", Replicas: 1}}, func(p *types.Project) {
			service := p.Services["web"]
			service.Build = &types.BuildConfig{}
			p.Services["web"] = service
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := localComposeProject()
			if tt.modify != nil {
				tt.modify(project)
			}
			up := &testComposeUp{}
			executor := &ComposeExecutor{up: up, identity: &testComposeIdentity{}, mutationGate: testMutationGate(t)}
			if err := executor.ApplyUpdate(context.Background(), "engine", project, tt.targets); !errors.Is(err, ErrComposeUnsupported) || up.calls != 0 {
				t.Fatalf("invalid target accepted: err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeApplyUpdateRejectsFileBackedPathsOutsideProjectRoot(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*testing.T, *types.Project, string, string)
		reject bool
	}{
		{
			name: "bind source inside project root",
			setup: func(t *testing.T, project *types.Project, root, _ string) {
				source := filepath.Join(root, "data")
				if err := os.Mkdir(source, 0o700); err != nil {
					t.Fatal(err)
				}
				service := project.Services["web"]
				service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: source, Target: "/data"}}
				project.Services["web"] = service
			},
		},
		{
			name: "bind source outside project root",
			setup: func(t *testing.T, project *types.Project, _, outside string) {
				service := project.Services["web"]
				service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: outside, Target: "/data"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "relative bind source",
			setup: func(t *testing.T, project *types.Project, _, _ string) {
				service := project.Services["web"]
				service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: "data", Target: "/data"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "missing bind source",
			setup: func(t *testing.T, project *types.Project, root, _ string) {
				service := project.Services["web"]
				service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: filepath.Join(root, "missing"), Target: "/data"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "symlinked bind source escapes project root",
			setup: func(t *testing.T, project *types.Project, root, outside string) {
				if err := os.Symlink(outside, filepath.Join(root, "data")); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
				service := project.Services["web"]
				service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: filepath.Join(root, "data"), Target: "/data"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "file-backed config outside project root",
			setup: func(t *testing.T, project *types.Project, _, outside string) {
				file := filepath.Join(outside, "config")
				if err := os.WriteFile(file, []byte("value"), 0o600); err != nil {
					t.Fatal(err)
				}
				project.Configs = types.Configs{"config": types.ConfigObjConfig{File: file}}
				service := project.Services["web"]
				service.Configs = []types.ServiceConfigObjConfig{{Source: "config"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "file-backed secret outside project root",
			setup: func(t *testing.T, project *types.Project, _, outside string) {
				file := filepath.Join(outside, "secret")
				if err := os.WriteFile(file, []byte("secret"), 0o600); err != nil {
					t.Fatal(err)
				}
				project.Secrets = types.Secrets{"secret": types.SecretConfig{File: file}}
				service := project.Services["web"]
				service.Secrets = []types.ServiceSecretConfig{{Source: "secret"}}
				project.Services["web"] = service
			},
			reject: true,
		},
		{
			name: "credential spec outside project root",
			setup: func(t *testing.T, project *types.Project, _, outside string) {
				file := filepath.Join(outside, "credential-spec")
				if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
				service := project.Services["web"]
				service.CredentialSpec = &types.CredentialSpecConfig{File: file}
				project.Services["web"] = service
			},
			reject: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root, outside := resolvedTempDir(t), resolvedTempDir(t)
			project := localComposeProject()
			project.WorkingDir = root
			test.setup(t, project, root, outside)
			project.Services["other"] = types.ServiceConfig{
				Name: "other",
				ContainerSpec: types.ContainerSpec{
					Image:   "example/other:v1",
					Volumes: []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: outside, Target: "/data"}},
				},
			}
			up := &testComposeUp{}
			executor := &ComposeExecutor{
				up:           up,
				identity:     &testComposeIdentity{ids: []string{"engine", "engine"}},
				containers:   testContainerLister{},
				mutationGate: testMutationGate(t),
			}
			err := executor.ApplyUpdate(context.Background(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
			if test.reject {
				if !errors.Is(err, ErrComposeUnsupported) || up.calls != 0 {
					t.Fatalf("unsupported path reached Compose: err=%v calls=%d", err, up.calls)
				}
			} else if err != nil || up.calls != 1 {
				t.Fatalf("supported path rejected: err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeApplyUpdateRejectsNestedRemappedMountBeforeDocker(t *testing.T) {
	root, hostSource := resolvedTempDir(t), resolvedTempDir(t)
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(nested, "config")
	if err := os.WriteFile(source, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	gate := NewMutationGate()
	if err := gate.Verify(root, []ContainerMount{
		{Type: "bind", Source: root, Destination: root},
		{Type: "bind", Source: hostSource, Destination: nested},
	}); err != nil {
		t.Fatal(err)
	}
	project := localComposeProject()
	project.WorkingDir = root
	service := project.Services["web"]
	service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: source, Target: "/config"}}
	project.Services["web"] = service
	up := &testComposeUp{}
	executor := &ComposeExecutor{up: up, identity: fixedComposeIdentity("engine"), mutationGate: gate}
	err := executor.ApplyUpdate(context.Background(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
	if !errors.Is(err, ErrDockerPathUnverified) || up.calls != 0 {
		t.Fatalf("nested remapped path reached Compose: err=%v calls=%d", err, up.calls)
	}
}

func TestComposeApplyUpdateRejectsSymlinkIntoRemappedMount(t *testing.T) {
	root, hostSource := resolvedTempDir(t), resolvedTempDir(t)
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(nested, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	gate := NewMutationGate()
	if err := gate.Verify(root, []ContainerMount{
		{Type: "bind", Source: root, Destination: root},
		{Type: "bind", Source: hostSource, Destination: nested},
	}); err != nil {
		t.Fatal(err)
	}
	project := localComposeProject()
	project.WorkingDir = root
	service := project.Services["web"]
	service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeBind, Source: alias, Target: "/data"}}
	project.Services["web"] = service
	up := &testComposeUp{}
	executor := &ComposeExecutor{up: up, identity: fixedComposeIdentity("engine"), mutationGate: gate}
	err := executor.ApplyUpdate(context.Background(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
	if !errors.Is(err, ErrDockerPathUnverified) || up.calls != 0 {
		t.Fatalf("symlink into remapped mount reached Compose: err=%v calls=%d", err, up.calls)
	}
}

func TestComposeApplyUpdateChecksSelectedNamedVolumes(t *testing.T) {
	for _, tt := range []struct {
		name     string
		config   types.VolumeConfig
		observed volume.Volume
		err      error
		wantErr  error
	}{
		{"ordinary local", types.VolumeConfig{Name: "data"}, volume.Volume{Name: "data", Driver: "local"}, nil, nil},
		{"new local", types.VolumeConfig{Name: "data"}, volume.Volume{}, errdefs.ErrNotFound, nil},
		{"configured host bind", types.VolumeConfig{Name: "data", DriverOpts: types.Options{"type": "none", "o": "bind", "device": "/outside"}}, volume.Volume{}, nil, ErrComposeUnsupported},
		{"configured custom driver", types.VolumeConfig{Name: "data", Driver: "plugin"}, volume.Volume{}, nil, ErrComposeUnsupported},
		{"existing host bind", types.VolumeConfig{Name: "data"}, volume.Volume{Name: "data", Driver: "local", Options: map[string]string{"type": "none", "o": "bind", "device": "/outside"}}, nil, ErrDockerPathUnverified},
		{"external missing", types.VolumeConfig{Name: "data", External: true}, volume.Volume{}, errdefs.ErrNotFound, ErrDockerPathUnverified},
		{"mismatched volume", types.VolumeConfig{Name: "data"}, volume.Volume{Name: "other", Driver: "local"}, nil, ErrDockerPathUnverified},
		{"unknown driver", types.VolumeConfig{Name: "data"}, volume.Volume{Name: "data", Driver: "plugin"}, nil, ErrDockerPathUnverified},
		{"inspection failed", types.VolumeConfig{Name: "data"}, volume.Volume{}, errors.New("unavailable"), ErrDockerPathUnverified},
	} {
		t.Run(tt.name, func(t *testing.T) {
			project := localComposeProject()
			service := project.Services["web"]
			service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Source: "data", Target: "/data"}}
			project.Services["web"] = service
			project.Services["worker"] = types.ServiceConfig{
				Name: "worker", ContainerSpec: types.ContainerSpec{
					Image:   "example/worker:v1",
					Volumes: []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Source: "unused", Target: "/data"}},
				},
			}
			project.Volumes = types.Volumes{
				"data":   tt.config,
				"unused": {Name: "unused", DriverOpts: types.Options{"device": "/outside"}},
			}
			up := &testComposeUp{}
			executor := &ComposeExecutor{
				up: up, identity: fixedComposeIdentity("engine"), mutationGate: testMutationGate(t),
				containers: testContainerLister{},
				volumes:    testVolumeInspector{result: client.VolumeInspectResult{Volume: tt.observed}, err: tt.err},
			}
			err := executor.ApplyUpdate(t.Context(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
			if !errors.Is(err, tt.wantErr) || (err == nil) != (up.calls == 1) {
				t.Fatalf("named volume outcome: err=%v calls=%d, want %v", err, up.calls, tt.wantErr)
			}
		})
	}
}

func TestComposeApplyUpdateChecksInheritedMounts(t *testing.T) {
	root, outside := resolvedTempDir(t), resolvedTempDir(t)
	tests := []struct {
		name       string
		mount      container.MountPoint
		observed   volume.Volume
		listErr    error
		other      bool
		volumeFrom bool
		wantErr    error
	}{
		{name: "inside bind", mount: container.MountPoint{Type: mount.TypeBind, Source: root}},
		{name: "outside bind", mount: container.MountPoint{Type: mount.TypeBind, Source: outside}, wantErr: ErrComposeUnsupported},
		{name: "anonymous local volume", mount: container.MountPoint{Type: mount.TypeVolume, Name: "anonymous"}, observed: volume.Volume{Name: "anonymous", Driver: "local"}},
		{name: "bind-backed inherited volume", mount: container.MountPoint{Type: mount.TypeVolume, Name: "anonymous"}, observed: volume.Volume{Name: "anonymous", Driver: "local", Options: map[string]string{"device": outside}}, wantErr: ErrDockerPathUnverified},
		{name: "uninspectable inherited volume", mount: container.MountPoint{Type: mount.TypeVolume, Name: "anonymous"}, wantErr: ErrDockerPathUnverified},
		{name: "tmpfs", mount: container.MountPoint{Type: mount.TypeTmpfs}},
		{name: "unknown mount", mount: container.MountPoint{Type: "unknown"}, wantErr: ErrDockerPathUnverified},
		{name: "other service", mount: container.MountPoint{Type: mount.TypeBind, Source: outside}, other: true},
		{name: "list failure", listErr: errors.New("private detail"), wantErr: ErrDockerPathUnverified},
		{name: "volumes from", volumeFrom: true, wantErr: ErrComposeUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := localComposeProject()
			project.WorkingDir = root
			service := project.Services["web"]
			if tt.volumeFrom {
				service.VolumesFrom = []string{"container:other"}
			}
			project.Services["web"] = service
			serviceName := "web"
			if tt.other {
				serviceName = "other"
			}
			up := &testComposeUp{}
			executor := &ComposeExecutor{
				up: up, identity: fixedComposeIdentity("engine"), mutationGate: testMutationGate(t),
				containers: testContainerLister{err: tt.listErr, result: client.ContainerListResult{Items: []container.Summary{{
					Labels: map[string]string{api.ProjectLabel: project.Name, api.ServiceLabel: serviceName},
					Mounts: []container.MountPoint{tt.mount},
				}}}},
				volumes: testVolumeInspector{result: client.VolumeInspectResult{Volume: tt.observed}},
			}
			err := executor.ApplyUpdate(t.Context(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
			if !errors.Is(err, tt.wantErr) || (err == nil) != (up.calls == 1) {
				t.Fatalf("inherited mount outcome: err=%v calls=%d, want %v", err, up.calls, tt.wantErr)
			}
		})
	}
}

func TestComposeApplyUpdateInspectsDockerVolumes(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Compose execution boundary currently uses Unix sockets")
	}
	for _, tt := range []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{"missing local volume", http.StatusNotFound, `{"message":"not found"}`, nil},
		{"existing bind-backed volume", http.StatusOK, `{"Name":"data","Driver":"local","Options":{"type":"none","o":"bind","device":"/outside"}}`, ErrDockerPathUnverified},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("unix", testutil.SocketPath(t))
			if err != nil {
				t.Fatal(err)
			}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/_ping":
					w.Header().Set("API-Version", "1.51")
				case strings.HasSuffix(r.URL.Path, "/volumes/data"):
					w.WriteHeader(tt.status)
					_, _ = io.WriteString(w, tt.body)
				case strings.HasSuffix(r.URL.Path, "/containers/json"):
					if r.URL.Query().Get("all") != "1" || !strings.Contains(r.URL.Query().Get("filters"), api.ProjectLabel+"=example") {
						t.Errorf("container list did not select the whole project: %s", r.URL.RawQuery)
					}
					_, _ = io.WriteString(w, `[]`)
				default:
					http.Error(w, "unexpected request", http.StatusInternalServerError)
				}
			})}
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(func() { _ = server.Close() })
			executor, err := NewComposeExecutor(listener.Addr().String(), testMutationGate(t))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = executor.Close() })
			up := &testComposeUp{}
			executor.up, executor.identity = up, fixedComposeIdentity("engine")
			project := localComposeProject()
			service := project.Services["web"]
			service.Volumes = []types.ServiceVolumeConfig{{Type: types.VolumeTypeVolume, Source: "data", Target: "/data"}}
			project.Services["web"] = service
			project.Volumes = types.Volumes{"data": {Name: "data"}}
			err = executor.ApplyUpdate(t.Context(), "engine", project, []UpdateService{{Name: "web", Replicas: 1}})
			if !errors.Is(err, tt.wantErr) || (err == nil) != (up.calls == 1) {
				t.Fatalf("Docker volume outcome: err=%v calls=%d, want %v", err, up.calls, tt.wantErr)
			}
		})
	}
}

func TestComposeSDKApplyUpdateCreatesAndStartsOnlySelectedService(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Compose execution boundary currently uses Unix sockets")
	}
	socket := testutil.SocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var requests []string
	var createdImage string
	var createdLabels map[string]string
	var creates int
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1.40/info":
			_, _ = io.WriteString(w, `{"ID":"test-engine"}`)
		case r.URL.Path == "/_ping":
			w.Header().Set("API-Version", "1.51")
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/images/") && strings.HasSuffix(r.URL.Path, "/json"):
			_, _ = io.WriteString(w, `{"Id":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","Os":"linux","Architecture":"amd64","Config":{}}`)
		case r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/containers/json") || strings.HasSuffix(r.URL.Path, "/networks")):
			_, _ = io.WriteString(w, `[]`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/volumes"):
			_, _ = io.WriteString(w, `{"Volumes":[]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/containers/create"):
			var body struct {
				Image  string
				Labels map[string]string
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			createdImage = body.Image
			createdLabels = body.Labels
			creates++
			time.Sleep(dockerResponseHeaderTimeout + 100*time.Millisecond)
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"Id":"test-container","Warnings":[]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/containers/test-container/json"):
			_, _ = io.WriteString(w, `{"Id":"test-container","Name":"/example-web-1","Config":{"Image":"example/web:v1"},"State":{"Status":"created"},"HostConfig":{},"NetworkSettings":{"Networks":{}}}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/containers/test-container/start"):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	executor, err := NewComposeExecutor(socket, testMutationGate(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = executor.Close() })
	project := localComposeProject()
	web := project.Services["web"]
	web.DependsOn = types.DependsOnConfig{"worker": {Required: true}}
	project.Services["web"] = web
	project.Services["api"] = types.ServiceConfig{
		Name: "api", ContainerSpec: types.ContainerSpec{
			Image: "example/api:v1", PullPolicy: types.PullPolicyNever,
		},
	}
	project.DisabledServices = types.Services{"worker": {
		Name: "worker", ContainerSpec: types.ContainerSpec{
			Image: "example/worker:v1", PullPolicy: types.PullPolicyNever,
		},
	}}
	saved, err := discovery.MarshalConfiguration(project)
	if err != nil {
		t.Fatal(err)
	}
	project, err = discovery.UnmarshalConfiguration(saved)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	progress := &testComposeProgress{}
	ctx, err = WithComposeProgress(ctx, progress)
	if err != nil {
		t.Fatal(err)
	}
	err = executor.ApplyUpdate(ctx, "test-engine", project, []UpdateService{{Name: "web", Replicas: 1}})
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		t.Fatalf("Compose SDK Update failed: %v; requests=%v", err, requests)
	}
	progress.mu.Lock()
	defer progress.mu.Unlock()
	if len(progress.starts) == 0 || len(progress.finished) == 0 || len(progress.resources) == 0 {
		t.Fatalf("Compose SDK did not emit progress: starts=%v finished=%v resources=%v",
			progress.starts, progress.finished, progress.resources)
	}
	if creates != 1 || createdImage != "example/web:v1" {
		t.Fatalf("creates = %d, image = %q; requests=%v", creates, createdImage, requests)
	}
	if createdLabels[api.ProjectLabel] != "example" || createdLabels[api.ServiceLabel] != "web" ||
		createdLabels[api.OneoffLabel] != "False" || createdLabels[api.ContainerNumberLabel] != "1" ||
		createdLabels[api.WorkingDirLabel] != project.WorkingDir || createdLabels[api.ConfigFilesLabel] != strings.Join(project.ComposeFiles, ",") {
		t.Fatalf("saved project did not create an identifiable Compose container: %#v", createdLabels)
	}
	var starts int
	for _, request := range requests {
		if strings.HasSuffix(request, "/containers/test-container/start") {
			starts++
		}
		if strings.HasPrefix(request, "POST ") &&
			!strings.HasSuffix(request, "/containers/create") &&
			!strings.HasSuffix(request, "/containers/test-container/start") {
			t.Fatalf("unexpected SDK mutation: %s", request)
		}
	}
	if starts != 1 {
		t.Fatalf("starts = %d; requests=%v", starts, requests)
	}
}

func TestComposeSDKUsesConfiguredSocketAndReportsFailure(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Compose execution boundary currently uses Unix sockets")
	}
	socket := testutil.SocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var sdkRequests []string
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1.40/info" {
			_, _ = w.Write([]byte(`{"ID":"test-engine"}`))
			return
		}
		mu.Lock()
		sdkRequests = append(sdkRequests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/_ping" {
			w.Header().Set("API-Version", "1.51")
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Error(w, "private daemon detail", http.StatusInternalServerError)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:1")
	t.Setenv("DOCKER_CONFIG", filepath.Join(t.TempDir(), "unavailable"))
	executor, err := NewComposeExecutor(socket, testMutationGate(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = executor.Close() })
	err = executor.Up(context.Background(), "test-engine", localComposeProject(), false, false)
	if !errors.Is(err, ErrComposeOutcomeUncertain) || strings.Contains(err.Error(), "private daemon detail") {
		t.Fatalf("SDK failure not safely reported: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sdkRequests) == 0 {
		t.Fatal("Compose SDK did not reach the configured fake Docker socket")
	}
	for _, request := range sdkRequests {
		if !strings.HasPrefix(request, "GET ") && !strings.HasPrefix(request, "HEAD ") {
			t.Fatalf("unexpected mutation before fake daemon failure: %s", request)
		}
	}
}
