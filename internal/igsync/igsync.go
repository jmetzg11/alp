package igsync

import (
	"context"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
)

type Syncer struct {
	Meta  *meta.Client
	Posts *models.IGPostModel
}

func (s *Syncer) FetchOwnPage(ctx context.Context, a models.Account, after string, since time.Time) (string, error) {
	page, err := s.Meta.Media(a.IGUserID, a.AccessToken, after)
	if err != nil {
		return "", err
	}
	return s.savePage(ctx, a, page, since)
}

func (s *Syncer) FetchCollabsPage(ctx context.Context, a models.Account, after string, since time.Time) (string, error) {
	page, err := s.Meta.CollaborativeMedia(a.IGUserID, a.AccessToken, after)
	if err != nil {
		return "", err
	}
	return s.savePage(ctx, a, page, since)
}

// FetchOwn and FetchCollabs page until done, for running by hand. The
// workflows call the Page functions so each page is its own activity.
func (s *Syncer) FetchOwn(ctx context.Context, a models.Account, since time.Time) error {
	return fetchAll(func(after string) (string, error) {
		return s.FetchOwnPage(ctx, a, after, since)
	})
}

func (s *Syncer) FetchCollabs(ctx context.Context, a models.Account, since time.Time) error {
	return fetchAll(func(after string) (string, error) {
		return s.FetchCollabsPage(ctx, a, after, since)
	})
}

func fetchAll(fetchPage func(after string) (string, error)) error {
	after := ""
	for {
		next, err := fetchPage(after)
		if err != nil || next == "" {
			return err
		}
		after = next
	}
}

// savePage upserts posts until it reaches one posted before since. Pages are
// newest first, so everything after it is older.
func (s *Syncer) savePage(ctx context.Context, a models.Account, page meta.MediaPage, since time.Time) (string, error) {
	done := page.Next == ""

	var posts []models.IGPost
	for _, m := range page.Media {
		if m.Timestamp.Before(since) {
			done = true
			break
		}
		posts = append(posts, toPost(a, m))
	}
	err := s.Posts.Save(ctx, posts)
	if err != nil || done {
		return "", err
	}
	return page.Next, nil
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
