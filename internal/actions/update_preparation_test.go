package actions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type updateRuntimeFixture struct {
	snapshots []*runtime.Snapshot
	pulls     []string
	pullErr   map[string]error
	engine    string
	onPull    func(string)
}

func (d *updateRuntimeFixture) EngineID(context.Context) (string, error) {
	return d.engine, nil
}

func (d *updateRuntimeFixture) Snapshot(context.Context) (*runtime.Snapshot, error) {
	if len(d.snapshots) == 0 {
		return nil, errors.New("snapshot unavailable")
	}
	snapshot := d.snapshots[0]
	d.snapshots = d.snapshots[1:]
	return snapshot, nil
}

func (d *updateRuntimeFixture) PullImage(_ context.Context, image, platform string) error {
	d.pulls = append(d.pulls, image+"|"+platform)
	if d.onPull != nil {
		d.onPull(image)
	}
	return d.pullErr[image]
}

func updateCopy(id, service, state string) runtime.Container {
	return runtime.Container{ID: id, Project: "stack", Service: service, OneOff: "False", State: state, ImageID: "image-" + id, Replica: id}
}

func updateSnapshot(copies ...runtime.Container) *runtime.Snapshot {
	return &runtime.Snapshot{ByProject: map[string][]runtime.Container{"stack": copies}}
}

func updateService(image string) types.ServiceConfig {
	return types.ServiceConfig{ContainerSpec: types.ContainerSpec{Image: image}}
}

func updateJob() Job {
	return Job{Action: Update, EngineID: "engine", ProjectName: "stack"}
}

func TestPrepareUpdateNarrowsRunningTargetsAndPreparesInactiveServices(t *testing.T) {
	web, stopped, worker := updateCopy("one", "web", "running"), updateCopy("two", "web", "exited"), updateCopy("three", "worker", "running")
	later := updateCopy("four", "web", "running")
	project := &types.Project{
		Name: "stack", Environment: types.Mapping{"DOCKER_DEFAULT_PLATFORM": "linux/amd64"},
		Services:         types.Services{"web": updateService("web:v1"), "missing": updateService("missing:v1")},
		DisabledServices: types.Services{"worker": updateService("worker:v1")},
	}
	service := project.DisabledServices["worker"]
	service.Platform = "linux/arm64"
	project.DisabledServices["worker"] = service
	worker.State = "exited"
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(web, stopped, updateCopy("three", "worker", "running")),
		updateSnapshot(web, stopped, worker, later),
	}}
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(docker.pulls, []string{"missing:v1|linux/amd64", "web:v1|linux/amd64", "worker:v1|linux/arm64"}) {
		t.Fatalf("unexpected preparation scope or platform: %v", docker.pulls)
	}
	if !reflect.DeepEqual(report.InitialTargets, []UpdateCopy{{"web", "one"}, {"worker", "three"}}) ||
		!reflect.DeepEqual(report.EligibleTargets, []UpdateCopy{{"web", "one"}}) ||
		!reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{"worker", "three"}}) || report.ApplicationBlocked {
		t.Fatalf("unexpected targeting: %+v", report)
	}
}

func TestPrepareUpdateBarrierOnlyUsesRevalidatedTargets(t *testing.T) {
	for _, tt := range []struct {
		name         string
		fail         string
		stillRunning bool
		blocked      bool
	}{
		{"running target failed", "web:v1", true, true},
		{"missing service failed", "worker:v1", true, false},
		{"failed target stopped", "web:v1", false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			web := updateCopy("one", "web", "running")
			later := web
			if !tt.stillRunning {
				later.State = "exited"
			}
			docker := &updateRuntimeFixture{engine: "engine", pullErr: map[string]error{tt.fail: runtime.ErrImagePullFailed},
				snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(later)}}
			project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1"), "worker": updateService("worker:v1")}}
			report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
			if err != nil || report.ApplicationBlocked != tt.blocked {
				t.Fatalf("report=%+v err=%v", report, err)
			}
			found := false
			for _, service := range report.Services {
				if service.Status == ImageFailed {
					found = true
				}
			}
			if !found {
				t.Fatalf("failure not reported: %+v", report)
			}
		})
	}
}

func TestPrepareUpdateRefusesUnsupportedPoliciesAndBuilds(t *testing.T) {
	web := updateCopy("one", "web", "running")
	for _, service := range []types.ServiceConfig{
		{ContainerSpec: types.ContainerSpec{Image: "image", PullPolicy: "never"}},
		{ContainerSpec: types.ContainerSpec{Image: "image", PullPolicy: "missing"}},
		{ContainerSpec: types.ContainerSpec{Image: "image"}, WorkloadSpec: types.WorkloadSpec{Build: &types.BuildConfig{}}},
	} {
		project := &types.Project{Name: "stack", Services: types.Services{"web": service}}
		docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)}}
		report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
		if err != nil || len(docker.pulls) != 0 || !report.ApplicationBlocked || len(report.Services) != 1 || report.Services[0].Status != ImageUnsupported {
			t.Fatalf("unsupported configuration accepted: %+v %v", report, err)
		}
	}
}

func TestPrepareUpdateHandlesSharedImagePoliciesAndPlatforms(t *testing.T) {
	for _, tt := range []struct {
		name       string
		policy     string
		platform   string
		wantPulls  int
		wantStatus PreparationStatus
	}{
		{"same target", "", "", 1, ImagePrepared},
		{"protected policy", "never", "", 0, ImageUnsupported},
		{"different platform", "", "linux/arm64", 0, ImageUnsupported},
	} {
		t.Run(tt.name, func(t *testing.T) {
			first := updateService("alpine")
			second := updateService("docker.io/library/alpine:latest")
			second.PullPolicy, second.Platform = tt.policy, tt.platform
			project := &types.Project{Name: "stack", Services: types.Services{"one": first, "two": second}}
			docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(), updateSnapshot()}}
			report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
			if err != nil || len(docker.pulls) != tt.wantPulls || len(report.Services) != 2 ||
				report.Services[0].Status != tt.wantStatus || report.Services[1].Status != tt.wantStatus {
				t.Fatalf("shared target report=%+v pulls=%v err=%v", report, docker.pulls, err)
			}
		})
	}
}

func TestPrepareUpdateStopsOnUncertainPullOrEngineChange(t *testing.T) {
	project := &types.Project{Name: "stack", Services: types.Services{"a": updateService("a"), "b": updateService("b")}}
	for _, change := range []bool{false, true} {
		docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot()},
			pullErr: map[string]error{"a": runtime.ErrImagePullUncertain}}
		if change {
			docker.pullErr = nil
			docker.onPull = func(string) { docker.engine = "different" }
		}
		report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
		if !errors.Is(err, ErrUpdateUncertain) || len(docker.pulls) != 1 || len(report.Services) != 1 || report.Services[0].Status != ImageUncertain {
			t.Fatalf("uncertainty not preserved: %+v %v pulls=%v", report, err, docker.pulls)
		}
	}
}

func TestPrepareUpdateCancellationAfterPullIsUncertain(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot()},
		onPull: func(string) { cancel() }}
	report, err := PrepareUpdate(ctx, updateJob(), project, docker)
	if !errors.Is(err, ErrUpdateUncertain) || !report.ApplicationBlocked || len(report.Services) != 1 || report.Services[0].Status != ImageUncertain {
		t.Fatalf("cancelled preparation reported as complete: %+v %v", report, err)
	}
}

func TestPrepareUpdateExcludesReplacedAndChangedCopies(t *testing.T) {
	before := updateCopy("one", "web", "running")
	after := before
	after.ImageID = "different"
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("image")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(before), updateSnapshot(after, updateCopy("two", "web", "running"))}}
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil || len(report.EligibleTargets) != 0 || !reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{"web", "one"}}) {
		t.Fatalf("changed or new copy was eligible: %+v %v", report, err)
	}
}

func TestPrepareUpdateRefusesUnverifiedRuntimeIdentity(t *testing.T) {
	copy := updateCopy("one", "web", "running")
	copy.OneOff = ""
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("image")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(copy)}}
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if !errors.Is(err, ErrUpdateContext) || !report.ApplicationBlocked || len(docker.pulls) != 0 {
		t.Fatalf("unverified copy accepted: %+v %v", report, err)
	}
}

func TestPrepareUpdateUsesDockerPullAndSnapshotBoundaries(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Docker runtime uses Unix sockets")
	}
	socket := filepath.Join(t.TempDir(), "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var pulls []string
	snapshotCalls := 0
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1.40/info":
			_, _ = io.WriteString(w, `{"ID":"engine"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1.40/containers/json":
			snapshotCalls++
			state := "running"
			if snapshotCalls == 2 {
				state = "exited"
			}
			_ = json.NewEncoder(w).Encode([]any{map[string]any{
				"Id": "id", "ImageID": "sha256:example", "State": state,
				"Labels": map[string]string{"com.docker.compose.project": "stack", "com.docker.compose.service": "web",
					"com.docker.compose.oneoff": "False", "com.docker.compose.container-number": "1"},
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1.40/images/create":
			ref := r.URL.Query().Get("fromImage")
			pulls = append(pulls, ref)
			if strings.Contains(ref, "/worker") {
				_, _ = io.WriteString(w, `{"error":"private daemon detail"}`+"\n")
			} else {
				_, _ = io.WriteString(w, `{"status":"Status: Downloaded newer image for web:latest"}`+"\n")
			}
		default:
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web")},
		DisabledServices: types.Services{"worker": updateService("worker")}}
	report, err := PrepareUpdate(t.Context(), updateJob(), project, runtime.NewClient(socket))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{"web", "id"}}) ||
		len(report.EligibleTargets) != 0 || report.ApplicationBlocked ||
		!reflect.DeepEqual(report.Services, []UpdateServicePreparation{{"web", ImagePrepared}, {"worker", ImageFailed}}) {
		t.Fatalf("unexpected report: %+v", report)
	}
	mu.Lock()
	defer mu.Unlock()
	if snapshotCalls != 2 || !reflect.DeepEqual(pulls, []string{"index.docker.io/library/web", "index.docker.io/library/worker"}) {
		t.Fatalf("snapshots=%d pulls=%v", snapshotCalls, pulls)
	}
}
