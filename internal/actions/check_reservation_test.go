package actions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
)

func TestCheckReservationHonorsRunningDomainsAndWorkers(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	other := f.addProject(t, "other", "other")
	mutation := f.confirm(t, f.prepare(t, f.path, Up), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	shared, _, err := f.store.EnqueueScheduledCheck(f.ctx, alias, mutation.EngineID)
	if err != nil {
		t.Fatal(err)
	}
	independent, _, err := f.store.EnqueueScheduledCheck(f.ctx, other, mutation.EngineID)
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := f.store.claimScheduledCheck(f.ctx)
	if err != nil || job.ID != independent.Job.ID || job.ProjectName != "other" || job.State != Running {
		t.Fatalf("independent check = %+v, %v", job, err)
	}
	if _, _, err := f.store.claimScheduledCheck(f.ctx); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("worker limit = %v", err)
	}
	if err := f.store.Finish(f.ctx, mutation.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	job, _, err = f.store.claimScheduledCheck(f.ctx)
	if err != nil || job.ID != shared.Job.ID || job.ProjectName != "example" {
		t.Fatalf("shared lane successor = %+v, %v", job, err)
	}
}

func TestConcurrentCheckReservationsSerializeRuntimeAliases(t *testing.T) {
	f := newFixture(t)
	alias := f.addProject(t, "alias", "example")
	for _, path := range []string{f.path, alias} {
		if _, _, err := f.store.EnqueueScheduledCheck(f.ctx, path, "engine"); err != nil {
			t.Fatal(err)
		}
	}
	db, err := auth.OpenDatabase(f.ctx, filepath.Join(f.dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.SQL.Close()
	results := make(chan error, 2)
	for _, store := range []*Store{f.store, openTestStore(t, db.SQL)} {
		go func(store *Store) {
			_, _, err := store.claimScheduledCheck(f.ctx)
			results <- err
		}(store)
	}
	var claimed, blocked int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			claimed++
		case errors.Is(err, ErrNoEligibleJob):
			blocked++
		default:
			t.Fatalf("claim error: %v", err)
		}
	}
	if claimed != 1 || blocked != 1 {
		t.Fatalf("claims = %d, blocked = %d", claimed, blocked)
	}
}

func TestCheckReservationRechecksContextAndManualPriority(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	candidate := checkCandidate{id: check.Job.ID, path: f.path, root: f.root, engine: "fixture-engine", position: check.Job.Position, revision: 1}
	manual := f.confirm(t, f.prepare(t, other, Up), "").Job
	if _, err := f.store.reserveCheck(f.ctx, candidate, "example"); !errors.Is(err, errManualReady) {
		t.Fatalf("manual priority = %v", err)
	}
	job, _, _, err := f.store.ClaimNext(f.ctx)
	if err != nil || job.ID != manual.ID {
		t.Fatalf("manual action = %+v, %v", job, err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovery_settings SET revision = revision + 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.reserveCheck(f.ctx, candidate, "example"); !errors.Is(err, ErrNoEligibleJob) {
		t.Fatalf("stale discovery context = %v", err)
	}
}

func TestCheckReservationReportsInvalidInputsAndContinues(t *testing.T) {
	f := newFixture(t)
	other := f.addProject(t, "other", "other")
	bad, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}
	good, _, err := f.store.EnqueueScheduledCheck(f.ctx, other, "engine")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.path, "compose.yaml"), []byte("services: [invalid]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, blocked, err := f.store.claimScheduledCheck(f.ctx)
	if err != nil || job.ID != good.Job.ID || len(blocked) != 1 ||
		blocked[0].ID != bad.Job.ID || !errors.Is(blocked[0].Reason, ErrCheckInputsUnavailable) {
		t.Fatalf("claim = %+v, blocked = %+v, err = %v", job, blocked, err)
	}
}
