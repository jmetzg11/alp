package main

import (
	"log/slog"
	"os"

	"alp.jmetzg11/internal/igsync"
	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	// The meta usage logs use the default logger
	slog.SetDefault(logger)

	metaAppID := os.Getenv("META_APP_ID")
	metaAppSecret := os.Getenv("META_APP_SECRET")
	if metaAppID == "" || metaAppSecret == "" {
		logger.Error("META_APP_ID and META_APP_SECRET must be set in .env")
		os.Exit(1)
	}

	db, err := models.OpenDB(os.Getenv("SUPABASE_DATABASE_URL"))
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer db.Close()

	// HostPort defaults to localhost:7233 when TEMPORAL_ADDRESS is empty
	c, err := client.Dial(client.Options{
		HostPort: os.Getenv("TEMPORAL_ADDRESS"),
		Logger:   log.NewStructuredLogger(logger),
	})
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer c.Close()

	syncer := &igsync.Syncer{
		// The worker never logs anyone in, so it doesn't need the config ID or redirect URL
		Meta:     meta.New(metaAppID, metaAppSecret, "", ""),
		Posts:    &models.IGPostModel{DB: db},
		Accounts: &models.AccountModel{DB: db},
		Runs:     &models.SyncRunModel{DB: db},
		Stats:    &models.IGDailyStatsModel{DB: db},
	}

	w := worker.New(c, igsync.TaskQueue, worker.Options{})
	w.RegisterWorkflow(igsync.Sync)
	w.RegisterWorkflow(igsync.PartnerViews)
	w.RegisterWorkflow(igsync.DailyStats)
	w.RegisterActivity(syncer)

	err = w.Run(worker.InterruptCh())
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
}
