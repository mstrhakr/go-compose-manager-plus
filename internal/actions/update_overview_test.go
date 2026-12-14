package actions

import (
	"context"
	"errors"
	"testing"
	"time"
)

type overviewOutputFixture struct {
	output JobOutput
	err    error
	read   func()
}

func (f overviewOutputFixture) Read(context.Context, string) (JobOutput, error) {
	if f.read != nil {
		f.read()
	}
	return f.output, f.err
}

func TestUpdateOverviewSelectsLatestStartedAndCountsWaiting(t *testing.T) {
	f := newFixture(t)
	first := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	queued, err := f.store.UpdateOverview(f.ctx, f.path)
	if err != nil || queued.Job == nil || queued.Job.ID != first.ID || queued.Waiting != 1 {
		t.Fatalf("queued overview = %+v, %v", queued, err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	second := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	view, err := f.store.UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job == nil || view.Job.ID != first.ID || view.Job.State != Running || view.Waiting != 1 {
		t.Fatalf("running plus waiting = %+v, %v", view, err)
	}
	if err := f.store.Finish(f.ctx, first.ID, Failed); err != nil {
		t.Fatal(err)
	}
	view, err = f.store.UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job == nil || view.Job.ID != first.ID || view.Job.State != Failed || view.Waiting != 1 {
		t.Fatalf("waiting job hid unviewed failure = %+v, %v", view, err)
	}
	if err := f.store.ResumePause(f.ctx, first.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	// Admission timestamps must not replace actual start ordering.
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET created_at_ns = 1 WHERE id = ?`, second.ID); err != nil {
		t.Fatal(err)
	}
	view, err = openTestStore(t, f.db.SQL).UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job == nil || view.Job.ID != second.ID || view.Waiting != 0 {
		t.Fatalf("later start did not replace older failure = %+v, %v", view, err)
	}
	if count, err := f.store.RecoverInterrupted(f.ctx); err != nil || count != 1 {
		t.Fatalf("recover running Update = %d, %v", count, err)
	}
	view, err = f.store.UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job == nil || view.Job.ID != second.ID || view.Job.State != Unknown {
		t.Fatalf("interrupted overview = %+v, %v", view, err)
	}
	pauses, err := f.store.Pauses(f.ctx)
	if err != nil || len(pauses) != 1 || pauses[0].JobID != second.ID {
		t.Fatalf("Overview read changed recovery state: %+v, %v", pauses, err)
	}
}

func TestUpdateOverviewReportsUnorderedLegacyHistory(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `UPDATE action_jobs SET state = 'succeeded' WHERE id = ?`, job.ID); err != nil {
		t.Fatal(err)
	}
	view, err := f.store.UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job != nil || !view.StartOrderUnavailable {
		t.Fatalf("legacy ordering was invented = %+v, %v", view, err)
	}
	other := f.addProject(t, "other", "other")
	view, err = f.store.UpdateOverview(f.ctx, other)
	if err != nil || view.Job != nil || view.StartOrderUnavailable || view.Waiting != 0 {
		t.Fatalf("another stack inherited history = %+v, %v", view, err)
	}
}

func TestUpdateProgressPublicationFreezesAndRejectsLateReads(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	reader := overviewOutputFixture{output: JobOutput{
		JobID: job.ID, UserID: job.UserID, Path: job.Path, EngineID: job.EngineID,
		ProjectName: job.ProjectName, Action: Update,
		Data: []byte("{\"kind\":\"work\",\"work\":{\"known\":2,\"completed\":1}}\n"),
	}}
	now := time.Now()
	progress, err := f.store.UpdateProgress(f.ctx, job.ID, reader, now)
	if err != nil || progress.Estimate.Percent != 50 || !progress.Estimate.Determinate {
		t.Fatalf("published progress = %+v, %v", progress, err)
	}
	reader.output.Data = []byte("{\"kind\":\"work\",\"work\":{\"known\":4,\"completed\":1}}\n")
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, reader, now.Add(time.Second))
	if err != nil || progress.Estimate.Percent != 25 {
		t.Fatalf("discovery did not lower progress = %+v, %v", progress, err)
	}
	reader.output.Data = []byte("{\"kind\":\"work\",\"work\":{\"known\":2,\"completed\":1}}\n")
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, reader, now)
	if err != nil || progress.Estimate.Percent != 25 {
		t.Fatalf("late poll replaced newer progress = %+v, %v", progress, err)
	}
	reader.read = func() {
		if err := f.store.Finish(f.ctx, job.ID, Failed); err != nil {
			t.Fatal(err)
		}
	}
	current, progress, err := f.store.UpdateProgressSnapshot(f.ctx, job.ID, reader, now.Add(2*time.Second))
	if err != nil || current.State != Failed || !progress.Frozen || progress.Estimate.Percent != 25 {
		t.Fatalf("completion race changed served state/progress = %s, %+v, %v", current.State, progress, err)
	}

	reader.read = nil
	progress, err = openTestStore(t, f.db.SQL).UpdateProgress(f.ctx, job.ID, reader, now.Add(time.Hour))
	if err != nil || !progress.Frozen || progress.Estimate.Percent != 25 {
		t.Fatalf("restart advanced failed progress = %+v, %v", progress, err)
	}
	pauses, err := f.store.Pauses(f.ctx)
	if err != nil || len(pauses) != 1 {
		t.Fatalf("progress read resumed action safety pause = %+v, %v", pauses, err)
	}
	reader.err = errors.New("output read failed")
	if _, err := f.store.UpdateProgress(f.ctx, job.ID, reader, now); !errors.Is(err, reader.err) {
		t.Fatalf("output read error was hidden: %v", err)
	}
}

func TestUpdateResultViewsArePerAccountDurableAndNeverResume(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if err := f.store.MarkUpdateResultViewed(f.ctx, f.user.ID, job.ID); !errors.Is(err, ErrUpdateResultUnavailable) {
		t.Fatalf("pending Update counted as opened: %v", err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.RecoverInterrupted(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO users
		SELECT 'other-account', 'other-admin', password_hash, 0, 1, created_at_unix
		FROM users WHERE id = ?`, f.user.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.store.MarkUpdateResultViewed(f.ctx, f.user.ID, job.ID); err != nil {
			t.Fatal(err)
		}
	}
	reopened := openTestStore(t, f.db.SQL)
	for userID, expected := range map[string]bool{f.user.ID: true, "other-account": false} {
		viewed, err := reopened.UpdateResultViewed(f.ctx, userID, job.ID)
		if err != nil || viewed != expected {
			t.Fatalf("account %s opened = %v, %v", userID, viewed, err)
		}
	}
	view, err := reopened.UpdateOverview(f.ctx, f.path)
	if err != nil || view.Job == nil || view.Job.ID != job.ID || view.Job.State != Unknown {
		t.Fatalf("opening a result changed the selected outcome: %+v, %v", view, err)
	}
	pauses, err := reopened.Pauses(f.ctx)
	if err != nil || len(pauses) != 1 || pauses[0].JobID != job.ID {
		t.Fatalf("opening unknown result changed recovery pause: %+v, %v", pauses, err)
	}
	successor := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	viewed, err := reopened.UpdateResultViewed(f.ctx, f.user.ID, successor.ID)
	if err != nil || viewed {
		t.Fatalf("opening an older result hid its successor: %v, %v", viewed, err)
	}
	if _, err := f.db.SQL.ExecContext(f.ctx, `DELETE FROM action_jobs WHERE id = ?`, job.ID); err != nil {
		t.Fatal(err)
	}
	viewed, err = reopened.UpdateResultViewed(f.ctx, f.user.ID, job.ID)
	if err != nil || viewed {
		t.Fatalf("job deletion retained orphan view state: %v, %v", viewed, err)
	}
}

func TestUpdateOverviewRejectsInvalidInputs(t *testing.T) {
	store := &Store{}
	for _, path := range []string{"", "relative", "/projects/../other"} {
		if _, err := store.UpdateOverview(t.Context(), path); err == nil {
			t.Fatalf("accepted invalid path %q", path)
		}
	}
	if _, err := store.UpdateProgress(t.Context(), "", nil, time.Now()); err == nil {
		t.Fatal("accepted missing Update identity")
	}
}

func TestUpdateOverviewStartOrderIsAtomicWithReservation(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	if _, err := f.db.SQL.ExecContext(f.ctx, `CREATE TRIGGER reject_overview BEFORE INSERT ON update_overview
		BEGIN SELECT RAISE(FAIL, 'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err == nil {
		t.Fatal("reservation ignored failed start-order persistence")
	}
	actual, err := f.store.Job(f.ctx, job.ID)
	if err != nil || actual.State != Pending {
		t.Fatalf("failed start-order write left claimed job = %+v, %v", actual, err)
	}
}

func TestUpdateProgressInterruptedAndUnavailableFallbacks(t *testing.T) {
	f := newFixture(t)
	job := f.confirm(t, f.prepare(t, f.path, Update), "").Job
	neverRead := overviewOutputFixture{read: func() { t.Fatal("pending Update read command output") }}
	progress, err := f.store.UpdateProgress(f.ctx, job.ID, neverRead, time.Now())
	if err != nil || progress != (UpdateProgress{}) {
		t.Fatalf("pending Update = %+v, %v", progress, err)
	}
	if _, _, _, err := f.store.ClaimNext(f.ctx); err != nil {
		t.Fatal(err)
	}
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, overviewOutputFixture{err: ErrOutputNotFound}, time.Now())
	if err != nil || !progress.Unavailable {
		t.Fatalf("missing output = %+v, %v", progress, err)
	}
	reader := overviewOutputFixture{output: JobOutput{
		JobID: job.ID, UserID: job.UserID, Path: job.Path, EngineID: job.EngineID,
		ProjectName: job.ProjectName, Action: Update,
		Data: []byte("{\"kind\":\"work\",\"work\":{\"known\":4,\"completed\":3}}\n"),
	}}
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, reader, time.Now())
	if err != nil || progress.Estimate.Percent != 75 {
		t.Fatalf("restored recording = %+v, %v", progress, err)
	}
	if _, err := f.store.RecoverInterrupted(f.ctx); err != nil {
		t.Fatal(err)
	}
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, reader, time.Now().Add(time.Hour))
	if err != nil || !progress.Frozen || progress.Estimate.Percent != 75 {
		t.Fatalf("interrupted progress = %+v, %v", progress, err)
	}
	reader.output.Unavailable = true
	progress, err = f.store.UpdateProgress(f.ctx, job.ID, reader, time.Now().Add(time.Hour))
	if err != nil || !progress.Unavailable || progress.Frozen {
		t.Fatalf("unavailable recording reused old percentage = %+v, %v", progress, err)
	}
}
