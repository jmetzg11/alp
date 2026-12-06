package views

import (
	"slices"
	"testing"
	"time"

	"alp.jmetzg11/internal/models"
)

func TestSyncName(t *testing.T) {
	tests := []struct {
		run  models.SyncRun
		want string
	}{
		{models.SyncRun{Kind: models.SyncRunPosts, LookbackDays: 7}, "Own, 7 days"},
		{models.SyncRun{Kind: models.SyncRunPosts, Collabs: true, LookbackDays: 1}, "Collabs, 1 day"},
		{models.SyncRun{Kind: models.SyncRunViews, LookbackDays: 30}, "Partner views, 30 days"},
		{models.SyncRun{Kind: models.SyncRunStats, LookbackDays: 3}, "Daily stats, 3 days"},
		{models.SyncRun{Kind: models.SyncRunPhotos, LookbackDays: 730}, "Own photos, 730 days"},
		{models.SyncRun{Kind: models.SyncRunPhotos, Collabs: true, LookbackDays: 730}, "Collab photos, 730 days"},
	}

	for _, tt := range tests {
		if got := syncName(tt.run); got != tt.want {
			t.Errorf("syncName(%+v) = %q, want %q", tt.run, got, tt.want)
		}
	}
}

func TestRunColumns(t *testing.T) {
	if startedBy(models.SyncRun{Custom: true}) != "Custom" || startedBy(models.SyncRun{}) != "Schedule" {
		t.Error("startedBy mixed up Custom and Schedule")
	}
	if progress(models.SyncRun{}) != "starting" || progress(models.SyncRun{Progress: "page 3"}) != "page 3" {
		t.Error("progress should say starting until there's progress")
	}
	if postCount(models.SyncRun{Kind: models.SyncRunStats}, 5) != "–" || postCount(models.SyncRun{Kind: models.SyncRunPosts}, 5) != "5" {
		t.Error("stats runs have no post counts")
	}
	if usage(nil) != "–" || usage(ptr(42)) != "42%" {
		t.Errorf("usage = %q, %q", usage(nil), usage(ptr(42)))
	}
}

func TestRunTime(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{45 * time.Second, "45s"},
		{12*time.Minute + 30*time.Second, "12m"},
		{3*time.Hour + 5*time.Minute, "3h 5m"},
		{26 * time.Hour, "26h 0m"},
	}

	for _, tt := range tests {
		if got := runTime(tt.d); got != tt.want {
			t.Errorf("runTime(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestDuration(t *testing.T) {
	start := time.Now().Add(-2 * time.Hour)
	end := start.Add(90 * time.Second)
	if got := duration(models.SyncRun{StartedAt: start, FinishedAt: &end}); got != "1m" {
		t.Errorf("finished run = %q, want 1m", got)
	}
	if got := duration(models.SyncRun{StartedAt: start}); got != "2h 0m so far" {
		t.Errorf("running run = %q, want 2h 0m so far", got)
	}
}

func TestAgo(t *testing.T) {
	tests := []struct {
		since time.Duration
		want  string
	}{
		{10 * time.Second, "just now"},
		{5 * time.Minute, "5m ago"},
		{30 * time.Hour, "30h ago"},
		{72 * time.Hour, "3d ago"},
	}

	for _, tt := range tests {
		if got := ago(time.Now().Add(-tt.since)); got != tt.want {
			t.Errorf("ago(-%v) = %q, want %q", tt.since, got, tt.want)
		}
	}
}

func TestPickedText(t *testing.T) {
	if got := pickedText(0); got != "(none picked = everyone)" {
		t.Errorf("got %q", got)
	}
	if got := pickedText(3); got != "(3 picked)" {
		t.Errorf("got %q", got)
	}
}

func TestAllSelected(t *testing.T) {
	if !allSelected([]string{"amy", "bob"}, []string{"bob", "cat", "amy"}) {
		t.Error("every member picked should be selected")
	}
	if allSelected([]string{"amy", "bob"}, []string{"amy"}) {
		t.Error("a missing member should not be selected")
	}
}

func TestPartners(t *testing.T) {
	if got := partners(models.IGPost{}); got != "—" {
		t.Errorf("no collabs = %q, want a dash", got)
	}
	p := models.IGPost{Collabs: []models.IGPostCollab{{Username: "amy"}, {Username: "bob"}}}
	if got := partners(p); got != "@amy, @bob" {
		t.Errorf("got %q", got)
	}
}

func TestCategoryURL(t *testing.T) {
	if got := categoryURL(7, "members/remove"); got != "/categories/7/members/remove" {
		t.Errorf("got %q", got)
	}
}

func TestHomeCharts(t *testing.T) {
	d := func(s string) time.Time {
		t, _ := time.Parse(time.DateOnly, s)
		return t
	}
	n := 1234
	buckets := []models.Bucket{
		{Start: d("2026-11-02"), Followers: &n, DayTotals: models.DayTotals{Days: 7, FollowerDays: 7, NewFollowers: 5, Views: 200, Interactions: 10}},
		{Start: d("2026-11-09")}, // nothing synced yet
	}

	charts := homeCharts(buckets, models.Week)
	if len(charts) != 5 {
		t.Fatalf("got %d charts, want 5", len(charts))
	}
	for _, c := range charts {
		if !slices.Equal(c.Labels, []string{"Nov 2", "Nov 9"}) {
			t.Errorf("%s labels = %v", c.Title, c.Labels)
		}
		if c.Values[1] != nil {
			t.Errorf("%s shows %v for an empty week, want a gap", c.Title, *c.Values[1])
		}
	}

	want := map[string]float64{"Followers": 1234, "Net followers": 5, "Views": 200, "Engagement": 10, "Engagement rate": 5}
	for _, c := range charts {
		if c.Values[0] == nil || *c.Values[0] != want[c.Title] {
			t.Errorf("%s = %v, want %v", c.Title, c.Values[0], want[c.Title])
		}
	}

	wantTotals := []string{"1,234", "5", "200", "10", "5.0%"}
	for i, c := range charts {
		if c.Total != wantTotals[i] {
			t.Errorf("%s total = %q, want %q", c.Title, c.Total, wantTotals[i])
		}
	}
	if charts[1].Sign != 1 {
		t.Errorf("net followers sign = %d, want 1", charts[1].Sign)
	}

	if got := bucketLabel(buckets[0], models.Month); got != "Nov" {
		t.Errorf("month label = %q, want Nov", got)
	}
}

func TestHomeChartsTotals(t *testing.T) {
	lost := homeCharts([]models.Bucket{{DayTotals: models.DayTotals{FollowerDays: 1, NewFollowers: -1234}}}, models.Day)
	if net := lost[1]; net.Total != "1,234" || net.Sign != -1 {
		t.Errorf("net followers = %d %q, want -1 \"1,234\"", net.Sign, net.Total)
	}

	empty := homeCharts([]models.Bucket{{}}, models.Day)
	for _, c := range empty {
		if c.Total != "—" || c.Sign != 0 {
			t.Errorf("%s with no data = %d %q, want 0 \"—\"", c.Title, c.Sign, c.Total)
		}
	}
}

func TestDevice(t *testing.T) {
	tests := []struct{ ua, want string }{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Mac · Chrome"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "Mac · Safari"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0 Mobile/15E148 Safari/604.1", "iPhone · Chrome"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", "Windows · Edge"},
		{"Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", "Android · Chrome"},
		{"curl/8.5.0", "Unknown · other"},
	}

	for _, tt := range tests {
		if got := device(tt.ua); got != tt.want {
			t.Errorf("device(%q) = %q, want %q", tt.ua, got, tt.want)
		}
	}
}

func TestUsageLabels(t *testing.T) {
	if pageName("/") != "Home" || pageName("/analysis.csv") != "Analysis CSV" || pageName("/docs/sync") != "/docs/sync" {
		t.Error("pageName should name nav pages and fall back to the path")
	}
	if shortID("abcdef") != "#abcd" || shortID("ab") != "#ab" {
		t.Error("shortID should keep up to 4 characters")
	}
}
