package views

import (
	"strconv"
	"time"
	_ "time/tzdata"

	"alp.jmetzg11/internal/models"
)

var newYork = loadNewYork()

func loadNewYork() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}

func nyTime(t time.Time) string {
	return t.In(newYork).Format("Jan 2, 2006 3:04 PM MST")
}

// count shows a dash when Meta didn't send the number (hidden or not
// available for this post), so it isn't mistaken for zero.
func count(n *int) string {
	if n == nil {
		return "—"
	}
	return commas(*n)
}

// commas writes 1234567 as 1,234,567.
func commas(n int) string {
	if n < 0 {
		return "-" + commas(-n)
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// percent shows an engagement rate like 4.3%, or a dash when there were no
// views to divide by.
func percent(rate float64, ok bool) string {
	if !ok {
		return "—"
	}
	return strconv.FormatFloat(rate*100, 'f', 1, 64) + "%"
}

func raw(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

func rawRate(rate float64, ok bool) string {
	if !ok {
		return ""
	}
	return strconv.FormatFloat(rate, 'f', -1, 64)
}

func postDate(t time.Time, withYear bool) string {
	if withYear {
		return t.Format("Jan 2, 2006")
	}
	return t.Format("Jan 2")
}

// spansYears is true when the posts aren't all from one year. They're newest
// first, so the ends are enough.
func spansYears(posts []models.IGPost) bool {
	return len(posts) > 0 && posts[0].PostedAt.Year() != posts[len(posts)-1].PostedAt.Year()
}

// image is the picture to show: the thumbnail for videos, the media itself
// otherwise.
func image(p models.IGPost) string {
	if p.ThumbnailURL != "" {
		return p.ThumbnailURL
	}
	return p.MediaURL
}
