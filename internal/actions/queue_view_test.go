package actions

import (
	"context"
	"fmt"
	"testing"
)

func TestQueueRejectsInvalidFilters(t *testing.T) {
	store := &Store{}
	for _, filter := range []QueueFilter{
		{Action: "delete"}, {State: "done"}, {Path: "relative"}, {Path: "/projects/../other"},
	} {
		if _, err := store.Queue(context.Background(), filter); err == nil {
			t.Errorf("accepted invalid queue filter: %+v", filter)
		}
	}
}

func TestQueueViewFiltersAndBoundsHistory(t *testing.T) {
	f := newFixture(t)
	second := f.addProject(t, "two", "other")
	admission, _, err := f.store.EnqueueScheduledCheck(f.ctx, f.path, "fixture-engine")
	if err != nil {
		t.Fatal(err)
	}
	source := admission.Job.ID
	for i := 0; i < QueueRecentLimit+2; i++ {
		path := f.path
		if i == 0 {
			path = second
		}
		_, err := f.db.SQL.ExecContext(f.ctx, `INSERT INTO action_jobs
			(id, user_id, path, root, engine_id, project_name, action, options, snapshot_id,
			state, queue_position, created_at_ns, completed_at_ns)
			SELECT ?, user_id, ?, root, engine_id, 'example', action, options, NULL,
				'succeeded', queue_position, ?, ? FROM action_jobs WHERE id = ?`,
			fmt.Sprintf("recent-%03d", i), path, i+1, i+1, source)
		if err != nil {
			t.Fatal(err)
		}
	}
	view, err := f.store.Queue(f.ctx, QueueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Active) != 1 || view.Active[0].ID != source || len(view.Recent) != QueueRecentLimit ||
		!view.Truncated || view.Recent[0].ID != "recent-101" {
		t.Fatalf("unexpected queue view: %+v", view)
	}
	view, err = f.store.Queue(f.ctx, QueueFilter{Action: Check, State: Succeeded, Path: second})
	if err != nil || len(view.Active) != 0 || len(view.Recent) != 1 || view.Recent[0].ID != "recent-000" || view.Truncated {
		t.Fatalf("filtered queue view = %+v, %v", view, err)
	}
	view, err = f.store.Queue(f.ctx, QueueFilter{Action: Update})
	if err != nil || len(view.Active) != 0 || len(view.Recent) != 0 {
		t.Fatalf("nonmatching queue view = %+v, %v", view, err)
	}
}
