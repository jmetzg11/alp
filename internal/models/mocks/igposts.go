package mocks

import (
	"context"
	"time"

	"alp.jmetzg11/internal/models"
)

type IGPostModel struct {
	Posts        []models.IGPost       // Range returns them all; Save upserts into them
	PartnerNames []string              // Partners returns these
	Reels        []models.PartnerReels // ReelPartners returns these
	Views        map[string]int        // what SaveViews saved, by media ID
	Filter       models.AnalysisFilter // the last one Range was given
	Err          error                 // every method returns it when set
}

func (m *IGPostModel) Save(ctx context.Context, posts []models.IGPost) (int, error) {
	if m.Err != nil {
		return 0, m.Err
	}
	newPosts := 0
outer:
	for _, p := range posts {
		for i, old := range m.Posts {
			if old.IGMediaID == p.IGMediaID {
				m.Posts[i] = p
				continue outer
			}
		}
		m.Posts = append(m.Posts, p)
		newPosts++
	}
	return newPosts, nil
}

func (m *IGPostModel) Range(ctx context.Context, f models.AnalysisFilter, igUserID string) ([]models.IGPost, error) {
	m.Filter = f
	return m.Posts, m.Err
}

func (m *IGPostModel) Partners(ctx context.Context) ([]string, error) {
	return m.PartnerNames, m.Err
}

func (m *IGPostModel) PartnersBetween(ctx context.Context, f models.AnalysisFilter) ([]string, error) {
	return m.PartnerNames, m.Err
}

func (m *IGPostModel) ReelPartners(ctx context.Context, since time.Time) ([]models.PartnerReels, error) {
	return m.Reels, m.Err
}

func (m *IGPostModel) SaveViews(ctx context.Context, mediaIDs []string, views []int) (int, error) {
	if m.Err != nil {
		return 0, m.Err
	}
	if m.Views == nil {
		m.Views = map[string]int{}
	}
	for i, id := range mediaIDs {
		m.Views[id] = views[i]
	}
	return len(mediaIDs), nil
}

func (m *IGPostModel) SavePhotos(ctx context.Context, posts []models.IGPost) (int, error) {
	if m.Err != nil {
		return 0, m.Err
	}
	saved := 0
	for _, p := range posts {
		for i, old := range m.Posts {
			if old.IGMediaID == p.IGMediaID {
				m.Posts[i].MediaURL = p.MediaURL
				m.Posts[i].ThumbnailURL = p.ThumbnailURL
				saved++
			}
		}
	}
	return saved, nil
}
