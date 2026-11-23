package mocks

import (
	"context"

	"alp.jmetzg11/internal/models"
)

// TakenIGUserID is an Instagram account another company already connected.
const TakenIGUserID = "taken"

// AccountModel keeps accounts in memory, all of them CompanyID's.
type AccountModel struct {
	Accounts []models.Account
	Err      error // every method returns it when set
}

func (m *AccountModel) Connect(ctx context.Context, companyID int64, fbUserID, pageID, igUserID, username, token string) error {
	if m.Err != nil {
		return m.Err
	}
	if igUserID == TakenIGUserID {
		return models.ErrAccountTaken
	}
	for i, a := range m.Accounts {
		if a.IGUserID == igUserID {
			m.Accounts[i].Username, m.Accounts[i].AccessToken = username, token
			return nil
		}
	}
	m.Accounts = append(m.Accounts, models.Account{
		ID: int64(len(m.Accounts) + 1), IGUserID: igUserID, Username: username, AccessToken: token,
	})
	return nil
}

func (m *AccountModel) ForCompany(ctx context.Context, companyID int64) ([]models.Account, error) {
	if m.Err != nil || companyID != CompanyID {
		return nil, m.Err
	}
	return m.Accounts, nil
}

func (m *AccountModel) All(ctx context.Context) ([]models.Account, error) {
	return m.Accounts, m.Err
}

func (m *AccountModel) Get(ctx context.Context, id int64) (models.Account, error) {
	if m.Err != nil {
		return models.Account{}, m.Err
	}
	for _, a := range m.Accounts {
		if a.ID == id {
			return a, nil
		}
	}
	return models.Account{}, models.ErrNoRecord
}
