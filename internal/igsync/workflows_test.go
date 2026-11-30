package igsync

import (
	"slices"
	"testing"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/testsuite"
)

// The workflow tests start on a fixed day, so LookbackDays lands on a known
// date. Temporal's test clock skips the rate limit waits instead of sleeping.
var testStart = time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC)

// runWorkflow runs wf to the end with s's activities and returns its result.
func runWorkflow(t *testing.T, s *testSyncer, wf any, in any, result any) error {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetStartTime(testStart)
	env.RegisterActivity(s.Syncer)
	env.RegisterWorkflow(wf)

	env.ExecuteWorkflow(wf, in)
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow didn't finish")
	}
	if err := env.GetWorkflowError(); err != nil {
		return err
	}
	if err := env.GetWorkflowResult(result); err != nil {
		t.Fatal(err)
	}
	return nil
}

// savedRun is the one row the workflow wrote.
func savedRun(t *testing.T, s *testSyncer) models.SyncRun {
	t.Helper()
	if len(s.runs.Runs) != 1 {
		t.Fatalf("got %d runs, want 1", len(s.runs.Runs))
	}
	run := s.runs.Runs[0]
	if run.FinishedAt == nil {
		t.Error("the run was never finished")
	}
	if run.WorkflowID == "" {
		t.Error("the run has no workflow ID")
	}
	return run
}

func TestSyncWorkflow(t *testing.T) {
	s := newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{
		"":   {Media: []meta.Media{media("m1", "alppouch", "2026-11-20"), media("m2", "alppouch", "2026-11-19")}, Next: "c1", UsagePct: ptr(20)},
		"c1": {Media: []meta.Media{media("m3", "alppouch", "2026-11-18")}, UsagePct: ptr(35)},
	}

	var got models.SyncRun
	err := runWorkflow(t, s, Sync, SyncInput{AccountID: 1, LookbackDays: 30, Custom: true}, &got)
	if err != nil {
		t.Fatal(err)
	}

	run := savedRun(t, s)
	if run.Kind != models.SyncRunPosts || run.Collabs || !run.Custom || run.LookbackDays != 30 ||
		run.Pages != 2 || run.PostsSeen != 3 || run.PostsNew != 3 || !intEqual(run.PeakUsagePct, ptr(35)) || run.Error != "" {
		t.Errorf("saved run = %+v", run)
	}
	if want := "page 2, back to Nov 18 (stops at Oct 23)"; run.Progress != want {
		t.Errorf("progress = %q, want %q", run.Progress, want)
	}
	if got.Pages != 2 || got.FinishedAt == nil {
		t.Errorf("workflow result = %+v, want the finished run", got)
	}
	if len(s.posts.Posts) != 3 {
		t.Errorf("saved %d posts, want 3", len(s.posts.Posts))
	}
}

func TestSyncWorkflowCollabs(t *testing.T) {
	s := newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("b1", "bob", "2026-11-20")}}}

	var got models.SyncRun
	err := runWorkflow(t, s, Sync, SyncInput{AccountID: 1, Collabs: true, LookbackDays: 7}, &got)
	if err != nil {
		t.Fatal(err)
	}
	if run := savedRun(t, s); !run.Collabs || run.Custom || s.meta.collabCalls != 1 {
		t.Errorf("run = %+v after %d collab calls, want a scheduled collabs run", run, s.meta.collabCalls)
	}
}

func TestSyncWorkflowPhotos(t *testing.T) {
	tests := []struct {
		name        string
		collabs     bool
		collabCalls int
	}{
		{"own", false, 0},
		{"collabs", true, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestSyncer()
			s.posts.Posts = []models.IGPost{{IGMediaID: "m1", MediaURL: "old"}}
			m1 := media("m1", "alppouch", "2026-11-20")
			m1.MediaURL = "new"
			s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{m1}}}

			var got models.SyncRun
			err := runWorkflow(t, s, Sync, SyncInput{AccountID: 1, Collabs: tt.collabs, LookbackDays: 730, Photos: true}, &got)
			if err != nil {
				t.Fatal(err)
			}

			run := savedRun(t, s)
			if run.Kind != models.SyncRunPhotos || run.Collabs != tt.collabs || run.LookbackDays != 730 || run.PostsSeen != 1 || run.Error != "" {
				t.Errorf("saved run = %+v", run)
			}
			if s.posts.Posts[0].MediaURL != "new" {
				t.Error("the link wasn't refreshed")
			}
			if s.meta.insightsCalls != 0 || s.meta.collabCalls != tt.collabCalls {
				t.Errorf("%d insights and %d collab calls, want 0 and %d", s.meta.insightsCalls, s.meta.collabCalls, tt.collabCalls)
			}
		})
	}
}

func TestSyncWorkflowWaitsOutRateLimit(t *testing.T) {
	s := newTestSyncer()
	s.meta.listErr = rateLimited // the first call only
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("m1", "alppouch", "2026-11-20")}}}

	var got models.SyncRun
	err := runWorkflow(t, s, Sync, SyncInput{AccountID: 1, LookbackDays: 7}, &got)
	if err != nil {
		t.Fatalf("got %v, want the retry to work", err)
	}
	if s.meta.listCalls != 2 || savedRun(t, s).Error != "" {
		t.Errorf("%d list calls, run %+v; want one retry, then ok", s.meta.listCalls, s.runs.Runs[0])
	}
	if took := got.FinishedAt.Sub(got.StartedAt); took < rateLimitWait {
		t.Errorf("run took %v, want it to wait %v first", took, rateLimitWait)
	}
}

func TestSyncWorkflowFails(t *testing.T) {
	s := newTestSyncer()
	s.meta.listErr = meta.ErrInvalidToken

	var got models.SyncRun
	err := runWorkflow(t, s, Sync, SyncInput{AccountID: 1, LookbackDays: 7}, &got)
	if err == nil {
		t.Fatal("want the workflow to fail")
	}
	if s.meta.listCalls != 1 {
		t.Errorf("%d list calls, want no retries for a bad token", s.meta.listCalls)
	}
	// The row still says why, for the sync page
	if run := savedRun(t, s); run.Error != meta.ErrInvalidToken.Error() {
		t.Errorf("run error = %q, want %q", run.Error, meta.ErrInvalidToken)
	}
}

func TestPartnerViewsWorkflow(t *testing.T) {
	s := newTestSyncer()
	s.posts.Reels = []models.PartnerReels{
		{Username: "bob", Oldest: date("2026-11-01")},
		{Username: "gone", Oldest: date("2026-11-01")},
	}
	b1 := media("b1", "", "2026-11-10")
	b1.ViewCount = ptr(500)
	b2 := media("b2", "", "2026-11-02")
	b2.ViewCount = ptr(300)
	s.meta.discovery = map[string]meta.MediaPage{
		"bob/":   {Media: []meta.Media{b1}, Next: "c1"},
		"bob/c1": {Media: []meta.Media{b2}},
	}
	s.meta.partnerErr = map[string]error{"gone": errBoom}

	var got PartnerViewsResult
	err := runWorkflow(t, s, PartnerViews, PartnerViewsInput{AccountID: 1, LookbackDays: 30, Custom: true}, &got)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got.Skipped, []string{"gone"}) {
		t.Errorf("skipped %v, want gone", got.Skipped)
	}
	run := savedRun(t, s)
	if run.Kind != models.SyncRunViews || run.Pages != 3 || run.PostsSeen != 2 || run.Error != "" {
		t.Errorf("saved run = %+v", run)
	}
	if want := "@gone page 1, partner 2 of 2, 1 skipped"; run.Progress != want {
		t.Errorf("progress = %q, want %q", run.Progress, want)
	}
	if s.posts.Views["b1"] != 500 || s.posts.Views["b2"] != 300 {
		t.Errorf("views = %v, want b1 500 and b2 300", s.posts.Views)
	}
}

func TestPartnerViewsWorkflowNoPartners(t *testing.T) {
	s := newTestSyncer()

	var got PartnerViewsResult
	err := runWorkflow(t, s, PartnerViews, PartnerViewsInput{AccountID: 1, LookbackDays: 30}, &got)
	if err != nil {
		t.Fatal(err)
	}
	if run := savedRun(t, s); run.Pages != 0 || run.Error != "" {
		t.Errorf("run = %+v, want an empty ok run", run)
	}
}

func TestPartnerViewsWorkflowListFails(t *testing.T) {
	s := newTestSyncer()
	s.posts.Err = errBoom

	var got PartnerViewsResult
	if err := runWorkflow(t, s, PartnerViews, PartnerViewsInput{AccountID: 1, LookbackDays: 30}, &got); err == nil {
		t.Fatal("want the workflow to fail")
	}
	if run := savedRun(t, s); run.Error != errBoom.Error() {
		t.Errorf("run error = %q, want %q", run.Error, errBoom)
	}
}

func TestDailyStatsWorkflow(t *testing.T) {
	s := newTestSyncer()
	s.meta.views = ptr(100)
	s.meta.followers = 1234

	var got models.SyncRun
	err := runWorkflow(t, s, DailyStats, DailyStatsInput{AccountID: 1, Days: 3}, &got)
	if err != nil {
		t.Fatal(err)
	}

	// Newest first, from yesterday on Meta's clock
	var days []string
	for _, d := range s.stats.Days {
		days = append(days, d.Date.Format(time.DateOnly))
	}
	if want := []string{"2026-11-21", "2026-11-20", "2026-11-19"}; !slices.Equal(days, want) {
		t.Errorf("saved %v, want %v", days, want)
	}
	if !intEqual(s.stats.Days[0].Followers, ptr(1234)) || s.stats.Days[1].Followers != nil {
		t.Error("only the newest day gets today's follower count")
	}

	run := savedRun(t, s)
	if run.Kind != models.SyncRunStats || run.Pages != 3 || run.LookbackDays != 3 || run.Progress != "day 3 of 3, Nov 19" {
		t.Errorf("saved run = %+v", run)
	}
}

func TestDailyStatsWorkflowFails(t *testing.T) {
	s := newTestSyncer()
	s.meta.dayErr = meta.ErrInvalidToken

	var got models.SyncRun
	if err := runWorkflow(t, s, DailyStats, DailyStatsInput{AccountID: 1, Days: 3}, &got); err == nil {
		t.Fatal("want the workflow to fail")
	}
	if run := savedRun(t, s); run.Error != meta.ErrInvalidToken.Error() || len(s.stats.Days) != 0 {
		t.Errorf("run = %+v with %d days saved, want it failed on the first day", run, len(s.stats.Days))
	}
}
