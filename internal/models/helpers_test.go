package models

import (
	"slices"
	"testing"
	"time"
)

func TestPeriodStart(t *testing.T) {
	tests := []struct {
		period string
		today  string
		want   string
		ok     bool
	}{
		{"ytd", "2026-11-29", "2026-01-01", true},
		{"qtd", "2026-11-29", "2026-10-01", true},
		{"qtd", "2026-03-31", "2026-01-01", true},
		{"qtd", "2026-04-01", "2026-04-01", true},
		{"mtd", "2026-11-29", "2026-11-01", true},
		{"mtd", "2026-11-01", "2026-11-01", true},
		{"", "2026-11-29", "", false},
		{"wtd", "2026-11-29", "", false},
	}

	for _, tt := range tests {
		got, ok := PeriodStart(tt.period, date(tt.today))
		if ok != tt.ok || (ok && !got.Equal(date(tt.want))) {
			t.Errorf("PeriodStart(%q, %s) = %s, %v; want %s, %v", tt.period, tt.today, got.Format(time.DateOnly), ok, tt.want, tt.ok)
		}
	}
}

func TestMatchingPeriods(t *testing.T) {
	tests := []struct {
		name       string
		start, end string
		latest     string
		want       []string
	}{
		{"year to date", "2026-01-01", "2026-11-29", "2026-11-29", []string{"ytd"}},
		{"quarter to date", "2026-10-01", "2026-11-29", "2026-11-29", []string{"qtd"}},
		{"month to date", "2026-11-01", "2026-11-29", "2026-11-29", []string{"mtd"}},
		{"October: quarter and month are the same", "2026-10-01", "2026-10-15", "2026-10-15", []string{"qtd", "mtd"}},
		{"January: all three are the same", "2026-01-01", "2026-01-05", "2026-01-05", []string{"ytd", "qtd", "mtd"}},
		{"ends before latest", "2026-11-01", "2026-11-20", "2026-11-29", nil},
		{"some other range", "2026-11-02", "2026-11-29", "2026-11-29", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchingPeriods(date(tt.start), date(tt.end), date(tt.latest))
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
