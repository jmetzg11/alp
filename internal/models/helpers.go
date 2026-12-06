package models

import (
	"time"
	_ "time/tzdata" // the Docker image has no timezone files
)

// NewYork is the time zone the site shows times in.
var NewYork = loadNewYork()

func loadNewYork() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}

// The shortcuts beside the date pickers. Each runs from the start of its
// year, quarter, or month through today.
var Periods = []string{"ytd", "qtd", "mtd"}

func PeriodStart(period string, today time.Time) (time.Time, bool) {
	y, m, _ := today.Date()
	switch period {
	case "ytd":
		m = time.January
	case "qtd":
		m = (m-1)/3*3 + 1
	case "mtd":
	default:
		return time.Time{}, false
	}
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), true
}

// MatchingPeriods are the periods that cover exactly start through end, for
// highlighting their buttons. latest is where a period ends: today, or the
// last day with data. Early in a month or quarter several can match.
func MatchingPeriods(start, end, latest time.Time) []string {
	var matches []string
	for _, p := range Periods {
		periodStart, _ := PeriodStart(p, latest)
		if start.Equal(periodStart) && end.Equal(latest) {
			matches = append(matches, p)
		}
	}
	return matches
}

func today() time.Time {
	return time.Now().UTC().Truncate(24 * time.Hour)
}
