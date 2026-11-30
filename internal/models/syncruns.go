package models

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// What a SyncRun was for.
const (
	SyncRunPosts  = "posts" // a Sync workflow
	SyncRunStats  = "stats" // a DailyStats workflow
	SyncRunViews  = "views" // a PartnerViews workflow
	SyncRunPhotos = "photos"
)

// A SyncRun is what one workflow did. The fields are in the order Recent
// selects them.
type SyncRun struct {
	ID           int64
	Kind         string
	Collabs      bool
	LookbackDays int
	Custom       bool
	WorkflowID   string
	StartedAt    time.Time
	FinishedAt   *time.Time // nil while running
	Pages        int        // days fetched for a stats run
	PostsSeen    int
	PostsNew     int
	PeakUsagePct *int // nil if Meta never sent it
	Progress     string
	Error        string // empty when the run worked
}

type SyncRunModelInterface interface {
	Start(ctx context.Context, r SyncRun) (int64, error)
	Update(ctx context.Context, r SyncRun) error
	Crashed(ctx context.Context, id int64, reason string) error
	Recent(ctx context.Context) ([]SyncRun, error)
	LastSuccess(ctx context.Context, kind string) (*time.Time, error)
}

type SyncRunModel struct {
	DB *pgxpool.Pool
}

func (m *SyncRunModel) Start(ctx context.Context, r SyncRun) (int64, error) {
	query := `
		INSERT INTO sync_runs (kind, collabs, lookback_days, custom, workflow_id, started_at,
			pages, posts_seen, posts_new)
		VALUES ($1, $2, $3, $4, $5, $6, 0, 0, 0)
		RETURNING id`

	var id int64
	err := m.DB.QueryRow(ctx, query, r.Kind, r.Collabs, r.LookbackDays, r.Custom, r.WorkflowID,
		r.StartedAt).Scan(&id)
	return id, err
}

// Update saves the totals so far, and how the run ended once FinishedAt is set.
func (m *SyncRunModel) Update(ctx context.Context, r SyncRun) error {
	query := `
		UPDATE sync_runs
		SET finished_at = $2, pages = $3, posts_seen = $4, posts_new = $5,
			peak_usage_pct = $6, progress = NULLIF($7, ''), error = NULLIF($8, '')
		WHERE id = $1`

	_, err := m.DB.Exec(ctx, query, r.ID, r.FinishedAt, r.Pages, r.PostsSeen, r.PostsNew,
		r.PeakUsagePct, r.Progress, r.Error)
	return err
}

// Crashed ends a run whose workflow closed without finishing its row, like one
// terminated in the Temporal UI.
func (m *SyncRunModel) Crashed(ctx context.Context, id int64, reason string) error {
	query := `UPDATE sync_runs SET finished_at = now(), error = $2 WHERE id = $1 AND finished_at IS NULL`
	_, err := m.DB.Exec(ctx, query, id, reason)
	return err
}

// Recent is the last week of runs, plus any still going.
func (m *SyncRunModel) Recent(ctx context.Context) ([]SyncRun, error) {
	query := `
		SELECT id, kind, collabs, lookback_days, custom, COALESCE(workflow_id, ''), started_at,
			finished_at, pages, posts_seen, posts_new, peak_usage_pct,
			COALESCE(progress, ''), COALESCE(error, '')
		FROM sync_runs
		WHERE started_at > now() - interval '7 days' OR finished_at IS NULL
		ORDER BY started_at DESC, id DESC`

	rows, err := m.DB.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SyncRun])
}

func (m *SyncRunModel) LastSuccess(ctx context.Context, kind string) (*time.Time, error) {
	var last *time.Time
	err := m.DB.QueryRow(ctx, `SELECT max(finished_at) FROM sync_runs WHERE error IS NULL AND kind = $1`, kind).Scan(&last)
	return last, err
}
