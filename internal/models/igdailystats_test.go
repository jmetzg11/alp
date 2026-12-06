package models

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

func TestParseUnit(t *testing.T) {
	tests := []struct {
		in   string
		want Unit
	}{
		{"day", Day},
		{"week", Week},
		{"month", Month},
		{"", Week},
		{"year", Week},
	}

	for _, tt := range tests {
		if got := ParseUnit(tt.in); got != tt.want {
			t.Errorf("ParseUnit(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseHomeFilter(t *testing.T) {
	days := []IGDailyStats{{Date: date("2026-11-01")}, {Date: date("2026-11-10")}}
	today := time.Now().UTC().Truncate(24 * time.Hour)

	tests := []struct {
		name      string
		query     string
		days      []IGDailyStats
		wantStart time.Time
		wantEnd   time.Time
		wantUnit  Unit
	}{
		{"defaults to the last 30 days of data", "", days, date("2026-10-12"), date("2026-11-10"), Week},
		{"keeps a valid range", "start=2026-11-02&end=2026-11-05&unit=month", days, date("2026-11-02"), date("2026-11-05"), Month},
		{"end past the data is pulled back", "start=2026-11-02&end=2026-12-25", days, date("2026-11-02"), date("2026-11-10"), Week},
		{"start after end is reset", "start=2026-11-09&end=2026-11-05", days, date("2026-10-07"), date("2026-11-05"), Week},
		{"bad dates fall back", "start=nope&end=nope", days, date("2026-10-12"), date("2026-11-10"), Week},
		{"no data ends today", "", nil, today.AddDate(0, 0, -29), today, Week},
		{"a period wins over the dates", "period=ytd&start=2026-11-02&end=2026-11-05", nil,
			time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC), today, Week},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, _ := url.ParseQuery(tt.query)
			f := ParseHomeFilter(query, tt.days)
			if !f.Start.Equal(tt.wantStart) || !f.End.Equal(tt.wantEnd) || f.Unit != tt.wantUnit {
				t.Errorf("got %s to %s by %s, want %s to %s by %s",
					f.Start.Format(time.DateOnly), f.End.Format(time.DateOnly), f.Unit,
					tt.wantStart.Format(time.DateOnly), tt.wantEnd.Format(time.DateOnly), tt.wantUnit)
			}
		})
	}
}

// Periods on / run through the last day with data, which lags today. On the
// 1st of a month that day is still last month's.
func TestParseHomeFilterPeriods(t *testing.T) {
	days := []IGDailyStats{{Date: date("2026-10-20")}, {Date: date("2026-11-30")}}

	tests := []struct {
		query       string
		wantStart   string
		wantPeriods []string
	}{
		{"period=ytd", "2026-01-01", []string{"ytd"}},
		{"period=qtd", "2026-10-01", []string{"qtd"}},
		{"period=mtd", "2026-11-01", []string{"mtd"}},
		{"start=2026-11-01&end=2026-11-30", "2026-11-01", []string{"mtd"}}, // typed in, still highlighted
		{"start=2026-11-02&end=2026-11-30", "2026-11-02", nil},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			query, _ := url.ParseQuery(tt.query)
			f := ParseHomeFilter(query, days)
			if !f.Start.Equal(date(tt.wantStart)) || !f.End.Equal(date("2026-11-30")) {
				t.Errorf("got %s to %s, want %s to 2026-11-30", f.Start.Format(time.DateOnly), f.End.Format(time.DateOnly), tt.wantStart)
			}
			if !slices.Equal(f.ActivePeriods, tt.wantPeriods) {
				t.Errorf("ActivePeriods = %v, want %v", f.ActivePeriods, tt.wantPeriods)
			}
		})
	}
}

func TestBuckets(t *testing.T) {
	days := []IGDailyStats{
		{Date: date("2026-10-25"), Views: ptr(999)}, // before start, left out
		{Date: date("2026-11-01"), Views: ptr(100), Interactions: ptr(10), NewFollowers: ptr(2)},
		{Date: date("2026-11-03"), Views: ptr(50), Interactions: ptr(5)},
		{Date: date("2026-11-04"), NewFollowers: ptr(-1)},
		{Date: date("2026-11-09"), Views: ptr(10), Interactions: ptr(1)},
		{Date: date("2026-11-11"), Views: ptr(999)}, // after end, left out
	}

	type want struct {
		start, end string
		views      int
		days       int
		net        int
		netOK      bool
	}

	tests := []struct {
		name string
		unit Unit
		want []want
	}{
		// Nov 1, 2026 is a Sunday, so it's a week of its own
		{"week", Week, []want{
			{"2026-11-01", "2026-11-01", 100, 1, 2, true},
			{"2026-11-02", "2026-11-08", 50, 1, -1, true},
			{"2026-11-09", "2026-11-10", 10, 1, 0, false},
		}},
		{"month", Month, []want{
			{"2026-11-01", "2026-11-10", 160, 3, 1, true},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Buckets(days, date("2026-11-01"), date("2026-11-10"), tt.unit)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d buckets, want %d", len(got), len(tt.want))
			}
			for i, w := range tt.want {
				b := got[i]
				net, netOK := b.NetFollowers()
				if !b.Start.Equal(date(w.start)) || !b.End.Equal(date(w.end)) ||
					b.Views != w.views || b.Days != w.days || net != w.net || netOK != w.netOK {
					t.Errorf("bucket %d = %s to %s, views %d, days %d, net %d %v; want %+v",
						i, b.Start.Format(time.DateOnly), b.End.Format(time.DateOnly),
						b.Views, b.Days, net, netOK, w)
				}
			}
		})
	}
}

func TestBucketsFollowers(t *testing.T) {
	days := []IGDailyStats{
		{Date: date("2026-11-01"), NewFollowers: ptr(2)},
		{Date: date("2026-11-02"), NewFollowers: ptr(3)},
		{Date: date("2026-11-03"), Followers: ptr(100), NewFollowers: ptr(1)},
	}

	got := Buckets(days, date("2026-11-01"), date("2026-11-10"), Week)
	want := []*int{ptr(96), ptr(100), nil} // Nov 1, Nov 2-8 (ends on Nov 3's count), Nov 9-10
	for i, w := range want {
		f := got[i].Followers
		if (f == nil) != (w == nil) || (f != nil && *f != *w) {
			t.Errorf("bucket %d followers = %v, want %v", i, f, w)
		}
	}
}

func TestBucketsDay(t *testing.T) {
	got := Buckets(nil, date("2026-11-01"), date("2026-11-03"), Day)
	if len(got) != 3 {
		t.Fatalf("got %d buckets, want 3", len(got))
	}
	for i, b := range got {
		if !b.Start.Equal(b.End) {
			t.Errorf("bucket %d spans %s to %s, want one day", i, b.Start, b.End)
		}
	}
}

func TestBucketsMonthSplit(t *testing.T) {
	got := Buckets(nil, date("2026-10-30"), date("2026-11-02"), Month)
	if len(got) != 2 || !got[0].End.Equal(date("2026-10-31")) || !got[1].Start.Equal(date("2026-11-01")) {
		t.Errorf("got %+v, want Oct 30-31 and Nov 1-2", got)
	}
}

func TestDayTotalsEngagementRate(t *testing.T) {
	if _, ok := (DayTotals{}).EngagementRate(); ok {
		t.Error("no views should have no rate")
	}
	rate, ok := DayTotals{Views: 200, Interactions: 10}.EngagementRate()
	if !ok || rate != 0.05 {
		t.Errorf("got %v %v, want 0.05 true", rate, ok)
	}
}

func TestFollowersAt(t *testing.T) {
	// Only the newest day has a real count. Earlier days are worked out by
	// subtracting each later day's change
	days := []IGDailyStats{
		{Date: date("2026-11-01"), NewFollowers: ptr(2)},
		{Date: date("2026-11-02"), NewFollowers: ptr(3)},
		{Date: date("2026-11-03"), Followers: ptr(100), NewFollowers: ptr(5)},
	}

	tests := []struct {
		end  string
		want *int
	}{
		{"2026-11-03", ptr(100)},
		{"2026-11-02", ptr(95)},
		{"2026-11-01", ptr(92)},
		{"2026-10-31", nil},
		{"2026-12-01", ptr(100)},
	}

	for _, tt := range tests {
		if got := FollowersAt(days, date(tt.end)); !intEqual(got, tt.want) {
			t.Errorf("FollowersAt(%s) = %v, want %v", tt.end, deref(got), deref(tt.want))
		}
	}
}

func TestFollowersAtGap(t *testing.T) {
	// Nov 2's change is missing, so Nov 1 can't be worked out
	days := []IGDailyStats{
		{Date: date("2026-11-01"), NewFollowers: ptr(2)},
		{Date: date("2026-11-02")},
		{Date: date("2026-11-03"), Followers: ptr(100), NewFollowers: ptr(5)},
	}

	if got := FollowersAt(days, date("2026-11-02")); !intEqual(got, ptr(95)) {
		t.Errorf("Nov 2 = %v, want 95", deref(got))
	}
	if got := FollowersAt(days, date("2026-11-01")); got != nil {
		t.Errorf("Nov 1 = %v, want nil", *got)
	}
}

func TestDailyStatsSave(t *testing.T) {
	db := newTestDB(t)
	m := &IGDailyStatsModel{DB: db}
	ctx := t.Context()

	saves := []IGDailyStats{
		{Date: date("2026-11-01"), Followers: ptr(1000), Views: ptr(50)},
		// Same day again: missing values keep what's there
		{Date: date("2026-11-01"), NewFollowers: ptr(3), Views: ptr(60)},
		{Date: date("2026-10-31"), Views: ptr(10)},
	}
	for _, s := range saves {
		if err := m.Save(ctx, s); err != nil {
			t.Fatal(err)
		}
	}

	got, err := m.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d rows, want 2", len(got))
	}

	if !got[0].Date.Equal(date("2026-10-31")) {
		t.Errorf("first row is %s, want the oldest day", got[0].Date)
	}
	nov1 := got[1]
	if !intEqual(nov1.Followers, ptr(1000)) || !intEqual(nov1.NewFollowers, ptr(3)) ||
		!intEqual(nov1.Views, ptr(60)) || nov1.Interactions != nil {
		t.Errorf("Nov 1 = followers %v, new %v, views %v, interactions %v; want 1000, 3, 60, nil",
			deref(nov1.Followers), deref(nov1.NewFollowers), deref(nov1.Views), deref(nov1.Interactions))
	}
}

// deref prints a *int in test messages.
func deref(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}
