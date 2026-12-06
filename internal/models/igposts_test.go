package models

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

var allKinds = []string{string(KindSolo), string(KindStarted), string(KindInvited)}

func TestEngagement(t *testing.T) {
	p := IGPost{Likes: ptr(10), Comments: ptr(2), Saves: ptr(3), Shares: ptr(4), Reposts: ptr(1), Views: ptr(200)}
	if got := p.Engagement(); got != 20 {
		t.Errorf("Engagement = %d, want 20", got)
	}
	if got := (IGPost{Likes: ptr(5)}).Engagement(); got != 5 {
		t.Errorf("Engagement with missing counts = %d, want 5", got)
	}

	rate, ok := p.EngagementRate()
	if !ok || rate != 0.1 {
		t.Errorf("EngagementRate = %v %v, want 0.1 true", rate, ok)
	}
	if _, ok := (IGPost{Likes: ptr(5)}).EngagementRate(); ok {
		t.Error("no views should have no rate")
	}
	if _, ok := (IGPost{Likes: ptr(5), Views: ptr(0)}).EngagementRate(); ok {
		t.Error("zero views should have no rate")
	}
}

func TestKind(t *testing.T) {
	tests := []struct {
		name string
		post IGPost
		want PostKind
	}{
		{"solo", IGPost{IGUserID: "me"}, KindSolo},
		{"started", IGPost{IGUserID: "me", Collabs: []IGPostCollab{{Username: "amy"}}}, KindStarted},
		{"invited", IGPost{Collabs: []IGPostCollab{{Username: "bob"}}}, KindInvited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.post.Kind("me"); got != tt.want {
				t.Errorf("Kind = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSum(t *testing.T) {
	posts := []IGPost{
		{Likes: ptr(10), Views: ptr(100)},
		{Likes: ptr(5), Comments: ptr(1)}, // no views: counts in the totals, not the rate
		{Likes: ptr(1), Views: ptr(0)},
	}

	got := Sum(posts)
	if got.Posts != 3 || got.Likes != 16 || got.Comments != 1 || got.Views != 100 || got.Engagement != 17 {
		t.Errorf("Sum = %+v", got)
	}

	rate, ok := got.EngagementRate()
	if !ok || rate != 0.1 {
		t.Errorf("EngagementRate = %v %v, want 0.1 true", rate, ok)
	}

	if _, ok := Sum(nil).EngagementRate(); ok {
		t.Error("no posts should have no rate")
	}
}

func TestParseAnalysisFilter(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)

	tests := []struct {
		name          string
		query         string
		wantStart     time.Time
		wantEnd       time.Time
		wantKinds     []string
		wantUsernames []string
	}{
		{"first visit is the last 30 days, every kind", "", today.AddDate(0, 0, -30), today, allKinds, nil},
		{"submitted form keeps its boxes", "start=2026-11-01&end=2026-11-05&kind=solo&username=amy&username=bob",
			date("2026-11-01"), date("2026-11-05"), []string{"solo"}, []string{"amy", "bob"}},
		{"no kinds means every kind", "start=2026-11-01&end=2026-11-05", date("2026-11-01"), date("2026-11-05"), allKinds, nil},
		{"bad dates fall back", "start=nope&end=nope", today.AddDate(0, 0, -30), today, allKinds, nil},
		{"a period wins over the dates", "period=mtd&start=2026-11-01&end=2026-11-05&kind=solo",
			time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC), today, []string{"solo"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, _ := url.ParseQuery(tt.query)
			f := ParseAnalysisFilter(query)
			if !f.Start.Equal(tt.wantStart) || !f.End.Equal(tt.wantEnd) {
				t.Errorf("range = %s to %s, want %s to %s", f.Start, f.End, tt.wantStart, tt.wantEnd)
			}
			if !slices.Equal(f.Kinds, tt.wantKinds) {
				t.Errorf("Kinds = %v, want %v", f.Kinds, tt.wantKinds)
			}
			if !slices.Equal(f.Usernames, tt.wantUsernames) {
				t.Errorf("Usernames = %v, want %v", f.Usernames, tt.wantUsernames)
			}
		})
	}

	query, _ := url.ParseQuery("period=ytd")
	if got := ParseAnalysisFilter(query).ActivePeriods; !slices.Contains(got, "ytd") {
		t.Errorf("YTD's button isn't highlighted: ActivePeriods = %v", got)
	}
}

func TestPostSave(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	ours := IGPost{
		IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Permalink: "https://www.instagram.com/p/1/",
		PostedAt: date("2026-11-01"), Likes: ptr(10), Views: ptr(100), Saves: ptr(5),
		Collabs: []IGPostCollab{{IGUserID: "p1", Username: "amy", AlpMadeInvite: true, InviteStatus: InviteStatusAccepted}},
	}
	theirs := IGPost{
		IGMediaID: "m2", Username: "bob", Permalink: "https://www.instagram.com/reel/2/",
		PostedAt: date("2026-11-02"), Likes: ptr(3), Collabs: []IGPostCollab{{Username: "bob"}},
	}

	n, err := m.Save(ctx, []IGPost{ours, theirs})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("first save: %d new, want 2", n)
	}

	// The next run: likes changed, insights failed, the collab changed
	ours.Likes = ptr(12)
	ours.Views = nil
	ours.Saves = nil
	ours.Collabs = []IGPostCollab{{IGUserID: "p2", Username: "cat", AlpMadeInvite: true, InviteStatus: InviteStatusPending}}
	n, err = m.Save(ctx, []IGPost{ours})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("second save: %d new, want 0", n)
	}

	posts, err := m.Range(ctx, AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-02"), Kinds: allKinds}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 || posts[0].IGMediaID != "m2" || posts[1].IGMediaID != "m1" {
		t.Fatalf("got %+v, want m2 then m1", posts)
	}

	got := posts[1]
	if !intEqual(got.Likes, ptr(12)) || !intEqual(got.Views, ptr(100)) || !intEqual(got.Saves, ptr(5)) {
		t.Errorf("m1 likes %v views %v saves %v, want 12 100 5", deref(got.Likes), deref(got.Views), deref(got.Saves))
	}
	if !slices.Equal(got.Collabs, ours.Collabs) {
		t.Errorf("m1 collabs = %+v, want %+v", got.Collabs, ours.Collabs)
	}

	if posts[0].IGUserID != "" || !slices.Equal(posts[0].Collabs, theirs.Collabs) {
		t.Errorf("m2 = %+v, want no ig_user_id and bob as the collab", posts[0])
	}
}

func TestPostSaveRollsBack(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	good := IGPost{IGMediaID: "m1", Username: "bob", Permalink: "p", PostedAt: date("2026-11-01")}
	bad := IGPost{IGMediaID: "m2", Username: "bob", Permalink: "p", PostedAt: date("2026-11-01"),
		Collabs: []IGPostCollab{{Username: "amy", InviteStatus: "Maybe"}}} // fails the CHECK

	if _, err := m.Save(ctx, []IGPost{good, bad}); err == nil {
		t.Fatal("want an error for a bad invite status")
	}

	posts, err := m.Range(ctx, AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-01"), Kinds: allKinds}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 0 {
		t.Errorf("got %d posts, want the whole page rolled back", len(posts))
	}
}

func TestPostRange(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{
		{IGMediaID: "old", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-10-20")},
		{IGMediaID: "solo", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-11-01")},
		{IGMediaID: "started", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-11-03"),
			Collabs: []IGPostCollab{{Username: "amy", AlpMadeInvite: true, InviteStatus: InviteStatusAccepted}}},
		// Late on the end day still counts
		{IGMediaID: "invited", Username: "bob", Permalink: "p", PostedAt: date("2026-11-05").Add(23 * time.Hour),
			Collabs: []IGPostCollab{{Username: "bob"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		f    AnalysisFilter
		want []string
	}{
		{"everything in range, newest first", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05"), Kinds: allKinds},
			[]string{"invited", "started", "solo"}},
		{"one kind", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05"), Kinds: []string{"solo"}},
			[]string{"solo"}},
		{"no kinds", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05")}, nil},
		{"partner we invited", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05"), Kinds: allKinds, Usernames: []string{"amy"}},
			[]string{"started"}},
		{"partner who invited us", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05"), Kinds: allKinds, Usernames: []string{"bob"}},
			[]string{"invited"}},
		{"narrower dates", AnalysisFilter{Start: date("2026-11-02"), End: date("2026-11-04"), Kinds: allKinds},
			[]string{"started"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			posts, err := m.Range(ctx, tt.f, "me")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range posts {
				got = append(got, p.IGMediaID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPartners(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{
		{IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-11-01"),
			Collabs: []IGPostCollab{{Username: "cat", AlpMadeInvite: true}, {Username: "amy", AlpMadeInvite: true}}},
		{IGMediaID: "m2", Username: "amy", Permalink: "p", PostedAt: date("2026-11-02"), Collabs: []IGPostCollab{{Username: "amy"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := m.Partners(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"amy", "cat"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPartnersBetween(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{
		{IGMediaID: "old", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-10-20"),
			Collabs: []IGPostCollab{{Username: "dan", AlpMadeInvite: true}}},
		{IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-11-01"),
			Collabs: []IGPostCollab{{Username: "cat", AlpMadeInvite: true}, {Username: "amy", AlpMadeInvite: true}}},
		// Late on the end day still counts
		{IGMediaID: "m2", Username: "amy", Permalink: "p", PostedAt: date("2026-11-05").Add(23 * time.Hour),
			Collabs: []IGPostCollab{{Username: "amy"}}},
		{IGMediaID: "new", Username: "eve", Permalink: "p", PostedAt: date("2026-11-06"),
			Collabs: []IGPostCollab{{Username: "eve"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		f    AnalysisFilter
		want []string
	}{
		{"only partners in range, once each", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05")}, []string{"amy", "cat"}},
		{"ignores the username filter", AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-05"), Usernames: []string{"amy"}},
			[]string{"amy", "cat"}},
		{"no posts in range", AnalysisFilter{Start: date("2026-11-02"), End: date("2026-11-04")}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := m.PartnersBetween(ctx, tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReelPartners(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{
		{IGMediaID: "b1", Username: "bob", Permalink: "https://www.instagram.com/reel/b1/", PostedAt: date("2026-11-05")},
		{IGMediaID: "b2", Username: "bob", Permalink: "https://www.instagram.com/reel/b2/", PostedAt: date("2026-11-01")},
		{IGMediaID: "b3", Username: "bob", Permalink: "https://www.instagram.com/p/b3/", PostedAt: date("2026-10-20")},                         // not a reel
		{IGMediaID: "c1", Username: "cat", Permalink: "https://www.instagram.com/reel/c1/", PostedAt: date("2026-10-01")},                      // too old
		{IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Permalink: "https://www.instagram.com/reel/m1/", PostedAt: date("2026-11-02")}, // ours
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := m.ReelPartners(ctx, date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Username != "bob" || !got[0].Oldest.Equal(date("2026-11-01")) {
		t.Errorf("got %+v, want bob back to Nov 1", got)
	}
}

func TestSaveViews(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{
		{IGMediaID: "theirs", Username: "bob", Permalink: "p", PostedAt: date("2026-11-01")},
		{IGMediaID: "ours", IGUserID: "me", Username: "alppouch", Permalink: "p", PostedAt: date("2026-11-01"), Views: ptr(100)},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Our own views come from insights, so they're never overwritten here
	n, err := m.SaveViews(ctx, []string{"theirs", "ours", "missing"}, []int{500, 1, 9})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("updated %d, want 1", n)
	}

	n, err = m.SaveViews(ctx, nil, nil)
	if err != nil || n != 0 {
		t.Errorf("empty page: %d, %v; want 0, nil", n, err)
	}

	posts, err := m.Range(ctx, AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-01"), Kinds: allKinds}, "me")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range posts {
		want := map[string]int{"theirs": 500, "ours": 100}[p.IGMediaID]
		if !intEqual(p.Views, &want) {
			t.Errorf("%s views = %v, want %d", p.IGMediaID, deref(p.Views), want)
		}
	}
}

func TestSavePhotos(t *testing.T) {
	db := newTestDB(t)
	m := &IGPostModel{DB: db}
	ctx := t.Context()

	_, err := m.Save(ctx, []IGPost{{
		IGMediaID: "m1", IGUserID: "me", Username: "alppouch", Caption: "hi", Permalink: "p",
		MediaURL: "https://cdn/old.jpg", ThumbnailURL: "https://cdn/old-thumb.jpg", PostedAt: date("2026-11-01"), Likes: ptr(5),
	}})
	if err != nil {
		t.Fatal(err)
	}

	n, err := m.SavePhotos(ctx, []IGPost{
		{IGMediaID: "m1", MediaURL: "https://cdn/new.jpg", ThumbnailURL: "https://cdn/new-thumb.jpg"},
		{IGMediaID: "missing", MediaURL: "https://cdn/x.jpg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("updated %d, want 1", n)
	}

	n, err = m.SavePhotos(ctx, nil)
	if err != nil || n != 0 {
		t.Errorf("empty page: %d, %v; want 0, nil", n, err)
	}

	posts, err := m.Range(ctx, AnalysisFilter{Start: date("2026-11-01"), End: date("2026-11-01"), Kinds: allKinds}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 {
		t.Fatalf("got %d posts, want 1: the missing one isn't added", len(posts))
	}
	p := posts[0]
	if p.MediaURL != "https://cdn/new.jpg" || p.ThumbnailURL != "https://cdn/new-thumb.jpg" {
		t.Errorf("links = %q %q, want the new ones", p.MediaURL, p.ThumbnailURL)
	}
	if p.Caption != "hi" || !intEqual(p.Likes, ptr(5)) || p.Username != "alppouch" {
		t.Errorf("post = %+v, want everything but the links left alone", p)
	}
}
