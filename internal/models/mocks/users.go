package mocks

import (
	"context"
	"errors"

	"alp.jmetzg11/internal/models"
)

// The logins UserModel knows. Both use Password.
const (
	Password    = "pa$$word"
	AliceEmail  = "alice@alp.com"  // an admin in company 1
	BobEmail    = "bob@alp.com"    // a client in company 1
	NobodyEmail = "nobody@alp.com" // not in any company yet
	BrokenEmail = "broken@alp.com" // fails like Supabase being down
	AliceID     = "alice-id"
	BobID       = "bob-id"
	NobodyID    = "nobody-id"
	CompanyID   = int64(1)
)

type UserModel struct{}

func (m *UserModel) Authenticate(email, password string) (models.User, error) {
	switch {
	case email == BrokenEmail:
		return models.User{}, errors.New("supabase sign in: 503 Service Unavailable")
	case password != Password:
		return models.User{}, models.ErrInvalidCredentials
	case email == AliceEmail:
		return models.User{ID: AliceID, Email: email, Role: "admin"}, nil
	case email == BobEmail:
		return models.User{ID: BobID, Email: email}, nil
	case email == NobodyEmail:
		return models.User{ID: NobodyID, Email: email}, nil
	}
	return models.User{}, models.ErrInvalidCredentials
}

type CompanyModel struct{}

func (m *CompanyModel) ForUser(ctx context.Context, userID string) (int64, error) {
	if userID == AliceID || userID == BobID {
		return CompanyID, nil
	}
	return 0, models.ErrNoRecord
}
