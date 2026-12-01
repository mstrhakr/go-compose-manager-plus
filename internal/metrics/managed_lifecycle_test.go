package metrics

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

func TestManagedHistoryReadsDoNotWaitForWriteFinalization(t *testing.T) {
	for _, kind := range []historyDatabase{metricsDatabase, logsDatabase} {
		t.Run(map[historyDatabase]string{metricsDatabase: "metrics", logsDatabase: "logs"}[kind], func(t *testing.T) {
			ctx := t.Context()
			store, err := openManagedHistory(ctx, t.TempDir(), 10<<20, kind)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			now := time.Now().UTC()
			at := now.Add(-time.Second)
			id := strings.Repeat("a", 64)
			writeKind := "samples"
			insert := func() error {
				return store.store.insert(ctx, []Sample{{
					ContainerID: id, Observation: runtime.Observations{Time: at},
				}}, true)
			}
			if kind == logsDatabase {
				writeKind = "logs"
				insert = func() error {
					return store.store.insertLogs(ctx, now, []Log{{
						ContainerID: id, Time: at, ReceivedAt: now, Stream: runtime.LogStdout, Message: "recorded",
					}}, true)
				}
			} else {
				if err := store.InsertStates(ctx, now, []State{{
					ContainerID: id, Time: at, State: "running", Health: HealthNone,
				}}); err != nil {
					t.Fatal(err)
				}
			}
			committed := make(chan struct{})
			finalize := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				done <- store.write(ctx, now, writeKind, func() error {
					if err := insert(); err != nil {
						return err
					}
					close(committed)
					<-finalize
					return nil
				})
			}()
			defer func() {
				close(finalize)
				if err := <-done; err != nil {
					t.Errorf("finalize write: %v", err)
				}
			}()
			select {
			case <-committed:
			case err := <-done:
				// Leave the result available for cleanup.
				done <- err
				t.Fatalf("write failed before committing: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			readCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			ids, err := store.SelectObservedContainers(readCtx, now.Add(-time.Minute), now)
			if err != nil || !reflect.DeepEqual(ids, []string{id}) {
				t.Fatalf("committed container identities blocked by write finalization: %v, %v", ids, err)
			}
			ids, err = store.SelectObservedContainersForSources(readCtx, now.Add(-time.Minute), now,
				kind == metricsDatabase, kind == metricsDatabase, kind == metricsDatabase, kind == logsDatabase)
			if err != nil || !reflect.DeepEqual(ids, []string{id}) {
				t.Fatalf("source-filtered identities blocked by write finalization: %v, %v", ids, err)
			}
			if kind == logsDatabase {
				page, err := store.SelectLogs(readCtx, id, now.Add(-time.Minute), now, 10)
				if err != nil || len(page.Logs) != 1 || page.Logs[0].Message != "recorded" {
					t.Fatalf("committed logs blocked by write finalization: %#v, %v", page, err)
				}
			} else {
				series, err := store.SelectChartSeries(readCtx, id, now.Add(-time.Minute), now, time.Second)
				if err != nil || len(series) != 1 {
					t.Fatalf("committed charts blocked by write finalization: %#v, %v", series, err)
				}
				history, err := store.SelectStateHistory(readCtx, id, now.Add(-time.Minute), now, 10)
				if err != nil || len(history.States) != 1 {
					t.Fatalf("state history blocked by write finalization: %#v, %v", history, err)
				}
			}
		})
	}
}

func TestManagedCanceledWaitAndClose(t *testing.T) {
	m, err := OpenManaged(context.Background(), t.TempDir(), 10<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Maintain(ctx, time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait = %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- m.Close() }()
	m.release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := m.Maintain(context.Background(), time.Now()); err == nil {
		t.Fatal("maintenance succeeded after close")
	}
}

func TestVersionFourMigrationCreatesPressureGate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	removeCurrentStateSchema(t, store.db)
	if _, err := store.db.ExecContext(ctx, `DROP TABLE pressure_gate`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `DROP TABLE pending_write`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `DROP TABLE event_dedup`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `DROP TABLE container_logs`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `PRAGMA user_version = 4`); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	m, err := OpenManaged(ctx, dir, 10<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := m.Maintain(ctx, time.Now()); err != nil {
		t.Fatalf("maintenance after version-four migration: %v", err)
	}
	var version int
	if err := m.store.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version=%d error=%v", version, err)
	}
}
