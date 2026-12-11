package actions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/testutil"
)

type updateRuntimeFixture struct {
	snapshots []*runtime.Snapshot
	pulls     []string
	pullErr   map[string]error
	local     map[string]bool
	localErr  error
	lookups   []string
	engine    string
	onPull    func(string)
	onLookup  func(string)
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

func (d *updateRuntimeFixture) LocalImageAvailable(_ context.Context, image, platform string) (bool, error) {
	d.lookups = append(d.lookups, image+"|"+platform)
	if d.onLookup != nil {
		d.onLookup(image)
	}
	return d.local[image], d.localErr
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
	web, worker := updateCopy("one", "web", "running"), updateCopy("three", "worker", "running")
	later := updateCopy("four", "new", "running")
	project := &types.Project{
		Name: "stack", Environment: types.Mapping{"DOCKER_DEFAULT_PLATFORM": "linux/amd64"},
		Services:         types.Services{"web": updateService("web:v1"), "missing": updateService("missing:v1")},
		DisabledServices: types.Services{"worker": updateService("worker:v1"), "new": updateService("new:v1")},
	}
	service := project.DisabledServices["worker"]
	service.Platform = "linux/arm64"
	project.DisabledServices["worker"] = service
	worker.State = "exited"
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(web, updateCopy("three", "worker", "running")),
		updateSnapshot(web, worker, later),
	}}
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(docker.pulls, []string{"missing:v1|linux/amd64", "new:v1|linux/amd64", "web:v1|linux/amd64", "worker:v1|linux/arm64"}) {
		t.Fatalf("unexpected preparation scope or platform: %v", docker.pulls)
	}
	if !reflect.DeepEqual(report.InitialTargets, []UpdateCopy{{"web", "one"}, {"worker", "three"}}) ||
		!reflect.DeepEqual(report.EligibleTargets, []UpdateCopy{{"web", "one"}}) ||
		!reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{"worker", "three"}}) ||
		!reflect.DeepEqual(report.ApplicationTargets, []UpdateServiceTarget{{Service: "web", Replicas: 1}}) ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{{Service: "worker", Reason: "replica_set_changed"}}) ||
		report.ApplicationBlocked {
		t.Fatalf("unexpected targeting: %+v", report)
	}
}

func TestPrepareUpdateSkipsWholeMixedServiceAndContinuesOthers(t *testing.T) {
	webOne := updateCopy("web-1", "web", "running")
	webTwo := updateCopy("web-2", "web", "exited")
	api := updateCopy("api-1", "api", "running")
	project := &types.Project{Name: "stack", Services: types.Services{
		"api": updateService("api:v1"), "web": updateService("web:v1"),
	}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(webOne, webTwo, api), updateSnapshot(webOne, webTwo, api),
	}}

	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.InitialTargets, []UpdateCopy{{Service: "api", ContainerID: "api-1"}}) ||
		!reflect.DeepEqual(report.EligibleTargets, report.InitialTargets) ||
		!reflect.DeepEqual(report.ApplicationTargets, []UpdateServiceTarget{{Service: "api", Replicas: 1}}) ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{{Service: "web", Reason: "mixed_replicas"}}) ||
		report.ApplicationBlocked || len(docker.pulls) != 2 {
		t.Fatalf("mixed service was not excluded independently: report=%+v pulls=%v", report, docker.pulls)
	}
}

func TestPrepareUpdateRejectsDuplicateContainerIdentityAcrossServices(t *testing.T) {
	first := updateCopy("duplicate", "web", "running")
	second := updateCopy("duplicate", "api", "running")
	project := &types.Project{Name: "stack", Services: types.Services{
		"api": updateService("api:v1"), "web": updateService("web:v1"),
	}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(first, second),
	}}

	if _, err := PrepareUpdate(t.Context(), updateJob(), project, docker); !errors.Is(err, ErrUpdateContext) {
		t.Fatalf("duplicate container identity was accepted: %v", err)
	}
}

func TestPrepareUpdateIgnoresUnconfiguredProjectContainers(t *testing.T) {
	web := updateCopy("web-1", "web", "running")
	orphan := updateCopy("orphan-1", "removed", "exited")
	orphan.OneOff = ""
	orphan.ImageID = ""
	project := &types.Project{Name: "stack", Services: types.Services{"web": updateService("web:v1")}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(web, orphan), updateSnapshot(web, orphan),
	}}

	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil || !reflect.DeepEqual(report.ApplicationTargets, []UpdateServiceTarget{{Service: "web", Replicas: 1}}) {
		t.Fatalf("unconfigured project container affected targeting: report=%+v err=%v", report, err)
	}
}

func TestPrepareUpdateSkipsWholeServiceIfReplicasBecomeMixed(t *testing.T) {
	webOne := updateCopy("web-1", "web", "running")
	webTwo := updateCopy("web-2", "web", "running")
	api := updateCopy("api-1", "api", "running")
	stoppedWeb := webTwo
	stoppedWeb.State = "exited"
	project := &types.Project{Name: "stack", Services: types.Services{
		"api": updateService("api:v1"), "web": updateService("web:v1"),
	}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{
		updateSnapshot(webOne, webTwo, api), updateSnapshot(webOne, stoppedWeb, api),
	}}

	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.EligibleTargets, []UpdateCopy{{Service: "api", ContainerID: "api-1"}}) ||
		!reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{Service: "web", ContainerID: "web-1"}, {Service: "web", ContainerID: "web-2"}}) ||
		!reflect.DeepEqual(report.ApplicationTargets, []UpdateServiceTarget{{Service: "api", Replicas: 1}}) ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{{Service: "web", Reason: "mixed_replicas"}}) {
		t.Fatalf("mixed service replicas were partially selected: %+v", report)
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
		{ContainerSpec: types.ContainerSpec{Image: "image", PullPolicy: "daily"}},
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

func TestPrepareUpdateHonorsExplicitLocalImagePolicies(t *testing.T) {
	for _, tt := range []struct {
		name        string
		image       string
		policy      string
		available   bool
		lookupErr   error
		wantStatus  PreparationStatus
		wantLookups int
		wantPulls   int
	}{
		{"never cached", "web:v1", "never", true, nil, ImagePrepared, 1, 0},
		{"never absent", "web:v1", "never", false, nil, ImageFailed, 1, 0},
		{"never lookup failure", "web:v1", "never", false, errors.New("private error"), ImageFailed, 1, 0},
		{"missing cached", "web:v1", "missing", true, nil, ImagePrepared, 1, 0},
		{"missing absent", "web:v1", "missing", false, nil, ImagePrepared, 1, 1},
		{"alias cached", "web:v1", "if_not_present", true, nil, ImagePrepared, 1, 0},
		{"missing latest", "web:latest", "missing", true, nil, ImagePrepared, 0, 1},
		{"missing implicit latest", "web", "missing", true, nil, ImagePrepared, 0, 1},
		{"missing lookup failure", "web:v1", "missing", false, errors.New("private error"), ImageFailed, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := updateService(tt.image)
			service.PullPolicy = tt.policy
			project := &types.Project{Name: "stack", Services: types.Services{"web": service}}
			web := updateCopy("one", "web", "running")
			docker := &updateRuntimeFixture{
				engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(web), updateSnapshot(web)},
				local: map[string]bool{tt.image: tt.available}, localErr: tt.lookupErr,
			}
			report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
			if err != nil || len(report.Services) != 1 || report.Services[0].Status != tt.wantStatus ||
				len(docker.lookups) != tt.wantLookups || len(docker.pulls) != tt.wantPulls ||
				report.ApplicationBlocked != (tt.wantStatus != ImagePrepared) {
				t.Fatalf("report=%+v lookups=%v pulls=%v err=%v", report, docker.lookups, docker.pulls, err)
			}
			if tt.lookupErr != nil && report.Services[0].Problem != "local_image_unverified" ||
				tt.policy == "never" && !tt.available && tt.lookupErr == nil && report.Services[0].Problem != "local_image_unavailable" {
				t.Fatalf("local image failure not explained: %+v", report.Services)
			}
		})
	}
}

func TestPrepareUpdateStopsWhenEngineChangesDuringLocalLookup(t *testing.T) {
	service := updateService("web:v1")
	service.PullPolicy = "missing"
	project := &types.Project{Name: "stack", Services: types.Services{"web": service}}
	docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot()}}
	docker.onLookup = func(string) { docker.engine = "other" }
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if !errors.Is(err, ErrUpdateContext) || !report.ApplicationBlocked || len(docker.pulls) != 0 ||
		len(report.Services) != 1 || report.Services[0].Status != ImageFailed {
		t.Fatalf("changed engine was accepted: %+v %v", report, err)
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
	socket := testutil.SocketPath(t)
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
	docker := runtime.NewClient(socket)
	gate := runtime.NewMutationGate()
	if err := gate.Verify("/", []runtime.ContainerMount{{Type: "bind", Source: "/", Destination: "/"}}); err != nil {
		t.Fatal(err)
	}
	docker.SetMutationGate(gate)
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.ExcludedTargets, []UpdateCopy{{"web", "id"}}) ||
		len(report.EligibleTargets) != 0 || report.ApplicationBlocked ||
		!reflect.DeepEqual(report.Services, []UpdateServicePreparation{{Service: "web", Status: ImagePrepared}, {Service: "worker", Status: ImageFailed}}) {
		t.Fatalf("unexpected report: %+v", report)
	}
	mu.Lock()
	defer mu.Unlock()
	if snapshotCalls != 2 || !reflect.DeepEqual(pulls, []string{"index.docker.io/library/web", "index.docker.io/library/worker"}) {
		t.Fatalf("snapshots=%d pulls=%v", snapshotCalls, pulls)
	}
}

func TestPrepareUpdateUsesLocalPolicyDockerBoundaries(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("Docker runtime uses Unix sockets")
	}
	socket := testutil.SocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var inspections, pulls []string
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1.40/info":
			_, _ = io.WriteString(w, `{"ID":"engine","OSType":"linux","Architecture":"amd64"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1.40/containers/json":
			_, _ = io.WriteString(w, `[{"Id":"id","ImageID":"sha256:example","State":"running","Labels":{"com.docker.compose.project":"stack","com.docker.compose.service":"web","com.docker.compose.oneoff":"False","com.docker.compose.container-number":"1"}}]`)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/images/") && strings.HasSuffix(r.URL.Path, "/json"):
			inspections = append(inspections, r.URL.Path)
			if strings.Contains(r.URL.Path, "/web:v1/") {
				_, _ = io.WriteString(w, `{"Id":"sha256:`+strings.Repeat("a", 64)+`","Os":"linux","Architecture":"amd64"}`)
			} else {
				http.NotFound(w, r)
			}
		case r.Method == http.MethodPost && r.URL.Path == "/v1.40/images/create":
			pulls = append(pulls, r.URL.Query().Get("fromImage"))
			_, _ = io.WriteString(w, `{"status":"Status: Downloaded newer image for app:v1"}`+"\n")
		default:
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	web, app, worker := updateService("web:v1"), updateService("app:v1"), updateService("worker:v1")
	web.PullPolicy, app.PullPolicy, worker.PullPolicy = "missing", "if_not_present", "never"
	project := &types.Project{Name: "stack", Services: types.Services{"web": web, "app": app},
		DisabledServices: types.Services{"worker": worker}}
	docker := runtime.NewClient(socket)
	gate := runtime.NewMutationGate()
	if err := gate.Verify("/", []runtime.ContainerMount{{Type: "bind", Source: "/", Destination: "/"}}); err != nil {
		t.Fatal(err)
	}
	docker.SetMutationGate(gate)
	report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
	if err != nil || report.ApplicationBlocked ||
		!reflect.DeepEqual(report.Services, []UpdateServicePreparation{
			{Service: "app", Status: ImagePrepared}, {Service: "web", Status: ImagePrepared},
			{Service: "worker", Status: ImageFailed, Problem: "local_image_unavailable"},
		}) {
		t.Fatalf("local policy report=%+v err=%v", report, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(inspections) != 3 || !reflect.DeepEqual(pulls, []string{"index.docker.io/library/app"}) {
		t.Fatalf("inspections=%v pulls=%v", inspections, pulls)
	}
}

func TestPrepareUpdateSharesEquivalentMissingPolicies(t *testing.T) {
	for _, tt := range []struct {
		name     string
		localErr error
		status   PreparationStatus
		problem  string
	}{
		{"cached", nil, ImagePrepared, ""},
		{"unverified", errors.New("private error"), ImageFailed, "local_image_unverified"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			first, second := updateService("alpine:v1"), updateService("docker.io/library/alpine:v1")
			first.PullPolicy, second.PullPolicy = "missing", "if_not_present"
			project := &types.Project{Name: "stack", Services: types.Services{"a": first, "b": second}}
			docker := &updateRuntimeFixture{engine: "engine", snapshots: []*runtime.Snapshot{updateSnapshot(), updateSnapshot()},
				local: map[string]bool{"alpine:v1": true}, localErr: tt.localErr}
			report, err := PrepareUpdate(t.Context(), updateJob(), project, docker)
			if err != nil || len(docker.lookups) != 1 || len(docker.pulls) != 0 ||
				!reflect.DeepEqual(report.Services, []UpdateServicePreparation{
					{Service: "a", Status: tt.status, Problem: tt.problem}, {Service: "b", Status: tt.status, Problem: tt.problem},
				}) {
				t.Fatalf("equivalent policies report=%+v lookups=%v pulls=%v err=%v", report, docker.lookups, docker.pulls, err)
			}
		})
	}
}
