package views

import (
	"testing"
	"time"

	"alp.jmetzg11/internal/models"
)

func ptr(n int) *int { return &n }

func TestCommas(t *testing.T) {
	tests := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1,000"},
		{123456, "123,456"},
		{1234567, "1,234,567"},
		{-1234, "-1,234"},
	}

	for _, tt := range tests {
		if got := commas(tt.in); got != tt.want {
			t.Errorf("commas(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCount(t *testing.T) {
	if got := count(nil); got != "—" {
		t.Errorf("count(nil) = %q, want a dash", got)
	}
	if got := count(ptr(0)); got != "0" {
		t.Errorf("count(0) = %q, want 0", got)
	}
	if got := count(ptr(12345)); got != "12,345" {
		t.Errorf("count(12345) = %q", got)
	}
}

func TestPercent(t *testing.T) {
	if got := percent(0.0434, true); got != "4.3%" {
		t.Errorf("got %q, want 4.3%%", got)
	}
	if got := percent(0, false); got != "—" {
		t.Errorf("got %q, want a dash", got)
	}
}

func TestRaw(t *testing.T) {
	if raw(nil) != "" || raw(ptr(1234)) != "1234" {
		t.Errorf("raw = %q, %q", raw(nil), raw(ptr(1234)))
	}
	if rawRate(0, false) != "" || rawRate(0.05, true) != "0.05" {
		t.Errorf("rawRate = %q, %q", rawRate(0, false), rawRate(0.05, true))
	}
}

func TestNYTime(t *testing.T) {
	tests := []struct {
		in   time.Time
		want string
	}{
		{time.Date(2026, 11, 22, 17, 0, 0, 0, time.UTC), "Nov 22, 2026 12:00 PM EST"},
		{time.Date(2026, 7, 4, 17, 30, 0, 0, time.UTC), "Jul 4, 2026 1:30 PM EDT"},
	}

	for _, tt := range tests {
		if got := nyTime(tt.in); got != tt.want {
			t.Errorf("nyTime(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPostDate(t *testing.T) {
	d := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	if got := postDate(d, false); got != "Nov 2" {
		t.Errorf("got %q", got)
	}
	if got := postDate(d, true); got != "Nov 2, 2026" {
		t.Errorf("got %q", got)
	}
}

func TestSpansYears(t *testing.T) {
	post := func(year int) models.IGPost {
		return models.IGPost{PostedAt: time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC)}
	}

	if spansYears(nil) {
		t.Error("no posts don't span years")
	}
	if spansYears([]models.IGPost{post(2026), post(2026)}) {
		t.Error("one year doesn't span years")
	}
	if !spansYears([]models.IGPost{post(2026), post(2025)}) {
		t.Error("2026 back to 2025 spans years")
	}
}

func TestImage(t *testing.T) {
	if got := image(models.IGPost{MediaURL: "photo.jpg"}); got != "photo.jpg" {
		t.Errorf("photo: got %q", got)
	}
	if got := image(models.IGPost{MediaURL: "video.mp4", ThumbnailURL: "thumb.jpg"}); got != "thumb.jpg" {
		t.Errorf("video: got %q, want the thumbnail", got)
	}
}
