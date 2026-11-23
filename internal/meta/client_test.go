package meta

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testSecret = "s3cr3t-app"
	testToken  = "page-token"
	// echo -n page-token | openssl dgst -sha256 -hmac s3cr3t-app
	testProof = "15c4f59e59d89e99f2c19b5192b3ef7ca49ab6f121d04b04027fce59a95ec305"
)

// newTestClient is a Client that calls h instead of Meta.
func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	c := New("app-id", testSecret, "config-id", "https://alp.example/auth/facebook/callback")
	c.baseURL = srv.URL
	return c
}

func TestGetSendsTokenAndProof(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("access_token") != testToken || q.Get("appsecret_proof") != testProof {
			t.Errorf("access_token %q, appsecret_proof %q", q.Get("access_token"), q.Get("appsecret_proof"))
		}
		w.Write([]byte(`{"id":"fb1"}`))
	})

	id, err := c.Me(testToken)
	if err != nil || id != "fb1" {
		t.Errorf("got %q, %v; want fb1", id, err)
	}
}

func TestGetErrors(t *testing.T) {
	tests := []struct {
		name        string
		code        string
		want        error // nil: an error that's neither sentinel
		wantMessage string
	}{
		{"invalid token", "190", ErrInvalidToken, ""},
		{"app rate limit", "4", ErrRateLimited, "(code 4)"},
		{"user rate limit", "17", ErrRateLimited, "(code 17)"},
		{"instagram rate limit", "80002", ErrRateLimited, "(code 80002)"},
		{"anything else", "100", nil, "Unsupported get request (code 100)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":{"message":"Unsupported get request","code":` + tt.code + `}}`))
			})

			_, err := c.Me(testToken)
			if err == nil {
				t.Fatal("want an error")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			if tt.want == nil && (errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrRateLimited)) {
				t.Errorf("got %v, want a plain error", err)
			}
			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Errorf("%q doesn't say %q", err, tt.wantMessage)
			}
		})
	}
}

func TestNetworkErrorHidesSecrets(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // nothing listening, so every call fails

	c := New("app-id", testSecret, "config-id", "https://alp.example/callback")
	c.baseURL = srv.URL

	_, err := c.ExchangeCode("the-code")
	if err == nil {
		t.Fatal("want an error")
	}
	_, err2 := c.Me(testToken)
	if err2 == nil {
		t.Fatal("want an error")
	}

	for _, e := range []error{err, err2} {
		for _, secret := range []string{testSecret, testToken, testProof} {
			if strings.Contains(e.Error(), secret) {
				t.Errorf("%q leaks %q", e, secret)
			}
		}
	}
}

func TestUsageHeaders(t *testing.T) {
	business := `{"123":[{"call_count":10,"total_cputime":40,"total_time":5,"estimated_time_to_regain_access":0}]}`
	app := `{"call_count":55,"total_cputime":1,"total_time":2}`

	tests := []struct {
		name     string
		business string
		app      string
		want     *int
	}{
		{"neither", "", "", nil},
		{"business only", business, "", ptr(40)},
		{"app only", "", app, ptr(55)},
		{"the higher of both", business, app, ptr(55)},
		{"unreadable", "nope", "nope", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if tt.business != "" {
					w.Header().Set("X-Business-Use-Case-Usage", tt.business)
				}
				if tt.app != "" {
					w.Header().Set("X-App-Usage", tt.app)
				}
				w.Write([]byte(`{"data":[]}`))
			})

			page, err := c.Media("ig1", testToken, "")
			if err != nil {
				t.Fatal(err)
			}
			if !intEqual(page.UsagePct, tt.want) {
				t.Errorf("UsagePct = %v, want %v", deref(page.UsagePct), deref(tt.want))
			}
		})
	}
}

func TestHigher(t *testing.T) {
	tests := []struct {
		a, b, want *int
	}{
		{nil, nil, nil},
		{ptr(1), nil, ptr(1)},
		{nil, ptr(2), ptr(2)},
		{ptr(3), ptr(2), ptr(3)},
		{ptr(3), ptr(4), ptr(4)},
	}

	for _, tt := range tests {
		if got := higher(tt.a, tt.b); !intEqual(got, tt.want) {
			t.Errorf("higher(%v, %v) = %v, want %v", deref(tt.a), deref(tt.b), deref(got), deref(tt.want))
		}
	}
}

func ptr(n int) *int { return &n }

func intEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func deref(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}
