package mocks

import (
	"context"
	"time"

	"alp.jmetzg11/internal/models"
)

type SyncRunModel struct {
	Runs []models.SyncRun // Recent returns them; Start appends and Update replaces
	Last *time.Time       // what LastSuccess returns
	Err  error            // every method returns it when set
}

func (m *SyncRunModel) Start(ctx context.Context, r models.SyncRun) (int64, error) {
	if m.Err != nil {
		return 0, m.Err
	}
	r.ID = int64(len(m.Runs) + 1)
	m.Runs = append(m.Runs, r)
	return r.ID, nil
}

func (m *SyncRunModel) Update(ctx context.Context, r models.SyncRun) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Runs {
		if m.Runs[i].ID == r.ID {
			m.Runs[i] = r
		}
	}
	return nil
}

func (m *SyncRunModel) Crashed(ctx context.Context, id int64, reason string) error {
	if m.Err != nil {
		return m.Err
	}
	for i := range m.Runs {
		if m.Runs[i].ID == id && m.Runs[i].FinishedAt == nil {
			now := time.Now()
			m.Runs[i].FinishedAt = &now
			m.Runs[i].Error = reason
		}
	}
	return nil
}

func (m *SyncRunModel) Recent(ctx context.Context) ([]models.SyncRun, error) {
	return m.Runs, m.Err
}

func (m *SyncRunModel) LastSuccess(ctx context.Context, kind string) (*time.Time, error) {
	return m.Last, m.Err
}
