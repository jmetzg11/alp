-- +goose Up
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs
    ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('posts', 'stats', 'views', 'photos'));

-- +goose Down
DELETE FROM sync_runs WHERE kind = 'photos';
ALTER TABLE sync_runs DROP CONSTRAINT sync_runs_kind_check;
ALTER TABLE sync_runs
    ADD CONSTRAINT sync_runs_kind_check CHECK (kind IN ('posts', 'stats', 'views'));