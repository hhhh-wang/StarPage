package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type ActivitySubmissionInput struct {
	WorkID        string `json:"workId"`
	PublicationID string `json:"publicationId"`
	Note          string `json:"note"`
}

type ActivityCompetitionView struct {
	Activity    cms.Activity                   `json:"activity"`
	Submission  *cms.ActivitySubmission        `json:"submission,omitempty"`
	Leaderboard []cms.ActivityLeaderboardEntry `json:"leaderboard"`
}

type ActivitySubmissionReviewInput struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

type ActivityScoreInput struct {
	Score   int    `json:"score"`
	Comment string `json:"comment"`
}

func (s *Service) SubmitActivityWork(userID, activityID string, input ActivitySubmissionInput) (*cms.ActivitySubmission, error) {
	if strings.TrimSpace(input.WorkID) == "" && strings.TrimSpace(input.PublicationID) == "" {
		return nil, apperr.BadRequest("请选择要参赛的已发布作品")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	activity := s.activities[activityID]
	if activity == nil || activity.Status != "published" || !activity.AllowSubmissions {
		return nil, apperr.NotFound("赛事不存在或未开放作品提交")
	}
	now := time.Now().UTC()
	if now.Before(activity.StartAt) || now.After(activity.EndAt) {
		return nil, apperr.BadRequest("当前不在赛事作品提交时间内")
	}
	publication := s.publications[strings.TrimSpace(input.PublicationID)]
	if publication == nil && strings.TrimSpace(input.WorkID) != "" {
		for _, candidate := range s.publications {
			if candidate.WorkID != strings.TrimSpace(input.WorkID) || candidate.Status != "published" {
				continue
			}
			if publication == nil || candidate.CreatedAt.After(publication.CreatedAt) {
				publication = candidate
			}
		}
	}
	if publication == nil || publication.Status != "published" || publication.AuthorID != userID {
		return nil, apperr.BadRequest("只能提交本人已发布的原创作品")
	}
	work := s.works[publication.WorkID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("参赛作品不存在")
	}
	var submission *cms.ActivitySubmission
	for _, item := range s.activitySubmissions {
		if item.ActivityID == activityID && item.UserID == userID {
			submission = item
			break
		}
	}
	if submission == nil {
		submission = &cms.ActivitySubmission{
			ID: idgen.New("subm"), ActivityID: activityID, UserID: userID,
			UserName: user.Nickname, CreatedAt: now,
		}
		s.activitySubmissions[submission.ID] = submission
	}
	submission.PublicationID = publication.ID
	submission.WorkID = publication.WorkID
	submission.Title = publication.Title
	submission.CoverURL = publication.CoverURL
	submission.Status = "pending"
	submission.Note = truncateRunes(strings.TrimSpace(input.Note), 300)
	submission.AverageScore = 0
	submission.JudgeCount = 0
	submission.Scores = nil
	submission.UpdatedAt = now
	s.addNotificationLocked(userID, "system", "参赛作品已提交", "《"+activity.Title+"》参赛作品已进入审核队列。", "/activities/"+activityID)
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "activity.competition.submit",
		"activity_submission", submission.ID, "提交赛事作品《"+publication.Title+"》")
	s.markDirtyLocked()
	result := copyValue(*submission)
	return &result, nil
}

func (s *Service) ActivityCompetition(activityID, viewerID string) (*ActivityCompetitionView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	activity := s.activities[activityID]
	if activity == nil || activity.Status != "published" {
		return nil, apperr.NotFound("活动不存在")
	}
	view := &ActivityCompetitionView{
		Activity:    copyValue(*activity),
		Leaderboard: make([]cms.ActivityLeaderboardEntry, 0),
	}
	if viewerID != "" {
		for _, submission := range s.activitySubmissions {
			if submission.ActivityID == activityID && submission.UserID == viewerID {
				item := copyValue(*submission)
				view.Submission = &item
				break
			}
		}
	}
	approved := make([]*cms.ActivitySubmission, 0)
	for _, submission := range s.activitySubmissions {
		if submission.ActivityID == activityID && submission.Status == "approved" && submission.JudgeCount > 0 {
			approved = append(approved, submission)
		}
	}
	sort.SliceStable(approved, func(i, j int) bool {
		if approved[i].AverageScore != approved[j].AverageScore {
			return approved[i].AverageScore > approved[j].AverageScore
		}
		if approved[i].JudgeCount != approved[j].JudgeCount {
			return approved[i].JudgeCount > approved[j].JudgeCount
		}
		return approved[i].CreatedAt.Before(approved[j].CreatedAt)
	})
	for index, submission := range approved {
		view.Leaderboard = append(view.Leaderboard, cms.ActivityLeaderboardEntry{
			Rank: index + 1, SubmissionID: submission.ID, PublicationID: submission.PublicationID,
			UserName: submission.UserName, Title: submission.Title, CoverURL: submission.CoverURL,
			AverageScore: submission.AverageScore, JudgeCount: submission.JudgeCount,
		})
	}
	return view, nil
}

func (s *Service) AdminActivitySubmissions(activityID, status string) []cms.ActivitySubmission {
	status = strings.TrimSpace(status)
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.ActivitySubmission, 0)
	for _, submission := range s.activitySubmissions {
		if activityID != "" && submission.ActivityID != activityID {
			continue
		}
		if status != "" && status != "all" && submission.Status != status {
			continue
		}
		result = append(result, copyValue(*submission))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) ReviewActivitySubmission(actor identity.Actor, submissionID string, input ActivitySubmissionReviewInput) (*cms.ActivitySubmission, error) {
	status := strings.TrimSpace(input.Status)
	if status != "pending" && status != "approved" && status != "rejected" {
		return nil, apperr.BadRequest("参赛作品状态无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	submission := s.activitySubmissions[submissionID]
	if submission == nil {
		return nil, apperr.NotFound("参赛作品不存在")
	}
	previous := submission.Status
	submission.Status = status
	if strings.TrimSpace(input.Note) != "" {
		submission.Note = truncateRunes(strings.TrimSpace(input.Note), 300)
	}
	submission.UpdatedAt = time.Now().UTC()
	if previous != status {
		title := "参赛作品已通过"
		body := "《" + submission.Title + "》已进入赛事排行榜。"
		if status == "rejected" {
			title = "参赛作品未通过"
			body = "《" + submission.Title + "》未通过审核：" + firstNonEmpty(strings.TrimSpace(input.Note), "请调整后重新提交。")
		} else if status == "pending" {
			title = "参赛作品回到待审"
			body = "《" + submission.Title + "》已回到待审队列。"
		}
		s.addNotificationLocked(submission.UserID, "system", title, body, "/activities/"+submission.ActivityID)
	}
	s.auditChangeLocked(actor, "admin.activity.submission."+status, "activity_submission", submission.ID,
		"审核参赛作品《"+submission.Title+"》", map[string]any{"status": previous}, map[string]any{"status": status})
	s.markDirtyLocked()
	result := copyValue(*submission)
	return &result, nil
}

func (s *Service) ScoreActivitySubmission(actor identity.Actor, submissionID string, input ActivityScoreInput) (*cms.ActivitySubmission, error) {
	if input.Score < 0 || input.Score > 100 {
		return nil, apperr.BadRequest("评审分数需在 0-100 之间")
	}
	judgeID := firstNonEmpty(actor.AdminID, actor.UserID)
	if judgeID == "" {
		return nil, apperr.Unauthorized("请使用管理员账号评分")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	submission := s.activitySubmissions[submissionID]
	if submission == nil {
		return nil, apperr.NotFound("参赛作品不存在")
	}
	now := time.Now().UTC()
	updated := false
	for index := range submission.Scores {
		if submission.Scores[index].JudgeID == judgeID {
			submission.Scores[index].Score = input.Score
			submission.Scores[index].Comment = truncateRunes(strings.TrimSpace(input.Comment), 500)
			submission.Scores[index].UpdatedAt = now
			updated = true
			break
		}
	}
	if !updated {
		submission.Scores = append(submission.Scores, cms.ActivityJudgeScore{
			JudgeID: judgeID, JudgeName: firstNonEmpty(actor.DisplayName, judgeID),
			Score: input.Score, Comment: truncateRunes(strings.TrimSpace(input.Comment), 500),
			CreatedAt: now, UpdatedAt: now,
		})
	}
	total := 0
	for _, score := range submission.Scores {
		total += score.Score
	}
	submission.JudgeCount = len(submission.Scores)
	if submission.JudgeCount > 0 {
		submission.AverageScore = float64(total) / float64(submission.JudgeCount)
		submission.AverageScore = float64(int(submission.AverageScore*10+0.5)) / 10
	}
	submission.UpdatedAt = now
	s.auditLocked(actor, "admin.activity.submission.score", "activity_submission", submission.ID,
		fmt.Sprintf("评审《%s》：%d 分", submission.Title, input.Score))
	s.markDirtyLocked()
	result := copyValue(*submission)
	return &result, nil
}
