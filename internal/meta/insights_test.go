package meta

import (
	"net/http"
	"testing"
	"time"
)

func TestYesterday(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		// 7am UTC is still 11pm the day before in Los Angeles
		{"late evening Pacific", time.Date(2026, 11, 22, 7, 0, 0, 0, time.UTC), time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)},
		{"after midnight Pacific", time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)},
		{"first of the month", time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Yesterday(tt.now); !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPacificTimeDST(t *testing.T) {
	// Daylight saving ends on Nov 1, 2026, so that day is 25 hours long
	nov1 := pacificTime(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), 0)
	nov2 := pacificTime(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), 0)
	if nov1 != "1793516400" || nov2 != "1793606400" {
		t.Errorf("got %s and %s, want 1793516400 (7am UTC) and 1793606400 (8am UTC)", nov1, nov2)
	}
}

func TestFollowersCount(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ig1" || r.URL.Query().Get("fields") != "followers_count" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.Write([]byte(`{"followers_count":1234,"id":"ig1"}`))
	})

	n, err := c.FollowersCount("ig1", testToken)
	if err != nil || n != 1234 {
		t.Errorf("got %d, %v; want 1234", n, err)
	}
}

func TestNewFollowers(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	body := `{"data":[{"name":"follows_and_unfollows","total_value":{"breakdowns":[{"dimension_keys":["follow_type"],"results":[
		{"dimension_values":["FOLLOWER"],"value":10},
		{"dimension_values":["NON_FOLLOWER"],"value":4}]}]}}]}`

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/ig1/insights" || q.Get("metric") != "follows_and_unfollows" ||
			q.Get("breakdown") != "follow_type" || q.Get("metric_type") != "total_value" {
			t.Errorf("unexpected request %s", r.URL)
		}
		// 1am to 1am Pacific
		if q.Get("since") != pacificTime(day, 1) || q.Get("until") != pacificTime(day.AddDate(0, 0, 1), 1) {
			t.Errorf("since %s until %s", q.Get("since"), q.Get("until"))
		}
		w.Write([]byte(body))
	})

	n, err := c.NewFollowers("ig1", testToken, day)
	if err != nil || !intEqual(n, ptr(6)) {
		t.Errorf("got %v, %v; want 6", deref(n), err)
	}

	body = `{"data":[]}`
	n, err = c.NewFollowers("ig1", testToken, day)
	if err != nil || n != nil {
		t.Errorf("nothing yet: got %v, %v; want nil", deref(n), err)
	}
}

func TestDayTotals(t *testing.T) {
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	body := `{"data":[
		{"name":"views","total_value":{"value":100}},
		{"name":"total_interactions","total_value":{"value":7}}
	]}`

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("metric") != "views,total_interactions" || q.Get("metric_type") != "total_value" {
			t.Errorf("unexpected request %s", r.URL)
		}
		if q.Get("since") != pacificTime(day, 1) || q.Get("until") != pacificTime(day.AddDate(0, 0, 1), 1) {
			t.Errorf("since %s until %s", q.Get("since"), q.Get("until"))
		}
		w.Write([]byte(body))
	})

	views, interactions, err := c.DayTotals("ig1", testToken, day)
	if err != nil || !intEqual(views, ptr(100)) || !intEqual(interactions, ptr(7)) {
		t.Errorf("got %v %v, %v; want 100 7", deref(views), deref(interactions), err)
	}

	body = `{"data":[]}`
	views, interactions, err = c.DayTotals("ig1", testToken, day)
	if err != nil || views != nil || interactions != nil {
		t.Errorf("nothing yet: got %v %v, %v; want nil nil", deref(views), deref(interactions), err)
	}
}

func TestMediaInsights(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/m1/insights" || r.URL.Query().Get("metric") != "views,saved" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.Write([]byte(`{"data":[
			{"name":"views","values":[{"value":50}]},
			{"name":"saved","values":[]}
		]}`))
	})

	views, saves, err := c.MediaInsights("m1", testToken)
	if err != nil || !intEqual(views, ptr(50)) || saves != nil {
		t.Errorf("got %v %v, %v; want 50 nil", deref(views), deref(saves), err)
	}
}
