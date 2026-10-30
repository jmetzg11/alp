We need quick queries by time, specific user(s), our posts, our posts where we invite people to collab, and posts where we were invited to collab.

Meta API are slow and limited.

Proposal:
sync data to our db. Have temporal workflows update the data by age of post

| Post age        | Refresh every |
|-----------------|---------------|
| < 1 day         | 3 hours       |
| 1–7 days        | 24 hours      |
| 7–14 days       | 48 hours      |
| 14 days–1 month | 1 week        |
| 1 month–1 year  | 1 month       |
| > 1 year        | never (`next_refresh_at = NULL`) |

We only keep the last year of posts.

## Plan

Jobs per account:

- **Fetch own posts** (`/media`) and **fetch collabs** (`/collaborative_media`): two workflows, each on a 3 hour schedule.
  - Page newest first with Meta's cursor, upsert each page.
  - Stop at the first post we already have (unique `ig_media_id`) or when posts get older than 1 year.
  - The first run finds nothing in the db, so it pages back the full year and builds up our db. Later runs stop after a page or two.
  - Schedule overlap policy stays `SKIP` (the default), so the next run waits for the long first run instead of starting next to it.
  - A `full` flag ignores known posts and pages back to 1 year. Start it by hand when an account connects, or if a run died halfway and left a gap.
- **Refresh**: each post has a `next_refresh_at` set from its age (table above). An hourly job refreshes the posts that are due. Refreshing also updates `media_url` and `thumbnail_url` (they're signed CDN links that expire).

The app reads only from our db, never from Meta.

### 1. Schema

- [x] `ig_posts`: one row per post, ours or one we were invited to
  - `ig_media_id` (unique), `ig_user_id` + `username` (who posted it), caption, `media_url`, `thumbnail_url`, permalink, `posted_at`
  - current counts: likes, comments, views, saves, shares, reposts
  - `next_refresh_at`: NULL once a post is over a year old or deleted
- [x] `ig_post_collabs (post_id, ig_user_id, username, alp_made_invite, invite_status)`: the other side of each collab
  - `alp_made_invite = true`: our post, we invited them, `invite_status` is their answer
  - `alp_made_invite = false`: their post, they invited us, `invite_status` is NULL
- [x] Indexes: `posted_at DESC`, `ig_user_id` and `username` on both tables, partial index `next_refresh_at WHERE next_refresh_at IS NOT NULL`
- [ ] `models.IGPostModel` with an upsert by `ig_media_id`. Collab rows are deleted and reinserted on each refresh so a renamed username doesn't leave a stale row.

Only `alppouch` for now.

### 2. Sync logic in `internal/sync` (plain Go, no Temporal yet)

- [ ] `FetchOwn(account, full)`: page through `/media`, upsert each page, stop as described above
- [ ] `FetchCollabs(account, full)`: same for `/collaborative_media` (10 per page: Meta rejects bigger pages there)
- [ ] `RefreshDue(limit)`:
  ```sql
  SELECT ig_media_id FROM ig_posts
  WHERE next_refresh_at <= now()
  ORDER BY next_refresh_at
  LIMIT 500;
  ```
  fetch them in batches of 50 with `GET /?ids=a,b,c&fields=...`, upsert, set the next `next_refresh_at`
- [ ] Deleted posts: a refresh that comes back "not found" sets `next_refresh_at = NULL` and keeps the row. A deleted post is one with `next_refresh_at IS NULL` and `posted_at` under a year old.
- [ ] Rate limits: read the `X-Business-Use-Case-Usage` header in `meta.Client.get` and back off when usage gets close to 100%
- [ ] Run each by hand against one account and check the data

### 3. Temporal locally

- [ ] `temporal server start-dev`
- [ ] `cmd/worker`: registers workflows and activities (`cmd/web` stays HTTP only)
- [ ] Activities wrap the `internal/sync` functions, one page or batch per activity
- [ ] `meta.ErrInvalidToken` is a non-retryable error: mark the account as needing to reconnect

### 4. Workflows

- [ ] Schedules: `FetchOwn` and `FetchCollabs` for every account, every 3 hours, overlap policy `SKIP`. Continue-as-new every N pages so the long first run's history stays small.
- [ ] When an account connects, start both with `full` right away instead of waiting for the schedule
- [ ] Schedule: `RefreshDue`, hourly

### 5. App reads from the db

- [ ] Replace the Meta calls in the handlers with db queries: by time, by user(s), our posts, our posts with collabs, posts we were invited to

### 6. Deploy to Fly

- [ ] Temporal server as its own Fly app, with its own database for persistence
- [ ] Worker as a second process group in the alp app

## Open questions

- "Specific user(s)": the poster, a collaborator, or both?
- Does `/collaborative_media` sort by when the post was made or when we were invited? If an invite arrives for an older post, "stop at the first known post" could skip it.

## Later

- Metric history (`media_snapshots`) to show growth over time
