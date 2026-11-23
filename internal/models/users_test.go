package models

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeSupabase answers like Supabase Auth's password sign in: "right" is the
// only password that works, and "broken" makes it fail.
func fakeSupabase(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/v1/token" || r.URL.Query().Get("grant_type") != "password" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if r.Header.Get("apikey") != "key" {
			t.Errorf("apikey = %q", r.Header.Get("apikey"))
		}

		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.UnmarshalRead(r.Body, &body); err != nil {
			t.Error(err)
		}

		switch body.Password {
		case "right":
			w.Write([]byte(`{"access_token":"x","user":{"id":"u1","email":"` + body.Email + `","app_metadata":{"role":"admin"}}}`))
		case "broken":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAuthenticate(t *testing.T) {
	m := NewUserModel(fakeSupabase(t).URL, "key")

	user, err := m.Authenticate("a@alp.com", "right")
	if err != nil {
		t.Fatal(err)
	}
	if want := (User{ID: "u1", Email: "a@alp.com", Role: "admin"}); user != want {
		t.Errorf("got %+v, want %+v", user, want)
	}

	_, err = m.Authenticate("a@alp.com", "wrong")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong password: got %v, want ErrInvalidCredentials", err)
	}

	_, err = m.Authenticate("a@alp.com", "broken")
	if err == nil || errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("server error: got %v, want a plain error", err)
	}
}
