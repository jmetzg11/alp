We need quick queries by time, specific user(s), our posts, our posts where we invite people to collab, and posts where we were invited to collab.

Meta API are slow and limited.

Proposal:
sync data to our db. Have temporal workflows page through Meta's lists and upsert what they see.

## Plan

One `Sync` workflow, run against two endpoints:

- `/media`: our posts, with the collaborators we invited
- `/collaborative_media`: posts other accounts invited us to

It takes a lookback, and works out the `since` cutoff from it. They page newest first, 10 posts per page (Meta rejects bigger pages on `/collaborative_media`), upsert every post on the page, sleep, and get the next page. They stop at the first post older than `since` or at the end of the list.

Every post a run passes gets fresh counts, `media_url`/`thumbnail_url` (signed CDN links that expire) and usernames, so the same run picks up new posts and refreshes old ones. How fresh a post stays depends on how far back each schedule reaches:

| Every    | `since`     |
|----------|-------------|
| 12 hours | 1 day ago   |
| 1 day    | 1 week ago  |
| 1 week   | 1 month ago |
| 1 month  | 1 year ago  |

Four schedules per endpoint, eight in total. Roughly 2.5 calls per day for each new post per day, per endpoint. We only keep the last year of posts.

- The first 1 year run is the backfill. Start it by hand when an account connects instead of waiting a month.
- A missed run fixes itself: the next longer schedule covers the same posts.
- Deleted posts stop showing up in the lists. Their rows stay with their last counts.

The app reads only from our db, never from Meta.

### 1. Schema

- [x] `ig_posts`: one row per post, ours or one we were invited to
  - `ig_media_id` (unique), `ig_user_id` + `username` (who posted it), caption, `media_url`, `thumbnail_url`, permalink, `posted_at`
  - current counts: likes, comments, views, saves, shares, reposts
- [x] `ig_post_collabs (post_id, ig_user_id, username, alp_made_invite, invite_status)`: the other side of each collab
  - `alp_made_invite = true`: our post, we invited them, `invite_status` is their answer
  - `alp_made_invite = false`: their post, they invited us, `invite_status` is NULL (`/collaborative_media` doesn't return collaborators)
- [x] Indexes: `posted_at DESC`, and `ig_user_id` and `username` on both tables
- [x] `models.IGPostModel.Save`: upserts a page by `ig_media_id` in one transaction. Collab rows are deleted and inserted again so a renamed username doesn't leave a stale row.

Only `alppouch` for now.

### 2. Sync logic in `internal/igsync` (plain Go, no Temporal yet)

- [x] `FetchOwnPage` / `FetchCollabsPage(accountID, after, since)`: one page, returns the next cursor or `""` when done
- [x] Rate limits: read the `X-Business-Use-Case-Usage` header in `meta.Client.get` and log it, so we see real usage before tuning the schedules

### 3. Worker and workflows

No local Temporal: we deploy and check the db after the first run. The upserts are safe to run again, so a bad run is fixed by fixing the code and running it again.

- [x] Activities: `Syncer.FetchOwnPage` / `FetchCollabsPage`, one page each. They take the account id so the token never lands in Temporal's history.
- [x] `meta.ErrInvalidToken` and `models.ErrNoRecord` are non-retryable: the account has to reconnect, or is gone
- [x] `Sync` workflow: loops over page activities with `workflow.Sleep` between them, continues as new when Temporal suggests it
- [x] `cmd/worker`: registers the workflow and activities (`cmd/web` stays HTTP only)
- [x] `Sync` takes `LookbackDays` (1, 7, 30, 365) so it's easy to type into the CLI or UI

### 4. Deploy to Fly

- [ ] Temporal (`alp-temporal`) as a private Fly app: the CLI dev server, which includes the UI, with SQLite on a 1GB volume and 7 day retention. No Postgres, since Fly's costs about $20 a month just to keep run history
- [ ] Worker as a second process group in `meta-alp`
- [ ] The eight schedules from the table above, created in the Temporal UI (see README)
- [ ] Start the 1 year runs for alppouch by hand and check the data in the db

## Open questions

- Does `/collaborative_media` sort by when the post was made or when we were invited? If an invite arrives for an older post, it's still saved, but a run could stop early at the age cutoff.

## Later

- App reads from the db: replace the Meta calls in the handlers with db queries (by time, by user(s), our posts, our posts with collabs, posts we were invited to)
- Metric history (`media_snapshots`) to show growth over time
- ALP's own answer on partner posts: `GET /<media-id>?fields=collaborators{...}` returns it, but that's one call per post
