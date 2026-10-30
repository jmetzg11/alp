package igsync

import (
	"time"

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
}

// Sync pages through one of the account's lists, newest first, until it
// reaches a post older than LookbackDays or the end of the list.
func Sync(ctx workflow.Context, in SyncInput) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		// If a page keeps failing, give up: the next scheduled run covers
		// the same posts.
		RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 5},
	})

	if in.Since.IsZero() {
		in.Since = workflow.Now(ctx).AddDate(0, 0, -in.LookbackDays)
	}

	var s *Syncer
	fetchPage := s.FetchOwnPage
	if in.Collabs {
		fetchPage = s.FetchCollabsPage
	}

	for {
		var next string
		err := workflow.ExecuteActivity(ctx, fetchPage, in.AccountID, in.After, in.Since).Get(ctx, &next)
		if err != nil || next == "" {
			return err
		}
		in.After = next

		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, Sync, in)
		}

		err = workflow.Sleep(ctx, pause)
		if err != nil {
			return err
		}
	}
}
