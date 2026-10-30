-- +goose Up
-- One row per Instagram post, ours or one we were invited to. Counts are
-- NULL when Meta leaves them out (hidden, or not available for that type).
CREATE TABLE ig_posts (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ig_media_id     text        NOT NULL UNIQUE,
    ig_user_id      text,                            -- who posted it; NULL if Meta won't give it for someone else's post
    username        text        NOT NULL,            -- who posted it; can change, refresh updates it
    caption         text        NOT NULL DEFAULT '',
    media_url       text        NOT NULL DEFAULT '', -- signed CDN link, expires; updated on every refresh
    thumbnail_url   text        NOT NULL DEFAULT '',
    permalink       text        NOT NULL,            -- the post on instagram.com
    posted_at       timestamptz NOT NULL,
    likes           integer,                         -- the total_* counts when Meta has them
    comments        integer,
    views           integer,
    saves           integer,
    shares          integer,
    reposts         integer,
    next_refresh_at timestamptz                      -- NULL: over a year old, done refreshing
);

CREATE INDEX ig_posts_posted_at_idx ON ig_posts (posted_at DESC);
CREATE INDEX ig_posts_ig_user_id_idx ON ig_posts (ig_user_id);
CREATE INDEX ig_posts_username_idx ON ig_posts (username);

-- Only posts still being refreshed, so the index stays small as the table grows
CREATE INDEX ig_posts_next_refresh_at_idx ON ig_posts (next_refresh_at)
    WHERE next_refresh_at IS NOT NULL;

-- The other side of each collab. A post can have several rows.
CREATE TABLE ig_post_collabs (
    post_id       bigint  NOT NULL REFERENCES ig_posts (id) ON DELETE CASCADE,
    ig_user_id    text,             -- NULL if Meta won't give it (someone who invited us)
    username      text    NOT NULL,
    alp_made_invite boolean NOT NULL, -- true: our post, we invited them; false: their post, they invited us
    invite_status   text CHECK (invite_status IN ('Accepted', 'Pending', 'Declined')), -- NULL when they invited us: Meta doesn't return it
    PRIMARY KEY (post_id, username)
);

CREATE INDEX ig_post_collabs_ig_user_id_idx ON ig_post_collabs (ig_user_id);
CREATE INDEX ig_post_collabs_username_idx ON ig_post_collabs (username);

-- Same as the other tables: RLS with no policies blocks the Data API.
-- The app connects as postgres, which bypasses RLS.
ALTER TABLE ig_posts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ig_post_collabs ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE ig_post_collabs;
DROP TABLE ig_posts;
