.PHONY: run down check

# Live-reloading dev server on http://localhost:4000
run:
	air

# Kill a stray server still holding port 4000
down:
	@pkill -f '[t]mp/web' || true

# Everything that should pass before a commit
check:
	go tool templ generate
	go fmt ./...
	go vet ./...
	go test ./...

# deploy: