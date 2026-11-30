package igsync

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"testing"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
)

// wantStop fails unless err is one Temporal won't retry.
func wantStop(t *testing.T, err error) {
	t.Helper()
	var appErr *temporal.ApplicationError
	if !errors.As(err, &appErr) || !appErr.NonRetryable() {
		t.Errorf("got %v, want a non-retryable error", err)
	}
}

// wantWait fails unless err makes Temporal wait out the rate limit.
func wantWait(t *testing.T, err error) {
	t.Helper()
	var appErr *temporal.ApplicationError
	if !errors.As(err, &appErr) || appErr.NextRetryDelay() != rateLimitWait {
		t.Errorf("got %v, want a retry after %v", err, rateLimitWait)
	}
}

var rateLimited = fmt.Errorf("%w: too many calls (code 4)", meta.ErrRateLimited)

func TestFetchOwnPage(t *testing.T) {
	s := newTestSyncer()

	m1 := media("m1", "alppouch", "2026-11-05")
	m1.TotalViewsCount = ptr(100)
	m1.TotalLikeCount = ptr(20)
	m1.Collaborators.Data = []meta.Collaborator{{ID: "p1", Username: "amy", InviteStatus: "Accepted"}}
	m2 := media("m2", "alppouch", "2026-11-03")
	m3 := media("m3", "alppouch", "2026-10-01") // before since: the run stops here

	s.meta.media = map[string]meta.MediaPage{
		"c1": {Media: []meta.Media{m1, m2, m3}, Next: "c2", UsagePct: ptr(30)},
	}
	s.meta.insights = map[string][2]*int{
		"m1": {ptr(999), ptr(5)}, // the total views win over these
		"m2": {ptr(40), ptr(2)},
	}

	got, err := s.FetchOwnPage(t.Context(), 1, "c1", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	want := PageResult{Posts: 2, NewPosts: 2, Oldest: "2026-11-03", UsagePct: got.UsagePct}
	if got != want || !intEqual(got.UsagePct, ptr(30)) {
		t.Errorf("got %+v, want %+v with usage 30 and no Next", got, want)
	}
	if s.meta.insightsCalls != 2 {
		t.Errorf("%d insights calls, want 2", s.meta.insightsCalls)
	}

	posts := s.posts.Posts
	if len(posts) != 2 {
		t.Fatalf("saved %d posts, want 2", len(posts))
	}
	p1, p2 := posts[0], posts[1]
	if p1.IGUserID != "me" || !intEqual(p1.Views, ptr(100)) || !intEqual(p1.Saves, ptr(5)) || !intEqual(p1.Likes, ptr(20)) {
		t.Errorf("m1 = %+v", p1)
	}
	wantCollabs := []models.IGPostCollab{{IGUserID: "p1", Username: "amy", AlpMadeInvite: true, InviteStatus: models.InviteStatusAccepted}}
	if !slices.Equal(p1.Collabs, wantCollabs) {
		t.Errorf("m1 collabs = %+v, want %+v", p1.Collabs, wantCollabs)
	}
	if !intEqual(p2.Views, ptr(40)) || !intEqual(p2.Saves, ptr(2)) || p2.Collabs != nil {
		t.Errorf("m2 = %+v", p2)
	}
}

func TestFetchOwnPageNext(t *testing.T) {
	s := newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{
		"": {Media: []meta.Media{media("m1", "alppouch", "2026-11-05")}, Next: "c1"},
	}

	got, err := s.FetchOwnPage(t.Context(), 1, "", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Next != "c1" || got.NoViews != 1 {
		t.Errorf("got %+v, want Next c1 and one post without views", got)
	}
}

func TestFetchCollabsPage(t *testing.T) {
	s := newTestSyncer()
	theirs := media("b1", "bob", "2026-11-05")
	theirs.TotalViewsCount = ptr(70)
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{theirs}}}

	got, err := s.FetchCollabsPage(t.Context(), 1, "", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Posts != 1 || s.meta.collabCalls != 1 {
		t.Errorf("got %+v after %d collab calls", got, s.meta.collabCalls)
	}
	if s.meta.insightsCalls != 0 {
		t.Error("insights only work on our own posts")
	}

	p := s.posts.Posts[0]
	if p.IGUserID != "" || !intEqual(p.Views, ptr(70)) || !slices.Equal(p.Collabs, []models.IGPostCollab{{Username: "bob"}}) {
		t.Errorf("got %+v, want bob's post with bob as the collab", p)
	}
}

func TestFetchOwnPhotosPage(t *testing.T) {
	s := newTestSyncer()
	s.posts.Posts = []models.IGPost{
		{IGMediaID: "m1", Caption: "hi", MediaURL: "old", Likes: ptr(5)},
		{IGMediaID: "m3", MediaURL: "old"},
	}

	m1 := media("m1", "alppouch", "2026-11-05")
	m1.MediaURL = "new"
	m2 := media("m2", "alppouch", "2026-11-03") // not saved yet: left for the full sync
	m3 := media("m3", "alppouch", "2026-10-01") // before since: the run stops here
	m3.MediaURL = "new"
	s.meta.media = map[string]meta.MediaPage{
		"": {Media: []meta.Media{m1, m2, m3}, Next: "c1", UsagePct: ptr(10)},
	}

	got, err := s.FetchOwnPhotosPage(t.Context(), 1, "", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Posts != 1 || got.Next != "" || got.Oldest != "2026-11-03" || !intEqual(got.UsagePct, ptr(10)) {
		t.Errorf("got %+v, want 1 post updated, back to Nov 3, and no Next", got)
	}
	if s.meta.insightsCalls != 0 {
		t.Errorf("%d insights calls, want 0", s.meta.insightsCalls)
	}

	p1, p3 := s.posts.Posts[0], s.posts.Posts[1]
	if p1.MediaURL != "new" || p1.Caption != "hi" || !intEqual(p1.Likes, ptr(5)) {
		t.Errorf("m1 = %+v, want only the link changed", p1)
	}
	if p3.MediaURL != "old" {
		t.Error("m3 is before since, so it shouldn't be touched")
	}
	if len(s.posts.Posts) != 2 {
		t.Errorf("got %d posts, want 2: the photo sync doesn't add posts", len(s.posts.Posts))
	}
}

func TestFetchCollabsPhotosPage(t *testing.T) {
	s := newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("b1", "bob", "2026-11-05")}, Next: "c1"}}

	got, err := s.FetchCollabsPhotosPage(t.Context(), 1, "", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if s.meta.collabCalls != 1 || got.Next != "c1" {
		t.Errorf("got %+v after %d collab calls, want Next c1 from the collab list", got, s.meta.collabCalls)
	}
}

func TestFetchPageInsightsFail(t *testing.T) {
	s := newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("m1", "alppouch", "2026-11-05")}}}
	s.meta.insightsErr = errBoom

	// One post's insights failing only leaves its counts blank
	got, err := s.FetchOwnPage(t.Context(), 1, "", date("2026-10-15"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Posts != 1 || got.NoViews != 1 {
		t.Errorf("got %+v, want the post saved without views", got)
	}

	// A rate limit stops the page, since every post after it would fail too
	s = newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("m1", "alppouch", "2026-11-05")}}}
	s.meta.insightsErr = rateLimited

	_, err = s.FetchOwnPage(t.Context(), 1, "", date("2026-10-15"))
	wantWait(t, err)
	if len(s.posts.Posts) != 0 {
		t.Error("the page was saved anyway")
	}
}

func TestFetchPageErrors(t *testing.T) {
	since := date("2026-10-15")

	s := newTestSyncer()
	_, err := s.FetchOwnPage(t.Context(), 99, "", since)
	wantStop(t, err)

	s = newTestSyncer()
	s.meta.listErr = meta.ErrInvalidToken
	_, err = s.FetchOwnPage(t.Context(), 1, "", since)
	wantStop(t, err)

	s = newTestSyncer()
	s.meta.listErr = rateLimited
	_, err = s.FetchOwnPage(t.Context(), 1, "", since)
	wantWait(t, err)

	s = newTestSyncer()
	s.meta.media = map[string]meta.MediaPage{"": {Media: []meta.Media{media("m1", "bob", "2026-11-05")}}}
	s.posts.Err = errBoom
	_, err = s.FetchCollabsPage(t.Context(), 1, "", since)
	if !errors.Is(err, errBoom) {
		t.Errorf("got %v, want the save error", err)
	}
}

func TestFetchPartnerPage(t *testing.T) {
	s := newTestSyncer()
	partner := models.PartnerReels{Username: "bob", Oldest: date("2026-11-01")}

	b1 := media("b1", "", "2026-11-05")
	b1.ViewCount = ptr(500)
	b2 := media("b2", "", "2026-11-03") // a photo: no views
	b3 := media("b3", "", "2026-10-20") // older than any reel we have: stop
	b3.ViewCount = ptr(1)
	s.meta.discovery = map[string]meta.MediaPage{
		"bob/":   {Media: []meta.Media{b1}, Next: "c1", UsagePct: ptr(60)},
		"bob/c1": {Media: []meta.Media{b2, b3}, Next: "c2"},
	}

	got, err := s.FetchPartnerPage(t.Context(), 1, partner, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Next != "c1" || got.Partner != "bob" || got.Posts != 1 || got.Oldest != "2026-11-05" || !intEqual(got.UsagePct, ptr(60)) {
		t.Errorf("first page = %+v", got)
	}

	got, err = s.FetchPartnerPage(t.Context(), 1, partner, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Next != "" || got.Posts != 0 || got.Oldest != "2026-11-03" {
		t.Errorf("second page = %+v, want it done at Nov 3", got)
	}

	if want := map[string]int{"b1": 500}; len(s.posts.Views) != 1 || s.posts.Views["b1"] != 500 {
		t.Errorf("saved views %v, want %v", s.posts.Views, want)
	}
}

func TestFetchPartnerPageErrors(t *testing.T) {
	partner := models.PartnerReels{Username: "bob", Oldest: date("2026-11-01")}

	// Private, renamed or deleted: skip them, don't fail the run
	s := newTestSyncer()
	s.meta.partnerErr = map[string]error{"bob": errBoom}
	got, err := s.FetchPartnerPage(t.Context(), 1, partner, "")
	if err != nil || got.Skipped == "" || got.Partner != "bob" || got.Next != "" {
		t.Errorf("got %+v, %v; want bob skipped", got, err)
	}

	// A network error says nothing about bob: retry the page
	s = newTestSyncer()
	netErr := fmt.Errorf("meta: GET me: %w", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")})
	s.meta.partnerErr = map[string]error{"bob": netErr}
	got, err = s.FetchPartnerPage(t.Context(), 1, partner, "")
	if !errors.Is(err, netErr) || got.Skipped != "" {
		t.Errorf("got %+v, %v; want the network error back", got, err)
	}

	s = newTestSyncer()
	s.meta.partnerErr = map[string]error{"bob": rateLimited}
	_, err = s.FetchPartnerPage(t.Context(), 1, partner, "")
	wantWait(t, err)

	s = newTestSyncer()
	s.meta.partnerErr = map[string]error{"bob": meta.ErrInvalidToken}
	_, err = s.FetchPartnerPage(t.Context(), 1, partner, "")
	wantStop(t, err)

	s = newTestSyncer()
	_, err = s.FetchPartnerPage(t.Context(), 99, partner, "")
	wantStop(t, err)
}

func TestFetchDay(t *testing.T) {
	s := newTestSyncer()
	s.meta.views = ptr(100)
	s.meta.followers = 1234
	yesterday := meta.Yesterday(time.Now())

	got, err := s.FetchDay(t.Context(), 1, yesterday.Format(time.DateOnly), true)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Date.Equal(yesterday) || !intEqual(got.Views, ptr(100)) || !intEqual(got.Interactions, ptr(7)) ||
		!intEqual(got.NewFollowers, ptr(3)) || !intEqual(got.Followers, ptr(1234)) {
		t.Errorf("got %+v", got)
	}
	if len(s.stats.Days) != 1 || !s.stats.Days[0].Date.Equal(yesterday) {
		t.Errorf("saved %+v, want yesterday", s.stats.Days)
	}

	// Past Meta's follower window, and not the newest day: no follower calls
	old := yesterday.AddDate(0, 0, -60)
	got, err = s.FetchDay(t.Context(), 1, old.Format(time.DateOnly), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.NewFollowers != nil || got.Followers != nil || s.meta.followerCalls != 1 {
		t.Errorf("got %+v after %d follower calls, want no follower numbers", got, s.meta.followerCalls)
	}
}

func TestFetchDayErrors(t *testing.T) {
	s := newTestSyncer()
	_, err := s.FetchDay(t.Context(), 1, "Nov 3", false)
	wantStop(t, err)

	_, err = s.FetchDay(t.Context(), 99, "2026-11-03", false)
	wantStop(t, err)

	s.meta.dayErr = rateLimited
	_, err = s.FetchDay(t.Context(), 1, "2026-11-03", false)
	wantWait(t, err)

	s.meta.dayErr = nil
	s.stats.Err = errBoom
	_, err = s.FetchDay(t.Context(), 1, "2026-11-03", false)
	if !errors.Is(err, errBoom) {
		t.Errorf("got %v, want the save error", err)
	}
}
