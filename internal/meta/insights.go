package meta

import (
	"net/url"
	"strconv"
	"time"
	_ "time/tzdata" // the Docker image has no timezone files
)

// Meta's insights days run on Pacific time. Days are passed around as midnight
// UTC on that date, so the date doesn't shift when they're formatted.
var pacific = loadPacific()

func loadPacific() *time.Location {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(err)
	}
	return loc
}

// Yesterday is the last full day on Meta's clock.
func Yesterday(now time.Time) time.Time {
	y, m, d := now.In(pacific).Date()
	return time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC)
}

// pacificTime is the given hour on day, Pacific, as a Unix time for since and
// until. It's one call so daylight saving is handled in one place.
func pacificTime(day time.Time, hour int) string {
	y, m, d := day.Date()
	return strconv.FormatInt(time.Date(y, m, d, hour, 0, 0, 0, pacific).Unix(), 10)
}

// setDay limits a call to one day. Meta stamps each day's value with the
// midnight that ended it and counts every stamp from since to until, both
// included, so 1am to 1am the next day holds exactly this day's value.
func setDay(params url.Values, day time.Time) {
	params.Set("since", pacificTime(day, 1))
	params.Set("until", pacificTime(day.AddDate(0, 0, 1), 1))
}

// FollowersCount is how many followers the account has right now. Meta can't
// say how many it had on an earlier day.
func (c *Client) FollowersCount(igUserID, token string) (int, error) {
	params := url.Values{}
	params.Set("fields", "followers_count")

	var data struct {
		FollowersCount int `json:"followers_count"`
	}
	err := c.get(igUserID, params, token, &data)
	return data.FollowersCount, err
}

// NewFollowers is the day's follows minus unfollows, nil if Meta doesn't have
// it yet. Meta only keeps the last 30 days and refuses anything older.
func (c *Client) NewFollowers(igUserID, token string, day time.Time) (*int, error) {
	params := url.Values{}
	params.Set("metric", "follows_and_unfollows")
	params.Set("metric_type", "total_value")
	params.Set("breakdown", "follow_type")
	params.Set("period", "day")
	setDay(params, day)

	var data struct {
		Data []struct {
			TotalValue struct {
				Breakdowns []struct {
					Results []struct {
						DimensionValues []string `json:"dimension_values"`
						Value           int      `json:"value"`
					} `json:"results"`
				} `json:"breakdowns"`
			} `json:"total_value"`
		} `json:"data"`
	}
	err := c.get(igUserID+"/insights", params, token, &data)
	if err != nil {
		return nil, err
	}

	if len(data.Data) == 0 || len(data.Data[0].TotalValue.Breakdowns) == 0 {
		return nil, nil
	}

	net := 0
	for _, r := range data.Data[0].TotalValue.Breakdowns[0].Results {
		if len(r.DimensionValues) == 0 {
			continue
		}
		switch r.DimensionValues[0] {
		case "FOLLOWER":
			net += r.Value
		case "NON_FOLLOWER":
			net -= r.Value
		}
	}
	return &net, nil
}

// DayTotals is the day's views and interactions, nil for any Meta doesn't have
// yet. These only come as one total per call, so a day takes a call of its own.
func (c *Client) DayTotals(igUserID, token string, day time.Time) (views, interactions *int, err error) {
	params := url.Values{}
	params.Set("metric", "views,total_interactions")
	params.Set("metric_type", "total_value")
	params.Set("period", "day")
	setDay(params, day)

	var data struct {
		Data []struct {
			Name       string `json:"name"`
			TotalValue struct {
				Value int `json:"value"`
			} `json:"total_value"`
		} `json:"data"`
	}
	err = c.get(igUserID+"/insights", params, token, &data)
	if err != nil {
		return nil, nil, err
	}

	for _, m := range data.Data {
		value := m.TotalValue.Value
		switch m.Name {
		case "views":
			views = &value
		case "total_interactions":
			interactions = &value
		}
	}
	return views, interactions, nil
}

// MediaInsights is a post's lifetime views and saves, nil for any Meta doesn't
// send. It only works on our own posts: anyone else's is a permission error.
func (c *Client) MediaInsights(mediaID, token string) (views, saves *int, err error) {
	params := url.Values{}
	params.Set("metric", "views,saved")

	var data struct {
		Data []struct {
			Name   string `json:"name"`
			Values []struct {
				Value int `json:"value"`
			} `json:"values"`
		} `json:"data"`
	}
	err = c.get(mediaID+"/insights", params, token, &data)
	if err != nil {
		return nil, nil, err
	}

	for _, m := range data.Data {
		if len(m.Values) == 0 {
			continue
		}
		value := m.Values[0].Value
		switch m.Name {
		case "views":
			views = &value
		case "saved":
			saves = &value
		}
	}
	return views, saves, nil
}
