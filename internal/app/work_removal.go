package app

import (
	"slices"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) validateWorkRemovalLocked(workID string) error {
	for _, job := range s.jobsByID {
		if job.WorkID == workID && (job.Status == ai.JobQueued || job.Status == ai.JobRunning) {
			return apperr.Conflict("作品仍有执行中的任务，请处理后再删除")
		}
	}
	for _, order := range s.printOrders {
		if order.WorkID == workID {
			return apperr.Conflict("作品关联实体订单，不能彻底删除")
		}
	}
	for _, record := range s.notaries {
		if record.WorkID == workID {
			return apperr.Conflict("作品关联存证记录，不能彻底删除")
		}
	}
	for _, submission := range s.assignmentSubmissions {
		if submission.WorkID == workID {
			return apperr.Conflict("作品关联学生作业，请先处理作业引用")
		}
	}
	for _, submission := range s.activitySubmissions {
		if submission.WorkID == workID {
			return apperr.Conflict("作品关联参赛投稿，请先处理投稿引用")
		}
	}
	for _, exhibition := range s.orgExhibitions {
		for _, id := range exhibition.WorkIDs {
			if id == workID {
				return apperr.Conflict("作品关联校内展映，请先移除展映引用")
			}
		}
	}
	return nil
}

func (s *Service) removeWorkLocked(workID string) {
	work := s.works[workID]
	seriesID := work.SeriesID
	delete(s.works, workID)
	delete(s.books, workID)
	delete(s.documents, workID)
	delete(s.revisions, workID)
	s.clearWorkCommandsLocked(workID)
	delete(s.videos, workID)
	delete(s.cardSets, workID)
	for publicationID, publication := range s.publications {
		if publication.WorkID == workID {
			delete(s.publications, publicationID)
			delete(s.likes, publicationID)
			delete(s.favorites, publicationID)
			delete(s.comments, publicationID)
		}
	}
	for cardID, card := range s.cardsByID {
		if card.SetID == workID {
			delete(s.cardsByID, cardID)
		}
	}
	for reviewID, review := range s.reviews {
		if review.WorkID == workID {
			delete(s.reviews, reviewID)
		}
	}
	for id, featured := range s.orgFeaturedWorks {
		if featured.WorkID == workID {
			delete(s.orgFeaturedWorks, id)
		}
	}
	if series := s.series[seriesID]; series != nil {
		order := make([]string, 0, len(series.WorkOrder))
		for _, id := range series.WorkOrder {
			if id != workID {
				order = append(order, id)
			}
		}
		series.WorkOrder = order
		s.refreshSeriesCountLocked(seriesID)
	}
	s.markDirtyLocked()
}

func (s *Service) clearWorkCommandsLocked(workID string) {
	for key, command := range s.editorCommands {
		if command.WorkID == workID {
			delete(s.editorCommands, key)
		}
	}
	for key, command := range s.publicationCommands {
		if command.WorkID == workID {
			delete(s.publicationCommands, key)
		}
	}
	for key, command := range s.moderationCommands {
		if slices.Contains(command.WorkIDs, workID) {
			delete(s.moderationCommands, key)
		}
	}
	for key, command := range s.contentCommands {
		if slices.Contains(command.WorkIDs, workID) {
			delete(s.contentCommands, key)
		}
	}
}

func (s *Service) clearSubjectModerationCommandsLocked(userID string) {
	for key, command := range s.moderationCommands {
		if slices.Contains(command.SubjectIDs, userID) {
			delete(s.moderationCommands, key)
		}
	}
	for key, command := range s.contentCommands {
		if command.OwnerID == userID {
			delete(s.contentCommands, key)
		}
	}
}
