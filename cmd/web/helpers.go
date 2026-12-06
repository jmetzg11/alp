package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"alp.jmetzg11/internal/models"
	"github.com/a-h/templ"
)

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	app.logger.Error(err.Error(), "method", r.Method, "uri", r.URL.RequestURI())
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// background runs fn in a goroutine that tests can wait for with app.wg.
func (app *application) background(fn func()) {
	app.wg.Add(1)
	go func() {
		defer app.wg.Done()
		defer func() {
			if pv := recover(); pv != nil {
				app.logger.Error(fmt.Sprint(pv))
			}
		}()
		fn()
	}()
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

// requireAccount is account for the handlers that need one. With none
// connected yet it sends the user to Settings. When ok is false the response
// is already written.
func (app *application) requireAccount(w http.ResponseWriter, r *http.Request) (account models.Account, ok bool) {
	account, err := app.account(r)
	if errors.Is(err, models.ErrNoRecord) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return models.Account{}, false
	}
	if err != nil {
		app.serverError(w, r, err)
		return models.Account{}, false
	}
	return account, true
}

// flashSettings sends the user back to Settings with a one-time message.
func (app *application) flashSettings(w http.ResponseWriter, r *http.Request, msg string) {
	app.sessionManager.Put(r.Context(), "flash", msg)
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

// categoryID is the {id} in a /categories/{id}/... path. A bad one is a 404,
// already written when ok is false.
func categoryID(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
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

func (app *application) writeCSV(w http.ResponseWriter, r *http.Request, name string, rows [][]string) {
	filename := name + "-" + time.Now().Format(time.DateOnly) + ".csv"
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)

	err := csv.NewWriter(w).WriteAll(rows)
	if err != nil {
		app.logger.Error(err.Error(), "uri", r.URL.RequestURI())
	}
}
