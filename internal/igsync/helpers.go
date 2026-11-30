package igsync

import (
	"context"
	"errors"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// What the workflows share. Each workflow and its activities are in their own
// sync_*.go file.

const TaskQueue = "igsync"

const rateLimitWait = time.Hour

// Syncer's exported methods are the Temporal activities. The page fetches do
// one page per call.
type Syncer struct {
	Meta     MetaAPI
	Posts    models.IGPostModelInterface
	Accounts models.AccountModelInterface
	Runs     models.SyncRunModelInterface
	Stats    models.IGDailyStatsModelInterface
}

// MetaAPI is the *meta.Client calls the activities make.
type MetaAPI interface {
	Media(igUserID, token, after string) (meta.MediaPage, error)
	CollaborativeMedia(igUserID, token, after string) (meta.MediaPage, error)
	DiscoveryMedia(igUserID, username, token, after string) (meta.MediaPage, error)
	MediaInsights(mediaID, token string) (views, saves *int, err error)
	DayTotals(igUserID, token string, day time.Time) (views, interactions *int, err error)
	NewFollowers(igUserID, token string, day time.Time) (*int, error)
	FollowersCount(igUserID, token string) (int, error)
	MediaPhotos(igUserID, token, after string) (meta.MediaPage, error)
	CollaborativeMediaPhotos(igUserID, token, after string) (meta.MediaPage, error)
}

// PageResult is what a fetch did, and it's what the Temporal UI shows for the
// activity. Next is the cursor for the following page, empty when the run is
// done.
type PageResult struct {
	Partner  string `json:",omitempty"` // whose feed, on partner pages
	Skipped  string `json:",omitempty"` // why a partner was skipped
	Next     string
	Posts    int    // posts saved
	NewPosts int    // of those, how many weren't in the table yet
	Oldest   string `json:",omitempty"` // date of the oldest post reached on this page
	NoViews  int    `json:",omitempty"` // posts saved without views, on post pages
	UsagePct *int   `json:",omitempty"` // highest rate limit percent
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

// startRun makes the run's row on the sync page and sets run.ID.
func startRun(ctx workflow.Context, run *models.SyncRun) error {
	run.WorkflowID = workflow.GetInfo(ctx).WorkflowExecution.ID

	var s *Syncer
	return workflow.ExecuteActivity(ctx, s.StartRun, *run).Get(ctx, &run.ID)
}

func saveProgress(ctx workflow.Context, run models.SyncRun) error {
	var s *Syncer
	return workflow.ExecuteActivity(ctx, s.SaveRun, run).Get(ctx, nil)
}

// recordRun finishes the run's row. err is how the run ended, and it's what
// the workflow returns, so a failed run still shows as failed in Temporal.
func recordRun(ctx workflow.Context, run models.SyncRun, err error) (models.SyncRun, error) {
	now := workflow.Now(ctx)
	run.FinishedAt = &now
	if err != nil {
		run.Error = errorMessage(err)
	}

	recordErr := saveProgress(ctx, run)
	if err != nil {
		return run, err
	}
	return run, recordErr
}

func (s *Syncer) StartRun(ctx context.Context, run models.SyncRun) (int64, error) {
	return s.Runs.Start(ctx, run)
}

func (s *Syncer) SaveRun(ctx context.Context, run models.SyncRun) error {
	return s.Runs.Update(ctx, run)
}

// shortDate turns a YYYY-MM-DD from a PageResult into "Oct 3".
func shortDate(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.Format("Jan 2")
}

func withActivityOptions(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 5},
	})
}

// blocksEveryCall is true for Meta errors every later call would hit too: the
// account has to connect again, or we're rate limited.
func blocksEveryCall(err error) bool {
	return errors.Is(err, meta.ErrInvalidToken) || errors.Is(err, meta.ErrRateLimited)
}

// activityError tells Temporal how to retry. A rate limit waits rateLimitWait
// and tries the same page again: the attempts are per page, so a long run can
// wait as often as it needs to. Errors a retry can't fix fail at once: the
// account was deleted, or it has to connect again.
func activityError(err error) error {
	if errors.Is(err, meta.ErrRateLimited) {
		return temporal.NewApplicationErrorWithOptions(err.Error(), "", temporal.ApplicationErrorOptions{
			NextRetryDelay: rateLimitWait,
			Cause:          err,
		})
	}
	if errors.Is(err, models.ErrNoRecord) || errors.Is(err, meta.ErrInvalidToken) {
		return temporal.NewNonRetryableApplicationError(err.Error(), "", err)
	}
	return err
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
