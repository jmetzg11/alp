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
	ID           int64 // set when read from the db, not used by Save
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

const postsPerPage = 10

// Page is one page of a dashboard section, newest first, with each post's
// collabs. more is true when there's another page after it. kind is:
//   - all: the account's own posts
//   - started: its own posts that have collaborators
//   - invited: other accounts' posts (synced from collaborative_media)
func (m *IGPostModel) Page(ctx context.Context, igUserID, kind string, page int) (posts []IGPost, more bool, err error) {
	var where string
	switch kind {
	case "started":
		where = `ig_user_id = $1 AND EXISTS (SELECT 1 FROM ig_post_collabs c WHERE c.post_id = ig_posts.id)`
	case "invited":
		where = `ig_user_id IS DISTINCT FROM $1`
	default:
		where = `ig_user_id = $1`
	}

	// One extra row tells us if there's a next page
	query := `
		SELECT id, ig_media_id, COALESCE(ig_user_id, ''), username, caption, media_url,
			thumbnail_url, permalink, posted_at, likes, comments, views, saves, shares, reposts
		FROM ig_posts
		WHERE ` + where + `
		ORDER BY posted_at DESC, id DESC
		LIMIT $2 OFFSET $3`

	rows, err := m.DB.Query(ctx, query, igUserID, postsPerPage+1, (page-1)*postsPerPage)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	for rows.Next() {
		var p IGPost
		err = rows.Scan(&p.ID, &p.IGMediaID, &p.IGUserID, &p.Username, &p.Caption, &p.MediaURL,
			&p.ThumbnailURL, &p.Permalink, &p.PostedAt, &p.Likes, &p.Comments, &p.Views,
			&p.Saves, &p.Shares, &p.Reposts)
		if err != nil {
			return nil, false, err
		}
		posts = append(posts, p)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}

	if len(posts) > postsPerPage {
		posts = posts[:postsPerPage]
		more = true
	}

	err = m.addCollabs(ctx, posts)
	return posts, more, err
}

// addCollabs fills in Collabs for the posts with one query.
func (m *IGPostModel) addCollabs(ctx context.Context, posts []IGPost) error {
	if len(posts) == 0 {
		return nil
	}

	ids := make([]int64, len(posts))
	byID := make(map[int64]*IGPost, len(posts))
	for i := range posts {
		ids[i] = posts[i].ID
		byID[posts[i].ID] = &posts[i]
	}

	query := `
		SELECT post_id, COALESCE(ig_user_id, ''), username, alp_made_invite, COALESCE(invite_status, '')
		FROM ig_post_collabs
		WHERE post_id = ANY($1)
		ORDER BY username`

	rows, err := m.DB.Query(ctx, query, ids)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var postID int64
		var c IGPostCollab
		err = rows.Scan(&postID, &c.IGUserID, &c.Username, &c.AlpMadeInvite, &c.InviteStatus)
		if err != nil {
			return err
		}
		p := byID[postID]
		p.Collabs = append(p.Collabs, c)
	}
	return rows.Err()
}
