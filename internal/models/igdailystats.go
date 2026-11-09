package models

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IGDailyStats is one day of account stats. Counts are nil when Meta has
// nothing for that day.
type IGDailyStats struct {
	Date         time.Time
	Followers    *int
	NewFollowers *int
	Views        *int
	Interactions *int
}

type IGDailyStatsModel struct {
	DB *pgxpool.Pool
}

// Save upserts a day. COALESCE keeps what's there when a value is nil: only the
// newest day gets a follower count, so a later run mustn't blank it out.
func (m *IGDailyStatsModel) Save(ctx context.Context, s IGDailyStats) error {
	query := `
		INSERT INTO ig_daily_stats (date, followers, new_followers, views, interactions)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (date) DO UPDATE SET
			followers     = COALESCE(EXCLUDED.followers, ig_daily_stats.followers),
			new_followers = COALESCE(EXCLUDED.new_followers, ig_daily_stats.new_followers),
			views         = COALESCE(EXCLUDED.views, ig_daily_stats.views),
			interactions  = COALESCE(EXCLUDED.interactions, ig_daily_stats.interactions)`

	_, err := m.DB.Exec(ctx, query, s.Date, s.Followers, s.NewFollowers, s.Views, s.Interactions)
	return err
}

// All is every day we have, oldest first.
func (m *IGDailyStatsModel) All(ctx context.Context) ([]IGDailyStats, error) {
	rows, err := m.DB.Query(ctx, `
		SELECT date, followers, new_followers, views, interactions
		FROM ig_daily_stats
		ORDER BY date`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IGDailyStats])
}

// DayTotals adds up a stretch of days. Counts Meta didn't have add nothing.
type DayTotals struct {
	Days                              int // days we have views for
	FollowerDays                      int // days we have NewFollowers for
	NewFollowers, Views, Interactions int
}

// NetFollowers is the change in followers over the days that have one. Follower
// history is shorter than the rest, so it can cover only part of the period.
func (t DayTotals) NetFollowers() (n int, ok bool) {
	return t.NewFollowers, t.FollowerDays > 0
}

// EngagementRate is interactions / views, the account-wide version of
// IGPost.EngagementRate.
func (t DayTotals) EngagementRate() (rate float64, ok bool) {
	if t.Views == 0 {
		return 0, false
	}
	return float64(t.Interactions) / float64(t.Views), true
}

func (t *DayTotals) add(d IGDailyStats) {
	if d.Views != nil {
		t.Days++
	}
	if d.NewFollowers != nil {
		t.FollowerDays++
	}
	t.NewFollowers += orZero(d.NewFollowers)
	t.Views += orZero(d.Views)
	t.Interactions += orZero(d.Interactions)
}

func orZero(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// A Period is a stretch of days, next to the same number of days just before
// it. Start and End are both included.
type Period struct {
	Start, End time.Time
	Followers  *int // at the end of the period
	This       DayTotals
	Previous   DayTotals

	// FollowersSince is the first day with a follower change, zero if none
	FollowersSince time.Time
}

// Length is how many days the period covers.
func (p Period) Length() int {
	return int(p.End.Sub(p.Start).Hours()/24) + 1
}

// Comparable is false until we have as many days for the previous period as
// for this one, since a partial total would look like a big drop.
func (p Period) Comparable() bool {
	return p.This.Days > 0 && p.Previous.Days == p.This.Days
}

// Summarize totals days for the period. days are oldest first.
func Summarize(days []IGDailyStats, start, end time.Time) Period {
	p := Period{Start: start, End: end}
	previousStart := start.AddDate(0, 0, -p.Length())

	for _, d := range days {
		if d.NewFollowers != nil && p.FollowersSince.IsZero() {
			p.FollowersSince = d.Date
		}
		switch {
		case between(d.Date, start, end):
			p.This.add(d)
		case between(d.Date, previousStart, start):
			p.Previous.add(d)
		}
	}

	for _, point := range followerPoints(days) {
		if !point.Date.After(end) {
			p.Followers = &point.Followers
		}
	}
	return p
}

func between(date, start, end time.Time) bool {
	return !date.Before(start) && !date.After(end)
}

// A FollowerPoint is the follower count at the end of a day.
type FollowerPoint struct {
	Date      time.Time
	Followers int
}

// followerPoints is a point for every day we can work out. Meta only gives
// today's count, so going backwards a day ended with the next day's count minus
// the next day's change. It stops at a gap: with no change to subtract, an
// earlier day can't be worked out.
func followerPoints(days []IGDailyStats) []FollowerPoint {
	var points []FollowerPoint

	var known *int  // the next day's count
	var change *int // the next day's change
	for i := len(days) - 1; i >= 0; i-- {
		d := days[i]

		switch {
		case d.Followers != nil:
			known = d.Followers
		case known != nil && change != nil:
			followers := *known - *change
			known = &followers
		default:
			known = nil
		}

		if known != nil {
			points = append(points, FollowerPoint{Date: d.Date, Followers: *known})
		}
		change = d.NewFollowers
	}

	slices.Reverse(points)
	return points
}
