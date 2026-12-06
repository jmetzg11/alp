package mocks

import (
	"context"
	"sync"
	"time"

	"alp.jmetzg11/internal/models"
)

// Insert runs in a goroutine after each page, hence the mutex.
type PageViewModel struct {
	mu    sync.Mutex
	Views []models.PageView // Between returns the ones in range; Insert appends
	Err   error             // every method returns it when set
}

func (m *PageViewModel) Insert(ctx context.Context, v models.PageView) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.Views = append(m.Views, v)
	return nil
}

func (m *PageViewModel) Between(ctx context.Context, from, to time.Time) ([]models.PageView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var views []models.PageView
	for _, v := range m.Views {
		if !v.CreatedAt.Before(from) && v.CreatedAt.Before(to) {
			views = append(views, v)
		}
	}
	return views, m.Err
}
