package main

import (
	"net/http"

	"alp.jmetzg11/ui"
)

func (app *application) routes() http.Handler {
	// Every route on protected needs a login
	protected := http.NewServeMux()
	protected.HandleFunc("GET /{$}", app.home)

	// Public routes. "/" catches everything else and sends it through basicAuth.
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(ui.Files))
	mux.HandleFunc("GET /ping", ping)
	mux.Handle("/", app.basicAuth(protected))

	return app.recoverPanic(app.logRequest(commonHeaders(mux)))
}
