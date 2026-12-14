package web

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
)

func TestQueueProgressUsesDurableExactJobAndProjectAccess(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := auth.OpenDatabase(ctx, filepath.Join(dir, "app"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.SQL.Close() })
	user, err := db.ProvisionInitialAdmin(ctx, "queue-fixture", "fixture-hash")
	if err != nil {
		t.Fatal(err)
	}
	store, err := actions.OpenStore(ctx, db.SQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	output, err := actions.OpenOutputStore(ctx, filepath.Join(dir, "output"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = output.Close() })
	path := "/projects/one"
	now := time.Now().UnixNano()
	runningID, pendingID := strings.Repeat("a", 32), strings.Repeat("b", 32)
	for _, entry := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO discovered_projects(path,root,active,available,resolution_error) VALUES (?,'/projects',1,1,'')`, []any{path}},
		{`INSERT INTO action_snapshots(id,fingerprint,payload) VALUES ('snapshot','fixture',X'01')`, nil},
		{`INSERT INTO action_jobs(id,user_id,path,root,engine_id,project_name,action,options,snapshot_id,state,queue_position,created_at_ns)
			VALUES (?, ?, ?, '/projects', 'engine', 'stack', 'update',
			'{"ForceRecreate":false,"Wait":false,"Rebuild":false}', 'snapshot', 'running', 1, ?)`, []any{runningID, user.ID, path, now}},
		{`INSERT INTO action_jobs(id,user_id,path,root,engine_id,project_name,action,options,snapshot_id,state,queue_position,created_at_ns)
			VALUES (?, ?, ?, '/projects', 'engine', 'stack', 'update',
			'{"ForceRecreate":false,"Wait":false,"Rebuild":false}', 'snapshot', 'pending', 2, ?)`, []any{pendingID, user.ID, path, now + 1}},
		{`INSERT INTO update_overview(job_id,path) VALUES (?,?)`, []any{runningID, path}},
	} {
		if _, err := db.SQL.ExecContext(ctx, entry.query, entry.args...); err != nil {
			t.Fatal(err)
		}
	}
	job := actions.Job{ID: runningID, UserID: user.ID, Path: path, EngineID: "engine", ProjectName: "stack", Action: actions.Update}
	if err := output.Start(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := output.Append(ctx, job.ID, []byte("{\"kind\":\"work\",\"work\":{\"known\":4,\"completed\":2}}\n")); err != nil {
		t.Fatal(err)
	}
	server := authServer{actions: store, output: output, discovery: discovery.NewStore(db.SQL),
		logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	load := func(query string) *queuePageView {
		t.Helper()
		recorder := httptest.NewRecorder()
		view := server.loadQueue(recorder, httptest.NewRequest("GET", "/activity/queue"+query, nil))
		if view == nil || recorder.Code != 200 {
			t.Fatalf("queue response %d: %s", recorder.Code, recorder.Body.String())
		}
		return view
	}
	view := load("")
	if len(view.Active) != 2 || view.Active[0].ID != runningID || view.Active[0].Progress == nil ||
		view.Active[0].Progress.Estimate.Percent != 50 || view.Active[1].ID != pendingID ||
		view.Active[1].Progress == nil || view.Active[1].Progress.Estimate.Determinate {
		t.Fatalf("running and queued progress = %+v", view.Active)
	}
	if err := store.Finish(ctx, runningID, actions.Failed); err != nil {
		t.Fatal(err)
	}
	view = load("?state=failed")
	if len(view.Recent) != 1 || view.Recent[0].ID != runningID || view.Recent[0].State != "Failed" ||
		view.Recent[0].Progress == nil || !view.Recent[0].Progress.Frozen || view.Recent[0].Progress.Estimate.Percent != 50 {
		t.Fatalf("failed progress = %+v", view.Recent)
	}
	pauses, err := store.Pauses(ctx)
	if err != nil || len(pauses) != 1 || pauses[0].JobID != runningID {
		t.Fatalf("queue read altered recovery pause: %+v, %v", pauses, err)
	}
	if _, err := db.SQL.ExecContext(ctx, `DELETE FROM discovered_projects WHERE path = ?`, path); err != nil {
		t.Fatal(err)
	}
	view = load("?state=failed")
	if len(view.Recent) != 1 || view.Recent[0].Progress == nil || !view.Recent[0].Progress.Unavailable {
		t.Fatalf("removed stack output was exposed: %+v", view.Recent)
	}
}
