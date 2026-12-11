package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/mstrhakr/go-compose-manager-plus/internal/actions"
	"github.com/mstrhakr/go-compose-manager-plus/internal/auth"
	"github.com/mstrhakr/go-compose-manager-plus/internal/discovery"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type blockedActionLog struct{ blocked chan struct{} }

func TestSavingEquivalentDiscoveryRootKeepsMutationGateEnabled(t *testing.T) {
	ctx := t.Context()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := auth.OpenDatabase(ctx, filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.SQL.Close() })
	manager, err := auth.NewManager(ctx, db, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := discovery.NewStore(db.SQL)
	if err := store.SetRoot(ctx, root); err != nil {
		t.Fatal(err)
	}
	gate := runtime.NewMutationGate()
	if err := gate.Verify(root, []runtime.ContainerMount{{Type: "bind", Source: root, Destination: root}}); err != nil {
		t.Fatal(err)
	}
	server := authServer{manager: manager, discovery: store, mutationGate: gate}
	form := url.Values{"root": {root + string(os.PathSeparator)}}
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	manager.SessionManager().LoadAndSave(http.HandlerFunc(server.saveRoot)).ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save root response = %d", response.Code)
	}
	settings, err := store.Settings(ctx)
	if err != nil || settings.Root != root {
		t.Fatalf("saved root = %q, err=%v", settings.Root, err)
	}
	if enabled, warning := gate.Status(); !enabled || warning != "" {
		t.Fatalf("equivalent root disabled mutation gate: enabled=%t warning=%q", enabled, warning)
	}
}

func (log blockedActionLog) Write(data []byte) (int, error) {
	if strings.Contains(string(data), "pending action blocked") {
		select {
		case log.blocked <- struct{}{}:
		default:
		}
	}
	return len(data), nil
}

func TestDiscoveryChangesWakeBlockedActions(t *testing.T) {
	for _, change := range []string{"root", "scan", "activate"} {
		t.Run(change, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			dir := t.TempDir()
			root := filepath.Join(dir, "root")
			project := filepath.Join(root, "example")
			if err := os.MkdirAll(project, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, "compose.yaml"), []byte("name: example\nservices:\n  web:\n    image: example:one\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			db, err := auth.OpenDatabase(ctx, filepath.Join(dir, "state"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.SQL.Close() })
			user, err := db.ProvisionInitialAdmin(ctx, "admin", "fixture-hash")
			if err != nil {
				t.Fatal(err)
			}
			user.AuthVersion, err = db.ChangePassword(ctx, user.ID, user.AuthVersion, "changed-fixture-hash")
			if err != nil {
				t.Fatal(err)
			}
			manager, err := auth.NewManager(ctx, db, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			store := discovery.NewStore(db.SQL)
			if err := store.SetRoot(ctx, root); err != nil {
				t.Fatal(err)
			}
			settings, err := store.Settings(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.ApplyScan(ctx, settings, []discovery.Project{{Path: project, Root: root}}); err != nil {
				t.Fatal(err)
			}
			settings, err = store.Settings(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Activate(ctx, settings, project); err != nil {
				t.Fatal(err)
			}
			actionStore, err := actions.OpenStore(ctx, db.SQL)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = actionStore.Close() })
			var job actions.Job
			if change == "scan" {
				admission, err := actionStore.EnqueueManualCheck(ctx, user.ID, user.AuthVersion, project, "fixture-engine")
				if err != nil {
					t.Fatal(err)
				}
				job = admission.Job
				if err := store.ApplyScan(ctx, settings, nil); err != nil {
					t.Fatal(err)
				}
			} else {
				confirmation, err := actionStore.Prepare(ctx, actions.Request{UserID: user.ID, AuthVersion: user.AuthVersion, Path: project, EngineID: "fixture-engine", Action: actions.Up})
				if err != nil {
					t.Fatal(err)
				}
				admission, err := actionStore.Confirm(ctx, confirmation, "")
				if err != nil {
					t.Fatal(err)
				}
				job = admission.Job
				if change == "root" {
					err = store.SetRoot(ctx, filepath.Join(dir, "other"))
				} else {
					_, err = db.SQL.ExecContext(ctx, `UPDATE discovered_projects SET active = 0 WHERE path = ?`, project)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			blocked := make(chan struct{}, 1)
			started := make(chan string, 1)
			execute := func(_ context.Context, job actions.Job, _ *types.Project) (actions.State, error) {
				started <- job.ID
				return actions.Failed, nil
			}
			check := func(ctx context.Context, job actions.Job, project *types.Project) (actions.State, *actions.CheckEvidence, error) {
				state, err := execute(ctx, job, project)
				return state, nil, err
			}
			scheduler, err := actions.NewScheduler(actionStore, execute, check, slog.New(slog.NewTextHandler(blockedActionLog{blocked}, nil)))
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- scheduler.Run(ctx) }()
			t.Cleanup(func() {
				cancel()
				select {
				case <-done:
				case <-time.After(time.Minute):
					t.Error("scheduler did not stop")
				}
			})
			select {
			case <-blocked:
			case <-ctx.Done():
				t.Fatal("scheduler did not report blocked action")
			}
			server := authServer{
				manager: manager, discovery: store, scheduler: scheduler,
				logger: slog.New(slog.NewTextHandler(io.Discard, nil)), mutationGate: runtime.NewMutationGate(),
			}
			var handler http.HandlerFunc
			form := url.Values{}
			switch change {
			case "root":
				handler = server.saveRoot
				form.Set("root", root)
			case "scan":
				handler = server.scanProjects
			case "activate":
				handler = server.activateProject
				form.Set("path", project)
			}
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			manager.SessionManager().LoadAndSave(handler).ServeHTTP(response, request)
			if response.Code != http.StatusSeeOther {
				t.Fatalf("discovery response = %d: %s", response.Code, response.Body.String())
			}
			select {
			case id := <-started:
				if id != job.ID {
					t.Fatalf("started %s, want %s", id, job.ID)
				}
			case <-ctx.Done():
				t.Fatal("eligible action was not woken by discovery change")
			}
		})
	}
}

func TestScanFailureReason(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("read: %w", os.ErrNotExist), "not_found"},
		{fmt.Errorf("inspect: %w", os.ErrPermission), "permission_denied"},
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "deadline_exceeded"},
		{errors.New("private details"), "other"},
		{nil, "other"},
	}
	for _, tt := range tests {
		if got := scanFailureReason(tt.err); got != tt.want {
			t.Errorf("scanFailureReason(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
