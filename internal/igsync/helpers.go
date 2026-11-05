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

const pause = time.Minute

// Syncer's exported methods are the Temporal activities. The page fetches do
// one page per call.
type Syncer struct {
	Meta     *meta.Client
	Posts    *models.IGPostModel
	Accounts *models.AccountModel
	Runs     *models.SyncRunModel
	Stats    *models.IGDailyStatsModel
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

	// Left out on partner pages: Meta sends no usage header for Business Discovery
	UsagePct *int `json:",omitempty"`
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

// recordRun saves the run for the logs page. err is how the run ended, and it's
// what the workflow returns, so a failed run still shows as failed in Temporal.
func recordRun(ctx workflow.Context, run models.SyncRun, err error) (models.SyncRun, error) {
	run.FinishedAt = workflow.Now(ctx)
	if err != nil {
		run.Error = errorMessage(err)
	}

	var s *Syncer
	recordErr := workflow.ExecuteActivity(ctx, s.RecordRun, run).Get(ctx, nil)
	if err != nil {
		return run, err
	}
	return run, recordErr
}

// RecordRun saves the run for the logs page.
func (s *Syncer) RecordRun(ctx context.Context, run models.SyncRun) error {
	return s.Runs.Insert(ctx, run)
}

func withActivityOptions(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		// If something keeps failing, give up: the next scheduled run covers
		// the same data.
		RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 5},
	})
}

// stopsRun is true for Meta errors every later call would hit too: the account
// has to connect again, or we're rate limited. The run fails, so it shows on
// the logs page, and the next scheduled run covers the same data.
func stopsRun(err error) bool {
	return errors.Is(err, meta.ErrInvalidToken) || errors.Is(err, meta.ErrRateLimited)
}

// nonRetryable tells Temporal not to retry errors a retry can't fix: the
// account was deleted, or stopsRun. A rate limit outlasts Temporal's retries,
// which are over in seconds.
func nonRetryable(err error) error {
	if errors.Is(err, models.ErrNoRecord) || stopsRun(err) {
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
