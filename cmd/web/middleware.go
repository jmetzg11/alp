package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"time"

	"alp.jmetzg11/internal/models"
)

// csp is strict because everything is served from our own origin.
// HTMX is vendored, so there are no CDNs. The one exception is images:
// Instagram post pictures come from Meta's CDNs.
const csp = "default-src 'self'; " +
	"img-src 'self' data: https://*.cdninstagram.com https://*.fbcdn.net; " +
	"frame-ancestors 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'"

func commonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Referrer-Policy", "origin-when-cross-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "deny")

		next.ServeHTTP(w, r)
	})
}

func (app *application) requireAuthentication(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !app.isAuthenticated(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		// Don't let the browser cache pages that need a login
		w.Header().Add("Cache-Control", "no-store")

		next.ServeHTTP(w, r)
	})
}

// requireAdmin 404s for everyone else, so they can't tell the page exists.
func (app *application) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if app.sessionManager.GetString(r.Context(), "role") != "admin" {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// trackPageView saves each page a client opens, for /usage. A company's
// employees share one login, so a cookie that lasts a year tells their
// browsers apart. The save runs after the response, so it adds no wait.
func (app *application) trackPageView(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// HTMX requests are polling and partial updates, not pages
		if r.Method != http.MethodGet || r.Header.Get("HX-Request") != "" ||
			app.sessionManager.GetString(r.Context(), "role") == "admin" {
			next.ServeHTTP(w, r)
			return
		}

		visitorID := rand.Text()
		if c, err := r.Cookie("visitor"); err == nil {
			visitorID = c.Value
		} else {
			http.SetCookie(w, &http.Cookie{
				Name:     "visitor",
				Value:    visitorID,
				Path:     "/",
				MaxAge:   365 * 24 * 60 * 60,
				HttpOnly: true,
				Secure:   true,
				SameSite: http.SameSiteLaxMode,
			})
		}
		view := models.PageView{
			VisitorID: visitorID,
			UserID:    app.sessionManager.GetString(r.Context(), "authenticatedUserID"),
			UserAgent: r.UserAgent(),
			Path:      r.URL.Path,
		}

		next.ServeHTTP(w, r)

		app.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := app.pageViews.Insert(ctx, view); err != nil {
				app.logger.Error("save page view", "err", err, "path", view.Path)
			}
		})
	})
}

func (app *application) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.logger.Info("request", "method", r.Method, "uri", r.URL.RequestURI())
		next.ServeHTTP(w, r)
	})
}

func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			pv := recover()
			if pv != nil {
				w.Header().Set("Connection", "close")
				app.serverError(w, r, fmt.Errorf("%v", pv))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
