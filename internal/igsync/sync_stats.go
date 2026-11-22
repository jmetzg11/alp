package igsync

import (
	"context"
	"fmt"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// The DailyStats workflow.

type DailyStatsInput struct {
	AccountID int64
	Days      int  // how many days to fetch, going back from yesterday
	Custom    bool // started from the sync page, not a schedule
}

// DailyStats saves one row per day, newest first, then records the run. The
// schedule asks for a few days so Meta's late updates and a missed run get
// filled in. A one-off run with a lot of days is the backfill.
func DailyStats(ctx workflow.Context, in DailyStatsInput) (models.SyncRun, error) {
	ctx = withActivityOptions(ctx)

	run := models.SyncRun{Kind: models.SyncRunStats, LookbackDays: in.Days, Custom: in.Custom, StartedAt: workflow.Now(ctx)}
	err := startRun(ctx, &run)
	if err != nil {
		return run, err
	}

	err = fetchDays(ctx, in, &run)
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
		run.Progress = fmt.Sprintf("day %d of %d, %s", run.Pages, in.Days, shortDate(date))

		if run.Pages < in.Days {
			err = saveProgress(ctx, *run)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// followerDays is how far back to ask for new followers. Meta refuses anything
// past its 30 days, and 28 is the most we've seen work.
const followerDays = 28

// FetchDay saves one day's stats and returns them, so the Temporal UI shows
// them. date is YYYY-MM-DD, and newest is true for the latest day, the only one
// the current follower count belongs to.
func (s *Syncer) FetchDay(ctx context.Context, accountID int64, date string, newest bool) (models.IGDailyStats, error) {
	var stats models.IGDailyStats

	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return stats, temporal.NewNonRetryableApplicationError(err.Error(), "", err)
	}
	stats.Date = day

	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return stats, activityError(err)
	}

	stats.Views, stats.Interactions, err = s.Meta.DayTotals(a.IGUserID, a.AccessToken, day)
	if err != nil {
		return stats, activityError(err)
	}

	if day.After(time.Now().AddDate(0, 0, -followerDays)) {
		stats.NewFollowers, err = s.Meta.NewFollowers(a.IGUserID, a.AccessToken, day)
		if err != nil {
			return stats, activityError(err)
		}
	}

	if newest {
		followers, err := s.Meta.FollowersCount(a.IGUserID, a.AccessToken)
		if err != nil {
			return stats, activityError(err)
		}
		stats.Followers = &followers
	}

	return stats, s.Stats.Save(ctx, stats)
}
