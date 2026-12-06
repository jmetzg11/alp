package main

import (
	"net/http"

	"alp.jmetzg11/ui"
)

func (app *application) routes() http.Handler {
	// Every route on protected needs a login
	protected := http.NewServeMux()
	protected.HandleFunc("GET /{$}", app.home)
	protected.HandleFunc("GET /account-stats.csv", app.homeCSV)
	protected.HandleFunc("GET /analysis", app.analysis)
	protected.HandleFunc("GET /analysis.csv", app.analysisCSV)
	protected.HandleFunc("GET /sync", app.syncPage)
	protected.HandleFunc("GET /sync/runs", app.syncRunsTable)
	protected.HandleFunc("POST /sync", app.syncPost)
	protected.HandleFunc("GET /docs", app.docs)
	protected.HandleFunc("GET /docs/sync", app.docsSync)
	protected.HandleFunc("GET /docs/views", app.docsViews)
	protected.HandleFunc("GET /docs/formulas", app.docsFormulas)
	protected.HandleFunc("GET /settings", app.settings)
	protected.HandleFunc("POST /categories", app.categoryCreatePost)
	protected.HandleFunc("POST /categories/{id}/rename", app.categoryRenamePost)
	protected.HandleFunc("POST /categories/{id}/delete", app.categoryDeletePost)
	protected.HandleFunc("POST /categories/{id}/members", app.categoryMemberAddPost)
	protected.HandleFunc("POST /categories/{id}/members/remove", app.categoryMemberRemovePost)
	protected.Handle("GET /usage", app.requireAdmin(http.HandlerFunc(app.usage)))
	protected.HandleFunc("POST /logout", app.userLogoutPost)
	protected.HandleFunc("GET /auth/facebook", app.facebookLogin)
	protected.HandleFunc("GET /auth/facebook/callback", app.facebookCallback)

	// dynamic loads the session from the sessions table and saves it after the handler runs
	dynamic := app.sessionManager.LoadAndSave

	// Public routes. "/" catches everything else and sends it through requireAuthentication.
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(ui.Files))
	mux.HandleFunc("GET /ping", ping)
	mux.Handle("GET /login", dynamic(http.HandlerFunc(app.userLogin)))
	mux.Handle("POST /login", dynamic(http.HandlerFunc(app.userLoginPost)))
	mux.Handle("/", dynamic(app.requireAuthentication(app.trackPageView(protected))))

	// Rejects POSTs that come from another site (CSRF), using the browser's
	// Sec-Fetch-Site header, so forms don't need CSRF tokens
	csrf := http.NewCrossOriginProtection()

	return app.recoverPanic(app.logRequest(commonHeaders(csrf.Handler(mux))))
}
