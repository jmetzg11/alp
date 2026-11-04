-- +goose Up
-- One row per finished Sync workflow, for the logs page. The row is written at
-- the end of the run, so a run that's still going has no row yet.
CREATE TABLE sync_runs (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collabs        boolean     NOT NULL, -- false: /media, true: /collaborative_media
    lookback_days  integer     NOT NULL,
    started_at     timestamptz NOT NULL,
    finished_at    timestamptz NOT NULL,
    pages          integer     NOT NULL, -- counts include what was saved before a failure
    posts_seen     integer     NOT NULL,
    posts_new      integer     NOT NULL, -- posts_seen that weren't in ig_posts yet
    peak_usage_pct integer,              -- highest rate limit percent; NULL if Meta never sent it
    error          text                  -- NULL when the run worked
);

-- Same as the other tables: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE sync_runs ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE sync_runs;
