package app

import (
	"context"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type SeriesDetail struct {
	Series content.Series `json:"series"`
	Works  []content.Work `json:"works"`
}

func (s *Service) GetSeries(ownerID, seriesID string) (*SeriesDetail, error) {
	var works []content.Work
	var series []content.Series
	if s.contentStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var err error
		works, series, err = s.contentStore.LoadOwnedWorks(ctx, ownerID)
		if err != nil {
			return nil, err
		}
	} else {
		s.mu.RLock()
		for _, row := range s.works {
			if row.OwnerID == ownerID {
				works = append(works, copyValue(*row))
			}
		}
		for _, row := range s.series {
			if row.OwnerID == ownerID {
				series = append(series, copyValue(*row))
			}
		}
		s.mu.RUnlock()
	}
	var chosen *content.Series
	for _, row := range series {
		if row.ID == seriesID {
			value := row
			chosen = &value
			break
		}
	}
	if chosen == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	items := make([]content.Work, 0)
	for _, work := range works {
		if work.SeriesID == seriesID && work.DeletedAt == nil {
			items = append(items, work)
		}
	}
	positions := map[string]int{}
	for i, id := range chosen.WorkOrder {
		if _, exists := positions[id]; !exists {
			positions[id] = i
		}
	}
	sort.Slice(items, func(i, j int) bool {
		left, leftPresent := positions[items[i].ID]
		right, rightPresent := positions[items[j].ID]
		if leftPresent != rightPresent {
			return leftPresent
		}
		if leftPresent {
			return left < right
		}
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	chosen.WorkCount = len(items)
	return &SeriesDetail{Series: *chosen, Works: items}, nil
}
