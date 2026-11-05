package meta

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// Instagram API with Facebook Login. Every call goes to graph.facebook.com,
// not graph.instagram.com, because only this setup has collaborative_media,
// collaborators and the total_* counts.
const (
	version  = "v26.0"
	graphURL = "https://graph.facebook.com/" + version
	loginURL = "https://www.facebook.com/" + version + "/dialog/oauth"
)

// ErrInvalidToken means Meta rejected the token (error code 190): it expired,
// the user removed the app, or changed their password. The user has to
// connect again.
var ErrInvalidToken = errors.New("meta: invalid access token")

// ErrRateLimited means Meta is refusing calls for now (error code 4 for the
// app, 17 for the user, 80002 for the Instagram account). Every call after it
// would fail too.
var ErrRateLimited = errors.New("meta: rate limited")

type Client struct {
	appID       string
	appSecret   string
	configID    string
	redirectURL string
	http        *http.Client
}

func New(appID, appSecret, configID, redirectURL string) *Client {
	return &Client{
		appID:       appID,
		appSecret:   appSecret,
		configID:    configID,
		redirectURL: redirectURL,
		http:        &http.Client{Timeout: 45 * time.Second},
	}
}

// proof is the appsecret_proof Meta requires on every call when "Require App
// Secret" is on. A stolen token is useless without the app secret.
func (c *Client) proof(token string) string {
	mac := hmac.New(sha256.New, []byte(c.appSecret))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// get calls GET graphURL/path and decodes the JSON response into dst.
// If token is set it's sent with its appsecret_proof.
func (c *Client) get(path string, params url.Values, token string, dst any) error {
	_, err := c.getUsage(path, params, token, dst)
	return err
}

// getUsage is get that also returns the rate limit percent from logUsage.
func (c *Client) getUsage(path string, params url.Values, token string, dst any) (*int, error) {
	if params == nil {
		params = url.Values{}
	}
	if token != "" {
		params.Set("access_token", token)
		params.Set("appsecret_proof", c.proof(token))
	}

	resp, err := c.http.Get(graphURL + "/" + path + "?" + params.Encode())
	if err != nil {
		// The *url.Error holds the full URL, which has the token or app
		// secret in it. Unwrap it so secrets never end up in the logs.
		return nil, fmt.Errorf("meta: GET %s: %w", path, errors.Unwrap(err))
	}
	defer resp.Body.Close()

	// Logged so we can see real usage before tuning the sync schedules.
	var usagePct *int
	if h := resp.Header.Get("X-Business-Use-Case-Usage"); h != "" {
		usagePct = logUsage(path, h)
	}
	// The app's own limit, the one behind error code 4
	if h := resp.Header.Get("X-App-Usage"); h != "" {
		slog.Info("app usage", "path", path, "usage", h)
	}

	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Code    int    `json:"code"`
			} `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		switch e.Error.Code {
		case 190:
			return usagePct, ErrInvalidToken
		case 4, 17, 80002:
			return usagePct, fmt.Errorf("%w: %s (code %d)", ErrRateLimited, e.Error.Message, e.Error.Code)
		}
		return usagePct, fmt.Errorf("meta: GET %s: %s: %s (code %d)", path, resp.Status, e.Error.Message, e.Error.Code)
	}

	return usagePct, json.NewDecoder(resp.Body).Decode(dst)
}

// logUsage logs Meta's X-Business-Use-Case-Usage header: the percent of each
// rate limit used so far, keyed by business ID. Meta throttles at 100. It
// returns the highest percent, or nil if the header can't be read.
func logUsage(path, header string) *int {
	var usage map[string][]struct {
		CallCount  int `json:"call_count"`
		CPUTime    int `json:"total_cputime"`
		TotalTime  int `json:"total_time"`
		RegainMins int `json:"estimated_time_to_regain_access"`
	}
	if err := json.Unmarshal([]byte(header), &usage); err != nil {
		slog.Warn("meta usage", "path", path, "header", header)
		return nil
	}

	var peak *int
	for _, limits := range usage {
		for _, l := range limits {
			slog.Info("meta usage", "path", path,
				"calls_pct", l.CallCount, "cpu_pct", l.CPUTime,
				"time_pct", l.TotalTime, "regain_mins", l.RegainMins)

			pct := max(l.CallCount, l.CPUTime, l.TotalTime)
			if peak == nil || pct > *peak {
				peak = &pct
			}
		}
	}
	return peak
}
