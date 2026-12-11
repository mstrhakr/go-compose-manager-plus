package actions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

func TestRunningCheckResolvesCurrentConfiguration(t *testing.T) {
	f := newFixture(t)
	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET active = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'running', project_name = 'example' WHERE id = ?`, check.Job.ID); err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(f.path, "compose.yaml")
	if err := os.WriteFile(compose, []byte("name: example\nservices:\n  web:\n    image: example:new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	project, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID)
	if err != nil || project.Services["web"].Image != "example:new" {
		t.Fatalf("check did not resolve current inputs: %+v, %v", project, err)
	}
	if err := os.WriteFile(compose, []byte("name: different\nservices:\n  web:\n    image: example:new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); !errors.Is(err, ErrCheckContextChanged) {
		t.Fatalf("changed runtime identity accepted: %v", err)
	}
	if err := os.WriteFile(compose, []byte("services: [invalid]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); err == nil {
		t.Fatal("invalid configuration accepted")
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE discovered_projects SET available = 0 WHERE path = ?`, f.path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); !errors.Is(err, ErrCheckProjectUnavailable) {
		t.Fatalf("unavailable project accepted: %v", err)
	}
}

func TestRunningCheckRequiresReservedIdentity(t *testing.T) {
	f := newFixture(t)
	if _, err := f.store.ResolveRunningCheck(f.ctx, "missing"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("missing check resolved: %v", err)
	}

	check, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); !errors.Is(err, ErrJobNotRunning) {
		t.Fatalf("pending check resolved: %v", err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'running' WHERE id = ?`, check.Job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); !errors.Is(err, ErrCheckContextChanged) {
		t.Fatalf("unbound runtime identity accepted: %v", err)
	}
	if err := f.store.Finish(f.ctx, check.Job.ID, Succeeded); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ResolveRunningCheck(f.ctx, check.Job.ID); !errors.Is(err, ErrJobNotRunning) {
		t.Fatalf("completed check resolved: %v", err)
	}
}

func TestFinishCheckRejectsDiscoveryRevisionChangeAfterValidation(t *testing.T) {
	f := newFixture(t)
	admission, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	project, execution, err := f.store.ResolveRunningCheckContext(f.ctx, admission.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	observations, err := makeCheckObservationRecord(project, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	discoveryStore := discovery.NewStore(f.db.SQL)
	settings, err := discoveryStore.Settings(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := discoveryStore.ApplyScan(f.ctx, settings, []discovery.Project{{Path: f.path, Root: f.root}}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.FinishCheck(f.ctx, admission.Job.ID, Succeeded, "", observations, &execution); err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Job(f.ctx, admission.Job.ID)
	if err != nil || job.State != Failed || job.FailureReason != CheckInputsUnavailable {
		t.Fatalf("check with stale discovery context = %+v, %v", job, err)
	}
	if _, _, err := f.store.CheckObservations(f.ctx, admission.Job.ID); !errors.Is(err, ErrCheckObservationsNotFound) {
		t.Fatalf("stale-context observations were recorded: %v", err)
	}
}
