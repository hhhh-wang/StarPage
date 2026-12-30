package app

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

const deletionCoolingPeriod = 7 * 24 * time.Hour

type AccountDeletionInput struct {
	Password string `json:"password"`
	Reason   string `json:"reason"`
}

func (s *Service) ExportPersonalData(userID string) (*media.Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	works := make([]*content.Work, 0)
	workIDs := make(map[string]bool)
	for _, work := range s.works {
		if work.OwnerID == userID && work.DeletedAt == nil {
			works = append(works, work)
			workIDs[work.ID] = true
		}
	}
	books := make(map[string]any)
	documents := make(map[string]any)
	videos := make(map[string]any)
	for workID := range workIDs {
		if book := s.books[workID]; book != nil {
			books[workID] = book
		}
		if document := s.documents[workID]; document != nil {
			documents[workID] = document
		}
		if project := s.videos[workID]; project != nil {
			videos[workID] = project
		}
	}
	jobs := make([]any, 0)
	for _, job := range s.jobsByID {
		if job.OwnerID == userID {
			jobs = append(jobs, job)
		}
	}
	orders := make([]billing.Order, 0)
	for _, order := range s.orders {
		if order.UserID == userID {
			orders = append(orders, *order)
		}
	}
	invoices := make([]billing.Invoice, 0)
	for _, invoice := range s.invoices {
		if invoice.UserID == userID {
			invoices = append(invoices, *invoice)
		}
	}
	ledger := make([]billing.LedgerEntry, 0)
	for _, entry := range s.ledger {
		if entry.UserID == userID {
			ledger = append(ledger, *entry)
		}
	}
	comments := make([]any, 0)
	for _, items := range s.comments {
		for _, comment := range items {
			if comment.UserID == userID {
				comments = append(comments, comment)
			}
		}
	}
	notifications := make([]any, 0)
	for _, notification := range s.notifications {
		if notification.UserID == userID {
			notifications = append(notifications, notification)
		}
	}
	deletionRequest := s.deletionRequests[userID]
	payload := map[string]any{
		"schemaVersion": 1,
		"exportedAt":    time.Now().UTC(),
		"profile":       user,
		"account":       s.accountViewLocked(userID),
		"works":         works,
		"books":         books,
		"documents":     documents,
		"videos":        videos,
		"jobs":          jobs,
		"orders":        orders,
		"invoices":      invoices,
		"ledger":        ledger,
		"comments":      comments,
		"notifications": notifications,
		"deletion":      deletionRequest,
	}
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, apperr.Internal("生成数据导出失败")
	}
	now := time.Now().UTC()
	artifactID := idgen.New("art")
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID:        artifactID,
			OwnerID:   userID,
			Name:      "starpage-personal-data.json",
			MimeType:  "application/json; charset=utf-8",
			Size:      int64(len(body)),
			URL:       s.absoluteURL("/api/v1/artifacts/" + artifactID + "/download"),
			Status:    "ready",
			ExpiresAt: now.Add(7 * 24 * time.Hour),
			CreatedAt: now,
		},
		Body: body,
	}
	s.artifacts[artifactID] = artifact
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "privacy.export", "user", userID, "导出个人数据")
	result := copyValue(artifact.Artifact)
	return &result, nil
}

func (s *Service) RequestAccountDeletion(userID string, input AccountDeletionInput) (*identity.DeletionRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	if existing := s.deletionRequests[userID]; existing != nil && existing.Status == "pending" {
		return nil, apperr.Conflict("已有待生效的注销申请")
	}
	credential, ok := s.userCredentials[userID]
	if !ok || strings.TrimSpace(input.Password) == "" || !identity.VerifyPassword(credential.Hash, input.Password) {
		return nil, apperr.BadRequest("密码不正确，无法提交注销申请")
	}
	now := time.Now().UTC()
	request := &identity.DeletionRequest{
		ID:          idgen.New("del"),
		UserID:      userID,
		Status:      "pending",
		Reason:      strings.TrimSpace(input.Reason),
		RequestedAt: now,
		ScheduledAt: now.Add(deletionCoolingPeriod),
	}
	s.deletionRequests[userID] = request
	s.addNotificationLocked(userID, "system", "账号注销申请已提交", "账号将在 7 天冷静期后停用并匿名化。期间可在个人中心撤销。", "/profile?tab=privacy")
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "privacy.deletion.request", "user", userID, "提交账号注销申请")
	result := copyValue(*request)
	return &result, nil
}

func (s *Service) AccountDeletion(userID string) *identity.DeletionRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	request := s.deletionRequests[userID]
	if request == nil {
		return nil
	}
	result := copyValue(*request)
	return &result
}

func (s *Service) CancelAccountDeletion(userID string) (*identity.DeletionRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	request := s.deletionRequests[userID]
	if request == nil || request.Status != "pending" {
		return nil, apperr.NotFound("没有待生效的注销申请")
	}
	now := time.Now().UTC()
	request.Status = "canceled"
	request.CanceledAt = &now
	s.addNotificationLocked(userID, "system", "账号注销已撤销", "你的账号已恢复正常，个人资料和作品不会被删除。", "/profile")
	s.auditLocked(identity.Actor{UserID: userID}, "privacy.deletion.cancel", "user", userID, "撤销账号注销申请")
	result := copyValue(*request)
	return &result, nil
}

func (s *Service) deletionLoop() {
	defer s.background.Done()
	run := func() {
		_ = s.runBackgroundStateStep("account and guardian expiry", func() error {
			s.processDueDeletions()
			s.processExpiredGuardianConsents()
			return nil
		})
	}
	run()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func (s *Service) processDueDeletions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	changed := false
	for userID, request := range s.deletionRequests {
		if request.Status != "pending" || request.ScheduledAt.After(now) {
			continue
		}
		user := s.users[userID]
		if user == nil {
			continue
		}
		originalPhone := user.Phone
		s.revokeOwnerVoicesLocked(userID, "")
		user.Status = identity.StatusDisabled
		user.Phone = "deleted_" + user.ID
		user.Email = ""
		user.Nickname = "已注销用户"
		user.AvatarURL = ""
		user.Bio = ""
		user.KidMode = false
		user.Minor = false
		user.DeletedAt = &now
		user.UpdatedAt = now
		delete(s.userCredentials, userID)
		for codeKey := range s.smsCodes {
			if strings.HasPrefix(codeKey, originalPhone+":") {
				delete(s.smsCodes, codeKey)
			}
		}
		for notificationID, notification := range s.notifications {
			if notification.UserID == userID {
				delete(s.notifications, notificationID)
			}
		}
		ownedWorks := make(map[string]bool)
		for workID, work := range s.works {
			if work.OwnerID == userID {
				ownedWorks[workID] = true
				s.clearWorkCommandsLocked(workID)
				delete(s.works, workID)
				delete(s.books, workID)
				delete(s.documents, workID)
				delete(s.revisions, workID)
				delete(s.videos, workID)
			}
		}
		for publicationID, publication := range s.publications {
			if !ownedWorks[publication.WorkID] {
				continue
			}
			delete(s.publications, publicationID)
			delete(s.likes, publicationID)
			delete(s.favorites, publicationID)
			delete(s.comments, publicationID)
			for reviewID, review := range s.reviews {
				if review.PublicationID == publicationID {
					delete(s.reviews, reviewID)
				}
			}
		}
		for seriesID, series := range s.series {
			if series.OwnerID == userID {
				delete(s.series, seriesID)
			}
		}
		for characterID, character := range s.characters {
			if character.OwnerID == userID {
				delete(s.characters, characterID)
				delete(s.characterVersions, characterID)
			}
		}
		for jobID, job := range s.jobsByID {
			if job.OwnerID == userID {
				delete(s.jobsByID, jobID)
				delete(s.jobCanceled, jobID)
			}
		}
		for publicationID, items := range s.comments {
			kept := items[:0]
			for _, comment := range items {
				if comment.UserID != userID {
					kept = append(kept, comment)
				}
			}
			s.comments[publicationID] = kept
		}
		for _, report := range s.reports {
			if report.ReporterID == userID {
				report.ReporterName = "已注销用户"
				report.Detail = ""
			}
		}
		s.clearSubjectModerationCommandsLocked(userID)
		for _, feedback := range s.feedbacks {
			if feedback.UserID == userID {
				feedback.UserName = "已注销用户"
				feedback.Content = "[用户已注销]"
				feedback.Contact = ""
				feedback.Images = nil
			}
		}
		for _, member := range s.orgMembers {
			if member.UserID == userID {
				member.Status = identity.StatusDisabled
			}
		}
		for artifactID, artifact := range s.artifacts {
			if artifact.OwnerID == userID {
				if s.stateStore == nil {
					_ = os.Remove(s.stateBodyPath("artifacts", artifactID, ".bin"))
				}
				delete(s.artifacts, artifactID)
			}
		}
		for assetID, users := range s.assetFavorites {
			delete(users, userID)
			if len(users) == 0 {
				delete(s.assetFavorites, assetID)
			}
		}
		for assetID, asset := range s.assets {
			if asset.OwnerID == userID {
				if s.mediaStore == nil {
					_ = s.deleteStorageKey(asset.StorageKey)
				}
				delete(s.assets, assetID)
				delete(s.assetFavorites, assetID)
			}
		}
		request.Status = "completed"
		request.CompletedAt = &now
		changed = true
	}
	if changed {
		s.markDirtyLocked()
	}
}
