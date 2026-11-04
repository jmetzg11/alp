-- +goose Up
-- One row per day of account stats, for the home page. Days are Meta's, which
-- run on Pacific time. Columns are NULL when Meta has nothing for that day.
CREATE TABLE ig_daily_stats (
    date          date PRIMARY KEY,
    followers     integer, -- real count, saved near the end of the day; NULL on backfilled days
    new_followers integer, -- Meta's daily change; it only keeps the last 30 days
    views         integer,
    interactions  integer
);

-- Same as the other tables: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE ig_daily_stats ENABLE ROW LEVEL SECURITY;

-- The logs page now lists DailyStats runs too. The rows so far are post syncs.
ALTER TABLE sync_runs
    ADD COLUMN kind text NOT NULL DEFAULT 'posts' CHECK (kind IN ('posts', 'stats'));

-- +goose Down
ALTER TABLE sync_runs DROP COLUMN kind;
DROP TABLE ig_daily_stats;
