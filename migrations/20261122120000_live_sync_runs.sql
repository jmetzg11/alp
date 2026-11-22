-- +goose Up
-- Runs are now saved when they start and updated as they go, so the logs page
-- can show the ones still going.
ALTER TABLE sync_runs ALTER COLUMN finished_at DROP NOT NULL; -- NULL while running
ALTER TABLE sync_runs
    ADD COLUMN custom      boolean NOT NULL DEFAULT false, -- started from the logs page
    ADD COLUMN workflow_id text, -- to ask Temporal about a run that never finished
    ADD COLUMN progress    text;

-- +goose Down
DELETE FROM sync_runs WHERE finished_at IS NULL;
ALTER TABLE sync_runs DROP COLUMN progress, DROP COLUMN workflow_id, DROP COLUMN custom;
ALTER TABLE sync_runs ALTER COLUMN finished_at SET NOT NULL;
