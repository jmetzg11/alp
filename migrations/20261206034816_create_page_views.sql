-- +goose Up
-- One row per page a client opens, for /usage. The login is shared, so
-- visitor_id (a long-lived cookie) is what tells browsers apart.
CREATE TABLE page_views (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    visitor_id text        NOT NULL,
    user_id    uuid        NOT NULL,
    user_agent text        NOT NULL,
    path       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Same as the other tables: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE page_views ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE page_views;
