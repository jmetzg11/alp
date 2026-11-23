package mocks

import (
	"context"
	"slices"

	"alp.jmetzg11/internal/models"
)

type CategoryModel struct {
	Categories []models.Category
	Err        error // every method returns it when set
}

func (m *CategoryModel) All(ctx context.Context) ([]models.Category, error) {
	return m.Categories, m.Err
}

func (m *CategoryModel) Insert(ctx context.Context, name string) error {
	if m.Err != nil {
		return m.Err
	}
	if m.find(name) != -1 {
		return models.ErrDuplicateName
	}
	var id int64
	for _, c := range m.Categories {
		id = max(id, c.ID)
	}
	m.Categories = append(m.Categories, models.Category{ID: id + 1, Name: name})
	return nil
}

func (m *CategoryModel) Rename(ctx context.Context, id int64, name string) error {
	if m.Err != nil {
		return m.Err
	}
	if i := m.find(name); i != -1 && m.Categories[i].ID != id {
		return models.ErrDuplicateName
	}
	if i := m.index(id); i != -1 {
		m.Categories[i].Name = name
	}
	return nil
}

func (m *CategoryModel) Delete(ctx context.Context, id int64) error {
	if m.Err != nil {
		return m.Err
	}
	if i := m.index(id); i != -1 {
		m.Categories = slices.Delete(m.Categories, i, i+1)
	}
	return nil
}

func (m *CategoryModel) AddMember(ctx context.Context, id int64, username string) error {
	if m.Err != nil {
		return m.Err
	}
	if i := m.index(id); i != -1 && !slices.Contains(m.Categories[i].Members, username) {
		m.Categories[i].Members = append(m.Categories[i].Members, username)
		slices.Sort(m.Categories[i].Members)
	}
	return nil
}

func (m *CategoryModel) RemoveMember(ctx context.Context, id int64, username string) error {
	if m.Err != nil {
		return m.Err
	}
	if i := m.index(id); i != -1 {
		m.Categories[i].Members = slices.DeleteFunc(m.Categories[i].Members, func(s string) bool { return s == username })
	}
	return nil
}

func (m *CategoryModel) Usernames(ctx context.Context, ids []int64) ([]string, error) {
	var names []string
	for _, c := range m.Categories {
		if slices.Contains(ids, c.ID) {
			names = append(names, c.Members...)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), m.Err
}

func (m *CategoryModel) find(name string) int {
	return slices.IndexFunc(m.Categories, func(c models.Category) bool { return c.Name == name })
}

func (m *CategoryModel) index(id int64) int {
	return slices.IndexFunc(m.Categories, func(c models.Category) bool { return c.ID == id })
}
