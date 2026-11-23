package models

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"
)

// Users live in Supabase Auth (Authentication → Users) with sign-ups turned
// off. Supabase only checks passwords; the app keeps its own session.

type User struct {
	ID    string
	Email string
	Role  string // "admin" or ""
}

type UserModelInterface interface {
	Authenticate(email, password string) (User, error)
}

type UserModel struct {
	url  string
	key  string
	http *http.Client
}

func NewUserModel(url, key string) *UserModel {
	return &UserModel{
		url:  url,
		key:  key,
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

func (m *UserModel) Authenticate(email, password string) (User, error) {
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		return User{}, err
	}

	req, err := http.NewRequest(http.MethodPost, m.url+"/auth/v1/token?grant_type=password", bytes.NewReader(body))
	if err != nil {
		return User{}, err
	}
	req.Header.Set("apikey", m.key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.http.Do(req)
	if err != nil {
		return User{}, err
	}
	defer resp.Body.Close()

	// Supabase answers 400 for a wrong email or password
	if resp.StatusCode == http.StatusBadRequest {
		return User{}, ErrInvalidCredentials
	}
	if resp.StatusCode != http.StatusOK {
		return User{}, fmt.Errorf("supabase sign in: %s", resp.Status)
	}

	// The response also has access and refresh tokens, which we don't need.
	// app_metadata can only be changed by us in SQL, never by the user.
	var data struct {
		User struct {
			ID          string `json:"id"`
			Email       string `json:"email"`
			AppMetadata struct {
				Role string `json:"role"`
			} `json:"app_metadata"`
		} `json:"user"`
	}
	err = json.UnmarshalRead(resp.Body, &data)
	if err != nil {
		return User{}, err
	}

	return User{
		ID:    data.User.ID,
		Email: data.User.Email,
		Role:  data.User.AppMetadata.Role,
	}, nil
}
