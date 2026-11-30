package igsync

import (
	"errors"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/internal/models/mocks"
)

var errBoom = errors.New("meta: GET x: Unsupported get request (code 100)")

// The account every test syncs.
var testAccount = models.Account{ID: 1, IGUserID: "me", Username: "alppouch", AccessToken: "token"}

// fakeMeta answers from canned pages. A missing page or day is an empty one.
type fakeMeta struct {
	media     map[string]meta.MediaPage // Media and CollaborativeMedia pages, by the after cursor
	discovery map[string]meta.MediaPage // DiscoveryMedia pages, by username + "/" + after
	insights  map[string][2]*int        // views and saves, by media ID
	views     *int                      // DayTotals
	followers int

	// Errors to return. A list error is returned once, then the call works.
	listErr     error
	partnerErr  map[string]error // by username, every time
	insightsErr error
	dayErr      error

	listCalls     int
	collabCalls   int
	insightsCalls int
	followerCalls int
}

func (f *fakeMeta) Media(igUserID, token, after string) (meta.MediaPage, error) {
	f.listCalls++
	if err := f.listErr; err != nil {
		f.listErr = nil
		return meta.MediaPage{}, err
	}
	return f.media[after], nil
}

func (f *fakeMeta) CollaborativeMedia(igUserID, token, after string) (meta.MediaPage, error) {
	f.collabCalls++
	return f.Media(igUserID, token, after)
}

func (f *fakeMeta) MediaPhotos(igUserID, token, after string) (meta.MediaPage, error) {
	return f.Media(igUserID, token, after)
}

func (f *fakeMeta) CollaborativeMediaPhotos(igUserID, token, after string) (meta.MediaPage, error) {
	return f.CollaborativeMedia(igUserID, token, after)
}

func (f *fakeMeta) DiscoveryMedia(igUserID, username, token, after string) (meta.MediaPage, error) {
	if err := f.partnerErr[username]; err != nil {
		return meta.MediaPage{}, err
	}
	return f.discovery[username+"/"+after], nil
}

func (f *fakeMeta) MediaInsights(mediaID, token string) (views, saves *int, err error) {
	f.insightsCalls++
	if f.insightsErr != nil {
		return nil, nil, f.insightsErr
	}
	got := f.insights[mediaID]
	return got[0], got[1], nil
}

func (f *fakeMeta) DayTotals(igUserID, token string, day time.Time) (views, interactions *int, err error) {
	if f.dayErr != nil {
		return nil, nil, f.dayErr
	}
	return f.views, ptr(7), nil
}

func (f *fakeMeta) NewFollowers(igUserID, token string, day time.Time) (*int, error) {
	f.followerCalls++
	return ptr(3), nil
}

func (f *fakeMeta) FollowersCount(igUserID, token string) (int, error) {
	return f.followers, nil
}

type testSyncer struct {
	*Syncer
	meta  *fakeMeta
	posts *mocks.IGPostModel
	runs  *mocks.SyncRunModel
	stats *mocks.IGDailyStatsModel
}

func newTestSyncer() *testSyncer {
	ts := &testSyncer{
		meta:  &fakeMeta{},
		posts: &mocks.IGPostModel{},
		runs:  &mocks.SyncRunModel{},
		stats: &mocks.IGDailyStatsModel{},
	}
	ts.Syncer = &Syncer{
		Meta:     ts.meta,
		Posts:    ts.posts,
		Accounts: &mocks.AccountModel{Accounts: []models.Account{testAccount}},
		Runs:     ts.runs,
		Stats:    ts.stats,
	}
	return ts
}

// media is a post on Meta, posted at the given day's noon.
func media(id, username, day string) meta.Media {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return meta.Media{ID: id, Username: username, Timestamp: meta.Time{Time: d.Add(12 * time.Hour)}}
}

func date(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func ptr(n int) *int { return &n }

func intEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
