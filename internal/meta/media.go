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

// A MediaPage is one page of posts, newest first. Next is the cursor to pass
// as after for the following page, empty on the last page.
type MediaPage struct {
	Media []Media
	Next  string
}

// Media lists the account's own posts, with their collaborators.
func (c *Client) Media(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/media", mediaFields+",collaborators{id,username,invite_status}", token, after)
}

// CollaborativeMedia lists posts other accounts made and invited this
// account to collaborate on.
func (c *Client) CollaborativeMedia(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/collaborative_media", mediaFields, token, after)
}

// listMedia gets one page of 10 posts, starting after the given cursor (empty
// for the first page). Meta refuses bigger pages on collaborative_media
// ("Please reduce the amount of data you're asking for").
func (c *Client) listMedia(path, fields, token, after string) (MediaPage, error) {
	params := url.Values{}
	params.Set("fields", fields)
	params.Set("limit", "10")
	if after != "" {
		params.Set("after", after)
	}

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
		return MediaPage{}, err
	}

	page := MediaPage{Media: data.Data}
	if data.Paging.Next != "" {
		page.Next = data.Paging.Cursors.After
	}
	return page, nil
}
