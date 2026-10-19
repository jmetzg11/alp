package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type application struct {
	logger *slog.Logger
	db     *pgxpool.Pool
	logins map[string]string
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	logins, err := loadLogins()
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}

	db, err := openDB(os.Getenv("DATABASE_URL"))
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer db.Close()

	app := &application{
		logger: logger,
		db:     db,
		logins: logins,
	}

	srv := &http.Server{
		Addr:              ":4000",
		Handler:           app.routes(),
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	logger.Info("starting server", "addr", srv.Addr)

	err = srv.ListenAndServe()
	logger.Error(err.Error())
	os.Exit(1)
}

func openDB(dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is not set (copy .env.example to .env)")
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

func loadLogins() (map[string]string, error) {
	logins := map[string]string{}

	for _, prefix := range []string{"ADMIN", "ALP"} {
		name := os.Getenv(prefix + "_NAME")
		pass := os.Getenv(prefix + "_PASS")
		if name == "" || pass == "" {
			return nil, errors.New(prefix + "_NAME and " + prefix + "_PASS must be set in .env")
		}
		logins[name] = pass
	}

	return logins, nil
}

