package models

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// testDB is the throwaway Postgres from make test-db, nil when
// TEST_DATABASE_URL isn't set.
var testDB *pgxpool.Pool

func TestMain(m *testing.M) {
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		db, err := setupTestDB(dsn)
		if err != nil {
			fmt.Fprintln(os.Stderr, "test db:", err)
			os.Exit(1)
		}
		testDB = db
		defer db.Close()
	}
	m.Run()
}

// setupTestDB wipes the database and runs every migration. Supabase has an
// auth.users table the migrations reference, so a stand-in is made first.
func setupTestDB(dsn string) (*pgxpool.Pool, error) {
	db, err := OpenDB(dsn)
	if err != nil {
		return nil, err
	}

	ctx := context.Background()
	_, err = db.Exec(ctx, `
		DROP SCHEMA IF EXISTS public CASCADE;
		DROP SCHEMA IF EXISTS auth CASCADE;
		CREATE SCHEMA public;
		CREATE SCHEMA auth;
		CREATE TABLE auth.users (id uuid PRIMARY KEY, email text);`)
	if err != nil {
		db.Close()
		return nil, err
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, stdlib.OpenDBFromPool(db), os.DirFS("../../migrations"))
	if err != nil {
		db.Close()
		return nil, err
	}
	_, err = provider.Up(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// newTestDB is the test database with every table emptied.
func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testDB == nil {
		t.Skip("TEST_DATABASE_URL not set: run make test")
	}

	_, err := testDB.Exec(t.Context(), `
		TRUNCATE auth.users, companies, company_users, accounts, ig_posts, ig_post_collabs,
			categories, category_members, sync_runs, ig_daily_stats, page_views
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatal(err)
	}
	return testDB
}

func insertCompany(t *testing.T, db *pgxpool.Pool, name string) int64 {
	t.Helper()
	var id int64
	err := db.QueryRow(t.Context(), `INSERT INTO companies (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func ptr(n int) *int { return &n }

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func intEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
