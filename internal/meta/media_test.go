package meta

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTimeUnmarshal(t *testing.T) {
	var got struct {
		T Time `json:"t"`
	}
	err := json.Unmarshal([]byte(`{"t":"2026-10-22T03:58:17+0000"}`), &got)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 10, 22, 3, 58, 17, 0, time.UTC); !got.T.Equal(want) {
		t.Errorf("got %v, want %v", got.T, want)
	}

	err = json.Unmarshal([]byte(`{"t":"Oct 22"}`), &got)
	if err == nil {
		t.Error("want an error for a bad timestamp")
	}
}

func TestLikesAndComments(t *testing.T) {
	m := Media{LikeCount: ptr(1), CommentsCount: ptr(2)}
	if !intEqual(m.Likes(), ptr(1)) || !intEqual(m.Comments(), ptr(2)) {
		t.Errorf("without totals: %v %v, want 1 2", deref(m.Likes()), deref(m.Comments()))
	}

	m.TotalLikeCount, m.TotalCommentsCount = ptr(10), ptr(20)
	if !intEqual(m.Likes(), ptr(10)) || !intEqual(m.Comments(), ptr(20)) {
		t.Errorf("with totals: %v %v, want 10 20", deref(m.Likes()), deref(m.Comments()))
	}
}

func TestMedia(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/ig1/media" || q.Get("limit") != "10" || !strings.Contains(q.Get("fields"), "collaborators{") {
			t.Errorf("unexpected request %s", r.URL)
		}

		switch q.Get("after") {
		case "":
			w.Write([]byte(`{
				"data":[{
					"id":"m1","username":"alppouch","media_product_type":"REELS",
					"timestamp":"2026-11-01T12:00:00+0000","total_like_count":5,"total_views_count":100,
					"collaborators":{"data":[{"id":"p1","username":"amy","invite_status":"Accepted"}]}
				}],
				"paging":{"cursors":{"after":"c1"},"next":"https://graph.facebook.com/next"}
			}`))
		case "c1":
			// The last page still has a cursor, but no next
			w.Write([]byte(`{"data":[{"id":"m2","timestamp":"2026-10-01T12:00:00+0000"}],"paging":{"cursors":{"after":"c2"}}}`))
		}
	})

	page, err := c.Media("ig1", testToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Next != "c1" || len(page.Media) != 1 {
		t.Fatalf("first page = %+v, want one post and next c1", page)
	}
	m := page.Media[0]
	if m.ID != "m1" || !intEqual(m.Likes(), ptr(5)) || !intEqual(m.TotalViewsCount, ptr(100)) ||
		!m.Timestamp.Equal(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("post = %+v", m)
	}
	if got := m.Collaborators.Data; len(got) != 1 || got[0] != (Collaborator{ID: "p1", Username: "amy", InviteStatus: "Accepted"}) {
		t.Errorf("collaborators = %+v", got)
	}

	page, err = c.Media("ig1", testToken, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if page.Next != "" || len(page.Media) != 1 {
		t.Errorf("last page = %+v, want one post and no next", page)
	}
}

func TestCollaborativeMedia(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ig1/collaborative_media" || strings.Contains(r.URL.Query().Get("fields"), "collaborators") {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.Write([]byte(`{"data":[{"id":"m1","username":"bob","timestamp":"2026-11-01T12:00:00+0000"}]}`))
	})

	page, err := c.CollaborativeMedia("ig1", testToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Media) != 1 || page.Media[0].Username != "bob" || page.Next != "" {
		t.Errorf("got %+v", page)
	}
}

func TestMediaPhotos(t *testing.T) {
	tests := []struct {
		name  string
		list  func(c *Client) (MediaPage, error)
		path  string
		limit string
	}{
		{"own", func(c *Client) (MediaPage, error) { return c.MediaPhotos("ig1", testToken, "") }, "/ig1/media", "50"},
		{"collabs", func(c *Client) (MediaPage, error) { return c.CollaborativeMediaPhotos("ig1", testToken, "") }, "/ig1/collaborative_media", "10"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.Path != tt.path || q.Get("limit") != tt.limit || q.Get("fields") != photoFields {
					t.Errorf("unexpected request %s", r.URL)
				}
				w.Write([]byte(`{"data":[{"id":"m1","timestamp":"2026-11-01T12:00:00+0000","media_url":"https://cdn/new.jpg"}]}`))
			})

			page, err := tt.list(c)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Media) != 1 || page.Media[0].MediaURL != "https://cdn/new.jpg" {
				t.Errorf("got %+v", page)
			}
		})
	}
}

func TestDiscoveryMedia(t *testing.T) {
	var gotFields string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ig1" {
			t.Errorf("path = %s, want our account", r.URL.Path)
		}
		gotFields = r.URL.Query().Get("fields")

		switch {
		case strings.Contains(gotFields, ".after(empty)"):
			w.Write([]byte(`{"business_discovery":{"media":{"data":[]}}}`))
		case strings.Contains(gotFields, ".after(c1)"):
			// Meta hands back the same cursor at the end of a feed
			w.Write([]byte(`{"business_discovery":{"media":{"data":[{"id":"b2","timestamp":"2026-10-01T12:00:00+0000"}],"paging":{"cursors":{"after":"c1"}}}}}`))
		default:
			w.Write([]byte(`{"business_discovery":{"media":{
				"data":[{"id":"b1","timestamp":"2026-11-01T12:00:00+0000","view_count":500}],
				"paging":{"cursors":{"after":"c1"}}}}}`))
		}
	})

	page, err := c.DiscoveryMedia("ig1", "bob", testToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "business_discovery.username(bob){media.limit(25){id,timestamp,view_count}}"; gotFields != want {
		t.Errorf("fields = %q, want %q", gotFields, want)
	}
	if page.Next != "c1" || len(page.Media) != 1 || !intEqual(page.Media[0].ViewCount, ptr(500)) {
		t.Errorf("first page = %+v", page)
	}

	page, err = c.DiscoveryMedia("ig1", "bob", testToken, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if page.Next != "" {
		t.Errorf("repeated cursor: Next = %q, want the end", page.Next)
	}

	page, err = c.DiscoveryMedia("ig1", "bob", testToken, "empty")
	if err != nil {
		t.Fatal(err)
	}
	if page.Next != "" {
		t.Errorf("empty page: Next = %q, want the end", page.Next)
	}
}
