package igsync

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
)

// Syncer's exported methods are the Temporal activities. The page fetches do
// one page per call.
type Syncer struct {
	Meta     *meta.Client
	Posts    *models.IGPostModel
	Accounts *models.AccountModel
	Runs     *models.SyncRunModel
	Stats    *models.IGDailyStatsModel
}

// PageResult is what a fetch did. Next is the cursor for the following page,
// empty when the run is done.
type PageResult struct {
	Next     string
	Posts    int // posts saved
	NewPosts int // of those, how many weren't in the table yet
	UsagePct *int
}

// The activities take the account's id, not the Account: Temporal stores
// activity inputs in its history, and the Account has the access token.
func (s *Syncer) FetchOwnPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.Media)
}

func (s *Syncer) FetchCollabsPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.CollaborativeMedia)
}

// ListPartners is who a PartnerViews run has to check.
func (s *Syncer) ListPartners(ctx context.Context, since time.Time) ([]models.PartnerReels, error) {
	return s.Posts.ReelPartners(ctx, since)
}

// FetchPartnerPage saves the views on one page of a partner's feed, stopping
// past their oldest reel in the run. Next is empty when they're done. Only a bad
// token stops the run: an account can be private, renamed or deleted, and that
// shouldn't cost the other partners their update.
func (s *Syncer) FetchPartnerPage(ctx context.Context, accountID int64, partner models.PartnerReels, after string) (PageResult, error) {
	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return PageResult{}, nonRetryable(err)
	}

	page, err := s.Meta.DiscoveryMedia(a.IGUserID, partner.Username, a.AccessToken, after)
	if errors.Is(err, meta.ErrInvalidToken) {
		return PageResult{}, nonRetryable(err)
	}
	if err != nil {
		slog.Warn("partner views", "partner", partner.Username, "err", err)
		return PageResult{}, nil
	}

	done := page.Next == ""

	var mediaIDs []string
	var views []int
	for _, m := range page.Media {
		if m.Timestamp.Before(partner.Oldest) {
			done = true
			break
		}
		if m.ViewCount != nil {
			mediaIDs = append(mediaIDs, m.ID)
			views = append(views, *m.ViewCount)
		}
	}
	saved, err := s.Posts.SaveViews(ctx, mediaIDs, views)
	if err != nil {
		return PageResult{}, err
	}

	result := PageResult{Posts: saved, UsagePct: page.UsagePct}
	if !done {
		result.Next = page.Next
	}
	return result, nil
}

// RecordRun saves the run for the logs page.
func (s *Syncer) RecordRun(ctx context.Context, run models.SyncRun) error {
	return s.Runs.Insert(ctx, run)
}

// followerDays is how far back to ask for new followers. Meta refuses anything
// past its 30 days, and 28 is the most we've seen work.
const followerDays = 28

// FetchDay saves one day's stats. date is YYYY-MM-DD, and newest is true for
// the latest day, the only one the current follower count belongs to.
func (s *Syncer) FetchDay(ctx context.Context, accountID int64, date string, newest bool) error {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return temporal.NewNonRetryableApplicationError(err.Error(), "", err)
	}

	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return nonRetryable(err)
	}

	stats := models.IGDailyStats{Date: day}

	stats.Views, stats.Interactions, err = s.Meta.DayTotals(a.IGUserID, a.AccessToken, day)
	if err != nil {
		return nonRetryable(err)
	}

	if day.After(time.Now().AddDate(0, 0, -followerDays)) {
		stats.NewFollowers, err = s.Meta.NewFollowers(a.IGUserID, a.AccessToken, day)
		if err != nil {
			return nonRetryable(err)
		}
	}

	if newest {
		followers, err := s.Meta.FollowersCount(a.IGUserID, a.AccessToken)
		if err != nil {
			return nonRetryable(err)
		}
		stats.Followers = &followers
	}

	return s.Stats.Save(ctx, stats)
}

func (s *Syncer) fetchPage(ctx context.Context, accountID int64, after string, since time.Time, list func(igUserID, token, after string) (meta.MediaPage, error)) (PageResult, error) {
	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return PageResult{}, nonRetryable(err)
	}
	page, err := list(a.IGUserID, a.AccessToken, after)
	if err != nil {
		return PageResult{}, nonRetryable(err)
	}
	return s.savePage(ctx, a, page, since)
}

// nonRetryable tells Temporal not to retry errors that won't fix themselves:
// the account was deleted, or it has to connect again.
func nonRetryable(err error) error {
	if errors.Is(err, models.ErrNoRecord) || errors.Is(err, meta.ErrInvalidToken) {
		return temporal.NewNonRetryableApplicationError(err.Error(), "", err)
	}
	return err
}

// savePage upserts posts until it reaches one posted before since. Pages are
// newest first, so everything after it is older.
func (s *Syncer) savePage(ctx context.Context, a models.Account, page meta.MediaPage, since time.Time) (PageResult, error) {
	done := page.Next == ""

	var posts []models.IGPost
	for _, m := range page.Media {
		if m.Timestamp.Before(since) {
			done = true
			break
		}
		p := toPost(a, m)
		if p.IGUserID == a.IGUserID {
			err := s.addInsights(a, &p)
			if err != nil {
				return PageResult{}, nonRetryable(err)
			}
		}
		posts = append(posts, p)
	}
	newPosts, err := s.Posts.Save(ctx, posts)
	if err != nil {
		return PageResult{}, err
	}

	result := PageResult{Posts: len(posts), NewPosts: newPosts, UsagePct: page.UsagePct}
	if !done {
		result.Next = page.Next
	}
	return result, nil
}

// addInsights fills in the counts the media list left out of our own post.
// total_views_count wins when it's there, since it counts every copy of a
// collab. Only a bad token stops the sync: one post failing just stays blank
// until the next run.
func (s *Syncer) addInsights(a models.Account, p *models.IGPost) error {
	views, saves, err := s.Meta.MediaInsights(p.IGMediaID, a.AccessToken)
	if errors.Is(err, meta.ErrInvalidToken) {
		return err
	}
	if err != nil {
		slog.Warn("media insights", "post", p.IGMediaID, "err", err)
		return nil
	}

	if p.Views == nil {
		p.Views = views
	}
	if p.Saves == nil {
		p.Saves = saves
	}
	return nil
}

func toPost(a models.Account, m meta.Media) models.IGPost {
	p := models.IGPost{
		IGMediaID:    m.ID,
		Username:     m.Username,
		Caption:      m.Caption,
		MediaURL:     m.MediaURL,
		ThumbnailURL: m.ThumbnailURL,
		Permalink:    m.Permalink,
		PostedAt:     m.Timestamp.Time,
		Likes:        m.Likes(),
		Comments:     m.Comments(),
		Views:        m.TotalViewsCount,
		Saves:        m.SavedCount,
		Shares:       m.SharesCount,
		Reposts:      m.RepostsCount,
	}

	// Our post: the collaborators are who we invited. Their post: Meta doesn't
	// list collaborators, so the one row is the poster who invited us.
	if m.Username == a.Username {
		p.IGUserID = a.IGUserID
		for _, c := range m.Collaborators.Data {
			p.Collabs = append(p.Collabs, models.IGPostCollab{
				IGUserID:      c.ID,
				Username:      c.Username,
				AlpMadeInvite: true,
				InviteStatus:  models.InviteStatus(c.InviteStatus),
			})
		}
	} else {
		p.Collabs = []models.IGPostCollab{{Username: m.Username}}
	}
	return p
}
