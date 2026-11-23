package mocks

import (
	"context"

	"alp.jmetzg11/internal/models"
)

type IGDailyStatsModel struct {
	Days []models.IGDailyStats // All returns them; Save appends to them
	Err  error                 // every method returns it when set
}

func (m *IGDailyStatsModel) Save(ctx context.Context, s models.IGDailyStats) error {
	if m.Err != nil {
		return m.Err
	}
	m.Days = append(m.Days, s)
	return nil
}

func (m *IGDailyStatsModel) All(ctx context.Context) ([]models.IGDailyStats, error) {
	return m.Days, m.Err
}
