package meta

import "net/url"

// Connecting an Instagram account:
//  1. Send the user to LoginURL. They log in to Facebook and pick their Pages.
//  2. Facebook redirects back with a code. ExchangeCode turns it into a
//     short-lived user token (about 1 hour).
//  3. LongLivedToken swaps that for a long-lived user token (about 60 days).
//  4. Pages, called with the long-lived token, returns each Page's own token.
//     Those don't expire, so they're what we save.

type Page struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AccessToken string `json:"access_token"`
	// Empty ID if the Page has no Instagram professional account linked
	Instagram struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	} `json:"instagram_business_account"`
}

// LoginURL is the Facebook Login for Business dialog. The configuration
// (config_id) sets the permissions, so there's no scope. state is a random
// value we check in the callback, so nobody can forge it.
func (c *Client) LoginURL(state string) string {
	params := url.Values{}
	params.Set("client_id", c.appID)
	params.Set("redirect_uri", c.redirectURL)
	params.Set("config_id", c.configID)
	params.Set("response_type", "code")
	params.Set("state", state)
	return loginURL + "?" + params.Encode()
}

// ExchangeCode turns the code from the callback into a short-lived user token.
// redirect_uri must match the one in LoginURL exactly.
func (c *Client) ExchangeCode(code string) (string, error) {
	params := url.Values{}
	params.Set("client_id", c.appID)
	params.Set("client_secret", c.appSecret)
	params.Set("redirect_uri", c.redirectURL)
	params.Set("code", code)

	var data struct {
		AccessToken string `json:"access_token"`
	}
	err := c.get("oauth/access_token", params, "", &data)
	return data.AccessToken, err
}

// LongLivedToken swaps a short-lived user token for a long-lived one.
func (c *Client) LongLivedToken(token string) (string, error) {
	params := url.Values{}
	params.Set("grant_type", "fb_exchange_token")
	params.Set("client_id", c.appID)
	params.Set("client_secret", c.appSecret)
	params.Set("fb_exchange_token", token)

	var data struct {
		AccessToken string `json:"access_token"`
	}
	err := c.get("oauth/access_token", params, "", &data)
	return data.AccessToken, err
}

// Me returns the Facebook user ID of whoever the token belongs to.
func (c *Client) Me(token string) (string, error) {
	params := url.Values{}
	params.Set("fields", "id")

	var data struct {
		ID string `json:"id"`
	}
	err := c.get("me", params, token, &data)
	return data.ID, err
}

// Pages lists the Pages the user granted us, each with its own token and
// linked Instagram account.
func (c *Client) Pages(token string) ([]Page, error) {
	params := url.Values{}
	params.Set("fields", "id,name,access_token,instagram_business_account{id,username}")
	params.Set("limit", "100")

	var data struct {
		Data []Page `json:"data"`
	}
	err := c.get("me/accounts", params, token, &data)
	return data.Data, err
}
