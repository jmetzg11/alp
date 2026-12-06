package models

import (
	"context"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A PageView is one page a client opened. The fields are in the order Between
// selects them.
type PageView struct {
	VisitorID string
	UserID    string
	Email     string // filled in by Between
	UserAgent string
	Path      string
	CreatedAt time.Time
}

type PageViewModelInterface interface {
	Insert(ctx context.Context, v PageView) error
	Between(ctx context.Context, from, to time.Time) ([]PageView, error)
}

// A UsageFilter is the days /usage shows, End included. The days start at
// midnight in now's time zone.
type UsageFilter struct {
	Start, End time.Time
}

// ParseUsageFilter defaults to the last 30 days through today.
func ParseUsageFilter(query url.Values, now time.Time) UsageFilter {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	var f UsageFilter
	var err error
	f.End, err = time.ParseInLocation(time.DateOnly, query.Get("end"), loc)
	if err != nil {
		f.End = today
	}
	f.Start, err = time.ParseInLocation(time.DateOnly, query.Get("start"), loc)
	if err != nil || f.Start.After(f.End) {
		f.Start = f.End.AddDate(0, 0, -29)
	}
	return f
}

type PageViewModel struct {
	DB *pgxpool.Pool
}

func (m *PageViewModel) Insert(ctx context.Context, v PageView) error {
	query := `INSERT INTO page_views (visitor_id, user_id, user_agent, path) VALUES ($1, $2, $3, $4)`
	_, err := m.DB.Exec(ctx, query, v.VisitorID, v.UserID, v.UserAgent, v.Path)
	return err
}

// Between is the views from from up to, but not including, to.
func (m *PageViewModel) Between(ctx context.Context, from, to time.Time) ([]PageView, error) {
	query := `
		SELECT p.visitor_id, p.user_id::text, COALESCE(u.email, ''), p.user_agent, p.path, p.created_at
		FROM page_views p
		LEFT JOIN auth.users u ON u.id = p.user_id
		WHERE p.created_at >= $1 AND p.created_at < $2
		ORDER BY p.created_at, p.id`

	rows, err := m.DB.Query(ctx, query, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PageView])
}

// A Visitor is one browser. Everyone shares a login, so this is the closest
// thing to a person.
type Visitor struct {
	ID        string
	Email     string // the login it used last
	UserAgent string // the latest one
	FirstSeen time.Time
	LastSeen  time.Time
	Views     []PageView     // oldest first
	Daily     map[string]int // views per day in loc, keyed by time.DateOnly
}

// Visitors groups views (oldest first) by browser, most recently seen first.
func Visitors(views []PageView, loc *time.Location) []Visitor {
	var visitors []Visitor
	index := map[string]int{}
	for _, v := range views {
		i, ok := index[v.VisitorID]
		if !ok {
			i = len(visitors)
			index[v.VisitorID] = i
			visitors = append(visitors, Visitor{ID: v.VisitorID, FirstSeen: v.CreatedAt, Daily: map[string]int{}})
		}
		vis := &visitors[i]
		vis.Email = v.Email
		vis.UserAgent = v.UserAgent
		vis.LastSeen = v.CreatedAt
		vis.Views = append(vis.Views, v)
		vis.Daily[v.CreatedAt.In(loc).Format(time.DateOnly)]++
	}
	slices.SortFunc(visitors, func(a, b Visitor) int { return b.LastSeen.Compare(a.LastSeen) })
	return visitors
}
