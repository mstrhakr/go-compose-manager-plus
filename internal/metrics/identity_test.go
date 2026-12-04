package metrics

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

func TestReplacementHistoryPersistsAndKeepsBoundaries(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	oldID, newID := strings.Repeat("a", 64), strings.Repeat("b", 64)
	identity := ContainerIdentity{EngineID: "engine", Project: "app", Service: "web", Replica: 1}
	cpu := 25.0
	samples := []Sample{
		{ContainerID: oldID, Identity: &identity, Observation: runtime.Observations{Time: start, CPUPercent: &cpu}},
		{ContainerID: newID, Identity: &identity, Observation: runtime.Observations{Time: start.Add(3 * time.Second)}},
	}
	for i, field := range []string{"engine", "project", "service", "replica", "unknown"} {
		other := identity
		switch field {
		case "engine":
			other.EngineID = "another-engine"
		case "project":
			other.Project = "another-project"
		case "service":
			other.Service = "another-service"
		case "replica":
			other.Replica = 2
		}
		sample := Sample{ContainerID: strings.Repeat(string(rune('0'+i)), 64), Identity: &other,
			Observation: runtime.Observations{Time: start.Add(time.Second), CPUPercent: &cpu}}
		if field == "unknown" {
			sample.Identity = nil
		}
		samples = append(samples, sample)
	}
	if err := store.Insert(ctx, samples); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	read := func(id string, want int) []ContainerChartSeries {
		t.Helper()
		got, err := store.SelectChartSeries(ctx, id, start, start.Add(6*time.Second), time.Second)
		if err != nil || len(got) != want {
			t.Fatalf("chart %q: %d series, want %d; %v", id, len(got), want, err)
		}
		return got
	}
	got := read(newID, 2)
	if got[0].ContainerID != oldID || got[1].ContainerID != newID ||
		got[0].Points[0].CPUPercent == nil || got[0].Points[1].CPUPercent != nil ||
		got[1].Points[0].CPUPercent != nil || got[1].Points[3].CPUPercent != nil {
		t.Fatalf("replacement boundaries or missing baseline changed: %#v", got)
	}
	read(oldID, 2)
	read("", len(samples))
	for _, sample := range samples[2:] {
		read(sample.ContainerID, 1)
	}
	conflict := identity
	conflict.EngineID = "another-engine"
	if err := store.Insert(ctx, []Sample{{ContainerID: newID, Identity: &conflict,
		Observation: runtime.Observations{Time: start.Add(5 * time.Second)}}}); err == nil {
		t.Fatal("conflicting physical identity accepted")
	}
	if err := store.Insert(ctx, []Sample{{ContainerID: oldID, Identity: &identity,
		Observation: runtime.Observations{Time: start.Add(4 * time.Second)}}}); err != nil {
		t.Fatal(err)
	}
	read(newID, 1) // Observed overlap makes the relationship ambiguous.
	if _, err := store.ExpireHistoryBefore(ctx, start.Add(4*time.Second)); err != nil {
		t.Fatal(err)
	}
	var identities int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM container_identities`).Scan(&identities); err != nil || identities != 1 {
		t.Fatalf("expired identities retained: %d, %v", identities, err)
	}
	if _, err := store.EvictOldestSamples(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM container_identities`).Scan(&identities); err != nil || identities != 0 {
		t.Fatalf("evicted identities retained: %d, %v", identities, err)
	}
}

func TestIdentityLookupFailureDoesNotBlockNumericCapture(t *testing.T) {
	ctx := context.Background()
	store, now := newCollectorTestStore(t)
	listener, socket := newDockerSocket(t)
	id := strings.Repeat("a", 64)
	docker := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.40/info":
			http.Error(w, "identity denied", http.StatusForbidden)
		case "/v1.40/containers/json":
			fmt.Fprintf(w, `[{"Id":%q,"State":"running","Labels":{"com.docker.compose.project":"app","com.docker.compose.service":"web","com.docker.compose.container-number":"1","com.docker.compose.oneoff":"False"}}]`, id)
		case "/v1.40/containers/" + id + "/json":
			fmt.Fprintf(w, `{"Id":%q,"State":{"Status":"running"}}`, id)
		case "/v1.40/containers/" + id + "/stats":
			fmt.Fprintf(w, `{"read":%q,"memory_stats":{"usage":10,"limit":1000}}`, time.Now().UTC().Format(time.RFC3339Nano))
		default:
			http.NotFound(w, r)
		}
	}))
	_ = docker.Listener.Close()
	docker.Listener = listener
	docker.Start()
	defer docker.Close()
	var logs bytes.Buffer
	collector := &Collector{docker: runtime.NewClient(socket), logger: slog.New(slog.NewTextHandler(&logs, nil))}
	ok, generation := false, uint64(0)
	settings := Settings{Enabled: true, Scope: ScopeAll, Interval: time.Second, StorageLimit: 10 << 20}
	if err := collector.collectCycleWithState(ctx, settings, store, &eventContinuity{},
		make(map[string]*Sampler), &ok, &generation, false); err != nil {
		t.Fatal(err)
	}
	samples, err := store.Select(ctx, id, now.Add(-time.Minute), now.Add(time.Minute), 10)
	if err != nil || len(samples) != 1 || samples[0].Observation.MemoryUsageBytes == nil ||
		*samples[0].Observation.MemoryUsageBytes != 10 ||
		!strings.Contains(logs.String(), "replacement history identity unavailable") {
		t.Fatalf("identity failure blocked capture or warning: %d samples, %v; %s", len(samples), err, logs.String())
	}
}

func TestComposeIdentityRequiresReplicaAndNonOneOffEvidence(t *testing.T) {
	container := runtime.Container{Project: "app", Service: "web", Replica: "1", OneOff: "False"}
	for _, change := range []func(*runtime.Container){
		func(c *runtime.Container) { c.Project = "" },
		func(c *runtime.Container) { c.Service = "" },
		func(c *runtime.Container) { c.Replica = "" },
		func(c *runtime.Container) { c.Replica = "0" },
		func(c *runtime.Container) { c.Replica = "01" },
		func(c *runtime.Container) { c.OneOff = "True" },
		func(c *runtime.Container) { c.OneOff = "" },
	} {
		other := container
		change(&other)
		if got := composeIdentity(other); got != nil {
			t.Fatalf("insufficient identity linked: %#v", other)
		}
	}
	if got := composeIdentity(container); got == nil || got.Replica != 1 {
		t.Fatal("complete native identity rejected")
	}
}

func TestCollectorPersistsReplacementIdentityAndRejectsActiveDuplicates(t *testing.T) {
	ctx := context.Background()
	store, now := newCollectorTestStore(t)
	containers := []runtime.Container{{ID: strings.Repeat("a", 64), Name: "app-web-1", Project: "app", Service: "web", Replica: "1", OneOff: "False", State: "running"}}
	collector := &Collector{docker: newCollectorDocker(t, containers), logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	continuity := &eventContinuity{}
	samplers := make(map[string]*Sampler)
	ok, generation := false, uint64(0)
	settings := Settings{Enabled: true, Scope: ScopeAll, Interval: time.Second, StorageLimit: 10 << 20}
	for _, id := range []string{strings.Repeat("a", 64), strings.Repeat("b", 64)} {
		containers[0].ID = id
		if err := collector.collectCycleWithState(ctx, settings, store, continuity, samplers, &ok, &generation, false); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.SelectChartSeries(ctx, containers[0].ID, now.Add(-time.Minute), now.Add(time.Minute), time.Second)
	if err != nil || len(got) != 2 {
		t.Fatalf("collected replacement baseline/history: %d series, %v", len(got), err)
	}
	for _, series := range got {
		for _, point := range series.Points {
			if point.CPUPercent != nil || point.NetworkRxBytesPerSec != nil {
				t.Fatal("counter baseline crossed a replacement boundary")
			}
		}
	}
	snapshot := &runtime.Snapshot{Containers: []runtime.Container{containers[0], containers[0]}}
	snapshot.Containers[1].ID = strings.Repeat("c", 64)
	identities := collector.snapshotIdentities(ctx, snapshot, map[string]bool{containers[0].ID: true})
	identity := identities[containers[0].ID]
	if identity == nil || !identity.Ambiguous {
		t.Fatal("active duplicate replica was not marked ambiguous")
	}
	if err := store.Insert(ctx, time.Now(), []Sample{{ContainerID: containers[0].ID, Identity: identity,
		Observation: runtime.Observations{Time: now.Add(5 * time.Second)}}}); err != nil {
		t.Fatal(err)
	}
	got, err = store.SelectChartSeries(ctx, containers[0].ID, now.Add(-time.Minute), now.Add(time.Minute), time.Second)
	if err != nil || len(got) != 1 {
		t.Fatalf("ambiguous slot linked: %d series, %v", len(got), err)
	}
}
