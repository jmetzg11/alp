.PHONY: run down check deploy schedules migrate-up migrate-down migrate-status migration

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

# Everything that should pass before a commit
check:
	go tool templ generate
	go fmt ./...
	go vet ./...
	go test ./...

# --ha=false: a new process group starts with one machine, not two
deploy: check
	fly deploy --ha=false

# Make the eight sync schedules and start the 1 year runs. Needs the temporal CLI
schedules:
	sh deploy/temporal/schedules.sh
