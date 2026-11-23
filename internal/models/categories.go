package models

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A Category is a named group of collab partners.
type Category struct {
	ID      int64
	Name    string
	Members []string // usernames, sorted
}

type CategoryModelInterface interface {
	All(ctx context.Context) ([]Category, error)
	Insert(ctx context.Context, name string) error
	Rename(ctx context.Context, id int64, name string) error
	Delete(ctx context.Context, id int64) error
	AddMember(ctx context.Context, id int64, username string) error
	RemoveMember(ctx context.Context, id int64, username string) error
	Usernames(ctx context.Context, ids []int64) ([]string, error)
}

type CategoryModel struct {
	DB *pgxpool.Pool
}

// All lists every category by name, with its members. LEFT JOIN keeps the
// empty ones, and FILTER leaves them with no members instead of one NULL.
func (m *CategoryModel) All(ctx context.Context) ([]Category, error) {
	query := `
		SELECT c.id, c.name,
			COALESCE(array_agg(cm.username ORDER BY cm.username) FILTER (WHERE cm.username IS NOT NULL), '{}')
		FROM categories c
		LEFT JOIN category_members cm ON cm.category_id = c.id
		GROUP BY c.id
		ORDER BY c.name`

	rows, err := m.DB.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Category, error) {
		var c Category
		err := row.Scan(&c.ID, &c.Name, &c.Members)
		return c, err
	})
}

// Insert adds a category, or returns ErrDuplicateName if one already has
// that name.
func (m *CategoryModel) Insert(ctx context.Context, name string) error {
	_, err := m.DB.Exec(ctx, `INSERT INTO categories (name) VALUES ($1)`, name)
	return duplicateName(err)
}

// duplicateName turns a unique violation on the name into ErrDuplicateName.
func duplicateName(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return ErrDuplicateName
	}
	return err
}

// Rename changes a category's name, or returns ErrDuplicateName if another
// category has it.
func (m *CategoryModel) Rename(ctx context.Context, id int64, name string) error {
	_, err := m.DB.Exec(ctx, `UPDATE categories SET name = $2 WHERE id = $1`, id, name)
	return duplicateName(err)
}

// Delete removes a category. Its members go with it (ON DELETE CASCADE).
func (m *CategoryModel) Delete(ctx context.Context, id int64) error {
	_, err := m.DB.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
	return err
}

// AddMember puts a partner in a category. Adding them twice does nothing.
func (m *CategoryModel) AddMember(ctx context.Context, id int64, username string) error {
	query := `
		INSERT INTO category_members (category_id, username)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`

	_, err := m.DB.Exec(ctx, query, id, username)
	return err
}

func (m *CategoryModel) RemoveMember(ctx context.Context, id int64, username string) error {
	_, err := m.DB.Exec(ctx, `DELETE FROM category_members WHERE category_id = $1 AND username = $2`, id, username)
	return err
}

// Usernames is everyone in any of the categories, for the Analysis filter.
func (m *CategoryModel) Usernames(ctx context.Context, ids []int64) ([]string, error) {
	query := `SELECT DISTINCT username FROM category_members WHERE category_id = ANY($1) ORDER BY username`

	rows, err := m.DB.Query(ctx, query, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
