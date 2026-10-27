package main

import (
	"bytes"
	"net/http"

	"alp.jmetzg11/internal/models"
	"github.com/a-h/templ"
)

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Error(err.Error(), "method", r.Method, "uri", r.URL.RequestURI())
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

func (app *application) isAuthenticated(r *http.Request) bool {
	return app.sessionManager.Exists(r.Context(), "authenticatedUserID")
}

// account is the Instagram account the dashboard shows: for now the company's
// first one. ErrNoRecord if the company hasn't connected one yet.
func (app *application) account(r *http.Request) (models.Account, error) {
	companyID := app.sessionManager.GetInt64(r.Context(), "companyID")

	accounts, err := app.accounts.ForCompany(r.Context(), companyID)
	if err != nil {
		return models.Account{}, err
	}
	if len(accounts) == 0 {
		return models.Account{}, models.ErrNoRecord
	}
	return accounts[0], nil
}

func (app *application) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	buf := new(bytes.Buffer)

	err := c.Render(r.Context(), buf)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	w.WriteHeader(status)
	buf.WriteTo(w)
}
