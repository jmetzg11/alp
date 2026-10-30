FROM golang:1.26-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
# The *_templ.go files are gitignored (and .dockerignored), so generate them here
RUN go tool templ generate
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/web ./cmd/web
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/worker ./cmd/worker

# CSS and JS are embedded by //go:embed and templates are compiled Go, so the
# final image needs nothing but the binaries. Migrations are run from a laptop
# with make migrate-up (dev and production share one database).
# fly.toml's [processes] picks which binary each machine runs.
FROM alpine:3.23
COPY --from=builder /bin/web /bin/worker /bin/
EXPOSE 4000
CMD ["/bin/web"]
