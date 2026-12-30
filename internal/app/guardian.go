package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var (
	guardianScopes      = map[string]bool{"publish": true, "voice_clone": true, "data_processing": true}
	guardianRelations   = map[string]bool{"parent": true, "guardian": true, "teacher": true, "school": true}
	personalInfoPattern = regexp.MustCompile(`(?i)(1[3-9][0-9]{9}|身份证|家庭住址|详细地址|微信号|加我微信|班级是|学校是)`)
)

type GuardianConsentInput struct {
	SMS           identity.SMSRequest `json:"-"`
	GuardianName  string              `json:"guardianName"`
	GuardianPhone string              `json:"guardianPhone"`
	Relationship  string              `json:"relationship"`
	Code          string              `json:"code"`
	Scopes        []string            `json:"scopes"`
	PolicyVersion string              `json:"policyVersion"`
}

func (s *Service) RequestGuardianConsentCode(userID, guardianPhone string) (map[string]any, error) {
	return s.RequestGuardianConsentCodeContext(context.Background(), userID, guardianPhone, identity.SMSRequest{})
}

func (s *Service) RequestGuardianConsentCodeContext(ctx context.Context, userID, guardianPhone string, request identity.SMSRequest) (map[string]any, error) {
	guardianPhone = strings.TrimSpace(guardianPhone)
	if !validPhone(guardianPhone) {
		return nil, apperr.BadRequest("请输入有效的监护人手机号")
	}
	if accounts := s.identityRepository(); accounts != nil {
		user, err := accounts.LoadUser(ctx, userID)
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if err := validateGuardianSMSUser(user, guardianPhone); err != nil {
			return nil, err
		}
		repo, _ := accounts.(identity.SMSRepository)
		return s.smsVerifier.Send(ctx, repo, guardianPhone, identity.SMSGuardian, userID, request)
	}
	s.mu.Lock()
	if err := validateGuardianSMSUser(s.users[userID], guardianPhone); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if !s.smsVerifier.Available() {
		s.mu.Unlock()
		return nil, identity.SMSUnavailable()
	}
	repo := s.smsRepositoryLocked(guardianPhone, identity.SMSGuardian, true)
	s.mu.Unlock()
	return s.smsVerifier.Send(ctx, repo, guardianPhone, identity.SMSGuardian, userID, request)
}

func validateGuardianSMSUser(user *identity.User, guardianPhone string) error {
	if user == nil || user.Status != identity.StatusActive || user.DeletedAt != nil {
		return apperr.NotFound("用户不存在")
	}
	if !protectedMinor(user) {
		return apperr.BadRequest("当前账号不是儿童或未成年人账号")
	}
	if guardianPhone == user.Phone {
		return apperr.BadRequest("监护人手机号不能与儿童账号手机号相同")
	}
	return nil
}

func (s *Service) SubmitGuardianConsent(userID string, input GuardianConsentInput) (*identity.GuardianConsent, error) {
	return s.SubmitGuardianConsentContext(context.Background(), userID, input)
}

func (s *Service) SubmitGuardianConsentContext(ctx context.Context, userID string, input GuardianConsentInput) (*identity.GuardianConsent, error) {
	guardianName := strings.TrimSpace(input.GuardianName)
	guardianPhone := strings.TrimSpace(input.GuardianPhone)
	relationship := strings.ToLower(strings.TrimSpace(input.Relationship))
	code := strings.TrimSpace(input.Code)
	if guardianName == "" || len([]rune(guardianName)) > 30 {
		return nil, apperr.BadRequest("请填写监护人姓名")
	}
	if !validPhone(guardianPhone) {
		return nil, apperr.BadRequest("请输入有效的监护人手机号")
	}
	if !guardianRelations[relationship] {
		return nil, apperr.BadRequest("请选择监护人、家长、教师或学校授权关系")
	}
	if !identity.ValidSMSCode(code) {
		return nil, apperr.BadRequest("请输入 6 位验证码")
	}
	scopes, err := normalizeGuardianScopes(input.Scopes)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if err := validateGuardianSMSUser(user, guardianPhone); err != nil {
		return nil, err
	}
	repo := s.smsRepositoryLocked(guardianPhone, identity.SMSGuardian, false)
	if err := s.smsVerifier.Verify(ctx, repo, guardianPhone, identity.SMSGuardian, userID, code, input.SMS); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	revokedPublish := false
	for _, existing := range s.guardianConsents[userID] {
		if existing.Status == "active" {
			if containsFold(existing.Scopes, "publish") {
				revokedPublish = true
			}
			existing.Status = "revoked"
			existing.RevokedAt = &now
			s.revokeOwnerVoicesLocked(userID, existing.ID)
		}
	}
	if revokedPublish && !containsFold(scopes, "publish") {
		s.unpublishMinorWorksLocked(userID)
	}
	policyVersion := strings.TrimSpace(input.PolicyVersion)
	if policyVersion == "" {
		policyVersion = identity.AgreementVersion
	}
	consent := &identity.GuardianConsent{
		ID:            idgen.New("gcs"),
		MinorUserID:   userID,
		GuardianName:  guardianName,
		GuardianPhone: guardianPhone,
		Relationship:  relationship,
		Scopes:        scopes,
		PolicyVersion: policyVersion,
		Status:        "active",
		VerifiedAt:    now,
		ExpiresAt:     now.AddDate(1, 0, 0),
		CreatedAt:     now,
	}
	s.guardianConsents[userID] = append(s.guardianConsents[userID], consent)
	s.addNotificationLocked(userID, "system", "监护授权已生效", guardianName+" 已确认授权范围，可在个人中心随时撤销。", "/profile?tab=guardian")
	s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "guardian.consent.verify", "guardian_consent", consent.ID, "监护人授权验证通过")
	result := copyValue(*consent)
	return &result, nil
}

func (s *Service) GuardianConsent(userID string) *identity.GuardianConsent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	consent := s.activeGuardianConsentLocked(userID)
	if consent == nil {
		return nil
	}
	result := copyValue(*consent)
	return &result
}

func (s *Service) RevokeGuardianConsent(userID string) (*identity.GuardianConsent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	consent := s.activeGuardianConsentLocked(userID)
	if consent == nil {
		return nil, apperr.NotFound("没有可撤销的监护授权")
	}
	hadPublishScope := containsFold(consent.Scopes, "publish")
	now := time.Now().UTC()
	consent.Status = "revoked"
	consent.RevokedAt = &now
	s.revokeOwnerVoicesLocked(userID, consent.ID)
	user := s.users[userID]
	if user != nil {
		removed := 0
		if hadPublishScope {
			removed = s.unpublishMinorWorksLocked(userID)
		}
		body := "语音克隆和新增个人素材上传将暂停。"
		if removed > 0 {
			body = fmt.Sprintf("%d 个公开或审核中的作品已撤回为草稿。语音克隆和新增个人素材上传将暂停。", removed)
		}
		s.addNotificationLocked(userID, "system", "监护授权已撤销", body, "/profile?tab=guardian")
		s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "guardian.consent.revoke", "guardian_consent", consent.ID, "监护人授权已撤销")
	}
	result := copyValue(*consent)
	return &result, nil
}

func (s *Service) processExpiredGuardianConsents() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	changed := false
	for userID, consents := range s.guardianConsents {
		for _, consent := range consents {
			if consent.Status != "active" || consent.ExpiresAt.After(now) {
				continue
			}
			consent.Status = "expired"
			s.revokeOwnerVoicesLocked(userID, consent.ID)
			if containsFold(consent.Scopes, "publish") {
				s.unpublishMinorWorksLocked(userID)
			}
			if user := s.users[userID]; user != nil {
				s.addNotificationLocked(userID, "system", "监护授权已到期", "请监护人重新验证授权。到期后新的发布、语音克隆和素材上传已暂停。", "/profile?tab=guardian")
				s.auditLocked(identity.Actor{UserID: userID, DisplayName: user.Nickname}, "guardian.consent.expire", "guardian_consent", consent.ID, "监护授权到期")
			}
			changed = true
		}
	}
	if changed {
		s.markDirtyLocked()
	}
}

func (s *Service) unpublishMinorWorksLocked(userID string) int {
	now := time.Now().UTC()
	removed := 0
	for workID, work := range s.works {
		if work.OwnerID != userID || (work.Status != content.StatusPublished && work.Status != content.StatusPending) {
			continue
		}
		work.Status = content.StatusDraft
		work.PublishedAt = nil
		work.UpdatedAt = now
		removed++
		for _, publication := range s.publications {
			if publication.WorkID != workID || (publication.Status != content.StatusPublished && publication.Status != content.StatusPending) {
				continue
			}
			publication.Status = "unpublished"
			for _, review := range s.reviews {
				if review.PublicationID == publication.ID && review.Status == "pending" {
					review.Status = "withdrawn"
				}
			}
		}
	}
	return removed
}

func (s *Service) activeGuardianConsentLocked(userID string) *identity.GuardianConsent {
	now := time.Now().UTC()
	for index := len(s.guardianConsents[userID]) - 1; index >= 0; index-- {
		consent := s.guardianConsents[userID][index]
		if consent.Status == "active" && consent.ExpiresAt.After(now) {
			return consent
		}
	}
	return nil
}

func (s *Service) requireGuardianScopeLocked(user *identity.User, scope, action string) error {
	if user == nil || !protectedMinor(user) {
		return nil
	}
	consent := s.activeGuardianConsentLocked(user.ID)
	if consent == nil {
		return apperr.Forbidden("儿童账号进行" + action + "前需要监护人授权")
	}
	for _, granted := range consent.Scopes {
		if granted == scope {
			return nil
		}
	}
	return apperr.Forbidden("监护人尚未授权" + action)
}

func protectedMinor(user *identity.User) bool {
	return user != nil && (user.Minor || user.KidMode)
}

func defaultMinorPolicy() identity.MinorPolicy {
	return identity.MinorPolicy{
		AllowSelfPublish: true, AllowVoiceClone: true, AllowUpload: true, DailyGenerationLimit: 20,
	}
}

func (s *Service) minorPolicyLocked(user *identity.User) identity.MinorPolicy {
	policy := defaultMinorPolicy()
	if user == nil || strings.TrimSpace(user.OrganizationID) == "" {
		return policy
	}
	organization := s.organizations[user.OrganizationID]
	if organization == nil || organization.MinorPolicy == nil {
		return policy
	}
	return copyValue(*organization.MinorPolicy)
}

func normalizeGuardianScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, apperr.BadRequest("请至少选择一项授权范围")
	}
	result := make([]string, 0, len(scopes))
	seen := map[string]bool{}
	for _, scope := range scopes {
		scope = strings.ToLower(strings.TrimSpace(scope))
		if !guardianScopes[scope] {
			return nil, apperr.BadRequest("授权范围包含不支持的选项")
		}
		if seen[scope] {
			continue
		}
		seen[scope] = true
		result = append(result, scope)
	}
	return result, nil
}

func assessRiskForUser(user *identity.User, text string) (string, string) {
	risk := assessRisk(text)
	if !protectedMinor(user) {
		return risk, ""
	}
	if personalInfoPattern.MatchString(text) {
		return "high", "检测到联系方式、住址或学校等未成年人个人信息"
	}
	if risk == "medium" {
		return "high", "儿童模式对冲突、暴力或诱导性表达使用更严格策略"
	}
	return risk, ""
}

func minorContentError(user *identity.User, text string) error {
	risk, reason := assessRiskForUser(user, text)
	if protectedMinor(user) && risk == "high" {
		if reason == "" {
			reason = "内容包含儿童模式下不允许的表达"
		}
		return apperr.Forbidden("儿童安全审核未通过：" + reason + "。请修改后再试。")
	}
	return nil
}
