package main

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"alp.jmetzg11/internal/igsync"
	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/internal/models/mocks"
)

func ptr(n int) *int { return &n }

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestPing(t *testing.T) {
	env := newTestEnv(t)

	resp := env.get(t, "/ping")
	if resp.status != http.StatusOK || resp.body != "OK" {
		t.Errorf("got %d %q, want 200 OK", resp.status, resp.body)
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name       string
		email      string
		password   string
		wantStatus int
		wantBody   string
	}{
		{"wrong password", mocks.AliceEmail, "nope", http.StatusUnprocessableEntity, "Invalid email or password"},
		{"unknown email", "who@alp.com", mocks.Password, http.StatusUnprocessableEntity, "Invalid email or password"},
		{"no company", mocks.NobodyEmail, mocks.Password, http.StatusForbidden, "linked to a company yet"},
		{"supabase down", mocks.BrokenEmail, mocks.Password, http.StatusInternalServerError, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)

			resp := env.post(t, "/login", url.Values{"email": {tt.email}, "password": {tt.password}})
			if resp.status != tt.wantStatus || !strings.Contains(resp.body, tt.wantBody) {
				t.Errorf("got %d, want %d with %q", resp.status, tt.wantStatus, tt.wantBody)
			}
			// Still logged out
			wantRedirect(t, env.get(t, "/"), "/login")
		})
	}
}

func TestLoginKeepsEmail(t *testing.T) {
	env := newTestEnv(t)

	resp := env.post(t, "/login", url.Values{"email": {mocks.AliceEmail}, "password": {"nope"}})
	if !strings.Contains(resp.body, `value="`+mocks.AliceEmail+`"`) {
		t.Error("the form should keep the email after a failed login")
	}
}

func TestLoginSuccess(t *testing.T) {
	env := newTestEnv(t)

	if resp := env.get(t, "/login"); resp.status != http.StatusOK || !strings.Contains(resp.body, `name="password"`) {
		t.Fatalf("GET /login = %d, want the form", resp.status)
	}

	// The email is trimmed and lowercased before it goes to Supabase
	resp := env.post(t, "/login", url.Values{"email": {"  Alice@ALP.com "}, "password": {mocks.Password}})
	wantRedirect(t, resp, "/")

	if resp := env.get(t, "/"); resp.status != http.StatusOK {
		t.Errorf("GET / after login = %d, want 200", resp.status)
	}
	wantRedirect(t, env.get(t, "/login"), "/")
}

func TestLogout(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	wantRedirect(t, env.post(t, "/logout", nil), "/login")
	wantRedirect(t, env.get(t, "/"), "/login")
}

func TestHome(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.stats.Days = []models.IGDailyStats{
		{Date: date("2026-11-01"), Views: ptr(100)},
		{Date: date("2026-11-02"), Followers: ptr(1234), Views: ptr(50)},
	}

	resp := env.get(t, "/")
	if resp.status != http.StatusOK {
		t.Fatalf("got %d, want 200", resp.status)
	}
	for _, want := range []string{"@alppouch", "1,234 followers", `value="2026-11-02"`} {
		if !strings.Contains(resp.body, want) {
			t.Errorf("home page doesn't show %q", want)
		}
	}
}

func TestNavKeepsDates(t *testing.T) {
	tests := []struct {
		name string
		path string
		want []string
	}{
		{"home to analysis", "/?start=2026-11-01&end=2026-11-05",
			[]string{`href="/analysis?start=2026-11-01&amp;end=2026-11-05"`}},
		{"analysis to home", "/analysis?start=2026-11-01&end=2026-11-05",
			[]string{`href="/?start=2026-11-01&amp;end=2026-11-05"`}},
		{"other pages don't", "/settings", []string{`href="/"`, `href="/analysis"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			env.login(t)

			resp := env.get(t, tt.path)
			for _, want := range tt.want {
				if !strings.Contains(resp.body, want) {
					t.Errorf("page doesn't have %s", want)
				}
			}
		})
	}
}

func TestHomeNoAccount(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.accounts.Accounts = nil

	wantRedirect(t, env.get(t, "/"), "/settings")
	wantRedirect(t, env.get(t, "/analysis"), "/settings")
	wantRedirect(t, env.get(t, "/analysis.csv"), "/settings")
	wantRedirect(t, env.post(t, "/sync", url.Values{"sync": {igsync.SyncOwn}, "days": {"7"}}), "/settings")
	if len(env.sync.started) != 0 {
		t.Errorf("started %v with no account", env.sync.started)
	}
}

func TestServerErrors(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		setup func(env *testEnv)
	}{
		{"home accounts", "/", func(env *testEnv) { env.accounts.Err = errBoom }},
		{"home stats", "/", func(env *testEnv) { env.stats.Err = errBoom }},
		{"home last sync", "/", func(env *testEnv) { env.syncRuns.Err = errBoom }},
		{"stats csv", "/account-stats.csv", func(env *testEnv) { env.stats.Err = errBoom }},
		{"analysis posts", "/analysis", func(env *testEnv) { env.posts.Err = errBoom }},
		{"analysis categories", "/analysis", func(env *testEnv) { env.categories.Err = errBoom }},
		{"analysis last sync", "/analysis", func(env *testEnv) { env.syncRuns.Err = errBoom }},
		{"analysis csv", "/analysis.csv", func(env *testEnv) { env.posts.Err = errBoom }},
		{"sync runs", "/sync/runs", func(env *testEnv) { env.sync.err = errBoom }},
		{"sync runs last sync", "/sync/runs", func(env *testEnv) { env.syncRuns.Err = errBoom }},
		{"settings accounts", "/settings", func(env *testEnv) { env.accounts.Err = errBoom }},
		{"settings categories", "/settings", func(env *testEnv) { env.categories.Err = errBoom }},
		{"settings partners", "/settings", func(env *testEnv) { env.posts.Err = errBoom }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			env.login(t)
			tt.setup(env)

			resp := env.get(t, tt.path)
			if resp.status != http.StatusInternalServerError {
				t.Errorf("got %d, want 500", resp.status)
			}
			if strings.Contains(resp.body, errBoom.Error()) {
				t.Error("the error message shouldn't reach the browser")
			}
		})
	}
}

func readCSV(t *testing.T, resp response) [][]string {
	t.Helper()
	if resp.status != http.StatusOK || resp.header.Get("Content-Type") != "text/csv" {
		t.Fatalf("got %d %q, want 200 text/csv", resp.status, resp.header.Get("Content-Type"))
	}
	rows, err := csv.NewReader(strings.NewReader(resp.body)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestHomeCSV(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.stats.Days = []models.IGDailyStats{
		{Date: date("2026-11-01"), Views: ptr(200), Interactions: ptr(5), NewFollowers: ptr(2)},
		{Date: date("2026-11-02"), Followers: ptr(50), NewFollowers: ptr(-1)},
		{Date: date("2026-11-03")},
	}

	resp := env.get(t, "/account-stats.csv?start=2026-11-01&end=2026-11-03&unit=day")
	want := [][]string{
		{"Start", "End", "Followers", "Net followers", "Views", "Engagement", "Engagement rate"},
		{"2026-11-01", "2026-11-01", "51", "2", "200", "5", "2.50%"},
		{"2026-11-02", "2026-11-02", "50", "-1", "", "", ""},
		{"2026-11-03", "2026-11-03", "", "", "", "", ""},
	}
	if got := readCSV(t, resp); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q, want %q", got, want)
	}

	wantFile := `attachment; filename="account-stats-` + time.Now().Format(time.DateOnly) + `.csv"`
	if got := resp.header.Get("Content-Disposition"); got != wantFile {
		t.Errorf("Content-Disposition = %q, want %q", got, wantFile)
	}
}

func TestAnalysis(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.posts.Posts = []models.IGPost{
		{IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Caption: "Summer drop", PostedAt: date("2026-11-02"),
			Permalink: "https://www.instagram.com/p/m1/", Likes: ptr(1500)},
	}
	env.posts.PartnerNames = []string{"amy"}
	env.categories.Categories = []models.Category{{ID: 1, Name: "Athletes", Members: []string{"amy"}}}

	resp := env.get(t, "/analysis?start=2026-11-01&end=2026-11-05&kind=solo&username=amy")
	if resp.status != http.StatusOK {
		t.Fatalf("got %d, want 200", resp.status)
	}
	for _, want := range []string{"Summer drop", "1,500", "Athletes", "@amy"} {
		if !strings.Contains(resp.body, want) {
			t.Errorf("analysis page doesn't show %q", want)
		}
	}

	f := env.posts.Filter
	if !f.Start.Equal(date("2026-11-01")) || !f.End.Equal(date("2026-11-05")) ||
		!slices.Equal(f.Kinds, []string{"solo"}) || !slices.Equal(f.Usernames, []string{"amy"}) {
		t.Errorf("Range got %+v, want the query's filter", f)
	}
}

// The nav link from Home sends dates but no kinds
func TestAnalysisFromNav(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.posts.Posts = []models.IGPost{{IGMediaID: "m1", Caption: "Summer drop", PostedAt: date("2026-11-02")}}

	resp := env.get(t, "/analysis?start=2026-11-01&end=2026-11-05")
	if !strings.Contains(resp.body, "Summer drop") {
		t.Error("analysis page doesn't show the post")
	}
	if got := env.posts.Filter.Kinds; len(got) != 3 {
		t.Errorf("Kinds = %v, want every kind", got)
	}
}

func TestAnalysisCSV(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.posts.Posts = []models.IGPost{
		{IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Caption: "Ours, with amy", PostedAt: date("2026-11-02"),
			Permalink: "https://www.instagram.com/p/m1/", Likes: ptr(10), Views: ptr(100),
			Collabs: []models.IGPostCollab{{Username: "amy"}, {Username: "cat"}}},
		{IGMediaID: "m2", Username: "bob", PostedAt: date("2026-11-01"), Permalink: "https://www.instagram.com/reel/m2/",
			Likes: ptr(3), Collabs: []models.IGPostCollab{{Username: "bob"}}},
		{IGMediaID: "m3", IGUserID: "me", Username: "alppouch", PostedAt: date("2026-11-01"), Permalink: "p3"},
	}

	got := readCSV(t, env.get(t, "/analysis.csv"))
	want := [][]string{
		{"Date", "Posted by", "Kind", "Partners", "Views", "Likes", "Comments", "Saves", "Shares", "Reposts",
			"Engagement", "Engagement rate", "Link", "Caption"},
		{"2026-11-02", "alppouch", "Collab I started", "amy, cat", "100", "10", "", "", "", "", "10", "10.00%",
			"https://www.instagram.com/p/m1/", "Ours, with amy"},
		{"2026-11-01", "bob", "Collab I was invited to", "bob", "", "3", "", "", "", "", "3", "",
			"https://www.instagram.com/reel/m2/", ""},
		{"2026-11-01", "alppouch", "No collab", "", "", "", "", "", "", "", "0", "", "p3", ""},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestUsage(t *testing.T) {
	env := newTestEnv(t)
	iPhone := "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile Safari/604.1"
	env.pageViews.Views = []models.PageView{
		{VisitorID: "abcd1234", Email: "alp@alppouch.com", UserAgent: iPhone, Path: "/", CreatedAt: time.Now()},
		{VisitorID: "abcd1234", Email: "alp@alppouch.com", UserAgent: iPhone, Path: "/analysis.csv", CreatedAt: time.Now()},
	}

	env.loginAs(t, mocks.BobEmail)
	if resp := env.get(t, "/usage"); resp.status != http.StatusNotFound {
		t.Errorf("a client got %d, want 404", resp.status)
	}

	env.login(t)
	resp := env.get(t, "/usage")
	if resp.status != http.StatusOK {
		t.Fatalf("an admin got %d, want 200", resp.status)
	}
	for _, want := range []string{"iPhone · Safari", "#abcd", "alp@alppouch.com", "Home", "Analysis CSV"} {
		if !strings.Contains(resp.body, want) {
			t.Errorf("page doesn't show %q", want)
		}
	}

	resp = env.get(t, "/usage?start=2026-01-01&end=2026-01-31")
	if !strings.Contains(resp.body, `value="2026-01-01"`) || !strings.Contains(resp.body, "No visits yet.") {
		t.Error("a range with no visits should keep its dates and show no visitors")
	}
}

func TestUsageError(t *testing.T) {
	env := newTestEnv(t)
	env.pageViews.Err = errBoom
	env.login(t)

	if resp := env.get(t, "/usage"); resp.status != http.StatusInternalServerError {
		t.Errorf("got %d, want 500", resp.status)
	}
}

func TestSyncPage(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	resp := env.get(t, "/sync")
	if resp.status != http.StatusOK || !strings.Contains(resp.body, "Start a sync") {
		t.Errorf("got %d, want the form", resp.status)
	}
}

func TestSyncRunsTable(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	finished := time.Now().Add(-50 * time.Minute)
	env.sync.runs = []models.SyncRun{
		{ID: 2, Kind: models.SyncRunPosts, LookbackDays: 7, StartedAt: time.Now().Add(-time.Minute), Progress: "page 2"},
		{ID: 1, Kind: models.SyncRunStats, LookbackDays: 3, Custom: true, StartedAt: time.Now().Add(-time.Hour),
			FinishedAt: &finished, Error: "meta: invalid access token"},
	}
	env.sync.waits = map[int64]igsync.RunState{2: {RetryAt: time.Now().Add(30 * time.Minute), Reason: "meta: rate limited"}}

	resp := env.get(t, "/sync/runs")
	if resp.status != http.StatusOK {
		t.Fatalf("got %d, want 200", resp.status)
	}
	for _, want := range []string{"No successful sync yet.", "page 2", "trying again in", "meta: rate limited",
		"Daily stats, 3 days", "failed: meta: invalid access token"} {
		if !strings.Contains(resp.body, want) {
			t.Errorf("runs table doesn't show %q", want)
		}
	}
}

func TestSyncPost(t *testing.T) {
	tests := []struct {
		name        string
		sync, days  string
		wantStatus  int
		wantFlash   string
		wantStarted []startCall
	}{
		{"starts a sync", igsync.SyncCollabs, "14", http.StatusSeeOther, "Sync started.", []startCall{{1, igsync.SyncCollabs, 14}}},
		{"one day", igsync.SyncStats, "1", http.StatusSeeOther, "Sync started.", []startCall{{1, igsync.SyncStats, 1}}},
		{"zero days", igsync.SyncOwn, "0", http.StatusSeeOther, "Pick between 1 and 720 days.", nil},
		{"too many days", igsync.SyncOwn, "721", http.StatusSeeOther, "Pick between 1 and 720 days.", nil},
		{"not a number", igsync.SyncOwn, "lots", http.StatusSeeOther, "Pick between 1 and 720 days.", nil},
		{"unknown sync", "everything", "7", http.StatusBadRequest, "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			env.login(t)

			resp := env.post(t, "/sync", url.Values{"sync": {tt.sync}, "days": {tt.days}})
			if resp.status != tt.wantStatus {
				t.Fatalf("got %d, want %d", resp.status, tt.wantStatus)
			}
			if tt.wantFlash != "" {
				wantRedirect(t, resp, "/sync")
				env.wantFlash(t, "/sync", tt.wantFlash)
			}
			if !slices.Equal(env.sync.started, tt.wantStarted) {
				t.Errorf("started %v, want %v", env.sync.started, tt.wantStarted)
			}
		})
	}
}

func TestSyncPostTemporalDown(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.sync.err = errBoom

	resp := env.post(t, "/sync", url.Values{"sync": {igsync.SyncOwn}, "days": {"7"}})
	if resp.status != http.StatusInternalServerError {
		t.Errorf("got %d, want 500", resp.status)
	}
}

func TestDocs(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	for _, path := range []string{"/docs", "/docs/sync", "/docs/views", "/docs/formulas"} {
		if resp := env.get(t, path); resp.status != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, resp.status)
		}
	}
}

func TestSettings(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.categories.Categories = []models.Category{
		{ID: 1, Name: "Athletes", Members: []string{"amy"}},
		{ID: 2, Name: "Brands"},
	}

	resp := env.get(t, "/settings")
	for _, want := range []string{"@alppouch", "Athletes", "@amy", "No partners yet."} {
		if !strings.Contains(resp.body, want) {
			t.Errorf("settings doesn't show %q", want)
		}
	}
}

func TestSettingsNoAccount(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.accounts.Accounts = nil

	resp := env.get(t, "/settings")
	if !strings.Contains(resp.body, `href="/auth/facebook"`) {
		t.Error("settings should offer to connect Instagram")
	}
}

func TestFlashShowsOnce(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	env.post(t, "/categories", url.Values{"name": {" "}})
	env.wantFlash(t, "/settings", "Give the category a name.")
	if strings.Contains(env.get(t, "/settings").body, "Give the category a name.") {
		t.Error("the flash showed twice")
	}
}

func TestCategoryCreate(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	wantRedirect(t, env.post(t, "/categories", url.Values{"name": {"  Athletes "}}), "/settings")
	if got := env.categories.Categories; len(got) != 1 || got[0].Name != "Athletes" {
		t.Fatalf("got %+v, want Athletes, trimmed", got)
	}

	wantRedirect(t, env.post(t, "/categories", url.Values{"name": {"Athletes"}}), "/settings")
	env.wantFlash(t, "/settings", "already a category called Athletes.")

	wantRedirect(t, env.post(t, "/categories", url.Values{"name": {""}}), "/settings")
	env.wantFlash(t, "/settings", "Give the category a name.")

	if len(env.categories.Categories) != 1 {
		t.Errorf("got %+v, want just Athletes", env.categories.Categories)
	}
}

func TestCategoryRename(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.categories.Categories = []models.Category{{ID: 1, Name: "Athletes"}, {ID: 2, Name: "Brands"}}

	wantRedirect(t, env.post(t, "/categories/2/rename", url.Values{"name": {" Shops "}}), "/settings")
	if got := env.categories.Categories[1].Name; got != "Shops" {
		t.Errorf("renamed to %q, want Shops", got)
	}

	env.post(t, "/categories/2/rename", url.Values{"name": {"Athletes"}})
	env.wantFlash(t, "/settings", "already a category called Athletes.")

	env.post(t, "/categories/2/rename", url.Values{"name": {" "}})
	env.wantFlash(t, "/settings", "A category needs a name.")

	if got := env.categories.Categories[1].Name; got != "Shops" {
		t.Errorf("name is %q, want it still Shops", got)
	}
}

func TestCategoryBadID(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	for _, action := range []string{"rename", "delete", "members", "members/remove"} {
		for _, id := range []string{"abc", "0", "-1"} {
			path := "/categories/" + id + "/" + action
			if resp := env.post(t, path, url.Values{"name": {"x"}, "username": {"x"}}); resp.status != http.StatusNotFound {
				t.Errorf("%s = %d, want 404", path, resp.status)
			}
		}
	}
}

func TestCategoryDelete(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.categories.Categories = []models.Category{{ID: 1, Name: "Athletes"}, {ID: 2, Name: "Brands"}}

	wantRedirect(t, env.post(t, "/categories/1/delete", nil), "/settings")
	if got := env.categories.Categories; len(got) != 1 || got[0].Name != "Brands" {
		t.Errorf("got %+v, want just Brands", got)
	}
}

func TestCategoryMembers(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.categories.Categories = []models.Category{{ID: 1, Name: "Athletes"}}
	env.posts.PartnerNames = []string{"amy", "bob"}

	// Typed with an @ and spaces
	wantRedirect(t, env.post(t, "/categories/1/members", url.Values{"username": {" @amy "}}), "/settings")
	wantRedirect(t, env.post(t, "/categories/1/members", url.Values{"username": {"bob"}}), "/settings")
	wantRedirect(t, env.post(t, "/categories/1/members", url.Values{"username": {" "}}), "/settings")

	// Never collabed with: probably a typo
	env.post(t, "/categories/1/members", url.Values{"username": {"zed"}})
	env.wantFlash(t, "/settings", "No collab partner @zed.")

	if got := env.categories.Categories[0].Members; !slices.Equal(got, []string{"amy", "bob"}) {
		t.Fatalf("members = %v, want amy and bob", got)
	}

	wantRedirect(t, env.post(t, "/categories/1/members/remove", url.Values{"username": {"amy"}}), "/settings")
	if got := env.categories.Categories[0].Members; !slices.Equal(got, []string{"bob"}) {
		t.Errorf("members = %v, want just bob", got)
	}
}

func TestCategoryPostErrors(t *testing.T) {
	tests := []struct {
		path string
		form url.Values
	}{
		{"/categories", url.Values{"name": {"Athletes"}}},
		{"/categories/1/rename", url.Values{"name": {"Shops"}}},
		{"/categories/1/delete", nil},
		{"/categories/1/members", url.Values{"username": {"amy"}}},
		{"/categories/1/members/remove", url.Values{"username": {"amy"}}},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			env := newTestEnv(t)
			env.login(t)
			env.posts.PartnerNames = []string{"amy"}
			env.categories.Err = errBoom

			if resp := env.post(t, tt.path, tt.form); resp.status != http.StatusInternalServerError {
				t.Errorf("got %d, want 500", resp.status)
			}
		})
	}
}

// startFacebookLogin follows GET /auth/facebook and returns the state it sent.
func startFacebookLogin(t *testing.T, env *testEnv) string {
	t.Helper()
	resp := env.get(t, "/auth/facebook")
	state, ok := strings.CutPrefix(resp.location, "https://facebook.test/dialog?state=")
	if resp.status != http.StatusSeeOther || !ok || state == "" {
		t.Fatalf("got %d to %q, want a redirect to Facebook with a state", resp.status, resp.location)
	}
	return state
}

func TestFacebookConnect(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.accounts.Accounts = nil
	env.meta.pages = []meta.Page{
		page("p1", "page-token-1", "ig2", "alpshop"),
		page("p2", "page-token-2", "", ""),                        // no Instagram linked
		page("p3", "page-token-3", mocks.TakenIGUserID, "theirs"), // another company's
	}

	state := startFacebookLogin(t, env)
	resp := env.get(t, "/auth/facebook/callback?code=good-code&state="+state)
	wantRedirect(t, resp, "/settings")

	want := []models.Account{{ID: 1, IGUserID: "ig2", Username: "alpshop", AccessToken: "page-token-1"}}
	if !slices.Equal(env.accounts.Accounts, want) {
		t.Errorf("accounts = %+v, want %+v", env.accounts.Accounts, want)
	}

	// The state only works once
	resp = env.get(t, "/auth/facebook/callback?code=good-code&state="+state)
	if resp.status != http.StatusBadRequest {
		t.Errorf("reused state: got %d, want 400", resp.status)
	}
}

func TestFacebookCallbackState(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	// No login started
	if resp := env.get(t, "/auth/facebook/callback?code=good-code&state=forged"); resp.status != http.StatusBadRequest {
		t.Errorf("no state in session: got %d, want 400", resp.status)
	}

	startFacebookLogin(t, env)
	if resp := env.get(t, "/auth/facebook/callback?code=good-code&state=forged"); resp.status != http.StatusBadRequest {
		t.Errorf("wrong state: got %d, want 400", resp.status)
	}
	if len(env.accounts.Accounts) != 1 {
		t.Errorf("accounts changed: %+v", env.accounts.Accounts)
	}
}

func TestFacebookCallbackOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		pages      []meta.Page
		metaErr    error
		wantStatus int
		wantFlash  string
	}{
		{"cancelled", "error=access_denied", nil, nil, http.StatusSeeOther, "Instagram wasn"},
		{"no instagram on any page", "code=good-code", []meta.Page{page("p1", "t", "", "")}, nil,
			http.StatusSeeOther, "None of the Pages you picked"},
		{"only another company's", "code=good-code", []meta.Page{page("p1", "t", mocks.TakenIGUserID, "x")}, nil,
			http.StatusSeeOther, "None of the Pages you picked"},
		{"bad code", "code=bad-code", nil, nil, http.StatusInternalServerError, ""},
		{"meta down", "code=good-code", nil, errBoom, http.StatusInternalServerError, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			env.login(t)
			env.meta.pages, env.meta.err = tt.pages, tt.metaErr

			state := startFacebookLogin(t, env)
			resp := env.get(t, "/auth/facebook/callback?"+tt.query+"&state="+state)
			if resp.status != tt.wantStatus {
				t.Fatalf("got %d, want %d", resp.status, tt.wantStatus)
			}
			if tt.wantFlash != "" {
				wantRedirect(t, resp, "/settings")
				env.wantFlash(t, "/settings", tt.wantFlash)
			}
		})
	}
}

func TestFacebookCallbackSaveError(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)
	env.meta.pages = []meta.Page{page("p1", "t", "ig2", "alpshop")}

	state := startFacebookLogin(t, env)
	env.accounts.Err = errBoom
	if resp := env.get(t, "/auth/facebook/callback?code=good-code&state="+state); resp.status != http.StatusInternalServerError {
		t.Errorf("got %d, want 500", resp.status)
	}
}
