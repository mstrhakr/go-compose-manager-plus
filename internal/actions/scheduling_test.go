package actions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func TestClaimSerializesDomainsAndSkipsBlockedPredecessors(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	shared := f.confirm(t, f.prepare(t, alias, Down), "").Job
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job

	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != first.ID || job.State != Running {
		t.Fatalf("first claim = %v, %v", job.ID, err)
	}
	job, _, _, err = f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != unrelated.ID {
		t.Fatalf("independent claim = %v, %v", job.ID, err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("worker limit error = %v", err)
	}
	if err := f.store.Finish(f.ctx, first.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	job, _, _, err = f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != shared.ID {
		t.Fatalf("shared lane successor = %v, %v", job.ID, err)
	}
}

func TestConcurrentClaimsAcrossHandlesRespectSharedRuntime(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	f.confirm(t, f.prepare(t, f.path, Up), "")
	f.confirm(t, f.prepare(t, alias, Down), "")
	second, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.SQL.Close()
	results := make(chan error, 2)
	for _, store := range []*Store{f.store, NewStore(second.SQL)} {
		go func(store *Store) {
			_, _, _, err := store.ClaimNext(f.ctx)
			results <- err
		}(store)
	}
	var accepted, blocked int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			accepted++
		case errors.Is(err, ErrNoEligibleJob):
			blocked++
		default:
			t.Fatalf("concurrent claim error: %v", err)
		}
	}
	if accepted != 1 || blocked != 1 {
		t.Fatalf("claims accepted=%d blocked=%d", accepted, blocked)
	}
}

func TestClaimPreservesTransitiveFolderAndRuntimeOrder(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "renamed")
	other := f.addProject(t, "other", "other")
	limit := 2
	if err := f.store.SetProjectPolicy(f.ctx, f.path, ProjectPolicy{PendingLimit: &limit}); err != nil {
		t.Fatal(err)
	}
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("name: renamed\nservices:\n  web:\n    image: example:one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := f.confirm(t, f.prepare(t, f.path, Down), "").Job
	third := f.confirm(t, f.prepare(t, alias, Up), "").Job
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
	for _, want := range []Job{first, unrelated} {
		job, _, _, err := f.store.ClaimNext(f.ctx)
		if err != nil || job.ID != want.ID {
			t.Fatalf("claim = %v, want %v: %v", job.ID, want.ID, err)
		}
	}
	if err := f.store.Finish(f.ctx, first.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != second.ID {
		t.Fatalf("folder successor = %v, %v", job.ID, err)
	}
	if err := f.store.Finish(f.ctx, second.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	job, _, _, err = f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != third.ID {
		t.Fatalf("runtime successor = %v, %v", job.ID, err)
	}
}

func TestClaimChecksMembershipAndSnapshotBeforeReservation(t *testing.T) {
	for _, test := range []struct {
		name     string
		mutation string
	}{
		{"inactive", `UPDATE discovered_projects SET active = 0`},
		{"corrupt snapshot", `UPDATE action_snapshots SET payload = X'7b7d'`},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			pending := f.confirm(t, f.prepare(t, f.path, Up), "").Job
			if _, err := f.db.SQL.ExecContext(f.ctx, test.mutation); err != nil {
				t.Fatal(err)
			}
			_, _, blocked, err := f.store.ClaimNext(f.ctx)
			if err == nil {
				t.Fatal("invalid job was claimed")
			}
			if test.name == "inactive" && (!errors.Is(err, ErrNoEligibleJob) || len(blocked) != 1 ||
				blocked[0].ID != pending.ID || !errors.Is(blocked[0].Reason, ErrProjectUnavailable)) {
				t.Fatalf("inactive job was not reported: blocked=%v error=%v", blocked, err)
			}
			job, err := f.store.Job(f.ctx, pending.ID)
			if err != nil || job.State != Pending {
				t.Fatalf("invalid job did not remain pending: %v", err)
			}
		})
	}
}

func TestClaimReportsInactiveJobAndRunsUnrelatedJob(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	inactive := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	independent := f.confirm(t, f.prepare(t, other, Up), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET active = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	job, _, blocked, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != independent.ID {
		t.Fatalf("independent job = %q, error = %v", job.ID, err)
	}
	if len(blocked) != 1 || blocked[0].ID != inactive.ID || !errors.Is(blocked[0].Reason, ErrProjectUnavailable) {
		t.Fatalf("blocked jobs = %v", blocked)
	}
	job, err = f.store.Job(f.ctx, inactive.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("inactive job = %v, error = %v", job.State, err)
	}
}

func TestReservationPersistenceFailureDoesNotStartJob(t *testing.T) {
	f := newFixture(t)
	pending := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_running BEFORE UPDATE OF state ON action_jobs
		WHEN NEW.state = 'running' BEGIN SELECT RAISE(ABORT, 'fixture write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err == nil {
		t.Fatal("failed reservation reported a started job")
	}
	job, err := f.store.Job(f.ctx, pending.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("failed reservation changed pending job: %v", err)
	}
}

func TestRecoveryKeepsUnknownDomainsBlockedAndPendingSnapshot(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	shared := f.confirm(t, f.prepare(t, alias, Down), "").Job
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(other, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SQL.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.SQL.Close()
	store := NewStore(db.SQL)
	count, err := store.RecoverInterrupted(f.ctx)
	if err != nil || count != 1 {
		t.Fatalf("recovered = %d, %v", count, err)
	}
	job, err := store.Job(f.ctx, first.ID)
	if err != nil || job.State != Unknown || job.CompletedAt != nil {
		t.Fatalf("interrupted job = %v, %v", job.State, err)
	}
	job, project, _, err := store.ClaimNext(f.ctx)
	if err != nil || job.ID != unrelated.ID || project.Name != "other" {
		t.Fatalf("unrelated saved job = %v, %v", job.ID, err)
	}
	job, err = store.Job(f.ctx, shared.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("uncertain shared lane = %v, %v", job.State, err)
	}
}

func TestFailureBlocksRuntimeLaneWithoutBlockingUnrelatedWork(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	first := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	shared := f.confirm(t, f.prepare(t, alias, Up), "").Job
	unrelated := f.confirm(t, f.prepare(t, other, Up), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Finish(f.ctx, first.ID, Failed); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Finish(f.ctx, first.ID, Succeeded); !errors.Is(err, ErrJobNotRunning) {
		t.Fatalf("duplicate completion error = %v", err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != unrelated.ID {
		t.Fatalf("independent job after failure = %v, %v", job.ID, err)
	}
	job, err = f.store.Job(f.ctx, shared.ID)
	if err != nil || job.State != Pending {
		t.Fatalf("failed runtime lane = %v, %v", job.State, err)
	}
}
