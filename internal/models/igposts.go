package models

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type InviteStatus string

const (
	InviteStatusAccepted InviteStatus = "Accepted"
	InviteStatusPending  InviteStatus = "Pending"
	InviteStatusDeclined InviteStatus = "Declined"
)

type IGPost struct {
	IGMediaID    string
	IGUserID     string // empty for someone else's post
	Username     string
	Caption      string
	MediaURL     string
	ThumbnailURL string
	Permalink    string
	PostedAt     time.Time

	Likes    *int
	Comments *int
	Views    *int
	Saves    *int
	Shares   *int
	Reposts  *int

	Collabs []IGPostCollab
}

type IGPostCollab struct {
	IGUserID      string
	Username      string
	AlpMadeInvite bool
	InviteStatus  InviteStatus // empty when they invited us
}

type IGPostModel struct {
	DB *pgxpool.Pool
}

// Save upserts a page of posts in one transaction and replaces each post's
// collab rows.
func (m *IGPostModel) Save(ctx context.Context, posts []IGPost) error {
	tx, err := m.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	postQuery := `
		INSERT INTO ig_posts (ig_media_id, ig_user_id, username, caption, media_url, thumbnail_url,
			permalink, posted_at, likes, comments, views, saves, shares, reposts)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (ig_media_id) DO UPDATE SET
			ig_user_id    = EXCLUDED.ig_user_id,
			username      = EXCLUDED.username,
			caption       = EXCLUDED.caption,
			media_url     = EXCLUDED.media_url,
			thumbnail_url = EXCLUDED.thumbnail_url,
			permalink     = EXCLUDED.permalink,
			likes         = EXCLUDED.likes,
			comments      = EXCLUDED.comments,
			views         = EXCLUDED.views,
			saves         = EXCLUDED.saves,
			shares        = EXCLUDED.shares,
			reposts       = EXCLUDED.reposts
		RETURNING id`

	collabQuery := `
		INSERT INTO ig_post_collabs (post_id, ig_user_id, username, alp_made_invite, invite_status)
		VALUES ($1, NULLIF($2, ''), $3, $4, NULLIF($5, ''))`

	for _, p := range posts {
		var id int64
		err := tx.QueryRow(ctx, postQuery, p.IGMediaID, p.IGUserID, p.Username, p.Caption,
			p.MediaURL, p.ThumbnailURL, p.Permalink, p.PostedAt, p.Likes, p.Comments,
			p.Views, p.Saves, p.Shares, p.Reposts).Scan(&id)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `DELETE FROM ig_post_collabs WHERE post_id = $1`, id)
		if err != nil {
			return err
		}
		for _, c := range p.Collabs {
			_, err = tx.Exec(ctx, collabQuery, id, c.IGUserID, c.Username, c.AlpMadeInvite, string(c.InviteStatus))
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit(ctx)
}
