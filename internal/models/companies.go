package models

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CompanyModelInterface interface {
	ForUser(ctx context.Context, userID string) (int64, error)
}

type CompanyModel struct {
	DB *pgxpool.Pool
}

// ForUser returns the ID of the company the user belongs to, or ErrNoRecord
// if they haven't been added to one yet.
func (m *CompanyModel) ForUser(ctx context.Context, userID string) (int64, error) {
	query := `SELECT company_id FROM company_users WHERE user_id = $1`

	var id int64
	err := m.DB.QueryRow(ctx, query, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoRecord
	}
	return id, err
}
