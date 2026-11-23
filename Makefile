.PHONY: run down test-db test cover check deploy schedules migrate-up migrate-down migrate-status migration

# Export every variable in .env into the shell for the rest of the recipe line
ENV := set -a; . ./.env; set +a;

export GOOSE_DRIVER := postgres
export GOOSE_MIGRATION_DIR := migrations

# Apply pending migrations, then start the live-reloading server on http://localhost:4000
run: migrate-up
	$(ENV) air

# Apply all pending migrations (already-applied ones are skipped)
migrate-up:
	$(ENV) GOOSE_DBSTRING="$$SUPABASE_DATABASE_URL" go tool goose up

# Roll back the most recent migration. This hits the real Supabase data!
migrate-down:
	$(ENV) GOOSE_DBSTRING="$$SUPABASE_DATABASE_URL" go tool goose down

# Show which migrations have been applied
migrate-status:
	$(ENV) GOOSE_DBSTRING="$$SUPABASE_DATABASE_URL" go tool goose status

# Create a new SQL migration file: make migration name=create_tokens
migration:
	go tool goose create $(name) sql

# Kill a stray server still holding port 4000
down:
	@pkill -f '[t]mp/web' || true

# Throwaway Postgres for the model tests, on port 5433 so it can't be mistaken
# for a real database. tmpfs keeps it in memory: nothing survives a restart
TEST_DATABASE_URL := postgres://postgres:test@localhost:5433/postgres?sslmode=disable

test-db:
	@docker start alp-test-db >/dev/null 2>&1 || \
		docker run -d --name alp-test-db -p 5433:5432 -e POSTGRES_PASSWORD=test \
		--tmpfs /var/lib/postgresql/data postgres:17-alpine >/dev/null
	@until docker exec alp-test-db pg_isready -h localhost -U postgres >/dev/null 2>&1; do sleep 0.2; done

test: test-db
	go tool templ generate
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./...

# Opens a page per file: covered lines green, never-run lines red
cover: test-db
	go tool templ generate
	@mkdir -p tmp
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -coverprofile=tmp/cover.out ./...
	go tool cover -html=tmp/cover.out

# Everything that should pass before a commit
check: test-db
	go tool templ generate
	go fmt ./...
	go vet ./...
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./...

# --ha=false: a new process group starts with one machine, not two
deploy: check
	fly deploy --ha=false

# Make every schedule and start the backfills. Needs the temporal CLI
schedules:
	sh deploy/temporal/schedules.sh
