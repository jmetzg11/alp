# Deploy

Two Fly apps. Only `meta-alp` changes with our code.

| App | Config | Deployed |
|---|---|---|
| `meta-alp` | `fly.toml` | every code change: `make deploy` |
| `alp-temporal` | `deploy/temporal/` | once, then only to upgrade Temporal |

One machine per process everywhere: 3 users don't need a spare, and two Temporal machines would each have their own SQLite file. `--ha=false` makes `fly deploy` create one machine instead of two when it creates a process group for the first time.

## meta-alp: web + worker

One image, two process groups. `fly deploy` ships both, so the worker always runs the same code as web.

Dockerfile: build both binaries.

```dockerfile
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/web ./cmd/web
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/worker ./cmd/worker
...
COPY --from=builder /bin/web /bin/worker /bin/
```

fly.toml:

```toml
[processes]
  app = "/bin/web"
  worker = "/bin/worker"

[env]
  TEMPORAL_ADDRESS = "alp-temporal.flycast:7233"
```

- `http_service` already has `processes = ['app']`, so only web gets traffic and auto-stops. The worker has no HTTP service, so it keeps running.
- The worker reads the same secrets as web (`META_APP_ID`, `META_APP_SECRET`, `SUPABASE_DATABASE_URL`). They're set per app, so nothing new to set.
- Deploying mid-run is fine: the page activity that was running times out and retries on the new worker. Open workflows replay against the new code, so don't change the `Sync` loop while a long run is open.

Web was first deployed with Fly's default of two machines. Drop to one, and check:

```
fly scale count app=1 -a meta-alp
fly scale count worker=1 -a meta-alp   # after the worker's first deploy
fly scale show -a meta-alp
```

## alp-temporal (once)

The Temporal CLI's dev server (`temporal server start-dev`): Temporal and its UI in one binary, everything in one SQLite file on a 1GB volume at `/data`. No Postgres. See `deploy/temporal/Dockerfile` and `fly.toml`.

```
cd deploy/temporal
fly apps create alp-temporal
fly ips allocate-v6 --private -a alp-temporal   # before the first deploy, or it adds public IPs
fly deploy --ha=false                           # creates the temporal_data volume
fly ips list -a alp-temporal                    # only one private v6
```

No public IP, ever: Temporal has no login. If `ips list` shows a public one: `fly ips release <ip> -a alp-temporal`.

Keep run history for 7 days. Stored in SQLite, so it's set once. The server's image is the `temporal` CLI, so it can run there:

```
fly ssh console -a alp-temporal -C "temporal operator namespace update --namespace default --retention 7d"
fly ssh console -a alp-temporal -C "temporal operator namespace describe --namespace default"
```

## First deploy, in order

1. [x] `alp-temporal`, with 7 day retention. Open the UI (README), the `default` namespace should be there.
2. [x] `make deploy`. Check `fly logs -a meta-alp` for the worker's "Started Worker" line.
3. [x] Scale web and worker to one machine each.
4. [ ] `make schedules`: the twelve schedules, plus the 2 year runs now (README). Then check `ig_posts` in the db.

## Makefile

```make
deploy: check
	fly deploy --ha=false

deploy-temporal:
	cd deploy/temporal && fly deploy --ha=false
```
