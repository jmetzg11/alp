package meta

import (
	"net/url"
	"strings"
	"time"
)

// A Media is an Instagram post. Counts are nil when Meta leaves them out: the
// owner hid them, the media type doesn't have them (views on photos), or
// we're not allowed to see them (saves on someone else's post).
type Media struct {
	ID               string `json:"id"`
	Username         string `json:"username"` // who posted it
	Caption          string `json:"caption"`
	MediaType        string `json:"media_type"`         // IMAGE, VIDEO, CAROUSEL_ALBUM
	MediaProductType string `json:"media_product_type"` // FEED, REELS, STORY
	MediaURL         string `json:"media_url"`          // can be missing for copyrighted videos
	ThumbnailURL     string `json:"thumbnail_url"`      // videos only
	Permalink        string `json:"permalink"`
	Timestamp        Time   `json:"timestamp"`

	// The total_* counts include engagement on the collaborators' copies
	LikeCount          *int `json:"like_count"`
	CommentsCount      *int `json:"comments_count"`
	TotalLikeCount     *int `json:"total_like_count"`
	TotalCommentsCount *int `json:"total_comments_count"`
	TotalViewsCount    *int `json:"total_views_count"`
	SavedCount         *int `json:"saved_count"`
	SharesCount        *int `json:"shares_count"`
	RepostsCount       *int `json:"reposts_count"`

	Collaborators struct {
		Data []Collaborator `json:"data"`
	} `json:"collaborators"`
}

type Collaborator struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	InviteStatus string `json:"invite_status"` // Accepted, Pending, Declined
}

// Image is the picture to show: the thumbnail for videos, the media itself
// otherwise.
func (m Media) Image() string {
	if m.ThumbnailURL != "" {
		return m.ThumbnailURL
	}
	return m.MediaURL
}

// Likes and Comments prefer the totals, which count every copy of a collab.
func (m Media) Likes() *int {
	if m.TotalLikeCount != nil {
		return m.TotalLikeCount
	}
	return m.LikeCount
}

func (m Media) Comments() *int {
	if m.TotalCommentsCount != nil {
		return m.TotalCommentsCount
	}
	return m.CommentsCount
}

// Time parses Meta's timestamps, which look like 2026-10-22T03:58:17+0000
// (no colon in the offset, so not RFC 3339).
type Time struct {
	time.Time
}

func (t *Time) UnmarshalJSON(b []byte) error {
	parsed, err := time.Parse("2006-01-02T15:04:05-0700", strings.Trim(string(b), `"`))
	if err != nil {
		return err
	}
	t.Time = parsed
	return nil
}

const (
	metricFields = "total_like_count,total_comments_count,total_views_count," +
		"saved_count,shares_count,reposts_count"
	mediaFields = "id,username,caption,media_type,media_product_type,media_url," +
		"thumbnail_url,timestamp,permalink,like_count,comments_count," + metricFields
)

// Media lists the account's own posts since the given time, with their
// collaborators.
func (c *Client) Media(igUserID, token string, since time.Time) ([]Media, error) {
	return c.listMedia(igUserID+"/media", mediaFields+",collaborators{id,username,invite_status}", token, since)
}

// CollaborativeMedia lists posts other accounts made and invited this
// account to collaborate on.
func (c *Client) CollaborativeMedia(igUserID, token string, since time.Time) ([]Media, error) {
	return c.listMedia(igUserID+"/collaborative_media", mediaFields, token, since)
}

// maxPages stops a runaway loop. 10 pages of 50 is plenty for 3 months.
const maxPages = 10

// listMedia follows Meta's pages (50 posts each) until a post is older than
// since, there are no more pages, or maxPages is reached. Posts come newest
// first.
func (c *Client) listMedia(path, fields, token string, since time.Time) ([]Media, error) {
	params := url.Values{}
	params.Set("fields", fields)
	params.Set("limit", "50")

	var media []Media
	for range maxPages {
		var data struct {
			Data   []Media `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"` // empty on the last page
			} `json:"paging"`
		}
		err := c.get(path, params, token, &data)
		if err != nil {
			return nil, err
		}

		done := data.Paging.Next == ""
		for _, m := range data.Data {
			if m.Timestamp.Before(since) {
				done = true
				continue
			}
			media = append(media, m)
		}
		if done {
			break
		}

		params.Set("after", data.Paging.Cursors.After)
	}

	return media, nil
}
