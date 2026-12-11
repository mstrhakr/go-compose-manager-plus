package actions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type liveUpdateInterleaving struct {
	*runtime.Client
	snapshots int
	before    func()
}

func (d *liveUpdateInterleaving) Snapshot(ctx context.Context) (*runtime.Snapshot, error) {
	d.snapshots++
	if d.snapshots == 2 {
		d.before()
	}
	return d.Client.Snapshot(ctx)
}

func TestLiveDockerGuardedUpdate(t *testing.T) {
	if os.Getenv("CMP_LIVE_DOCKER") != "1" {
		t.Skip("set CMP_LIVE_DOCKER=1 and CMP_LIVE_ACK to the exact Docker socket path")
	}
	socket := os.Getenv("CMP_LIVE_ACK")
	if socket == "" || !filepath.IsAbs(socket) || filepath.Clean(socket) != socket {
		t.Fatal("CMP_LIVE_ACK must be the exact absolute Docker socket path")
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	projectName := "cmp-update-test-" + hex.EncodeToString(nonce[:])
	imageTag := projectName + ":fixture"
	t.Logf("fixture project: %s; image tag: %s", projectName, imageTag)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(root, "project")
	if err := os.Mkdir(projectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "DOCKER_CONFIG=" + root, "DOCKER_HOST=unix://" + socket}
	docker := func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Env = env
		output, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(output)), err
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := docker(ctx, args...)
		if err != nil {
			t.Fatalf("docker %s: %v: %s", args[0], err, out)
		}
		return out
	}
	mutationGate := runtime.NewMutationGate()
	if err := mutationGate.Verify(root, []runtime.ContainerMount{{Type: "bind", Source: root, Destination: root}}); err != nil {
		t.Fatal(err)
	}
	client := runtime.NewClient(socket)
	client.SetMutationGate(mutationGate)
	engineID, err := client.EngineID(ctx)
	if err != nil {
		t.Fatalf("verify fixture engine: %v", err)
	}
	ids := run("ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.project="+projectName)
	if ids != "" || run("image", "ls", "-q", "--filter", "reference="+imageTag) != "" {
		t.Fatal("refusing to reuse a nonempty fixture project or image tag")
	}
	baseImage := run("image", "inspect", "postgres:16-alpine", "--format", "{{.Id}}")
	if !regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(baseImage) {
		t.Fatal("the already-local postgres:16-alpine fixture image has an invalid ID")
	}

	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 45*time.Second)
		defer stop()
		currentID, err := client.EngineID(cleanupCtx)
		if err != nil || currentID != engineID {
			t.Errorf("fixture cleanup refused: Docker engine identity changed or is unavailable: %v", err)
			return
		}
		out, err := docker(cleanupCtx, "ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.project="+projectName)
		if err != nil {
			t.Errorf("fixture cleanup could not enumerate containers: %v: %s", err, out)
			return
		}
		found := strings.Fields(out)
		if len(found) > 16 {
			t.Errorf("fixture cleanup refused unexpected container count %d", len(found))
			return
		}
		for _, id := range found {
			if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(id) {
				t.Errorf("fixture cleanup refused invalid container ID %q", id)
				return
			}
			owner, err := docker(cleanupCtx, "inspect", "--format", `{{index .Config.Labels "cmp.test.owner"}}`, id)
			if err != nil || owner != projectName {
				t.Errorf("fixture cleanup refused unverified container %s: %v", id, err)
				return
			}
			volumes, err := docker(cleanupCtx, "inspect", "--format", `{{range .Mounts}}{{if eq .Type "volume"}}{{.Name}}{{"\n"}}{{end}}{{end}}`, id)
			if err != nil {
				t.Errorf("fixture cleanup could not inspect volumes for %s: %v", id, err)
				return
			}
			for _, volume := range strings.Fields(volumes) {
				if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(volume) {
					t.Errorf("fixture cleanup refused named volume %q", volume)
					return
				}
			}
			if output, err := docker(cleanupCtx, "rm", "-f", "-v", id); err != nil {
				t.Errorf("fixture cleanup failed for %s: %v: %s", id, err, output)
				return
			}
			for _, volume := range strings.Fields(volumes) {
				remaining, err := docker(cleanupCtx, "volume", "ls", "-q", "--filter", "name=^"+volume+"$")
				if err != nil || remaining != "" {
					t.Errorf("fixture cleanup could not verify removal of anonymous volume %s: %v", volume, err)
				}
			}
		}
		remaining, err := docker(cleanupCtx, "ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.project="+projectName)
		if err != nil || remaining != "" {
			t.Errorf("fixture cleanup could not verify container removal: %v: %s", err, remaining)
			return
		}
		image, err := docker(cleanupCtx, "image", "ls", "-q", "--filter", "reference="+imageTag)
		if err != nil {
			t.Errorf("fixture cleanup could not inspect image tag: %v", err)
			return
		}
		if image != "" {
			owner, err := docker(cleanupCtx, "image", "inspect", imageTag, "--format", `{{index .Config.Labels "cmp.test.owner"}}`)
			if err != nil || owner != projectName {
				t.Errorf("fixture cleanup refused unverified image %s: %v", imageTag, err)
				return
			}
			if output, err := docker(cleanupCtx, "image", "rm", imageTag); err != nil {
				t.Errorf("fixture image cleanup failed: %v: %s", err, output)
				return
			}
			remaining, err := docker(cleanupCtx, "image", "ls", "-q", "--filter", "reference="+imageTag)
			if err != nil || remaining != "" {
				t.Errorf("fixture cleanup could not verify image tag removal: %v: %s", err, remaining)
			}
		}
	})

	dockerfile := fmt.Sprintf("FROM %s\nLABEL cmp.test.owner=%s\n", baseImage, projectName)
	if err := os.WriteFile(filepath.Join(root, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		t.Fatal(err)
	}
	run("build", "--network=none", "--pull=false", "-t", imageTag, root)
	newImage := run("image", "inspect", imageTag, "--format", "{{.Id}}")
	if newImage == baseImage || !regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(newImage) {
		t.Fatal("fixture update image must have a distinct verified image ID")
	}

	composeFile := filepath.Join(projectDir, "compose.yaml")
	writeProject := func(image string) {
		t.Helper()
		service := fmt.Sprintf(`    image: %s
    pull_policy: never
    entrypoint: ["/bin/sleep"]
    command: ["3600"]
    network_mode: none
    read_only: true
    user: "65532:65532"
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    mem_limit: 64m
    cpus: 0.1
    pids_limit: 32
    tmpfs: ["/var/lib/postgresql/data"]
    labels:
      cmp.test.owner: %s
`, image, projectName)
		content := "name: " + projectName + "\nservices:\n" +
			"  web:\n" + service + "    depends_on: [stopped]\n" +
			"  mixed:\n" + service + "  stopped:\n" + service + "  missing:\n" + service
		if err := os.WriteFile(composeFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeProject("postgres:16-alpine")
	compose := []string{"compose", "--project-directory", projectDir, "-f", composeFile}
	run(append(compose, "up", "-d", "--no-deps", "--no-build", "--pull", "never", "--scale", "web=2", "--scale", "mixed=2", "web", "mixed")...)
	run(append(compose, "create", "--no-build", "--pull", "never", "stopped")...)
	snapshot := func() []runtime.Container {
		t.Helper()
		state, err := client.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return state.ByProject[projectName]
	}
	before := snapshot()
	var mixedID string
	for _, c := range before {
		if c.Service == "mixed" && c.Replica == "2" {
			mixedID = c.ID
		}
	}
	if mixedID == "" {
		t.Fatalf("missing second mixed replica: %+v", before)
	}
	run("stop", "-t", "1", mixedID)
	before = snapshot()
	byService := func(containers []runtime.Container) map[string][]runtime.Container {
		result := make(map[string][]runtime.Container)
		for _, c := range containers {
			result[c.Service] = append(result[c.Service], c)
		}
		for service := range result {
			sort.Slice(result[service], func(i, j int) bool { return result[service][i].ID < result[service][j].ID })
		}
		return result
	}
	initial := byService(before)
	if len(before) != 5 || len(initial["web"]) != 2 || len(initial["mixed"]) != 2 || len(initial["stopped"]) != 1 || len(initial["missing"]) != 0 ||
		initial["web"][0].State != "running" || initial["web"][1].State != "running" ||
		!(initial["mixed"][0].State == "running" && initial["mixed"][1].State == "exited" ||
			initial["mixed"][0].State == "exited" && initial["mixed"][1].State == "running") ||
		initial["stopped"][0].State != "created" {
		t.Fatalf("unexpected fixture starting state: %+v", initial)
	}
	writeProject(imageTag)
	project, err := discovery.ResolveActionProject(ctx, root, projectDir)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := discovery.MarshalConfiguration(project)
	if err != nil {
		t.Fatal(err)
	}
	project, err = discovery.UnmarshalConfiguration(saved)
	if err != nil {
		t.Fatal(err)
	}
	applier, err := runtime.NewComposeExecutor(socket, mutationGate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := applier.Close(); err != nil {
			t.Errorf("close Compose executor: %v", err)
		}
	}()
	state, report, err := ComposeUpdateExecutor(client, applier)(ctx, Job{Action: Update, EngineID: engineID, ProjectName: projectName}, project)
	if err != nil || state != Partial ||
		!reflect.DeepEqual(report.AppliedServices, []string{"web"}) ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{{Service: "mixed", Reason: "mixed_replicas"}}) {
		t.Fatalf("guarded Update outcome = %s, %+v, %v", state, report, err)
	}
	afterSnapshot := snapshot()
	after := byService(afterSnapshot)
	if len(afterSnapshot) != 5 || len(after["web"]) != 2 || len(after["missing"]) != 0 {
		t.Fatalf("Update changed service scale or created missing service: %+v", after)
	}
	for _, c := range after["web"] {
		if c.State != "running" || c.ImageID != newImage || c.ID == initial["web"][0].ID || c.ID == initial["web"][1].ID {
			t.Fatalf("web replica did not converge to new image: %+v", c)
		}
	}
	type observedCopy struct {
		ID, Name, Replica, State, ImageID string
	}
	projectCopies := func(copies []runtime.Container) []observedCopy {
		result := make([]observedCopy, 0, len(copies))
		for _, c := range copies {
			result = append(result, observedCopy{c.ID, c.Name, c.Replica, c.State, c.ImageID})
		}
		return result
	}
	for _, service := range []string{"mixed", "stopped"} {
		if !reflect.DeepEqual(projectCopies(initial[service]), projectCopies(after[service])) {
			t.Fatalf("protected service %s changed: before=%+v after=%+v", service, initial[service], after[service])
		}
	}

	var stoppedDuringPreparation map[string][]runtime.Container
	interleaved := &liveUpdateInterleaving{Client: client, before: func() {
		run("stop", "-t", "1", after["web"][0].ID)
		stoppedDuringPreparation = byService(snapshot())
	}}
	state, report, err = ComposeUpdateExecutor(interleaved, applier)(ctx, Job{Action: Update, EngineID: engineID, ProjectName: projectName}, project)
	if err != nil || state != Succeeded || len(report.AppliedServices) != 0 ||
		!reflect.DeepEqual(report.SkippedServices, []UpdateServiceSkip{
			{Service: "mixed", Reason: "mixed_replicas"}, {Service: "web", Reason: "mixed_replicas"},
		}) {
		t.Fatalf("revalidated Update outcome = %s, %+v, %v", state, report, err)
	}
	final := byService(snapshot())
	for _, service := range []string{"web", "mixed", "stopped", "missing"} {
		if !reflect.DeepEqual(projectCopies(stoppedDuringPreparation[service]), projectCopies(final[service])) {
			t.Fatalf("service %s changed after revalidation: before=%+v after=%+v", service, stoppedDuringPreparation[service], final[service])
		}
	}
}
