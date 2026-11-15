package app

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type ActivitySignupInput = cms.SignupInput

func (s *Service) SignupActivity(userID, activityID string, input ActivitySignupInput) (*cms.ActivitySignup, error) {
	input, err := cms.NormalizeSignup(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if userID == "" {
		return nil, apperr.Unauthorized("请先登录后再报名")
	}
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	activity := s.activities[activityID]
	if activity == nil || activity.Status != "published" {
		return nil, apperr.NotFound("活动不存在或未开放报名")
	}
	now := time.Now().UTC()
	for _, signup := range s.signups {
		if signup.ActivityID == activityID && signup.UserID == userID {
			result := copyValue(*signup)
			return &result, nil
		}
	}
	if !activity.EndAt.After(now) {
		return nil, apperr.BadRequest("活动已结束，无法报名")
	}
	status := "pending"
	if activity.Capacity > 0 && activity.SignupCount >= activity.Capacity {
		status = "waitlisted"
	}
	signup := &cms.ActivitySignup{
		ID: idgen.New("sgn"), ActivityID: activityID, UserID: userID,
		Name: input.Name, School: input.School,
		Contact: input.Contact, Phone: input.Phone, Status: status,
		Note: input.Note, CreatedAt: now, UpdatedAt: now,
	}
	s.signups[signup.ID] = signup
	if activitySignupOccupiesSeat(status) {
		activity.SignupCount++
	}
	s.addNotificationLocked(userID, "system", "活动报名已提交", "《"+activity.Title+"》报名状态："+activitySignupStatusLabel(status)+"。", "/activities/"+activity.ID)
	result := copyValue(*signup)
	return &result, nil
}

func (s *Service) MyActivitySignups(userID string) []cms.ActivitySignup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.ActivitySignup, 0)
	for _, signup := range s.signups {
		if signup.UserID == userID {
			result = append(result, copyValue(*signup))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) AdminActivitySignups(activityID, status string) []cms.ActivitySignup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.ActivitySignup, 0)
	for _, signup := range s.signups {
		if activityID != "" && signup.ActivityID != activityID {
			continue
		}
		if status != "" && status != "all" && signup.Status != status {
			continue
		}
		result = append(result, copyValue(*signup))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

// ActivitySignupCSV renders the roster as CSV for offline review. The BOM keeps
// Excel from mis-decoding Chinese names on Windows.
func (s *Service) ActivitySignupCSV(actor identity.Actor, activityID string) ([]byte, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.read")
	if err != nil {
		return nil, "", err
	}
	activity := s.activities[activityID]
	if activity == nil {
		return nil, "", apperr.NotFound("活动不存在")
	}
	signups := make([]cms.ActivitySignup, 0)
	for _, signup := range s.signups {
		if signup.ActivityID == activityID {
			signups = append(signups, copyValue(*signup))
		}
	}
	sort.SliceStable(signups, func(i, j int) bool { return signups[i].CreatedAt.Before(signups[j].CreatedAt) })

	var builder strings.Builder
	builder.WriteString("\uFEFF")
	writer := csv.NewWriter(&builder)
	_ = writer.Write([]string{"报名编号", "报名人", "手机号", "联系方式", "学校/机构", "状态", "报名备注", "审核备注", "提交时间", "更新时间"})
	for _, signup := range signups {
		_ = writer.Write([]string{
			csvLiteral(signup.ID), csvLiteral(signup.Name), csvLiteral(signup.Phone), csvLiteral(signup.Contact), csvLiteral(signup.School),
			activitySignupStatusLabel(signup.Status), csvLiteral(signup.Note), csvLiteral(signup.ReviewNote),
			signup.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
			signup.UpdatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("%s-报名名单.csv", safeFilename(activity.Title))
	s.auditLocked(actor, "admin.activity.signup.export", "activity", activityID, fmt.Sprintf("导出活动报名名单 %d 条", len(signups)))
	s.markDirtyLocked()
	return []byte(builder.String()), filename, nil
}

type ActivitySignupReviewInput struct {
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
	Status            string     `json:"status"`
	Note              string     `json:"note"`
}

func (s *Service) ReviewActivitySignup(actor identity.Actor, signupID string, input ActivitySignupReviewInput) (*cms.ActivitySignup, error) {
	status := strings.TrimSpace(input.Status)
	if status != "approved" && status != "rejected" && status != "waitlisted" {
		return nil, apperr.BadRequest("报名状态无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	note, err := identity.AdministrationReason(input.Note)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	signup := s.signups[signupID]
	if signup == nil {
		return nil, apperr.NotFound("报名记录不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, signup.UpdatedAt) {
		return nil, apperr.Conflict("报名记录已更新，请重新读取")
	}
	activity := s.activities[signup.ActivityID]
	if activity == nil {
		return nil, apperr.NotFound("活动不存在")
	}
	if status == "approved" {
		occupied := 0
		for _, item := range s.signups {
			if item.ActivityID == signup.ActivityID && item.ID != signup.ID && activitySignupOccupiesSeat(item.Status) {
				occupied++
			}
		}
		if activity.Capacity > 0 && occupied >= activity.Capacity {
			return nil, apperr.Conflict("活动名额已满，不能继续通过报名")
		}
	}
	previousStatus, previousNote := signup.Status, signup.ReviewNote
	signup.Status = status
	signup.ReviewNote = note
	signup.UpdatedAt = cms.NextSubmissionTime(signup.UpdatedAt, time.Now().UTC())
	if activitySignupOccupiesSeat(status) && !activitySignupOccupiesSeat(previousStatus) {
		activity.SignupCount++
	} else if !activitySignupOccupiesSeat(status) && activitySignupOccupiesSeat(previousStatus) && activity.SignupCount > 0 {
		activity.SignupCount--
	}
	if signup.UserID != "" && previousStatus != status {
		s.addNotificationLocked(signup.UserID, "system", "活动报名状态更新", "《"+activity.Title+"》报名状态："+activitySignupStatusLabel(status)+"。", "/activities/"+activity.ID)
	}
	s.auditChangeLocked(actor, "admin.activity.signup."+status, "activity_signup", signup.ID, "活动报名审核",
		map[string]any{"status": previousStatus, "reviewNote": previousNote}, map[string]any{"status": status, "reviewNote": note})
	s.markDirtyLocked()
	result := copyValue(*signup)
	return &result, nil
}

func activitySignupOccupiesSeat(status string) bool {
	return status == "approved" || status == "pending"
}

func activitySignupStatusLabel(status string) string {
	switch status {
	case "approved":
		return "已通过"
	case "rejected":
		return "未通过"
	case "waitlisted":
		return "候补"
	default:
		return "待审核"
	}
}
