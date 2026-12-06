package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"alp.jmetzg11/internal/igsync"
	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/internal/models/mocks"
	"github.com/alexedwards/scs/v2"
)

var errBoom = errors.New("boom")

// The account every test starts with.
var testAccount = models.Account{ID: 1, IGUserID: "me", Username: "alppouch", AccessToken: "token"}

// fakeMeta stands in for Facebook Login. Only "good-code" exchanges.
type fakeMeta struct {
	pages []meta.Page
	err   error
}

func (f *fakeMeta) LoginURL(state string) string {
	return "https://facebook.test/dialog?state=" + state
}

func (f *fakeMeta) ExchangeCode(code string) (string, error) {
	if code != "good-code" {
		return "", errors.New("meta: bad code")
	}
	return "short", f.err
}

func (f *fakeMeta) LongLivedToken(token string) (string, error) { return "long", f.err }
func (f *fakeMeta) Me(token string) (string, error)             { return "fb1", f.err }
func (f *fakeMeta) Pages(token string) ([]meta.Page, error)     { return f.pages, f.err }

func page(id, token, igUserID, username string) meta.Page {
	p := meta.Page{ID: id, AccessToken: token}
	p.Instagram.ID, p.Instagram.Username = igUserID, username
	return p
}

type startCall struct {
	accountID int64
	sync      string
	days      int
}

// fakeSync stands in for Temporal, keeping the syncs it was asked to start.
type fakeSync struct {
	started []startCall
	runs    []models.SyncRun
	waits   map[int64]igsync.RunState
	err     error
}

func (f *fakeSync) Start(ctx context.Context, accountID int64, sync string, days int) error {
	if !slices.Contains([]string{igsync.SyncOwn, igsync.SyncCollabs, igsync.SyncViews, igsync.SyncStats}, sync) {
		return igsync.ErrUnknownSync
	}
	if f.err != nil {
		return f.err
	}
	f.started = append(f.started, startCall{accountID, sync, days})
	return nil
}

func (f *fakeSync) RecentRuns(ctx context.Context) ([]models.SyncRun, map[int64]igsync.RunState, error) {
	return f.runs, f.waits, f.err
}

// testEnv is the app behind a test server, with its mocks at hand so tests
// can set them up and check what handlers did.
type testEnv struct {
	*httptest.Server
	accounts   *mocks.AccountModel
	posts      *mocks.IGPostModel
	stats      *mocks.IGDailyStatsModel
	categories *mocks.CategoryModel
	syncRuns   *mocks.SyncRunModel
	pageViews  *mocks.PageViewModel
	meta       *fakeMeta
	sync       *fakeSync
	app        *application
}

func newTestEnv(t *testing.T) *testEnv {
	env := &testEnv{
		accounts:   &mocks.AccountModel{Accounts: []models.Account{testAccount}},
		posts:      &mocks.IGPostModel{},
		stats:      &mocks.IGDailyStatsModel{},
		categories: &mocks.CategoryModel{},
		syncRuns:   &mocks.SyncRunModel{},
		pageViews:  &mocks.PageViewModel{},
		meta:       &fakeMeta{},
		sync:       &fakeSync{},
	}

	// The in-memory store, so tests don't need the sessions table
	sessionManager := scs.New()
	sessionManager.Cookie.Secure = true

	env.app = &application{
		logger:         slog.New(slog.DiscardHandler),
		users:          &mocks.UserModel{},
		companies:      &mocks.CompanyModel{},
		accounts:       env.accounts,
		igPosts:        env.posts,
		igDailyStats:   env.stats,
		categories:     env.categories,
		syncRuns:       env.syncRuns,
		pageViews:      env.pageViews,
		temporal:       env.sync,
		meta:           env.meta,
		sessionManager: sessionManager,
	}

	// TLS, because the session cookie is Secure like in production
	env.Server = httptest.NewTLSServer(env.app.routes())
	t.Cleanup(env.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	env.Client().Jar = jar
	// Return redirects instead of following them, so tests can check them
	env.Client().CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return env
}

type response struct {
	status   int
	header   http.Header
	body     string
	location string // where a redirect goes
}

func (env *testEnv) do(t *testing.T, req *http.Request) response {
	t.Helper()
	resp, err := env.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{resp.StatusCode, resp.Header, string(body), resp.Header.Get("Location")}
}

func (env *testEnv) get(t *testing.T, path string) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, env.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return env.do(t, req)
}

func (env *testEnv) post(t *testing.T, path string, form url.Values) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, env.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return env.do(t, req)
}

// login logs in as Alice, an admin.
func (env *testEnv) login(t *testing.T) {
	t.Helper()
	env.loginAs(t, mocks.AliceEmail)
}

func (env *testEnv) loginAs(t *testing.T, email string) {
	t.Helper()
	resp := env.post(t, "/login", url.Values{"email": {email}, "password": {mocks.Password}})
	if resp.status != http.StatusSeeOther || resp.location != "/" {
		t.Fatalf("login: got %d to %q, want 303 to /", resp.status, resp.location)
	}
}

// wantRedirect fails unless resp is a 303 to location.
func wantRedirect(t *testing.T, resp response, location string) {
	t.Helper()
	if resp.status != http.StatusSeeOther || resp.location != location {
		t.Errorf("got %d to %q, want 303 to %q", resp.status, resp.location, location)
	}
}

// wantFlash fails unless the page at path shows msg.
func (env *testEnv) wantFlash(t *testing.T, path, msg string) {
	t.Helper()
	if body := env.get(t, path).body; !strings.Contains(body, msg) {
		t.Errorf("%s doesn't show %q", path, msg)
	}
}
