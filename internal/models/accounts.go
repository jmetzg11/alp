package models

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// An Account is a connected Instagram professional account. AccessToken is
// the token of the Facebook Page it's linked to, which doesn't expire.
type Account struct {
	ID          int64
	IGUserID    string
	Username    string
	AccessToken string
}

type AccountModelInterface interface {
	Connect(ctx context.Context, companyID int64, fbUserID, pageID, igUserID, username, token string) error
	ForCompany(ctx context.Context, companyID int64) ([]Account, error)
	All(ctx context.Context) ([]Account, error)
	Get(ctx context.Context, id int64) (Account, error)
}

type AccountModel struct {
	DB *pgxpool.Pool
}

// Connect saves the account under the company. If the account is already
// saved (someone else at the company connected it), its token is replaced
// with the new one, so connecting twice is harmless. An account saved under
// another company is left alone and ErrAccountTaken is returned.
func (m *AccountModel) Connect(ctx context.Context, companyID int64, fbUserID, pageID, igUserID, username, token string) error {
	query := `
		INSERT INTO accounts (company_id, ig_user_id, username, page_id, fb_user_id, access_token)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (ig_user_id) DO UPDATE SET
			username     = EXCLUDED.username,
			page_id      = EXCLUDED.page_id,
			fb_user_id   = EXCLUDED.fb_user_id,
			access_token = EXCLUDED.access_token,
			updated_at   = now()
		WHERE accounts.company_id = EXCLUDED.company_id`

	tag, err := m.DB.Exec(ctx, query, companyID, igUserID, username, pageID, fbUserID, token)
	if err != nil {
		return err
	}

	// The WHERE above skipped the update, so the account is another company's
	if tag.RowsAffected() == 0 {
		return ErrAccountTaken
	}
	return nil
}

// ForCompany lists the company's accounts.
func (m *AccountModel) ForCompany(ctx context.Context, companyID int64) ([]Account, error) {
	query := `
		SELECT id, ig_user_id, username, access_token
		FROM accounts
		WHERE company_id = $1
		ORDER BY username`

	rows, err := m.DB.Query(ctx, query, companyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
}

// All lists every account. Only for admins.
func (m *AccountModel) All(ctx context.Context) ([]Account, error) {
	query := `
		SELECT id, ig_user_id, username, access_token
		FROM accounts
		ORDER BY username`

	rows, err := m.DB.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
}

func (m *AccountModel) Get(ctx context.Context, id int64) (Account, error) {
	query := `
		SELECT id, ig_user_id, username, access_token
		FROM accounts
		WHERE id = $1`

	var a Account
	err := m.DB.QueryRow(ctx, query, id).Scan(&a.ID, &a.IGUserID, &a.Username, &a.AccessToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNoRecord
	}
	return a, err
}
