package models

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenDB connects to Postgres and checks the connection. Used by both
// cmd/web and cmd/worker.
func OpenDB(dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, errors.New("SUPABASE_DATABASE_URL is not set (copy .env.example to .env)")
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = 5

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}
