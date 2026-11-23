package models

import (
	"testing"
	"time"
)

// now is rounded to what Postgres stores, so times read back compare equal.
func now() time.Time {
	return time.Now().Truncate(time.Microsecond)
}

func TestSyncRunLifecycle(t *testing.T) {
	db := newTestDB(t)
	m := &SyncRunModel{DB: db}
	ctx := t.Context()

	started := now().Add(-time.Hour)
	id, err := m.Start(ctx, SyncRun{Kind: SyncRunPosts, Collabs: true, LookbackDays: 7, Custom: true, WorkflowID: "wf-1", StartedAt: started})
	if err != nil {
		t.Fatal(err)
	}

	runs, err := m.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := SyncRun{ID: id, Kind: SyncRunPosts, Collabs: true, LookbackDays: 7, Custom: true, WorkflowID: "wf-1", StartedAt: started}
	if len(runs) != 1 || !sameRun(runs[0], want) {
		t.Fatalf("got %+v, want [%+v]", runs, want)
	}

	last, err := m.LastSuccess(ctx, SyncRunPosts)
	if err != nil || last != nil {
		t.Errorf("LastSuccess while running = %v, %v; want nil", last, err)
	}

	// Progress partway through
	run := runs[0]
	run.Pages, run.PostsSeen, run.PostsNew, run.PeakUsagePct, run.Progress = 2, 20, 1, ptr(30), "page 2"
	if err := m.Update(ctx, run); err != nil {
		t.Fatal(err)
	}

	// Finished
	finished := now()
	run.FinishedAt = &finished
	run.Pages, run.Progress = 3, "page 3"
	if err := m.Update(ctx, run); err != nil {
		t.Fatal(err)
	}

	runs, err = m.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || !sameRun(runs[0], run) {
		t.Errorf("got %+v, want [%+v]", runs, run)
	}

	last, err = m.LastSuccess(ctx, SyncRunPosts)
	if err != nil || last == nil || !last.Equal(finished) {
		t.Errorf("LastSuccess = %v, %v; want %v", last, err, finished)
	}
	last, err = m.LastSuccess(ctx, SyncRunStats)
	if err != nil || last != nil {
		t.Errorf("LastSuccess for another kind = %v, %v; want nil", last, err)
	}
}

func TestSyncRunFailed(t *testing.T) {
	db := newTestDB(t)
	m := &SyncRunModel{DB: db}
	ctx := t.Context()

	id, err := m.Start(ctx, SyncRun{Kind: SyncRunStats, StartedAt: now()})
	if err != nil {
		t.Fatal(err)
	}
	finished := now()
	err = m.Update(ctx, SyncRun{ID: id, FinishedAt: &finished, Error: "meta: rate limited"})
	if err != nil {
		t.Fatal(err)
	}

	last, err := m.LastSuccess(ctx, SyncRunStats)
	if err != nil || last != nil {
		t.Errorf("LastSuccess = %v, %v; want a failed run not to count", last, err)
	}
}

func TestSyncRunCrashed(t *testing.T) {
	db := newTestDB(t)
	m := &SyncRunModel{DB: db}
	ctx := t.Context()

	id, err := m.Start(ctx, SyncRun{Kind: SyncRunViews, StartedAt: now()})
	if err != nil {
		t.Fatal(err)
	}

	if err := m.Crashed(ctx, id, "workflow terminated"); err != nil {
		t.Fatal(err)
	}
	// A finished row is left alone
	if err := m.Crashed(ctx, id, "something else"); err != nil {
		t.Fatal(err)
	}

	runs, err := m.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].FinishedAt == nil || runs[0].Error != "workflow terminated" {
		t.Errorf("got %+v, want it finished with the first reason", runs)
	}
}

func TestSyncRunsRecent(t *testing.T) {
	db := newTestDB(t)
	m := &SyncRunModel{DB: db}
	ctx := t.Context()

	start := func(started time.Time, finished bool) int64 {
		id, err := m.Start(ctx, SyncRun{Kind: SyncRunPosts, StartedAt: started})
		if err != nil {
			t.Fatal(err)
		}
		if finished {
			f := started.Add(time.Minute)
			if err := m.Update(ctx, SyncRun{ID: id, FinishedAt: &f}); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}

	oldDone := start(now().AddDate(0, 0, -8), true)
	oldStuck := start(now().AddDate(0, 0, -9), false)
	recent := start(now().Add(-time.Hour), true)

	runs, err := m.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, r := range runs {
		got = append(got, r.ID)
	}
	if len(got) != 2 || got[0] != recent || got[1] != oldStuck {
		t.Errorf("got %v, want [%d %d] (not %d, finished over a week ago)", got, recent, oldStuck, oldDone)
	}
}

func sameRun(a, b SyncRun) bool {
	sameFinish := (a.FinishedAt == nil) == (b.FinishedAt == nil) &&
		(a.FinishedAt == nil || a.FinishedAt.Equal(*b.FinishedAt))
	return a.ID == b.ID && a.Kind == b.Kind && a.Collabs == b.Collabs &&
		a.LookbackDays == b.LookbackDays && a.Custom == b.Custom && a.WorkflowID == b.WorkflowID &&
		a.StartedAt.Equal(b.StartedAt) && sameFinish && a.Pages == b.Pages &&
		a.PostsSeen == b.PostsSeen && a.PostsNew == b.PostsNew &&
		intEqual(a.PeakUsagePct, b.PeakUsagePct) && a.Progress == b.Progress && a.Error == b.Error
}
