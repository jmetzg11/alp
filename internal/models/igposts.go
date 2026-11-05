package models

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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
// collab rows. It returns how many posts weren't in the table yet.
func (m *IGPostModel) Save(ctx context.Context, posts []IGPost) (newPosts int, err error) {
	tx, err := m.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	// xmax is 0 on a row that was just inserted, and set on one that was updated.
	// COALESCE keeps views and saves when a post's insights call fails.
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
			views         = COALESCE(EXCLUDED.views, ig_posts.views),
			saves         = COALESCE(EXCLUDED.saves, ig_posts.saves),
			shares        = EXCLUDED.shares,
			reposts       = EXCLUDED.reposts
		RETURNING id, xmax = 0`

	collabQuery := `
		INSERT INTO ig_post_collabs (post_id, ig_user_id, username, alp_made_invite, invite_status)
		VALUES ($1, NULLIF($2, ''), $3, $4, NULLIF($5, ''))`

	for _, p := range posts {
		var id int64
		var inserted bool
		err := tx.QueryRow(ctx, postQuery, p.IGMediaID, p.IGUserID, p.Username, p.Caption,
			p.MediaURL, p.ThumbnailURL, p.Permalink, p.PostedAt, p.Likes, p.Comments,
			p.Views, p.Saves, p.Shares, p.Reposts).Scan(&id, &inserted)
		if err != nil {
			return 0, err
		}
		if inserted {
			newPosts++
		}

		_, err = tx.Exec(ctx, `DELETE FROM ig_post_collabs WHERE post_id = $1`, id)
		if err != nil {
			return 0, err
		}
		for _, c := range p.Collabs {
			_, err = tx.Exec(ctx, collabQuery, id, c.IGUserID, c.Username, c.AlpMadeInvite, string(c.InviteStatus))
			if err != nil {
				return 0, err
			}
		}
	}

	err = tx.Commit(ctx)
	if err != nil {
		return 0, err
	}
	return newPosts, nil
}

// A RangeFilter picks the posts for the Analysis page.
type RangeFilter struct {
	From, To  time.Time // To is exclusive
	Usernames []string  // collab partners; empty means everyone
}

// Range is every post in the filter, newest first, with each post's collabs.
func (m *IGPostModel) Range(ctx context.Context, f RangeFilter) ([]IGPost, error) {
	args := []any{f.From, f.To}
	where := `posted_at >= $1 AND posted_at < $2`

	if len(f.Usernames) > 0 {
		args = append(args, f.Usernames)
		where += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM ig_post_collabs c WHERE c.post_id = ig_posts.id AND c.username = ANY($%d))`, len(args))
	}

	posts, err := m.list(ctx, where, args...)
	if err != nil {
		return nil, err
	}

	err = m.addCollabs(ctx, posts)
	return posts, err
}

// Started is the posts we made and have collabs on. igUserID is our account.
func Started(posts []IGPost, igUserID string) []IGPost {
	var started []IGPost
	for _, p := range posts {
		if p.IGUserID == igUserID && len(p.Collabs) > 0 {
			started = append(started, p)
		}
	}
	return started
}

// Invited is the posts someone else made, that we were invited to.
func Invited(posts []IGPost, igUserID string) []IGPost {
	var invited []IGPost
	for _, p := range posts {
		if p.IGUserID != igUserID {
			invited = append(invited, p)
		}
	}
	return invited
}

// Partners lists everyone we've collabed with, either way.
func (m *IGPostModel) Partners(ctx context.Context) ([]string, error) {
	rows, err := m.DB.Query(ctx, `SELECT DISTINCT username FROM ig_post_collabs ORDER BY username`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// PartnerReels is a partner whose reels we have, and the oldest one in a run's
// lookback, which is how far back their feed has to be read.
type PartnerReels struct {
	Username string
	Oldest   time.Time
}

// ReelPartners lists the partners with reels posted since. Photos and carousels
// don't count: Meta has no views for them.
func (m *IGPostModel) ReelPartners(ctx context.Context, since time.Time) ([]PartnerReels, error) {
	rows, err := m.DB.Query(ctx, `
		SELECT username, min(posted_at)
		FROM ig_posts
		WHERE ig_user_id IS NULL AND permalink LIKE '%/reel/%' AND posted_at >= $1
		GROUP BY username
		ORDER BY username`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PartnerReels])
}

// SaveViews updates partner posts we already have, and returns how many. It
// never adds any: most of a partner's feed has nothing to do with us. mediaIDs
// and views line up.
func (m *IGPostModel) SaveViews(ctx context.Context, mediaIDs []string, views []int) (int, error) {
	tag, err := m.DB.Exec(ctx, `
		UPDATE ig_posts p SET views = v.views
		FROM unnest($1::text[], $2::int[]) AS v(ig_media_id, views)
		WHERE p.ig_media_id = v.ig_media_id AND p.ig_user_id IS NULL`, mediaIDs, views)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// list runs a posts query, newest first.
func (m *IGPostModel) list(ctx context.Context, where string, args ...any) ([]IGPost, error) {
	query := `
		SELECT id, ig_media_id, COALESCE(ig_user_id, ''), username, caption, media_url,
			thumbnail_url, permalink, posted_at, likes, comments, views, saves, shares, reposts
		FROM ig_posts
		WHERE ` + where + `
		ORDER BY posted_at DESC, id DESC`

	rows, err := m.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var posts []IGPost
	for rows.Next() {
		var p IGPost
		err = rows.Scan(&p.ID, &p.IGMediaID, &p.IGUserID, &p.Username, &p.Caption, &p.MediaURL,
			&p.ThumbnailURL, &p.Permalink, &p.PostedAt, &p.Likes, &p.Comments, &p.Views,
			&p.Saves, &p.Shares, &p.Reposts)
		if err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	return posts, rows.Err()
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

// Engagement is (likes + comments + saves + shares + reposts) / views. ok is
// false when there are no views to divide by (photos, or Meta hid them).
// Counts Meta didn't send add nothing.
func (p IGPost) Engagement() (rate float64, ok bool) {
	if p.Views == nil || *p.Views == 0 {
		return 0, false
	}
	return float64(p.interactions()) / float64(*p.Views), true
}

func (p IGPost) interactions() int {
	n := 0
	for _, c := range []*int{p.Likes, p.Comments, p.Saves, p.Shares, p.Reposts} {
		if c != nil {
			n += *c
		}
	}
	return n
}

// Totals adds up a list of posts. Counts Meta didn't send are skipped.
type Totals struct {
	Posts, Likes, Comments, Views, Saves, Shares, Reposts int

	// Only posts with views, so posts without them don't inflate Engagement
	engagedInteractions, engagedViews int
}

// Engagement is the same rate as IGPost.Engagement, over every post that has
// views.
func (t Totals) Engagement() (rate float64, ok bool) {
	if t.engagedViews == 0 {
		return 0, false
	}
	return float64(t.engagedInteractions) / float64(t.engagedViews), true
}

func Sum(posts []IGPost) Totals {
	add := func(total *int, n *int) {
		if n != nil {
			*total += *n
		}
	}

	t := Totals{Posts: len(posts)}
	for _, p := range posts {
		add(&t.Likes, p.Likes)
		add(&t.Comments, p.Comments)
		add(&t.Views, p.Views)
		add(&t.Saves, p.Saves)
		add(&t.Shares, p.Shares)
		add(&t.Reposts, p.Reposts)
		if p.Views != nil && *p.Views > 0 {
			t.engagedInteractions += p.interactions()
			t.engagedViews += *p.Views
		}
	}
	return t
}
