package igsync

import (
	"context"
	"errors"
	"time"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
)

// Syncer's FetchOwnPage and FetchCollabsPage are the Temporal activities,
// one page per call.
type Syncer struct {
	Meta     *meta.Client
	Posts    *models.IGPostModel
	Accounts *models.AccountModel
}

// The activities take the account's id, not the Account: Temporal stores
// activity inputs in its history, and the Account has the access token.
func (s *Syncer) FetchOwnPage(ctx context.Context, accountID int64, after string, since time.Time) (string, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.Media)
}

func (s *Syncer) FetchCollabsPage(ctx context.Context, accountID int64, after string, since time.Time) (string, error) {
	return s.fetchPage(ctx, accountID, after, since, s.Meta.CollaborativeMedia)
}

func (s *Syncer) fetchPage(ctx context.Context, accountID int64, after string, since time.Time, list func(igUserID, token, after string) (meta.MediaPage, error)) (string, error) {
	a, err := s.Accounts.Get(ctx, accountID)
	if err != nil {
		return "", nonRetryable(err)
	}
	page, err := list(a.IGUserID, a.AccessToken, after)
	if err != nil {
		return "", nonRetryable(err)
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
