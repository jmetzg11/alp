package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"alp.jmetzg11/internal/igsync"
	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/log"
)

type application struct {
	logger         *slog.Logger
	db             *pgxpool.Pool
	users          models.UserModelInterface
	companies      models.CompanyModelInterface
	accounts       models.AccountModelInterface
	igPosts        models.IGPostModelInterface
	igDailyStats   models.IGDailyStatsModelInterface
	categories     models.CategoryModelInterface
	syncRuns       models.SyncRunModelInterface
	pageViews      models.PageViewModelInterface
	temporal       syncClient
	meta           metaLogin
	sessionManager *scs.SessionManager
	wg             sync.WaitGroup
}

// syncClient is the *igsync.Client calls the sync page makes.
type syncClient interface {
	Start(ctx context.Context, accountID int64, sync string, days int) error
	RecentRuns(ctx context.Context) ([]models.SyncRun, map[int64]igsync.RunState, error)
}

// metaLogin is the *meta.Client calls connecting an account makes.
type metaLogin interface {
	LoginURL(state string) string
	ExchangeCode(code string) (string, error)
	LongLivedToken(token string) (string, error)
	Me(token string) (string, error)
	Pages(token string) ([]meta.Page, error)
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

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

	db, err := models.OpenDB(os.Getenv("SUPABASE_DATABASE_URL"))
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer db.Close()

	// Lazy, so the site still starts when Temporal is down. HostPort defaults to
	// localhost:7233 when TEMPORAL_ADDRESS is empty
	temporalClient, err := client.NewLazyClient(client.Options{
		HostPort: os.Getenv("TEMPORAL_ADDRESS"),
		Logger:   log.NewStructuredLogger(logger),
	})
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer temporalClient.Close()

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
		igPosts:        &models.IGPostModel{DB: db},
		igDailyStats:   &models.IGDailyStatsModel{DB: db},
		categories:     &models.CategoryModel{DB: db},
		syncRuns:       &models.SyncRunModel{DB: db},
		pageViews:      &models.PageViewModel{DB: db},
		temporal:       &igsync.Client{Temporal: temporalClient, Runs: &models.SyncRunModel{DB: db}},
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
