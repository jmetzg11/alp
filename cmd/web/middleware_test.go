package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"alp.jmetzg11/internal/models/mocks"
)

func TestCommonHeaders(t *testing.T) {
	env := newTestEnv(t)

	resp := env.get(t, "/ping")
	want := map[string]string{
		"Content-Security-Policy": csp,
		"Referrer-Policy":         "origin-when-cross-origin",
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "deny",
	}
	for k, v := range want {
		if got := resp.header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestRequireAuthentication(t *testing.T) {
	env := newTestEnv(t)

	gets := []string{"/", "/account-stats.csv", "/analysis", "/analysis.csv", "/sync", "/sync/runs",
		"/docs", "/docs/sync", "/docs/views", "/docs/formulas", "/settings", "/usage", "/auth/facebook", "/auth/facebook/callback"}
	for _, path := range gets {
		wantRedirect(t, env.get(t, path), "/login")
	}

	posts := []string{"/sync", "/categories", "/categories/1/rename", "/categories/1/delete",
		"/categories/1/members", "/categories/1/members/remove", "/logout"}
	for _, path := range posts {
		wantRedirect(t, env.post(t, path, url.Values{"name": {"x"}, "sync": {"own"}, "days": {"7"}}), "/login")
	}
	if len(env.categories.Categories) != 0 || len(env.sync.started) != 0 {
		t.Error("a logged out POST changed something")
	}

	env.login(t)
	resp := env.get(t, "/docs")
	if resp.status != http.StatusOK || resp.header.Get("Cache-Control") != "no-store" {
		t.Errorf("logged in: got %d with Cache-Control %q, want 200 no-store", resp.status, resp.header.Get("Cache-Control"))
	}
}

func TestPublicRoutes(t *testing.T) {
	env := newTestEnv(t)

	if resp := env.get(t, "/static/css/main.css"); resp.status != http.StatusOK {
		t.Errorf("static file = %d, want 200", resp.status)
	}

	env.login(t)
	if resp := env.get(t, "/no-such-page"); resp.status != http.StatusNotFound {
		t.Errorf("unknown page = %d, want 404", resp.status)
	}
}

func TestCrossOriginPost(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	post := func(site string) int {
		req, err := http.NewRequest(http.MethodPost, env.URL+"/categories", strings.NewReader("name=Athletes"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", site)
		return env.do(t, req).status
	}

	if got := post("cross-site"); got != http.StatusForbidden {
		t.Errorf("cross-site POST = %d, want 403", got)
	}
	if len(env.categories.Categories) != 0 {
		t.Fatal("a cross-site POST made a category")
	}

	if got := post("same-origin"); got != http.StatusSeeOther {
		t.Errorf("same-origin POST = %d, want 303", got)
	}
}

func TestTrackPageView(t *testing.T) {
	env := newTestEnv(t)
	env.loginAs(t, mocks.BobEmail)

	// Waits so the saves land in order
	env.get(t, "/docs")
	env.app.wg.Wait()
	env.get(t, "/docs/sync")
	env.post(t, "/categories", url.Values{"name": {"Athletes"}})
	req, err := http.NewRequest(http.MethodGet, env.URL+"/sync/runs", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	env.do(t, req)
	env.app.wg.Wait()

	views := env.pageViews.Views
	if len(views) != 2 || views[0].Path != "/docs" || views[1].Path != "/docs/sync" {
		t.Fatalf("got %+v, want /docs then /docs/sync", views)
	}
	if views[0].VisitorID == "" || views[0].VisitorID != views[1].VisitorID {
		t.Errorf("visitor IDs %q and %q, want the same cookie both times", views[0].VisitorID, views[1].VisitorID)
	}
	if views[0].UserID != mocks.BobID || views[0].UserAgent == "" {
		t.Errorf("got user %q, agent %q; want bob-id and Go's user agent", views[0].UserID, views[0].UserAgent)
	}

	// A second browser, with no cookies yet, is a new visitor
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	env.Client().Jar = jar
	env.loginAs(t, mocks.BobEmail)
	env.get(t, "/docs")
	env.app.wg.Wait()
	if views := env.pageViews.Views; len(views) != 3 || views[2].VisitorID == views[0].VisitorID {
		t.Errorf("got %+v, want a third view with a new visitor", views)
	}
}

func TestTrackPageViewSkipsAdmins(t *testing.T) {
	env := newTestEnv(t)
	env.login(t)

	env.get(t, "/docs")
	env.app.wg.Wait()
	if len(env.pageViews.Views) != 0 {
		t.Errorf("saved %d views for an admin, want none", len(env.pageViews.Views))
	}
}

func TestRecoverPanic(t *testing.T) {
	app := &application{logger: slog.New(slog.DiscardHandler)}
	panics := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("something broke")
	})

	rr := httptest.NewRecorder()
	app.recoverPanic(panics).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if rr.Code != http.StatusInternalServerError || rr.Header().Get("Connection") != "close" {
		t.Errorf("got %d with Connection %q, want 500 close", rr.Code, rr.Header().Get("Connection"))
	}
	if body, _ := io.ReadAll(rr.Body); strings.Contains(string(body), "something broke") {
		t.Error("the panic message shouldn't reach the browser")
	}
}
