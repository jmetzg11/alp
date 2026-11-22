package igsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/workflow"
)

// The PartnerViews workflow.

type PartnerViewsInput struct {
	AccountID    int64
	LookbackDays int  // how far back to go, from when the run starts
	Custom       bool // started from the sync page, not a schedule

	// Set when the run continues as new, so it picks up where it left off
	Partners      []models.PartnerReels // still to do, starting with the current one
	PartnersTotal int
	PartnerPage   int // pages done of the current partner
	After         string
	Run           models.SyncRun // the totals so far
	Skipped       []string       // partners skipped so far
}

// PartnerViewsResult is the Result in the Temporal UI: the run, and who to look
// at in the logs.
type PartnerViewsResult struct {
	models.SyncRun
	Skipped []string
}

// PartnerViews updates the views on partners' reels, then records the run. The
// collab sync can't: Business Discovery works per account and only has views,
// so it reads each partner's feed and keeps the posts we already have.
func PartnerViews(ctx workflow.Context, in PartnerViewsInput) (PartnerViewsResult, error) {
	ctx = withActivityOptions(ctx)

	if in.Run.StartedAt.IsZero() {
		now := workflow.Now(ctx)
		in.Run = models.SyncRun{Kind: models.SyncRunViews, LookbackDays: in.LookbackDays, Custom: in.Custom, StartedAt: now}

		err := startRun(ctx, &in.Run)
		if err != nil {
			return PartnerViewsResult{}, err
		}

		var s *Syncer
		since := now.AddDate(0, 0, -in.LookbackDays)
		err = workflow.ExecuteActivity(ctx, s.ListPartners, since).Get(ctx, &in.Partners)
		if err != nil {
			run, err := recordRun(ctx, in.Run, err)
			return PartnerViewsResult{SyncRun: run}, err
		}
		in.PartnersTotal = len(in.Partners)
	}

	err := fetchPartners(ctx, &in)
	if workflow.IsContinueAsNewError(err) {
		return PartnerViewsResult{}, err
	}
	run, err := recordRun(ctx, in.Run, err)
	return PartnerViewsResult{SyncRun: run, Skipped: in.Skipped}, err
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
		if page.Skipped != "" {
			in.Skipped = append(in.Skipped, page.Partner)
		}

		in.PartnerPage++
		partner := in.PartnersTotal - len(in.Partners) + 1
		in.Run.Progress = fmt.Sprintf("@%s page %d, partner %d of %d", page.Partner, in.PartnerPage, partner, in.PartnersTotal)
		if len(in.Skipped) > 0 {
			in.Run.Progress += fmt.Sprintf(", %d skipped", len(in.Skipped))
		}

		in.After = page.Next
		if page.Next == "" {
			in.Partners = in.Partners[1:]
			in.PartnerPage = 0
			if len(in.Partners) == 0 {
				return nil
			}
		}

		err = saveProgress(ctx, in.Run)
		if err != nil {
			return err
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

// ListPartners is who a PartnerViews run has to check.
func (s *Syncer) ListPartners(ctx context.Context, since time.Time) ([]models.PartnerReels, error) {
	return s.Posts.ReelPartners(ctx, since)
}

// FetchPartnerPage saves the views on one page of a partner's feed, stopping
// past their oldest reel in the run. Next is empty when they're done. If Meta
// refuses a partner it's skipped: an account can be private, renamed or deleted,
// and that shouldn't cost the other partners their update. Network errors and
// timeouts say nothing about the partner, so those retry the page.
func (s *Syncer) FetchPartnerPage(ctx context.Context, accountID int64, partner models.PartnerReels, after string) (PageResult, error) {
	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return PageResult{}, activityError(err)
	}

	page, err := s.Meta.DiscoveryMedia(a.IGUserID, partner.Username, a.AccessToken, after)
	if blocksEveryCall(err) {
		return PageResult{}, activityError(err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return PageResult{}, err
	}
	if err != nil {
		slog.Warn("partner views", "partner", partner.Username, "err", err)
		return PageResult{Partner: partner.Username, Skipped: err.Error()}, nil
	}

	done := page.Next == ""

	var mediaIDs []string
	var views []int
	var oldest string
	for _, m := range page.Media {
		if m.Timestamp.Before(partner.Oldest) {
			done = true
			break
		}
		oldest = m.Timestamp.Format(time.DateOnly)
		if m.ViewCount != nil {
			mediaIDs = append(mediaIDs, m.ID)
			views = append(views, *m.ViewCount)
		}
	}
	saved, err := s.Posts.SaveViews(ctx, mediaIDs, views)
	if err != nil {
		return PageResult{}, err
	}

	result := PageResult{Partner: partner.Username, Posts: saved, Oldest: oldest, UsagePct: page.UsagePct}
	if !done {
		result.Next = page.Next
	}
	return result, nil
}
