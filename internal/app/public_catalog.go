package app

import (
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
)

func (s *Service) publicationVisibleLocked(publication *editor.Publication) bool {
	if publication == nil || publication.Status != content.StatusPublished {
		return false
	}
	work := s.works[publication.WorkID]
	return work != nil && work.DeletedAt == nil
}

func (s *Service) publicSeriesLocked(series *content.Series) *content.Series {
	if series == nil || series.Status != content.StatusPublished {
		return nil
	}
	visible := map[string]bool{}
	for _, publication := range s.latestPublicationsLocked() {
		if publication.SeriesID == series.ID && publication.AuthorID == series.OwnerID && s.publicationVisibleLocked(publication) {
			visible[publication.WorkID] = true
		}
	}
	if len(visible) == 0 {
		return nil
	}
	result := *series
	result.Tags = append([]string{}, series.Tags...)
	result.WorkOrder = []string{}
	ordered := map[string]bool{}
	for _, workID := range series.WorkOrder {
		if visible[workID] && !ordered[workID] {
			result.WorkOrder = append(result.WorkOrder, workID)
			ordered[workID] = true
		}
	}
	result.WorkCount = len(visible)
	return &result
}

func (s *Service) latestPublicationsLocked() map[string]*editor.Publication {
	result := map[string]*editor.Publication{}
	for _, publication := range s.publications {
		if !s.publicationVisibleLocked(publication) {
			continue
		}
		existing := result[publication.WorkID]
		if existing == nil || newerPublication(PublicationCard{PublicationSummary: publicationSummary(publication)}, PublicationCard{PublicationSummary: publicationSummary(existing)}) {
			result[publication.WorkID] = publication
		}
	}
	return result
}
