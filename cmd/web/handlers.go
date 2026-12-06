package main

import (
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"alp.jmetzg11/internal/igsync"
	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/ui/views"
)

func ping(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("OK"))
}

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	account, ok := app.requireAccount(w, r)
	if !ok {
		return
	}

	days, err := app.igDailyStats.All(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	f := models.ParseHomeFilter(r.URL.Query(), days)
	buckets := models.Buckets(days, f.Start, f.End, f.Unit)
	followers := models.FollowersAt(days, f.End)

	syncedAt, err := app.syncRuns.LastSuccess(r.Context(), models.SyncRunStats)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	app.render(w, r, http.StatusOK, views.Home(account.Username, followers, f.Start, f.End, f.Unit, f.ActivePeriods, buckets, syncedAt))
}

func (app *application) homeCSV(w http.ResponseWriter, r *http.Request) {
	days, err := app.igDailyStats.All(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	f := models.ParseHomeFilter(r.URL.Query(), days)

	rows := [][]string{
		{"Start", "End", "Followers", "Net followers", "Views", "Engagement", "Engagement rate"},
	}
	for _, b := range models.Buckets(days, f.Start, f.End, f.Unit) {
		views, engagement := "", ""
		if b.Days > 0 {
			views = strconv.Itoa(b.Views)
			engagement = strconv.Itoa(b.Interactions)
		}
		rows = append(rows, []string{
			b.Start.Format(time.DateOnly),
			b.End.Format(time.DateOnly),
			csvCount(b.Followers),
			csvNet(b.NetFollowers()),
			views,
			engagement,
			csvRate(b.EngagementRate()),
		})
	}
	app.writeCSV(w, r, "account-stats", rows)
}

func csvNet(n int, ok bool) string {
	if !ok {
		return ""
	}
	return strconv.Itoa(n)
}

func (app *application) analysis(w http.ResponseWriter, r *http.Request) {
	account, ok := app.requireAccount(w, r)
	if !ok {
		return
	}

	f := models.ParseAnalysisFilter(r.URL.Query())

	partners, err := app.igPosts.PartnersBetween(r.Context(), f)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	categories, err := app.categories.All(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	posts, err := app.igPosts.Range(r.Context(), f, account.IGUserID)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	syncedAt, err := app.syncRuns.LastSuccess(r.Context(), models.SyncRunPosts)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.render(w, r, http.StatusOK, views.Analysis(
		f.Start,
		f.End,
		f.ActivePeriods,
		f.Kinds,
		f.Usernames,
		partners,
		categories,
		posts,
		syncedAt,
	))
}

func (app *application) analysisCSV(w http.ResponseWriter, r *http.Request) {
	account, ok := app.requireAccount(w, r)
	if !ok {
		return
	}

	posts, err := app.igPosts.Range(r.Context(), models.ParseAnalysisFilter(r.URL.Query()), account.IGUserID)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	rows := [][]string{
		{"Date", "Posted by", "Kind", "Partners",
			"Views", "Likes", "Comments", "Saves", "Shares", "Reposts",
			"Engagement", "Engagement rate", "Link", "Caption"},
	}
	for _, p := range posts {
		rows = append(rows, []string{
			p.PostedAt.Format(time.DateOnly),
			p.Username,
			kindNames[p.Kind(account.IGUserID)],
			partnerNames(p),
			csvCount(p.Views),
			csvCount(p.Likes),
			csvCount(p.Comments),
			csvCount(p.Saves),
			csvCount(p.Shares),
			csvCount(p.Reposts),
			strconv.Itoa(p.Engagement()),
			csvRate(p.EngagementRate()),
			p.Permalink,
			p.Caption,
		})
	}
	app.writeCSV(w, r, "analysis", rows)
}

var kindNames = map[models.PostKind]string{
	models.KindSolo:    "No collab",
	models.KindStarted: "Collab I started",
	models.KindInvited: "Collab I was invited to",
}

func partnerNames(p models.IGPost) string {
	names := make([]string, len(p.Collabs))
	for i, c := range p.Collabs {
		names[i] = c.Username
	}
	return strings.Join(names, ", ")
}

func csvCount(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

func csvRate(rate float64, ok bool) string {
	if !ok {
		return ""
	}
	return strconv.FormatFloat(rate*100, 'f', 2, 64) + "%"
}

// syncPage is the start-a-sync form. The runs table loads from syncRunsTable.
func (app *application) syncPage(w http.ResponseWriter, r *http.Request) {
	flash := app.sessionManager.PopString(r.Context(), "flash")
	app.render(w, r, http.StatusOK, views.SyncPage(flash))
}

// syncRunsTable is the part of the sync page htmx reloads every few seconds.
func (app *application) syncRunsTable(w http.ResponseWriter, r *http.Request) {
	runs, waits, err := app.temporal.RecentRuns(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	lastSuccess, err := app.syncRuns.LastSuccess(r.Context(), models.SyncRunPosts)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.render(w, r, http.StatusOK, views.SyncRuns(lastSuccess, runs, waits))
}

func (app *application) syncPost(w http.ResponseWriter, r *http.Request) {
	account, ok := app.requireAccount(w, r)
	if !ok {
		return
	}

	days, err := strconv.Atoi(r.PostFormValue("days"))
	if err != nil || days < 1 || days > 720 {
		app.sessionManager.Put(r.Context(), "flash", "Pick between 1 and 720 days.")
		http.Redirect(w, r, "/sync", http.StatusSeeOther)
		return
	}

	err = app.temporal.Start(r.Context(), account.ID, r.PostFormValue("sync"), days)
	if errors.Is(err, igsync.ErrUnknownSync) {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	app.sessionManager.Put(r.Context(), "flash", "Sync started. It shows up below in a few seconds.")
	http.Redirect(w, r, "/sync", http.StatusSeeOther)
}

// docs is the home of the docs, with a card per page.
func (app *application) docs(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, views.Docs())
}

func (app *application) docsSync(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, views.DocsSync())
}

func (app *application) docsViews(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, views.DocsViews())
}

func (app *application) docsFormulas(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, views.DocsFormulas())
}

func (app *application) settings(w http.ResponseWriter, r *http.Request) {
	companyID := app.sessionManager.GetInt64(r.Context(), "companyID")

	accounts, err := app.accounts.ForCompany(r.Context(), companyID)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	categories, err := app.categories.All(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	partners, err := app.igPosts.Partners(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	// Pop so the message shows once
	flash := app.sessionManager.PopString(r.Context(), "flash")

	app.render(w, r, http.StatusOK, views.Settings(flash, accounts, categories, partners))
}

func (app *application) usage(w http.ResponseWriter, r *http.Request) {
	f := models.ParseUsageFilter(r.URL.Query(), time.Now().In(models.NewYork))

	pageViews, err := app.pageViews.Between(r.Context(), f.Start, f.End.AddDate(0, 0, 1))
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	app.render(w, r, http.StatusOK, views.Usage(f, pageViews))
}

// The category forms on Settings all post back there, with a flash when
// something's wrong.

func (app *application) categoryCreatePost(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PostFormValue("name"))
	if name == "" {
		app.flashSettings(w, r, "Give the category a name.")
		return
	}

	err := app.categories.Insert(r.Context(), name)
	if errors.Is(err, models.ErrDuplicateName) {
		app.flashSettings(w, r, "There's already a category called "+name+".")
		return
	}
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (app *application) categoryRenamePost(w http.ResponseWriter, r *http.Request) {
	id, ok := categoryID(w, r)
	if !ok {
		return
	}

	name := strings.TrimSpace(r.PostFormValue("name"))
	if name == "" {
		app.flashSettings(w, r, "A category needs a name.")
		return
	}

	err := app.categories.Rename(r.Context(), id, name)
	if errors.Is(err, models.ErrDuplicateName) {
		app.flashSettings(w, r, "There's already a category called "+name+".")
		return
	}
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (app *application) categoryDeletePost(w http.ResponseWriter, r *http.Request) {
	id, ok := categoryID(w, r)
	if !ok {
		return
	}

	err := app.categories.Delete(r.Context(), id)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

// categoryMemberAddPost adds a partner typed into the search box. It has to
// be someone we've collabed with, so a typo doesn't add a name that never
// matches a post.
func (app *application) categoryMemberAddPost(w http.ResponseWriter, r *http.Request) {
	id, ok := categoryID(w, r)
	if !ok {
		return
	}

	username := strings.TrimPrefix(strings.TrimSpace(r.PostFormValue("username")), "@")
	if username == "" {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}

	partners, err := app.igPosts.Partners(r.Context())
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	if !slices.Contains(partners, username) {
		app.flashSettings(w, r, "No collab partner @"+username+".")
		return
	}

	err = app.categories.AddMember(r.Context(), id, username)
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (app *application) categoryMemberRemovePost(w http.ResponseWriter, r *http.Request) {
	id, ok := categoryID(w, r)
	if !ok {
		return
	}

	err := app.categories.RemoveMember(r.Context(), id, r.PostFormValue("username"))
	if err != nil {
		app.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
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
