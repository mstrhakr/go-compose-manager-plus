package actions

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func outputJob(id string) Job {
	return Job{ID: id, UserID: "user", Path: "/projects/stack", EngineID: "engine", ProjectName: "stack", Action: Update}
}

func openTestOutputStore(t *testing.T, dir string) *OutputStore {
	t.Helper()
	store, err := OpenOutputStore(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestOutputStoreRetainsNewestBytesAndSurvivesReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	store := openTestOutputStore(t, dir)
	job := outputJob("first")
	if err := store.Start(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), job.ID, []byte("before")); err != nil {
		t.Fatal(err)
	}
	input := append(bytes.Repeat([]byte("x"), maxJobOutputBytes), []byte("end")...)
	if err := store.Append(t.Context(), job.ID, input); err != nil {
		t.Fatal(err)
	}
	completed := time.Now().UTC().Truncate(time.Second)
	if err := store.Complete(t.Context(), job.ID, completed); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestOutputStore(t, dir)
	output, err := reopened.Read(t.Context(), job.ID)
	if err != nil || !output.Truncated || output.Unavailable || output.CompletedAt == nil ||
		!output.CompletedAt.Equal(completed) || output.Path != job.Path || output.UserID != job.UserID ||
		!bytes.Equal(output.Data, input[len(input)-maxJobOutputBytes:]) {
		t.Fatalf("reopened output: bytes=%d truncated=%v unavailable=%v completed=%v err=%v",
			len(output.Data), output.Truncated, output.Unavailable, output.CompletedAt, err)
	}
	if err := reopened.Append(t.Context(), job.ID, []byte("late")); err == nil {
		t.Fatal("completed output accepted a new chunk")
	}
}

func TestOutputStoreReplacesActiveProgressAndSealsPhaseHistory(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	job := outputJob("progress")
	if err := store.Start(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	key := "resource-phase"
	first := []byte("{\"current\":10}\n")
	latest := []byte("{\"current\":25}\n")
	if err := store.WriteProgress(t.Context(), job.ID, key, first, false); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteProgress(t.Context(), job.ID, key, latest, false); err != nil {
		t.Fatal(err)
	}
	output, err := store.Read(t.Context(), job.ID)
	if err != nil || !bytes.Equal(output.Data, latest) {
		t.Fatalf("active progress was not replaced: %q, %v", output.Data, err)
	}
	final := []byte("{\"current\":100}\n")
	if err := store.WriteProgress(t.Context(), job.ID, key, final, true); err != nil {
		t.Fatal(err)
	}
	output, err = store.Read(t.Context(), job.ID)
	if err != nil || !bytes.Equal(output.Data, final) {
		t.Fatalf("final progress was not retained once: %q, %v", output.Data, err)
	}
}

func TestOutputStoreBoundsAndPersistsWorkDurations(t *testing.T) {
	dir := t.TempDir()
	store := openTestOutputStore(t, dir)
	job := outputJob("timings")
	if err := store.Start(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 25; i++ {
		work := &WorkProgress{LastFinished: "image_pull", DurationNS: int64(i) * int64(time.Second), Succeeded: true}
		if err := store.WriteWorkProgress(t.Context(), job.ID, []byte("{}\n"), work, true); err != nil {
			t.Fatal(err)
		}
	}
	local := &WorkProgress{LastFinished: "image_local", DurationNS: int64(time.Second), Succeeded: true}
	if err := store.WriteWorkProgress(t.Context(), job.ID, []byte("{}\n"), local, true); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteWorkProgress(t.Context(), job.ID, []byte("{}\n"), local, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestOutputStore(t, dir)
	durations, err := reopened.RecentWorkDurations(t.Context(), "image_pull")
	if err != nil || len(durations) != 20 || durations[0] != 25*time.Second || durations[19] != 6*time.Second {
		t.Fatalf("pull timings = %v, %v", durations, err)
	}
	durations, err = reopened.RecentWorkDurations(t.Context(), "image_local")
	if err != nil || len(durations) != 1 || durations[0] != time.Second {
		t.Fatalf("local timings = %v, %v", durations, err)
	}
	if _, err := reopened.RecentWorkDurations(t.Context(), "unknown"); err == nil {
		t.Fatal("invalid work kind accepted")
	}
}

func TestOutputStoreRetainsFailedWorkEstimateAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	store := openTestOutputStore(t, dir)
	job := outputJob("estimate")
	if err := store.Start(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	sample := &WorkProgress{LastFinished: "image_pull", DurationNS: int64(20 * time.Second), Succeeded: true}
	if err := store.WriteWorkProgress(t.Context(), job.ID, []byte("{}\n"), sample, true); err != nil {
		t.Fatal(err)
	}
	processor, err := NewProgressProcessor(t.Context(), store, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	processor.workPlan(1)
	processor.workStart("image_pull")
	processor.workFinish(false, true)
	if err := processor.Finish(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := processor.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestOutputStore(t, dir)
	output, err := reopened.Read(t.Context(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	var last ProgressRecord
	for _, line := range bytes.Split(bytes.TrimSpace(output.Data), []byte("\n")) {
		var record ProgressRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if record.Work != nil {
			last = record
		}
	}
	if last.Work == nil || last.Work.FinishedKnown == nil || !*last.Work.FinishedKnown ||
		last.Work.EstimateNS != int64(20*time.Second) {
		t.Fatalf("reopened work estimate = %+v", last.Work)
	}
	if _, err := EstimateUpdateWork(last.Work, Failed, time.Now()); !errors.Is(err, ErrWorkEstimateUnavailable) {
		t.Fatalf("missing last displayed value after reopen was not reported: %v", err)
	}
}

func TestOutputStoreMigratesExistingOutputSchemaForProgressAndLatestLookup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "action-output.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`PRAGMA auto_vacuum = FULL`,
		`PRAGMA journal_mode = WAL`,
		`CREATE TABLE output_jobs (
			job_id TEXT PRIMARY KEY NOT NULL, user_id TEXT NOT NULL, path TEXT NOT NULL,
			engine_id TEXT NOT NULL, project_name TEXT NOT NULL,
			action TEXT NOT NULL CHECK (action IN ('up', 'down', 'update')),
			completed_ns INTEGER, truncated INTEGER NOT NULL DEFAULT 0 CHECK (truncated IN (0, 1)),
			unavailable INTEGER NOT NULL DEFAULT 0 CHECK (unavailable IN (0, 1))
		)`,
		`CREATE TABLE output_chunks (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id TEXT NOT NULL REFERENCES output_jobs(job_id) ON DELETE CASCADE,
			data BLOB NOT NULL CHECK (length(data) BETWEEN 1 AND 1048576)
		)`,
		`CREATE INDEX output_chunks_job ON output_chunks(job_id, sequence)`,
		`INSERT INTO output_jobs (job_id, user_id, path, engine_id, project_name, action)
			VALUES ('legacy', 'user', '/projects/stack', 'engine', 'stack', 'update')`,
		`INSERT INTO output_chunks (job_id, data) VALUES ('legacy', CAST('previous output' AS BLOB))`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.ExecContext(t.Context(), statement); err != nil {
			_ = db.Close()
			t.Fatalf("create legacy output database: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store := openTestOutputStore(t, dir)
	var version int
	if err := store.db.QueryRowContext(t.Context(), `PRAGMA user_version`).Scan(&version); err != nil || version != 4 {
		t.Fatalf("output schema version = %d, err=%v", version, err)
	}
	output, err := store.Read(t.Context(), "legacy")
	if err != nil || string(output.Data) != "previous output" {
		t.Fatalf("legacy output was not preserved: %+v, %v", output, err)
	}
	if err := store.WriteProgress(t.Context(), "legacy", "phase", []byte("current progress\n"), false); err != nil {
		t.Fatal(err)
	}
}

func TestOutputStoreFindsLatestOutputByProjectPath(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	projectDir := t.TempDir()
	first := outputJob("first")
	first.Path = filepath.Join(projectDir, "stack")
	if err := store.Start(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	second := outputJob("second")
	second.Path = first.Path
	if err := store.Start(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	other := outputJob("other")
	other.Path = filepath.Join(projectDir, "other")
	if err := store.Start(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	latest, err := store.LatestForPath(t.Context(), first.Path)
	if err != nil || latest.JobID != second.ID {
		t.Fatalf("latest output = %+v, %v", latest, err)
	}
}

func TestOutputStoreEvictsOldestAcrossJobs(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	for _, id := range []string{"running", "completed", "new"} {
		if err := store.Start(t.Context(), outputJob(id)); err != nil {
			t.Fatal(err)
		}
	}
	data := bytes.Repeat([]byte("a"), maxJobOutputBytes)
	if err := store.Append(t.Context(), "running", data); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), "completed", data); err != nil {
		t.Fatal(err)
	}
	if err := store.Complete(t.Context(), "completed", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(t.Context(), `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	size, err := store.fileBytes()
	if err != nil {
		t.Fatal(err)
	}
	store.target = size - 256<<10
	if err := store.Append(t.Context(), "new", []byte("newest")); err != nil {
		t.Fatal(err)
	}
	first, err := store.Read(t.Context(), "running")
	if err != nil || !first.Truncated || len(first.Data) >= len(data) {
		t.Fatalf("oldest running output not evicted: bytes=%d truncated=%v err=%v", len(first.Data), first.Truncated, err)
	}
	second, err := store.Read(t.Context(), "completed")
	if err != nil || second.Truncated || !bytes.Equal(second.Data, data) {
		t.Fatalf("newer completed output changed: bytes=%d truncated=%v err=%v", len(second.Data), second.Truncated, err)
	}
	newest, err := store.Read(t.Context(), "new")
	if err != nil || newest.Truncated || string(newest.Data) != "newest" {
		t.Fatalf("newest output changed: %+v err=%v", newest, err)
	}
	size, err = store.fileBytes()
	if err != nil || size > store.target {
		t.Fatalf("reclaimed files: bytes=%d target=%d err=%v", size, store.target, err)
	}
}

func TestOutputStoreActualTargetAndUnavailablePressure(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	data := bytes.Repeat([]byte("x"), maxJobOutputBytes)
	if err := store.Start(t.Context(), outputJob("job-32")); err != nil {
		t.Fatal(err)
	}
	tx, err := store.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := range 32 {
		id := fmt.Sprintf("job-%02d", i)
		if _, err := tx.ExecContext(t.Context(), `INSERT INTO output_jobs
			(job_id, user_id, path, engine_id, project_name, action)
			VALUES (?, 'user', '/projects/stack', 'engine', 'stack', 'update')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(t.Context(), `INSERT INTO output_chunks(job_id, data) VALUES (?, ?)`, id, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), "job-32", data); err != nil {
		t.Fatal(err)
	}
	size, err := store.fileBytes()
	if err != nil || size > outputTargetBytes {
		t.Fatalf("output files = %d, target %d, err=%v", size, outputTargetBytes, err)
	}
	oldest, err := store.Read(t.Context(), "job-00")
	if err != nil || !oldest.Truncated {
		t.Fatalf("oldest output was not marked truncated: %+v err=%v", oldest, err)
	}
	newest, err := store.Read(t.Context(), "job-32")
	if err != nil || newest.Truncated || len(newest.Data) != maxJobOutputBytes {
		t.Fatalf("newest output not retained: bytes=%d truncated=%v err=%v", len(newest.Data), newest.Truncated, err)
	}

	small := openTestOutputStore(t, t.TempDir())
	if err := small.Start(t.Context(), outputJob("blocked")); err != nil {
		t.Fatal(err)
	}
	small.target = 1
	if err := small.Append(t.Context(), "blocked", []byte("more")); !errors.Is(err, ErrOutputUnavailable) {
		t.Fatalf("unreclaimable pressure = %v", err)
	}
	newest, err = small.Read(t.Context(), "blocked")
	if err != nil || !newest.Unavailable || !newest.Truncated {
		t.Fatalf("unavailable output was not marked: %+v err=%v", newest, err)
	}
}

func TestOutputStoreConcurrentWritesAndExpiry(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	job := outputJob("job")
	if err := store.Start(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if err := store.Start(t.Context(), outputJob("running")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), "running", []byte("still running")); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	failures := make(chan error, 8)
	for range 8 {
		workers.Go(func() {
			failures <- store.Append(t.Context(), job.ID, bytes.Repeat([]byte("x"), 200<<10))
		})
	}
	workers.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	output, err := store.Read(t.Context(), job.ID)
	if err != nil || len(output.Data) != maxJobOutputBytes || !output.Truncated {
		t.Fatalf("concurrent output: bytes=%d truncated=%v err=%v", len(output.Data), output.Truncated, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := store.Complete(t.Context(), job.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := store.Expire(t.Context(), now.Add(outputRetention-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(t.Context(), job.ID); err != nil {
		t.Fatalf("output expired early: %v", err)
	}
	if err := store.Expire(t.Context(), now.Add(outputRetention)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(t.Context(), job.ID); !errors.Is(err, ErrOutputNotFound) {
		t.Fatalf("completed output did not expire: %v", err)
	}
	if running, err := store.Read(t.Context(), "running"); err != nil || string(running.Data) != "still running" {
		t.Fatalf("expiry changed unfinished output: %+v, %v", running, err)
	}
}

func TestOutputStoreFailureIsExplicitAndCanBeMarked(t *testing.T) {
	store := openTestOutputStore(t, t.TempDir())
	if err := store.Start(t.Context(), outputJob("job")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), "job", []byte("kept")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(t.Context(), `CREATE TRIGGER reject_output BEFORE INSERT ON output_chunks
		BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(t.Context(), "job", []byte("lost")); !errors.Is(err, ErrOutputUnavailable) {
		t.Fatal("write failure was hidden")
	}
	output, err := store.Read(t.Context(), "job")
	if err != nil || !output.Truncated || !output.Unavailable || string(output.Data) != "kept" {
		t.Fatalf("recording failure not reported: %+v err=%v", output, err)
	}
	if err := store.Append(t.Context(), "job", []byte("later")); !errors.Is(err, ErrOutputUnavailable) {
		t.Fatalf("unavailable recording resumed silently: %v", err)
	}
}

func TestOutputStoreRequiresExclusiveOwner(t *testing.T) {
	dir := t.TempDir()
	store := openTestOutputStore(t, dir)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	other, err := OpenOutputStore(ctx, dir)
	if err == nil {
		_ = other.Close()
		t.Fatal("second output owner acquired the database")
	}
	probe := func(expect string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOutputStoreProcessProbe$")
		cmd.Env = append(os.Environ(), "CMP_OUTPUT_OWNER_PROBE="+dir, "CMP_OUTPUT_OWNER_EXPECT="+expect)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("output ownership probe %s: %v: %s", expect, err, output)
		}
	}
	probe("blocked")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	probe("allowed")
	reopened := openTestOutputStore(t, dir)
	if err := reopened.Start(t.Context(), outputJob("after-close")); err != nil {
		t.Fatalf("output ownership not released: %v", err)
	}
}

func TestOutputStoreProcessProbe(t *testing.T) {
	dir := os.Getenv("CMP_OUTPUT_OWNER_PROBE")
	if dir == "" {
		t.Skip("subprocess helper")
	}
	store, err := OpenOutputStore(t.Context(), dir)
	if os.Getenv("CMP_OUTPUT_OWNER_EXPECT") == "blocked" {
		if err == nil {
			_ = store.Close()
			t.Fatal("second process acquired output ownership")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}
