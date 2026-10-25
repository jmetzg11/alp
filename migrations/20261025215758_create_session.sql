-- +goose Up
-- Login sessions for scs (the schema pgxstore expects). The browser cookie
-- holds only the token; the user ID, username and role live in data.
CREATE TABLE sessions (
    token  text        PRIMARY KEY,
    data   bytea       NOT NULL,
    expiry timestamptz NOT NULL
);

-- pgxstore deletes expired sessions every 5 minutes by expiry
CREATE INDEX sessions_expiry_idx ON sessions (expiry);

-- RLS with no policies blocks the Data API if it's ever turned on.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE sessions;
