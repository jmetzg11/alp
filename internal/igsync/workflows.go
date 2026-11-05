package igsync

import (
	"errors"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const TaskQueue = "igsync"

const pause = time.Minute

type SyncInput struct {
	AccountID    int64
	Collabs      bool // false: /media, true: /collaborative_media
	LookbackDays int  // how far back to go, from when the run starts

	// Set when the run continues as new, so it picks up where it left off
	Since time.Time
	After string
	Run   models.SyncRun // the totals so far
}

// Sync pages through one of the account's lists, then records the run,
// whether it worked or not.
func Sync(ctx workflow.Context, in SyncInput) error {
	ctx = withActivityOptions(ctx)

	if in.Since.IsZero() {
		now := workflow.Now(ctx)
		in.Since = now.AddDate(0, 0, -in.LookbackDays)
		in.Run = models.SyncRun{Kind: models.SyncRunPosts, Collabs: in.Collabs, LookbackDays: in.LookbackDays, StartedAt: now}
	}

	err := fetchPages(ctx, &in)
	if workflow.IsContinueAsNewError(err) {
		return err
	}
	return recordRun(ctx, in.Run, err)
}

// recordRun saves the run for the logs page. err is how the run ended, and it's
// what the workflow returns, so a failed run still shows as failed in Temporal.
func recordRun(ctx workflow.Context, run models.SyncRun, err error) error {
	run.FinishedAt = workflow.Now(ctx)
	if err != nil {
		run.Error = errorMessage(err)
	}

	var s *Syncer
	recordErr := workflow.ExecuteActivity(ctx, s.RecordRun, run).Get(ctx, nil)
	if err != nil {
		return err
	}
	return recordErr
}

// fetchPages goes newest first until it reaches a post older than
// LookbackDays or the end of the list, adding each page to in.Run.
func fetchPages(ctx workflow.Context, in *SyncInput) error {
	var s *Syncer
	fetchPage := s.FetchOwnPage
	if in.Collabs {
		fetchPage = s.FetchCollabsPage
	}

	for {
		var page PageResult
		err := workflow.ExecuteActivity(ctx, fetchPage, in.AccountID, in.After, in.Since).Get(ctx, &page)
		if err != nil {
			return err
		}

		addPage(&in.Run, page)

		if page.Next == "" {
			return nil
		}
		in.After = page.Next

		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, Sync, *in)
		}

		err = workflow.Sleep(ctx, pause)
		if err != nil {
			return err
		}
	}
}

// addPage adds a fetched page to the run's totals.
func addPage(run *models.SyncRun, page PageResult) {
	run.Pages++
	run.PostsSeen += page.Posts
	run.PostsNew += page.NewPosts
	if page.UsagePct != nil && (run.PeakUsagePct == nil || *page.UsagePct > *run.PeakUsagePct) {
		run.PeakUsagePct = page.UsagePct
	}
}

type PartnerViewsInput struct {
	AccountID    int64
	LookbackDays int // how far back to go, from when the run starts

	// Set when the run continues as new, so it picks up where it left off
	Partners []models.PartnerReels // still to do, starting with the current one
	After    string
	Run      models.SyncRun // the totals so far
}

// PartnerViews updates the views on partners' reels, then records the run. The
// collab sync can't: Business Discovery works per account and only has views,
// so it reads each partner's feed and keeps the posts we already have.
func PartnerViews(ctx workflow.Context, in PartnerViewsInput) error {
	ctx = withActivityOptions(ctx)

	if in.Run.StartedAt.IsZero() {
		now := workflow.Now(ctx)
		in.Run = models.SyncRun{Kind: models.SyncRunViews, LookbackDays: in.LookbackDays, StartedAt: now}

		var s *Syncer
		since := now.AddDate(0, 0, -in.LookbackDays)
		err := workflow.ExecuteActivity(ctx, s.ListPartners, since).Get(ctx, &in.Partners)
		if err != nil {
			return recordRun(ctx, in.Run, err)
		}
	}

	err := fetchPartners(ctx, &in)
	if workflow.IsContinueAsNewError(err) {
		return err
	}
	return recordRun(ctx, in.Run, err)
}

func fetchPartners(ctx workflow.Context, in *PartnerViewsInput) error {
	var s *Syncer

	for len(in.Partners) > 0 {
		var page PageResult
		err := workflow.ExecuteActivity(ctx, s.FetchPartnerPage, in.AccountID, in.Partners[0], in.After).Get(ctx, &page)
		if err != nil {
			return err
		}

		addPage(&in.Run, page)

		in.After = page.Next
		if page.Next == "" {
			in.Partners = in.Partners[1:]
			if len(in.Partners) == 0 {
				return nil
			}
		}

		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, PartnerViews, *in)
		}

		err = workflow.Sleep(ctx, pause)
		if err != nil {
			return err
		}
	}
	return nil
}

type DailyStatsInput struct {
	AccountID int64
	Days      int // how many days to fetch, going back from yesterday
}

// DailyStats saves one row per day, newest first, then records the run. The
// schedule asks for a few days so Meta's late updates and a missed run get
// filled in. A one-off run with a lot of days is the backfill.
func DailyStats(ctx workflow.Context, in DailyStatsInput) error {
	ctx = withActivityOptions(ctx)

	run := models.SyncRun{Kind: models.SyncRunStats, LookbackDays: in.Days, StartedAt: workflow.Now(ctx)}
	err := fetchDays(ctx, in, &run)
	return recordRun(ctx, run, err)
}

func fetchDays(ctx workflow.Context, in DailyStatsInput, run *models.SyncRun) error {
	var s *Syncer
	yesterday := meta.Yesterday(workflow.Now(ctx))

	for i := range in.Days {
		if i > 0 {
			err := workflow.Sleep(ctx, pause)
			if err != nil {
				return err
			}
		}

		date := yesterday.AddDate(0, 0, -i).Format(time.DateOnly)
		err := workflow.ExecuteActivity(ctx, s.FetchDay, in.AccountID, date, i == 0).Get(ctx, nil)
		if err != nil {
			return err
		}
		run.Pages++
	}
	return nil
}

func withActivityOptions(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		// If something keeps failing, give up: the next scheduled run covers
		// the same data.
		RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 5},
	})
}

// errorMessage is the activity's own error, without the Temporal wrapping
// around it.
func errorMessage(err error) string {
	var appErr *temporal.ApplicationError
	if errors.As(err, &appErr) {
		return appErr.Message()
	}
	return err.Error()
}
