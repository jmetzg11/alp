package meta

import (
	"net/http"
	"net/url"
	"testing"
)

func TestLoginURL(t *testing.T) {
	c := New("app-id", testSecret, "config-id", "https://alp.example/auth/facebook/callback")

	u, err := url.Parse(c.LoginURL("random-state"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "www.facebook.com" || u.Path != "/"+version+"/dialog/oauth" {
		t.Errorf("got %s, want the Facebook login dialog", u)
	}

	want := map[string]string{
		"client_id":     "app-id",
		"redirect_uri":  "https://alp.example/auth/facebook/callback",
		"config_id":     "config-id",
		"response_type": "code",
		"state":         "random-state",
	}
	for k, v := range want {
		if got := u.Query().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if u.Query().Has("client_secret") {
		t.Error("the login URL must never have the app secret")
	}
}

// TestConnectFlow walks the calls facebookCallback makes, checking what each
// one sends.
func TestConnectFlow(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/oauth/access_token" && q.Get("code") == "the-code":
			if q.Get("client_id") != "app-id" || q.Get("client_secret") != testSecret ||
				q.Get("redirect_uri") != "https://alp.example/auth/facebook/callback" {
				t.Errorf("exchange code: %v", q)
			}
			w.Write([]byte(`{"access_token":"short"}`))
		case r.URL.Path == "/oauth/access_token" && q.Get("grant_type") == "fb_exchange_token":
			if q.Get("fb_exchange_token") != "short" || q.Get("client_secret") != testSecret {
				t.Errorf("long-lived token: %v", q)
			}
			w.Write([]byte(`{"access_token":"long"}`))
		case r.URL.Path == "/me" && q.Get("access_token") == "long":
			w.Write([]byte(`{"id":"fb1"}`))
		case r.URL.Path == "/me/accounts" && q.Get("access_token") == "long":
			w.Write([]byte(`{"data":[
				{"id":"p1","name":"Alp","access_token":"page-token-1","instagram_business_account":{"id":"ig1","username":"alppouch"}},
				{"id":"p2","name":"No IG","access_token":"page-token-2"}
			]}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	short, err := c.ExchangeCode("the-code")
	if err != nil || short != "short" {
		t.Fatalf("ExchangeCode = %q, %v", short, err)
	}
	long, err := c.LongLivedToken(short)
	if err != nil || long != "long" {
		t.Fatalf("LongLivedToken = %q, %v", long, err)
	}
	id, err := c.Me(long)
	if err != nil || id != "fb1" {
		t.Fatalf("Me = %q, %v", id, err)
	}

	pages, err := c.Pages(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if p := pages[0]; p.ID != "p1" || p.AccessToken != "page-token-1" || p.Instagram.ID != "ig1" || p.Instagram.Username != "alppouch" {
		t.Errorf("page 1 = %+v", p)
	}
	if pages[1].Instagram.ID != "" {
		t.Errorf("page 2 has Instagram %+v, want none", pages[1].Instagram)
	}
}
