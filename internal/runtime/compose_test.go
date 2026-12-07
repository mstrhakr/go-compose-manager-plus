package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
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

func (i *testComposeIdentity) EngineID(context.Context) (string, error) {
	if i.err != nil || len(i.ids) == 0 {
		return "", i.err
	}
	id := i.ids[0]
	i.ids = i.ids[1:]
	return id, nil
}

func localComposeProject() *types.Project {
	return &types.Project{
		Name: "example", WorkingDir: "/fixture", ComposeFiles: []string{"/fixture/compose.yaml"},
		Services: types.Services{"web": {
			Name: "web",
			ContainerSpec: types.ContainerSpec{
				Image: "example/web:v1", PullPolicy: types.PullPolicyNever,
			},
		}},
	}
}

func TestComposeUpUsesConfirmedProjectAndNativeOptions(t *testing.T) {
	up := &testComposeUp{mutate: func(p *types.Project) {
		p.Services["other"] = types.ServiceConfig{Name: "other"}
	}}
	identity := &testComposeIdentity{ids: []string{"engine", "engine"}}
	executor := &ComposeExecutor{up: up, identity: identity}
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
		labels[api.WorkingDirLabel] != "/fixture" || labels[api.ConfigFilesLabel] != "/fixture/compose.yaml" {
		t.Fatalf("Compose identity labels are missing or inconsistent: %#v", labels)
	}
	if project.Services["web"].CustomLabels[api.ProjectLabel] != "incorrect" {
		t.Fatal("SDK identity labels changed the saved project")
	}
	if _, changed := project.Services["other"]; changed {
		t.Fatal("SDK mutated the saved project")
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
			executor := &ComposeExecutor{up: up, identity: identity}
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
			executor := &ComposeExecutor{up: up, identity: &testComposeIdentity{ids: tt.ids, err: tt.identityErr}}
			err := executor.Up(context.Background(), "engine", localComposeProject(), false, false)
			if !errors.Is(err, tt.want) || strings.Contains(err.Error(), "private") || up.calls != tt.calls {
				t.Fatalf("err=%v calls=%d", err, up.calls)
			}
		})
	}
}

func TestComposeSDKUpCreatesAndStartsSelectedService(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Compose execution boundary currently uses Unix sockets")
	}
	socket := filepath.Join(t.TempDir(), "docker.sock")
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
	executor, err := NewComposeExecutor(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = executor.Close() })
	project := localComposeProject()
	project.DisabledServices = types.Services{"worker": {
		Name: "worker", ContainerSpec: types.ContainerSpec{Image: "example/worker:v1"},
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
	err = executor.Up(ctx, "test-engine", project, false, false)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		t.Fatalf("Compose SDK Up failed: %v; requests=%v", err, requests)
	}
	if creates != 1 || createdImage != "example/web:v1" {
		t.Fatalf("creates = %d, image = %q; requests=%v", creates, createdImage, requests)
	}
	if createdLabels[api.ProjectLabel] != "example" || createdLabels[api.ServiceLabel] != "web" ||
		createdLabels[api.OneoffLabel] != "False" || createdLabels[api.ContainerNumberLabel] != "1" ||
		createdLabels[api.WorkingDirLabel] != "/fixture" || createdLabels[api.ConfigFilesLabel] != "/fixture/compose.yaml" {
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
	socket := filepath.Join(t.TempDir(), "docker.sock")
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
	executor, err := NewComposeExecutor(socket)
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
