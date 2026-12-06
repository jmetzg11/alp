package models

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

func TestVisitors(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	at := func(s string) time.Time {
		t, _ := time.Parse(time.RFC3339, s)
		return t
	}
	views := []PageView{
		{VisitorID: "mac", Email: "alp@alppouch.com", UserAgent: "Mac", CreatedAt: at("2026-11-01T15:00:00Z")},
		{VisitorID: "mac", Email: "alp@alppouch.com", UserAgent: "Mac", CreatedAt: at("2026-11-02T03:00:00Z")}, // Nov 1 in EST
		{VisitorID: "mac", Email: "ellina@alppouch.com", UserAgent: "Mac 2", CreatedAt: at("2026-11-03T15:00:00Z")},
		{VisitorID: "phone", Email: "alp@alppouch.com", UserAgent: "iPhone", CreatedAt: at("2026-11-04T15:00:00Z")},
	}

	got := Visitors(views, est)
	if len(got) != 2 || !slices.Equal([]string{got[0].ID, got[1].ID}, []string{"phone", "mac"}) {
		t.Fatalf("got %+v, want phone then mac", got)
	}

	mac := got[1]
	if len(mac.Views) != 3 || mac.Views[2].UserAgent != "Mac 2" || mac.Email != "ellina@alppouch.com" || mac.UserAgent != "Mac 2" ||
		!mac.FirstSeen.Equal(at("2026-11-01T15:00:00Z")) || !mac.LastSeen.Equal(at("2026-11-03T15:00:00Z")) {
		t.Errorf("mac = %+v", mac)
	}
	if len(mac.Daily) != 2 || mac.Daily["2026-11-01"] != 2 || mac.Daily["2026-11-03"] != 1 {
		t.Errorf("mac daily = %v, want 2 on Nov 1 and 1 on Nov 3", mac.Daily)
	}
}

func TestPageViews(t *testing.T) {
	db := newTestDB(t)
	m := &PageViewModel{DB: db}
	ctx := t.Context()

	userID := "11111111-1111-1111-1111-111111111111"
	_, err := db.Exec(ctx, `INSERT INTO auth.users (id, email) VALUES ($1, 'alp@alppouch.com')`, userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/analysis"} {
		if err := m.Insert(ctx, PageView{VisitorID: "mac", UserID: userID, UserAgent: "Mac", Path: path}); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now()
	got, err := m.Between(ctx, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "/" || got[1].Path != "/analysis" ||
		got[0].Email != "alp@alppouch.com" || got[0].UserID != userID {
		t.Errorf("got %+v", got)
	}

	got, err = m.Between(ctx, now.Add(time.Hour), now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %d views after now, want none", len(got))
	}
}

func TestParseUsageFilter(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	now := time.Date(2026, 12, 5, 23, 0, 0, 0, est)
	day := func(s string) time.Time {
		d, _ := time.ParseInLocation(time.DateOnly, s, est)
		return d
	}

	tests := []struct {
		name, query, wantStart, wantEnd string
	}{
		{"defaults to the last 30 days", "", "2026-11-06", "2026-12-05"},
		{"keeps a valid range", "start=2026-11-01&end=2026-11-03", "2026-11-01", "2026-11-03"},
		{"start after end is reset", "start=2026-11-09&end=2026-11-05", "2026-10-07", "2026-11-05"},
		{"bad dates fall back", "start=nope&end=nope", "2026-11-06", "2026-12-05"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, _ := url.ParseQuery(tt.query)
			f := ParseUsageFilter(query, now)
			if !f.Start.Equal(day(tt.wantStart)) || !f.End.Equal(day(tt.wantEnd)) {
				t.Errorf("got %s to %s, want %s to %s", f.Start, f.End, tt.wantStart, tt.wantEnd)
			}
		})
	}
}
