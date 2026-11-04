package models

import (
	"context"
	"time"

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
