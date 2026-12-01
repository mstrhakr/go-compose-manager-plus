package metrics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

func TestDiskHistoryResponsivenessDuringCollection(t *testing.T) {
	if os.Getenv("CMP_METRICS_DISK_LOAD_TEST") != "1" {
		t.Skip("set CMP_METRICS_DISK_LOAD_TEST=1 for the disk-backed collection/history workload")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	store, err := OpenManaged(ctx, t.TempDir(), DefaultMetricsStorageLimit)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	logStore, err := OpenManagedLogs(ctx, t.TempDir(), DefaultLogsStorageLimit)
	if err != nil {
		t.Fatal(err)
	}
	defer logStore.Close()
	const containers = 44
	start := time.Now().UTC().Add(-time.Hour)
	samples := make([]Sample, 0, containers*3600)
	for second := range 3600 {
		for container := range containers {
			samples = append(samples, capacitySample(fmt.Sprintf("%064x", container+1), container, second, start))
		}
	}
	setup := time.Now()
	if err := store.store.Insert(ctx, samples); err != nil {
		t.Fatal(err)
	}
	states := make([]State, containers)
	for container := range containers {
		states[container] = State{ContainerID: fmt.Sprintf("%064x", container+1),
			Time: start.Add(30 * time.Minute), State: "running", Health: HealthNone}
	}
	if err := store.store.InsertStates(ctx, states); err != nil {
		t.Fatal(err)
	}
	if err := store.Maintain(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	t.Logf("prepared %d disk-backed observations in %s", len(samples), time.Since(setup))
	writes := make(chan error, containers+1)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			now := time.Now().UTC()
			batch := make([]Sample, containers)
			for container := range containers {
				batch[container] = capacitySample(fmt.Sprintf("%064x", container+1), container, 0, now)
			}
			if err := store.Insert(ctx, now, batch); err != nil {
				writes <- err
				return
			}
			if wait(ctx, ticker.C) != nil {
				break
			}
		}
		writes <- ctx.Err()
	}()
	for _, state := range states {
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				now := time.Now().UTC()
				batch := make([]Log, 32)
				for i := range batch {
					batch[i] = Log{ContainerID: state.ContainerID, Time: now.Add(-time.Millisecond),
						ReceivedAt: now, Stream: runtime.LogStdout, Message: "concurrent live output"}
				}
				if err := logStore.InsertLogs(ctx, now, batch); err != nil {
					writes <- err
					return
				}
				if wait(ctx, ticker.C) != nil {
					break
				}
			}
			writes <- ctx.Err()
		}()
	}
	defer func() {
		cancel()
		for range containers + 1 {
			if err := <-writes; err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("background collection: %v", err)
			}
		}
	}()
	var durations []time.Duration
	for range 12 {
		readCtx, stop := context.WithTimeout(ctx, 5*time.Second)
		at := time.Now()
		end := time.Now().UTC()
		ids, err := store.SelectObservedContainersForSources(readCtx, end.Add(-time.Hour), end, true, true, true, false)
		if err == nil && len(ids) != containers {
			err = fmt.Errorf("container count = %d, want %d", len(ids), containers)
		}
		if err == nil {
			_, err = logStore.SelectObservedContainersForSources(readCtx, end.Add(-time.Hour), end, false, false, false, true)
		}
		t.Logf("request %d identities completed after %s: %v", len(durations)+1, time.Since(at), err)
		if err == nil {
			var series []ContainerChartSeries
			series, err = store.SelectChartSeries(readCtx, "", end.Add(-time.Hour), end, 30*time.Second)
			if err == nil && len(series) != containers {
				err = fmt.Errorf("chart container count = %d, want %d", len(series), containers)
			}
		}
		t.Logf("request %d aggregate chart completed after %s: %v", len(durations)+1, time.Since(at), err)
		if err == nil {
			_, err = store.SelectChartSeries(readCtx, states[0].ContainerID, end.Add(-time.Hour), end, 30*time.Second)
		}
		if err == nil {
			var history StateHistory
			history, err = store.SelectStateHistory(readCtx, states[0].ContainerID, end.Add(-time.Hour), end, 1000)
			if err == nil && len(history.States) != 1 {
				err = fmt.Errorf("selected state history = %d rows, want 1", len(history.States))
			}
		}
		if err == nil {
			_, err = store.SelectTimelineEvents(readCtx, states[0].ContainerID, end.Add(-time.Hour), end, 1000)
		}
		if err == nil {
			_, err = logStore.SelectLogs(readCtx, states[0].ContainerID, end.Add(-time.Hour), end, 200)
		}
		elapsed := time.Since(at)
		stop()
		if err != nil {
			t.Fatalf("disk history request %d failed after %s during collection: %v", len(durations)+1, elapsed, err)
		}
		durations = append(durations, elapsed)
	}
	checkCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	end := time.Now().UTC()
	logIDs, err := logStore.SelectObservedContainersForSources(checkCtx, end.Add(-time.Hour), end, false, false, false, true)
	if err != nil || len(logIDs) != containers {
		t.Fatalf("concurrent log writers committed %d container histories, want %d: %v", len(logIDs), containers, err)
	}
	collected, err := store.Select(checkCtx, states[0].ContainerID, start.Add(time.Hour), end, 1000)
	if err != nil || len(collected) == 0 {
		t.Fatalf("concurrent metrics collection committed no new samples: %v", err)
	}
	slices.Sort(durations)
	p95 := durations[(len(durations)*95+99)/100-1]
	t.Logf("disk-backed identities, aggregate chart, selected charts/state/events/logs: requests=%d median=%s p95=%s max=%s",
		len(durations), durations[len(durations)/2], p95, durations[len(durations)-1])
	if p95 > 2*time.Second {
		t.Fatalf("disk-backed history p95 = %s, exceeds the 2s responsiveness budget", p95)
	}
}

func TestSyntheticHourSQLiteCapacity(t *testing.T) {
	if os.Getenv("CMP_METRICS_SQLITE_CAPACITY_TEST") != "1" {
		t.Skip("set CMP_METRICS_SQLITE_CAPACITY_TEST=1 to run the synthetic SQLite measurement")
	}
	ctx := context.Background()
	base := time.Date(2026, 11, 22, 21, 0, 0, 0, time.UTC)
	for _, containers := range []int{1, 5, 25, 50} {
		t.Run(fmt.Sprint(containers), func(t *testing.T) {
			dir := t.TempDir()
			store, err := Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			open := true
			defer func() {
				if open {
					if err := store.Close(); err != nil {
						t.Error(err)
					}
				}
			}()
			ids := make([]string, containers)
			for i := range ids {
				ids[i] = fmt.Sprintf("%064x", i+1)
			}
			start := time.Now()
			for minute := 0; minute < 60; minute++ {
				samples := make([]Sample, 0, containers*60)
				for offset := 0; offset < 60; offset++ {
					second := minute*60 + offset
					for i, id := range ids {
						samples = append(samples, capacitySample(id, i, second, base))
					}
				}
				if err := store.Insert(ctx, samples); err != nil {
					t.Fatal(err)
				}
			}
			elapsed := time.Since(start)
			before := fileSizes(t, dir)
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			open = false
			after := fileSizes(t, dir)
			store, err = Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			open = true
			for i, id := range ids {
				samples, err := store.Select(ctx, id, base, base.Add(time.Hour), 3600)
				if err != nil || len(samples) != 3600 {
					t.Fatalf("reopened samples for %s: %d, error %v", id, len(samples), err)
				}
				for second, sample := range samples {
					if !reflect.DeepEqual(sample, capacitySample(id, i, second, base)) {
						t.Fatalf("reopened sample %s at second %d differs: %#v", id, second, sample)
					}
				}
			}
			t.Logf("containers=%d samples=%d elapsed=%s at_ingest=%v after_close=%v",
				containers, containers*3600, elapsed.Round(time.Millisecond), before, after)
		})
	}
}

func capacitySample(id string, container, second int, base time.Time) Sample {
	cpu := float64((container*3+second)%200) / 2
	memory := uint64(100000000 + container*123456 + second*100)
	limit := uint64(1073741824 + container*4096)
	rx := float64((second*37 + container*13) % 100000)
	tx := float64((second*31 + container*7) % 100000)
	read := float64((second*17 + container*5) % 10000)
	write := float64((second*23 + container*11) % 10000)
	return Sample{ContainerID: id, Observation: runtime.Observations{
		Time: base.Add(time.Duration(second) * time.Second), CPUPercent: &cpu,
		MemoryUsageBytes: &memory, MemoryLimitBytes: &limit,
		NetworkRxBytesPerSec: &rx, NetworkTxBytesPerSec: &tx,
		BlockReadBytesPerSec: &read, BlockWriteBytesPerSec: &write,
	}}
}

func fileSizes(t *testing.T, dir string) map[string]int64 {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	result := make(map[string]int64, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			t.Fatalf("unexpected metrics storage entry %s", entry.Name())
		}
		info, err := os.Stat(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		result[entry.Name()] = info.Size()
	}
	return result
}
