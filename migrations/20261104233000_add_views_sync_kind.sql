-- +goose Up
-- The logs page now lists PartnerViews runs too.
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs
    ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('posts', 'stats', 'views'));

-- +goose Down
DELETE FROM sync_runs WHERE kind = 'views';
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs
    ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('posts', 'stats'));
