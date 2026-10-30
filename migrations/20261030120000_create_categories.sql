-- +goose Up
-- A named group of collab partners, picked as one filter on the Analysis page.
CREATE TABLE categories (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE
);

-- The partners in each category, by username like ig_post_collabs (there's
-- no partners table to reference). A partner can be in several categories.
CREATE TABLE category_members (
    category_id bigint NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    username    text   NOT NULL,
    PRIMARY KEY (category_id, username)
);

-- Same as the other tables: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE category_members ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE category_members;
DROP TABLE categories;
