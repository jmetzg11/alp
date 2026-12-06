package models

import (
	"context"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type IGDailyStats struct {
	Date         time.Time
	Followers    *int
	NewFollowers *int
	Views        *int
	Interactions *int
}

type IGDailyStatsModelInterface interface {
	Save(ctx context.Context, s IGDailyStats) error
	All(ctx context.Context) ([]IGDailyStats, error)
}

type IGDailyStatsModel struct {
	DB *pgxpool.Pool
}

type Unit string

const (
	Day   Unit = "day"
	Week  Unit = "week"
	Month Unit = "month"
)

var Units = []Unit{Day, Week, Month}

func ParseUnit(s string) Unit {
	u := Unit(s)
	if slices.Contains(Units, u) {
		return u
	}
	return Week
}

type HomeFilter struct {
	Start, End    time.Time // days in UTC, End included
	Unit          Unit
	ActivePeriods []string // the period buttons the range matches
}

func ParseHomeFilter(query url.Values, days []IGDailyStats) HomeFilter {
	f := HomeFilter{Unit: ParseUnit(query.Get("unit"))}

	// Stats lag a day, so periods run through the last day with data
	latest := today()
	if len(days) > 0 {
		latest = days[len(days)-1].Date
	}
	periodStart, isPeriod := PeriodStart(query.Get("period"), latest)

	var err error
	f.End, err = time.Parse(time.DateOnly, query.Get("end"))
	if err != nil || isPeriod {
		f.End = latest
	}
	if len(days) > 0 && f.End.After(latest) {
		f.End = latest
	}

	f.Start, err = time.Parse(time.DateOnly, query.Get("start"))
	if isPeriod {
		f.Start, err = periodStart, nil
	}
	if err != nil || f.Start.After(f.End) {
		f.Start = f.End.AddDate(0, 0, -29)
	}
	f.ActivePeriods = MatchingPeriods(f.Start, f.End, latest)
	return f
}

func (u Unit) start(t time.Time) time.Time {
	switch u {
	case Week:
		// counts days since Monday. Go's Sunday is 0
		return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
	case Month:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	}
	return t
}

type Bucket struct {
	Start, End time.Time
	Followers  *int
	DayTotals
}

func Buckets(days []IGDailyStats, start, end time.Time, unit Unit) []Bucket {
	var buckets []Bucket
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if len(buckets) == 0 || !unit.start(d).Equal(unit.start(buckets[len(buckets)-1].Start)) {
			buckets = append(buckets, Bucket{Start: d})
		}
		buckets[len(buckets)-1].End = d
	}

	i := 0
	for _, d := range days {
		if !between(d.Date, start, end) {
			continue
		}
		for buckets[i].End.Before(d.Date) {
			i++
		}
		buckets[i].add(d)
	}

	for _, p := range followerPoints(days) {
		for j := range buckets {
			if between(p.Date, buckets[j].Start, buckets[j].End) {
				buckets[j].Followers = &p.Followers
			}
		}
	}

	return buckets
}

func between(date, start, end time.Time) bool {
	return !date.Before(start) && !date.After(end)
}

func FollowersAt(days []IGDailyStats, end time.Time) *int {
	var followers *int
	for _, p := range followerPoints(days) {
		if !p.Date.After(end) {
			followers = &p.Followers
		}
	}
	return followers
}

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

type DayTotals struct {
	Days                              int // days we have views for
	FollowerDays                      int // days we have NewFollowers for
	NewFollowers, Views, Interactions int
}

func (t DayTotals) NetFollowers() (n int, ok bool) {
	return t.NewFollowers, t.FollowerDays > 0
}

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
