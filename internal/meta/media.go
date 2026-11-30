package meta

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// A Media is an Instagram post. Counts are nil when Meta leaves them out: views
// never come on photos and carousels, and saves never come on our own posts.
// MediaInsights has both for our own posts.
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

	// Only DiscoveryMedia has this, and only on reels
	ViewCount *int `json:"view_count"`

	Collaborators struct {
		Data []Collaborator `json:"data"`
	} `json:"collaborators"`
}

type Collaborator struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	InviteStatus string `json:"invite_status"` // Accepted, Pending, Declined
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
	photoFields = "id,timestamp,media_url,thumbnail_url"
)

// A MediaPage is one page of posts, newest first. Next is the cursor to pass
// as after for the following page, empty on the last page.
type MediaPage struct {
	Media    []Media
	Next     string
	UsagePct *int // highest rate limit percent, nil if Meta didn't send it
}

// Media lists the account's own posts, with their collaborators.
func (c *Client) Media(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/media", mediaFields+",collaborators{id,username,invite_status}", token, after, 10)
}

// CollaborativeMedia lists posts other accounts made and invited this
// account to collaborate on.
func (c *Client) CollaborativeMedia(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/collaborative_media", mediaFields, token, after, 10)
}

func (c *Client) MediaPhotos(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/media", photoFields, token, after, 50)
}

func (c *Client) CollaborativeMediaPhotos(igUserID, token, after string) (MediaPage, error) {
	return c.listMedia(igUserID+"/collaborative_media", photoFields, token, after, 10)
}

// DiscoveryMedia lists another account's posts through Business Discovery, the
// only place view_count works. It has views on reels whose owner hid their
// likes, which total_views_count doesn't. igUserID is our account.
func (c *Client) DiscoveryMedia(igUserID, username, token, after string) (MediaPage, error) {
	media := "media.limit(25)"
	if after != "" {
		media += ".after(" + after + ")"
	}
	params := url.Values{}
	params.Set("fields", fmt.Sprintf("business_discovery.username(%s){%s{id,timestamp,view_count}}", username, media))

	var data struct {
		BusinessDiscovery struct {
			Media struct {
				Data   []Media `json:"data"`
				Paging struct {
					Cursors struct {
						After string `json:"after"`
					} `json:"cursors"`
				} `json:"paging"`
			} `json:"media"`
		} `json:"business_discovery"`
	}
	usagePct, err := c.getUsage(igUserID, params, token, &data)
	if err != nil {
		return MediaPage{}, err
	}

	found := data.BusinessDiscovery.Media
	page := MediaPage{Media: found.Data, UsagePct: usagePct}
	// An empty page or a repeated cursor is the end of the feed
	if len(found.Data) > 0 && found.Paging.Cursors.After != after {
		page.Next = found.Paging.Cursors.After
	}
	return page, nil
}

// listMedia gets one page of 50 or 10 posts, starting after the given cursor (empty
// for the first page). Meta refuses bigger pages on collaborative_media
// ("Please reduce the amount of data you're asking for").
func (c *Client) listMedia(path, fields, token, after string, limit int) (MediaPage, error) {
	params := url.Values{}
	params.Set("fields", fields)
	params.Set("limit", strconv.Itoa(limit))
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
	usagePct, err := c.getUsage(path, params, token, &data)
	if err != nil {
		return MediaPage{}, err
	}

	page := MediaPage{Media: data.Data, UsagePct: usagePct}
	if data.Paging.Next != "" {
		page.Next = data.Paging.Cursors.After
	}
	return page, nil
}
