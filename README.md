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
| `alp-temporal` | Temporal server, with its own Postgres | 7233 (gRPC) |
| `alp-temporal-ui` | `temporalio/ui` | 8080 |

The worker and web use `TEMPORAL_ADDRESS=alp-temporal.flycast:7233`. Empty means `localhost:7233`.

Never give `alp-temporal` or `alp-temporal-ui` a public IP. Temporal has no login.

## Temporal UI

```
fly proxy 8080 -a alp-temporal-ui
```

Then open http://localhost:8080.

## Temporal CLI

Proxy the server first, then the `temporal` CLI works against localhost:

```
fly proxy 7233 -a alp-temporal
temporal workflow list
```

Start a run by hand (the backfill):

```
temporal workflow start \
  --type Sync --task-queue igsync \
  --workflow-id backfill-own \
  --input '{"AccountID":1,"Collabs":false,"LookbackDays":365}'
```

- `LookbackDays`: how far back the run goes. The schedules use 1, 7, 30 and 365
- `AccountID` is `accounts.id` in our db, not the IG user ID
- `Collabs: true` syncs `/collaborative_media` instead of `/media`

Schedules: same input, plus `--schedule-id` and `--interval`. Keep the commands in a script so they're in git:

```
temporal schedule create \
  --schedule-id sync-own-12h --interval 12h \
  --workflow-type Sync --task-queue igsync \
  --input '{"AccountID":1,"Collabs":false,"LookbackDays":1}'
```

## Gotchas

- Workflow code must be deterministic: `workflow.Now`/`workflow.Sleep`, never `time.Now`/`time.Sleep`. All I/O goes in activities.
- Changing workflow code while runs are open can break their replay. Let them finish first.
- If the workflow type or task queue name doesn't match what the worker registered, runs start and sit there forever.
- Activities take the account ID, not the token, so tokens never land in Temporal's history.
- The worker logs `meta usage` with Meta's rate limit header. Check it before tuning the schedules.
- Meta Graph API test queries are in `notes.txt`.
