package igsync

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/workflow"
)

// The Sync workflow, for both our own posts and collabs. They're the same run:
// only the list it pages through differs.

type SyncInput struct {
	AccountID    int64
	Collabs      bool // false: /media, true: /collaborative_media
	LookbackDays int  // how far back to go, from when the run starts
	Custom       bool // started from the sync page, not a schedule
	Photos       bool // only refresh the image links, which expire

	// Set when the run continues as new, so it picks up where it left off
	Since time.Time
	After string
	Run   models.SyncRun // the totals so far
}

// Sync pages through one of the account's lists, then records the run, whether
// it worked or not. The run it returns is the Result in the Temporal UI.
func Sync(ctx workflow.Context, in SyncInput) (models.SyncRun, error) {
	ctx = withActivityOptions(ctx)

	if in.Since.IsZero() {
		now := workflow.Now(ctx)
		in.Since = now.AddDate(0, 0, -in.LookbackDays)
		kind := models.SyncRunPosts
		if in.Photos {
			kind = models.SyncRunPhotos
		}
		in.Run = models.SyncRun{Kind: kind, Collabs: in.Collabs, LookbackDays: in.LookbackDays, Custom: in.Custom, StartedAt: now}

		err := startRun(ctx, &in.Run)
		if err != nil {
			return models.SyncRun{}, err
		}
	}

	err := fetchPages(ctx, &in)
	if workflow.IsContinueAsNewError(err) {
		return models.SyncRun{}, err
	}
	return recordRun(ctx, in.Run, err)
}

// fetchPages goes newest first until it reaches a post older than
// LookbackDays or the end of the list, adding each page to in.Run.
func fetchPages(ctx workflow.Context, in *SyncInput) error {
	var s *Syncer
	fetchPage := s.FetchOwnPage
	switch {
	case in.Photos && in.Collabs:
		fetchPage = s.FetchCollabsPhotosPage
	case in.Photos:
		fetchPage = s.FetchOwnPhotosPage
	case in.Collabs:
		fetchPage = s.FetchCollabsPage
	}

	for {
		var page PageResult
		err := workflow.ExecuteActivity(ctx, fetchPage, in.AccountID, in.After, in.Since).Get(ctx, &page)
		if err != nil {
			return err
		}

		addPage(&in.Run, page)
		in.Run.Progress = fmt.Sprintf("page %d", in.Run.Pages)
		if page.Oldest != "" {
			in.Run.Progress += fmt.Sprintf(", back to %s (stops at %s)", shortDate(page.Oldest), in.Since.Format("Jan 2"))
		}

		if page.Next == "" {
			return nil
		}
		in.After = page.Next

		err = saveProgress(ctx, in.Run)
		if err != nil {
			return err
		}

		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, Sync, *in)
		}
	}
}

// The activities take the account's id, not the Account: Temporal stores
// activity inputs in its history, and the Account has the access token.
func (s *Syncer) FetchOwnPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.Media, s.savePage)
}

func (s *Syncer) FetchCollabsPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.CollaborativeMedia, s.savePage)
}

func (s *Syncer) FetchOwnPhotosPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.MediaPhotos, s.savePhotos)
}

func (s *Syncer) FetchCollabsPhotosPage(ctx context.Context, accountID int64, after string, since time.Time) (PageResult, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.CollaborativeMediaPhotos, s.savePhotos)
}

func (s *Syncer) fetchPage(ctx context.Context, accountID int64, after string, since time.Time,
	list func(igUserID, token, after string) (meta.MediaPage, error),
	save func(ctx context.Context, a models.Account, page meta.MediaPage, since time.Time) (PageResult, error)) (PageResult, error) {
	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return PageResult{}, activityError(err)
	}
	page, err := list(a.IGUserID, a.AccessToken, after)
	if err != nil {
		return PageResult{}, activityError(err)
	}
	return save(ctx, a, page, since)
}

// savePage upserts posts until it reaches one posted before since. Pages are
// newest first, so everything after it is older.
func (s *Syncer) savePage(ctx context.Context, a models.Account, page meta.MediaPage, since time.Time) (PageResult, error) {
	done := page.Next == ""

	var posts []models.IGPost
	var oldest string
	noViews := 0
	for _, m := range page.Media {
		if m.Timestamp.Before(since) {
			done = true
			break
		}
		oldest = m.Timestamp.Format(time.DateOnly)
		p := toPost(a, m)
		if p.IGUserID == a.IGUserID {
			err := s.addInsights(a, &p)
			if err != nil {
				return PageResult{}, activityError(err)
			}
		}
		if p.Views == nil {
			noViews++
		}
		posts = append(posts, p)
	}
	newPosts, err := s.Posts.Save(ctx, posts)
	if err != nil {
		return PageResult{}, err
	}

	result := PageResult{Posts: len(posts), NewPosts: newPosts, Oldest: oldest, NoViews: noViews, UsagePct: page.UsagePct}
	if !done {
		result.Next = page.Next
	}
	return result, nil
}

func (s *Syncer) savePhotos(ctx context.Context, a models.Account, page meta.MediaPage, since time.Time) (PageResult, error) {
	done := page.Next == ""

	var posts []models.IGPost
	var oldest string
	for _, m := range page.Media {
		if m.Timestamp.Before(since) {
			done = true
			break
		}
		oldest = m.Timestamp.Format(time.DateOnly)
		posts = append(posts, models.IGPost{IGMediaID: m.ID, MediaURL: m.MediaURL, ThumbnailURL: m.ThumbnailURL})
	}
	saved, err := s.Posts.SavePhotos(ctx, posts)
	if err != nil {
		return PageResult{}, err
	}

	result := PageResult{Posts: saved, Oldest: oldest, UsagePct: page.UsagePct}
	if !done {
		result.Next = page.Next
	}
	return result, nil
}

// addInsights fills in the counts the media list left out of our own post.
// total_views_count wins when it's there, since it counts every copy of a
// collab. Only blocksEveryCall errors stop the page: one post failing just stays
// blank until the next run.
func (s *Syncer) addInsights(a models.Account, p *models.IGPost) error {
	views, saves, err := s.Meta.MediaInsights(p.IGMediaID, a.AccessToken)
	if blocksEveryCall(err) {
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
