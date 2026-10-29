package main

import (
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/ui/views"
)

func ping(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("OK"))
}

// home is the dashboard. Each section loads its posts with HTMX when opened.
func (app *application) home(w http.ResponseWriter, r *http.Request) {
	_, err := app.account(r)
	if err != nil {
		if errors.Is(err, models.ErrNoRecord) {
			http.Redirect(w, r, "/settings", http.StatusSeeOther)
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	app.render(w, r, http.StatusOK, views.Home())
}

// posts is one page of a dashboard section, newest first:
//   - all: the account's own posts
//   - started: its own posts that have collaborators
//   - invited: other accounts' posts it was invited to collaborate on
func (app *application) posts(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind != "all" && kind != "started" && kind != "invited" {
		http.NotFound(w, r)
		return
	}

	account, err := app.account(r)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	// after is the cursor from the Load more button, empty for the first page
	after := r.URL.Query().Get("after")

	var page meta.MediaPage
	if kind == "invited" {
		page, err = app.meta.CollaborativeMedia(account.IGUserID, account.AccessToken, after)
	} else {
		page, err = app.meta.Media(account.IGUserID, account.AccessToken, after)
	}

	// The section is a fragment inside the page, so show errors there instead
	// of a bare 500 that HTMX would ignore
	if errors.Is(err, meta.ErrInvalidToken) {
		app.render(w, r, http.StatusOK, views.MediaError("The Instagram connection stopped working. Reconnect it in Settings."))
		return
	}
	if err != nil {
		app.logger.Error(err.Error(), "method", r.Method, "uri", r.URL.RequestURI())
		app.render(w, r, http.StatusOK, views.MediaError("Couldn't load posts from Instagram. Try again in a minute."))
		return
	}

	media := page.Media
	if kind == "started" {
		media = slices.DeleteFunc(media, func(m meta.Media) bool {
			return len(m.Collaborators.Data) == 0
		})
	}

	// Later pages are just more posts, added to the end of the list
	if after != "" {
		app.render(w, r, http.StatusOK, views.MediaItems(kind, media, page.Next))
		return
	}
	app.render(w, r, http.StatusOK, views.MediaList(kind, media, page.Next))
}

// settings shows the company's connected accounts and the Connect link.
func (app *application) settings(w http.ResponseWriter, r *http.Request) {
	companyID := app.sessionManager.GetInt64(r.Context(), "companyID")

	accounts, err := app.accounts.ForCompany(r.Context(), companyID)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	// Pop so the message shows once
	flash := app.sessionManager.PopString(r.Context(), "flash")

	app.render(w, r, http.StatusOK, views.Settings(flash, accounts))
}

func (app *application) userLogin(w http.ResponseWriter, r *http.Request) {
	if app.isAuthenticated(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	app.render(w, r, http.StatusOK, views.Login("", ""))
}

func (app *application) userLoginPost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	email := strings.ToLower(strings.TrimSpace(r.PostForm.Get("email")))
	password := r.PostForm.Get("password")

	user, err := app.users.Authenticate(email, password)
	if err != nil {
		if errors.Is(err, models.ErrInvalidCredentials) {
			app.render(w, r, http.StatusUnprocessableEntity, views.Login(email, "Invalid email or password"))
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	// Users are added to a company by hand in SQL. Without one there's nothing
	// for them to see yet.
	companyID, err := app.companies.ForUser(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, models.ErrNoRecord) {
			app.render(w, r, http.StatusForbidden, views.Login(email, "This login isn't linked to a company yet"))
		} else {
			app.serverError(w, r, err)
		}
		return
	}

	// New token on login so an old session ID can't be reused (session fixation)
	err = app.sessionManager.RenewToken(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.sessionManager.Put(r.Context(), "authenticatedUserID", user.ID)
	app.sessionManager.Put(r.Context(), "email", user.Email)
	app.sessionManager.Put(r.Context(), "role", user.Role)
	app.sessionManager.Put(r.Context(), "companyID", companyID)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (app *application) userLogoutPost(w http.ResponseWriter, r *http.Request) {
	err := app.sessionManager.Destroy(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// facebookLogin sends the user to Facebook to connect their Instagram account.
// It's a GET link, not a form: the CSP's form-action 'self' would block a form
// that redirects to facebook.com.
func (app *application) facebookLogin(w http.ResponseWriter, r *http.Request) {
	// Facebook sends state back to the callback. Checking it there proves the
	// callback came from a login this user started, not a forged link.
	state := rand.Text()
	app.sessionManager.Put(r.Context(), "oauthState", state)

	http.Redirect(w, r, app.meta.LoginURL(state), http.StatusSeeOther)
}

// facebookCallback is where Facebook redirects after the login dialog. It saves
// every granted Page's Instagram account under the user's company, so everyone
// at the company can see it.
func (app *application) facebookCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	// Pop so each state works only once
	state := app.sessionManager.PopString(r.Context(), "oauthState")
	if state == "" || query.Get("state") != state {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	// The user clicked cancel in the dialog
	if query.Get("error") != "" {
		app.sessionManager.Put(r.Context(), "flash", "Instagram wasn't connected.")
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	shortToken, err := app.meta.ExchangeCode(query.Get("code"))
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	longToken, err := app.meta.LongLivedToken(shortToken)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	fbUserID, err := app.meta.Me(longToken)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	pages, err := app.meta.Pages(longToken)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	companyID := app.sessionManager.GetInt64(r.Context(), "companyID")

	connected := 0
	for _, page := range pages {
		if page.Instagram.ID == "" {
			continue
		}

		err = app.accounts.Connect(r.Context(), companyID, fbUserID, page.ID, page.Instagram.ID, page.Instagram.Username, page.AccessToken)
		if errors.Is(err, models.ErrAccountTaken) {
			app.logger.Warn("instagram account belongs to another company", "ig_user_id", page.Instagram.ID, "company_id", companyID)
			continue
		}
		if err != nil {
			app.serverError(w, r, err)
			return
		}
		connected++
	}

	if connected == 0 {
		app.sessionManager.Put(r.Context(), "flash", "None of the Pages you picked have an Instagram professional account linked.")
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}
