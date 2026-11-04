package igsync

import (
	"errors"
	"time"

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
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		// If a page keeps failing, give up: the next scheduled run covers
		// the same posts.
		RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 5},
	})

	if in.Since.IsZero() {
		now := workflow.Now(ctx)
		in.Since = now.AddDate(0, 0, -in.LookbackDays)
		in.Run = models.SyncRun{Collabs: in.Collabs, LookbackDays: in.LookbackDays, StartedAt: now}
	}

	err := fetchPages(ctx, &in)
	if workflow.IsContinueAsNewError(err) {
		return err
	}

	in.Run.FinishedAt = workflow.Now(ctx)
	if err != nil {
		in.Run.Error = errorMessage(err)
	}

	var s *Syncer
	recordErr := workflow.ExecuteActivity(ctx, s.RecordRun, in.Run).Get(ctx, nil)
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

		in.Run.Pages++
		in.Run.PostsSeen += page.Posts
		in.Run.PostsNew += page.NewPosts
		if page.UsagePct != nil && (in.Run.PeakUsagePct == nil || *page.UsagePct > *in.Run.PeakUsagePct) {
			in.Run.PeakUsagePct = page.UsagePct
		}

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

// errorMessage is the activity's own error, without the Temporal wrapping
// around it.
func errorMessage(err error) string {
	var appErr *temporal.ApplicationError
	if errors.As(err, &appErr) {
		return appErr.Message()
	}
	return err.Error()
}
