-- +goose Up
-- Each client is a company. Its employees log in to alp and all see the
-- company's Instagram accounts, whoever connected them.
CREATE TABLE companies (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       text        NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Which company each login belongs to. Added by hand in SQL. user_id is the
-- primary key, so a user belongs to exactly one company.
CREATE TABLE company_users (
    user_id    uuid   PRIMARY KEY REFERENCES auth.users (id) ON DELETE CASCADE,
    company_id bigint NOT NULL REFERENCES companies (id) ON DELETE CASCADE
);

-- Page tokens fetched with a long-lived user token don't expire, so the
-- expiry is only set when Meta gives us one.
ALTER TABLE accounts
    ADD COLUMN company_id bigint NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    ADD COLUMN page_id    text   NOT NULL, -- the Facebook Page the Instagram account is linked to
    ADD COLUMN fb_user_id text   NOT NULL, -- the Facebook user who last connected it (needed for data deletion requests)
    ALTER COLUMN token_expires_at DROP NOT NULL;

-- Same as sessions: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE companies ENABLE ROW LEVEL SECURITY;
ALTER TABLE company_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE accounts DISABLE ROW LEVEL SECURITY;
ALTER TABLE accounts
    DROP COLUMN company_id,
    DROP COLUMN page_id,
    DROP COLUMN fb_user_id,
    ALTER COLUMN token_expires_at SET NOT NULL;

DROP TABLE company_users;
DROP TABLE companies;
