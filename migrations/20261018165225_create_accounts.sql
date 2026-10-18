-- +goose Up
-- One row per connected Instagram account and its long-lived access token.
CREATE TABLE accounts (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ig_user_id       text        NOT NULL UNIQUE, -- Meta IDs are strings in the API; don't trust them to fit an int
    username         text        NOT NULL,
    access_token     text        NOT NULL,
    token_expires_at timestamptz NOT NULL,        -- long-lived tokens last ~60 days and must be refreshed
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE accounts;
