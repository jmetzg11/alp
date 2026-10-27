package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type application struct {
	logger         *slog.Logger
	db             *pgxpool.Pool
	users          *models.UserModel
	companies      *models.CompanyModel
	accounts       *models.AccountModel
	meta           *meta.Client
	sessionManager *scs.SessionManager
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	supabaseURL := os.Getenv("SUPABASE_URL")
	supabaseKey := os.Getenv("SUPABASE_PUBLISHABLE_KEY")
	if supabaseURL == "" || supabaseKey == "" {
		logger.Error("SUPABASE_URL and SUPABASE_PUBLISHABLE_KEY must be set in .env")
		os.Exit(1)
	}

	metaAppID := os.Getenv("META_APP_ID")
	metaAppSecret := os.Getenv("META_APP_SECRET")
	metaConfigID := os.Getenv("META_CONFIG_ID")
	metaRedirectURL := os.Getenv("META_REDIRECT_URL")
	if metaAppID == "" || metaAppSecret == "" || metaConfigID == "" || metaRedirectURL == "" {
		logger.Error("META_APP_ID, META_APP_SECRET, META_CONFIG_ID and META_REDIRECT_URL must be set in .env")
		os.Exit(1)
	}

	db, err := openDB(os.Getenv("SUPABASE_DATABASE_URL"))
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer db.Close()

	sessionManager := scs.New()
	sessionManager.Store = pgxstore.New(db)
	sessionManager.Lifetime = 7 * 24 * time.Hour
	sessionManager.Cookie.Secure = true

	app := &application{
		logger:         logger,
		db:             db,
		users:          models.NewUserModel(supabaseURL, supabaseKey),
		companies:      &models.CompanyModel{DB: db},
		accounts:       &models.AccountModel{DB: db},
		meta:           meta.New(metaAppID, metaAppSecret, metaConfigID, metaRedirectURL),
		sessionManager: sessionManager,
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
