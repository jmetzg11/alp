# alp

Instagram collab dashboard for alppouch. Go, HTMX, templ, Postgres (Supabase), Temporal.
The plan and progress are in [PLAN.md](PLAN.md).

## Local

```
make run      # migrations, then air on http://localhost:4000
make check    # templ generate, fmt, vet, test
make migration name=create_x
```

Env vars are in `.env` (copy `.env.example`).

## Fly apps

All private except `meta-alp`. They talk over Fly's private network.

| App | What | Port |
|---|---|---|
| `meta-alp` | `app` process: `cmd/web`. `worker` process: `cmd/worker` | 4000 |
| `alp-temporal` | Temporal dev server (`temporal server start-dev`), SQLite on a 1GB volume. Config in `deploy/temporal/` | 7233 (gRPC), 8233 (UI) |

The worker uses `TEMPORAL_ADDRESS=alp-temporal.flycast:7233`. Empty means `localhost:7233`.

One machine per process, each its own small VM (1 shared CPU, 256MB): web and the worker don't share CPU or memory.

- `app` (web) auto-stops when idle. Fly's proxy starts it again on the next request.
- `worker` and `alp-temporal` run all the time. Nothing wakes a stopped worker: it polls Temporal for work, and Temporal never calls it. If it were stopped, scheduled runs would queue up and never start.

Never give `alp-temporal` a public IP. Temporal has no login.

Deploy it from its own folder: `cd deploy/temporal && fly deploy --ha=false`.

## Temporal UI

```
fly proxy 8233 alp-temporal.flycast -a alp-temporal
```

Then open http://localhost:8233.

Open a run to see what it did. Each activity's result is that page: `Partner`, `Skipped`, `Oldest` (how far back it got) and `NoViews`, or the day's numbers for a stats run. The run's Result is the totals, and for Partner views the list of partners skipped. Details for those are in `fly logs -a meta-alp | grep "partner views"`.

## Temporal CLI

Proxy the server first, then the `temporal` CLI works against localhost:

```
fly proxy 7233 alp-temporal.flycast -a alp-temporal
temporal workflow list
```

Keep run history for 7 days. This is stored in SQLite, so it only needs setting once:

```
temporal operator namespace update --namespace default --retention 7d
```

Start a run by hand (the backfill):

```
temporal workflow start \
  --type Sync --task-queue igsync \
  --workflow-id backfill-own \
  --input '{"AccountID":3,"Collabs":false,"LookbackDays":730}'
```

- `LookbackDays`: how far back the run goes. The schedules use 1, 7, 30 and 730
- `AccountID` is `accounts.id` in our db, not the IG user ID. alppouch is 3. A wrong ID fails at once with `models: no matching record found`
- `Collabs: true` syncs `/collaborative_media` instead of `/media`

## Schedules

Twelve in total: each interval three times, once for our own posts (`"Collabs": false`, `/media`), once for collabs (`"Collabs": true`, `/collaborative_media`), and once for partner views (the `PartnerViews` workflow, Business Discovery).

All made by one command, which also starts the 2 year runs right away (the backfill):

```
make schedules                  # AccountID 3, alppouch
ACCOUNT_ID=4 make schedules     # another account
```

The script is `deploy/temporal/schedules.sh`. It opens the `fly proxy` itself and needs the `temporal` CLI installed locally. It's safe to run again: each schedule is deleted and made fresh. Schedules live only in Temporal's SQLite file, so if the volume is lost, run it again.

Times are UTC and staggered so no two start together. Collabs (`sync-collabs-*`) run 30 minutes after own, and partner views (`sync-views-*`) 45 minutes after. The 2 year runs get a day each instead: own on the 1st, collabs on the 2nd, partner views on the 3rd.

| Schedule | When (UTC) | `LookbackDays` |
|---|---|---|
| `sync-own-12h` | 00:00, 12:00 | 1 |
| `sync-own-1d` | 06:00 | 7 |
| `sync-own-1w` | Monday 03:00 | 30 |
| `sync-own-1m` | the 1st, 09:00 | 730 |

Temporal's overlap policy (Skip, the default) only works within one schedule: a `sync-own-12h` run is skipped if the last `sync-own-12h` run is still going. Runs from different schedules can run at the same time, e.g. a 12h run during a 2 year run. That's harmless for the data, since posts are upserted on `ig_media_id`, but they share Meta's rate limit. Own posts are the heavy run: 11 calls a page, the list plus one insights call per post. Collabs and partner views make about one call a minute.

## Meta rate limits

The worker logs Meta's `X-Business-Use-Case-Usage` header on every call:

```
fly logs -a meta-alp | grep "meta usage"
```

`fly logs` shows new lines only. Older ones are in the Fly dashboard → meta-alp → Logs.

Business Discovery calls don't send this header, so Partner views runs show `–` for Meta usage on the sync page.

That column isn't a warning of a rate limit: it stayed at 1% while Meta was refusing calls with error code 4, the app's limit. The worker also logs `X-App-Usage`, the header for that limit, when Meta sends it:

```
fly logs -a meta-alp | grep "app usage"
```

The limit we hit is `total_time` in that header: the time Meta spends on our calls, not how many we make. Deep pages of a big partner's feed are the slow ones.

A rate limit (codes 4, 17, 80002) makes the activity wait an hour and try the same page again, up to 5 attempts per page. The run carries on from where it was. It only fails, and shows as failed on the sync page and in Temporal, if one page runs out of attempts.

```
{"<ig id>":[{"type":"instagram","call_count":4,"total_cputime":1,"total_time":2,"estimated_time_to_regain_access":0}]}
```

- `call_count`, `total_cputime`, `total_time`: percent of the limit used in the current rolling window, not counts. Meta throttles at 100.
- `estimated_time_to_regain_access`: minutes until unthrottled. Above 0 only when throttled.

## Gotchas

- Workflow code must be deterministic: `workflow.Now`/`workflow.Sleep`, never `time.Now`/`time.Sleep`. All I/O goes in activities.
- Changing workflow code while runs are open can break their replay. Let them finish first.
- If the workflow type or task queue name doesn't match what the worker registered, runs start and sit there forever.
- Activities take the account ID, not the token, so tokens never land in Temporal's history.
- Meta Graph API test queries are in `notes.txt`.
