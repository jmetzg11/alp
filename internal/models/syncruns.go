package models

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// What a SyncRun was for.
const (
	SyncRunPosts = "posts" // a Sync workflow
	SyncRunStats = "stats" // a DailyStats workflow
	SyncRunViews = "views" // a PartnerViews workflow
)

// A SyncRun is what one workflow did. The fields are in the order Recent
// selects them.
type SyncRun struct {
	Kind         string
	Collabs      bool
	LookbackDays int
	StartedAt    time.Time
	FinishedAt   time.Time
	Pages        int // days fetched for a stats run
	PostsSeen    int
	PostsNew     int
	PeakUsagePct *int   // nil if Meta never sent it
	Error        string // empty when the run worked
}

type SyncRunModel struct {
	DB *pgxpool.Pool
}

func (m *SyncRunModel) Insert(ctx context.Context, r SyncRun) error {
	query := `
		INSERT INTO sync_runs (kind, collabs, lookback_days, started_at, finished_at, pages,
			posts_seen, posts_new, peak_usage_pct, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''))`

	_, err := m.DB.Exec(ctx, query, r.Kind, r.Collabs, r.LookbackDays, r.StartedAt, r.FinishedAt,
		r.Pages, r.PostsSeen, r.PostsNew, r.PeakUsagePct, r.Error)
	return err
}

const recentRuns = 100

// Recent is the latest runs, newest first.
func (m *SyncRunModel) Recent(ctx context.Context) ([]SyncRun, error) {
	query := `
		SELECT kind, collabs, lookback_days, started_at, finished_at, pages, posts_seen,
			posts_new, peak_usage_pct, COALESCE(error, '')
		FROM sync_runs
		ORDER BY finished_at DESC, id DESC
		LIMIT $1`

	rows, err := m.DB.Query(ctx, query, recentRuns)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SyncRun])
}

// LastSuccess is when the latest post sync that worked finished, nil if none
// has. Stats runs don't count, so one can't hide that the post syncs stopped.
func (m *SyncRunModel) LastSuccess(ctx context.Context) (*time.Time, error) {
	var last *time.Time
	err := m.DB.QueryRow(ctx, `SELECT max(finished_at) FROM sync_runs WHERE error IS NULL AND kind = $1`, SyncRunPosts).Scan(&last)
	return last, err
}
