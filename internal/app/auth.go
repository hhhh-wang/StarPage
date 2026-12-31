package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type RegisterInput struct {
	Phone        string `json:"phone"`
	Password     string `json:"password"`
	Nickname     string `json:"nickname"`
	InviteCode   string `json:"inviteCode"`
	ChannelCode  string `json:"channelCode"`
	AgreeTerms   bool   `json:"agreeTerms"`
	AgreePrivacy bool   `json:"agreePrivacy"`
	Device       string `json:"device"`
	IP           string `json:"ip"`
	UserAgent    string `json:"userAgent"`
}

type LoginInput struct {
	SMS       identity.SMSRequest `json:"-"`
	Type      string              `json:"type"`
	Account   string              `json:"account"`
	Phone     string              `json:"phone"`
	Password  string              `json:"password"`
	Code      string              `json:"code"`
	Device    string              `json:"device"`
	IP        string              `json:"ip"`
	UserAgent string              `json:"userAgent"`
}

type AuthSession struct {
	AccessToken  string                 `json:"accessToken"`
	RefreshToken string                 `json:"refreshToken"`
	ExpiresAt    time.Time              `json:"expiresAt"`
	User         identity.User          `json:"user"`
	Account      billing.Account        `json:"account"`
	Subscription *billing.Subscription  `json:"subscription,omitempty"`
	Plan         *billing.Plan          `json:"plan,omitempty"`
	Organization *identity.Organization `json:"organization,omitempty"`
}

type ResetPasswordInput struct {
	SMS         identity.SMSRequest `json:"-"`
	Phone       string              `json:"phone"`
	Code        string              `json:"code"`
	NewPassword string              `json:"newPassword"`
}

type Profile struct {
	User         identity.User          `json:"user"`
	Account      billing.Account        `json:"account"`
	Subscription *billing.Subscription  `json:"subscription,omitempty"`
	Plan         *billing.Plan          `json:"plan,omitempty"`
	Organization *identity.Organization `json:"organization,omitempty"`
	Stats        map[string]int64       `json:"stats"`
}

type PatchMeInput = identity.ProfilePatch

type CheckinResult struct {
	Rewarded bool            `json:"rewarded"`
	Points   int64           `json:"points"`
	Streak   int             `json:"streak"`
	Account  billing.Account `json:"account"`
	Message  string          `json:"message"`
}

func (s *Service) SendSMSCode(phone, purpose string) (map[string]any, error) {
	return s.SendSMSCodeContext(context.Background(), phone, purpose, identity.SMSRequest{})
}

func (s *Service) SendSMSCodeContext(ctx context.Context, phone, purpose string, request identity.SMSRequest) (map[string]any, error) {
	phone = strings.TrimSpace(phone)
	if !validPhone(phone) {
		return nil, apperr.BadRequest("请输入有效的手机号")
	}
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		purpose = identity.SMSLogin
	}
	if purpose != identity.SMSLogin && purpose != identity.SMSReset {
		return nil, apperr.BadRequest("公开验证码入口仅支持登录和密码恢复")
	}
	if !s.smsVerifier.Available() {
		return nil, identity.SMSUnavailable()
	}
	// 请求体读取期间其他实例可能完成注册或注销。绑定已提交的账号，避免读取待回滚的候选状态。
	owner := ""
	if accounts := s.identityRepository(); accounts != nil {
		principal, err := accounts.FindLogin(ctx, identity.PrincipalUser, phone, "")
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if principal != nil && principal.User != nil && principal.User.Phone == phone {
			owner = principal.User.ID
		}
		repo, _ := accounts.(identity.SMSRepository)
		return s.smsVerifier.Send(ctx, repo, phone, purpose, owner, request)
	}
	s.mu.Lock()
	for _, candidate := range s.users {
		if candidate.Phone == phone {
			owner = candidate.ID
			break
		}
	}
	repo := s.smsRepositoryLocked(phone, purpose, true)
	s.mu.Unlock()
	return s.smsVerifier.Send(ctx, repo, phone, purpose, owner, request)
}

func (s *Service) smsRepositoryLocked(phone, purpose string, create bool) identity.SMSRepository {
	if s.identityStore != nil || s.cfg.DatabaseURL != "" {
		repo, _ := s.identityStore.(identity.SMSRepository)
		return repo
	}
	key := phone + ":" + purpose
	if create {
		now := time.Now().UTC()
		if !now.Before(s.smsNextSweep) {
			for name, record := range s.smsCodes {
				if record.Expired(now) {
					delete(s.smsCodes, name)
				}
			}
			s.smsNextSweep = now.Add(time.Minute)
		}
		if current := s.smsCodes[key]; current == nil || current.Expired(now) {
			s.smsCodes[key] = identity.NewMemorySMS(now)
		}
	}
	if record := s.smsCodes[key]; record != nil {
		return record
	}
	return &identity.MemorySMS{}
}

func (s *Service) Register(input RegisterInput) (*AuthSession, error) {
	phone := strings.TrimSpace(input.Phone)
	if !validPhone(phone) {
		return nil, apperr.BadRequest("请输入有效的手机号")
	}
	if strings.TrimSpace(input.Nickname) == "" {
		input.Nickname = "小星星"
	}
	if len([]rune(strings.TrimSpace(input.Nickname))) > 24 {
		return nil, apperr.BadRequest("昵称不能超过 24 个字符")
	}
	if !input.AgreeTerms || !input.AgreePrivacy {
		return nil, apperr.BadRequest("请先阅读并同意用户协议与隐私政策")
	}
	passwordHash, err := identity.HashPassword(input.Password)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.settings.AllowRegistration {
		return nil, apperr.Forbidden("当前暂未开放注册，请稍后再试")
	}
	for _, existing := range s.users {
		if existing.Phone == phone {
			return nil, apperr.Conflict("该手机号已注册")
		}
	}
	var channel *billing.Channel
	if channelCode := strings.TrimSpace(input.ChannelCode); channelCode != "" {
		for _, candidate := range s.channels {
			if candidate.Enabled && strings.EqualFold(candidate.Code, channelCode) {
				channel = candidate
				break
			}
		}
		if channel == nil {
			return nil, apperr.BadRequest("渠道码无效或已停用")
		}
	}
	channelIDValue := ""
	if channel != nil {
		channelIDValue = channel.ID
	}
	now := time.Now().UTC()
	user := &identity.User{
		ID:                       idgen.New("usr"),
		Phone:                    phone,
		Nickname:                 strings.TrimSpace(input.Nickname),
		Role:                     identity.RoleUser,
		Status:                   identity.StatusActive,
		ChannelID:                channelIDValue,
		AgreementVersion:         identity.AgreementVersion,
		AgreementAcceptedAt:      &now,
		CreatedAt:                now,
		UpdatedAt:                now,
		PreferredContentLanguage: "zh-CN",
	}
	user.InviteCode = s.newUserInviteCodeLocked(user.ID)
	if user.InviteCode == "" {
		return nil, apperr.Conflict("邀请码暂时无法分配，请重试")
	}
	s.users[user.ID] = user
	if channel != nil {
		channel.Users++
		channel.UpdatedAt = now
	}
	s.userCredentials[user.ID] = credential{Hash: passwordHash}
	s.recordUserEventLocked(user.ID, "register", "web")
	account := s.accountLocked(user.ID)
	account.Balance = 80
	account.LifetimeEarned = 80
	account.UpdatedAt = now
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       user.ID,
		Type:         billing.LedgerGrant,
		Amount:       80,
		BalanceAfter: account.Balance,
		Scene:        "新用户注册",
		Note:         "初始体验积分",
	})
	inviteCode := strings.ToUpper(strings.TrimSpace(input.InviteCode))
	if inviteCode != "" {
		s.applyInviteLocked(user, inviteCode, sessionMeta{
			Device: input.Device, IP: input.IP, UserAgent: input.UserAgent,
		})
	}
	s.addNotificationLocked(user.ID, "system", "欢迎来到星页", "你的创作之旅已经开启，送你 80 积分作为见面礼。", "/works")
	return s.issueUserSessionLocked(user, sessionMeta{
		Device:    input.Device,
		IP:        input.IP,
		UserAgent: input.UserAgent,
	}), nil
}

func (s *Service) Login(input LoginInput) (*AuthSession, error) {
	return s.LoginContext(context.Background(), input)
}

func (s *Service) LoginContext(ctx context.Context, input LoginInput) (*AuthSession, error) {
	loginType := input.Type
	if loginType == "" {
		loginType = "password"
	}
	account := strings.TrimSpace(firstNonEmpty(input.Account, input.Phone))
	if loginType == "sms" && !validPhone(account) {
		return nil, apperr.BadRequest("请输入有效的手机号")
	}
	var principal *identity.LoginPrincipal
	if repository := s.identityRepository(); repository != nil {
		var err error
		principal, err = repository.FindLogin(ctx, identity.PrincipalUser, account, "")
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if principal == nil || principal.User == nil {
			return nil, s.rejectUserLogin(account)
		}
		if principal.User.Status != identity.StatusActive || principal.User.DeletedAt != nil {
			return nil, apperr.Forbidden("账号已被停用，请联系客服")
		}
		if principal.User.LockedUntil != nil && principal.User.LockedUntil.After(time.Now().UTC()) {
			return nil, apperr.TooManyRequests("账号暂时锁定，请稍后再试")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	failureKey := "user:" + strings.ToLower(account)
	if failure := s.loginFailures[failureKey]; failure.LockedAt.After(time.Now().UTC()) {
		return nil, apperr.TooManyRequests("登录失败次数过多，请 15 分钟后再试")
	}
	var user *identity.User
	for _, candidate := range s.users {
		if principal != nil && candidate.ID != principal.User.ID {
			continue
		}
		if candidate.Phone == account || loginType != "sms" && candidate.Email == account {
			user = candidate
			break
		}
	}
	if user == nil {
		s.recordUserFailureLocked(failureKey)
		return nil, apperr.Unauthorized("账号或密码不正确")
	}
	if user.Status != identity.StatusActive {
		return nil, apperr.Forbidden("账号已被停用，请联系客服")
	}
	if principal != nil && (s.userCredentials[user.ID].Hash != principal.PasswordHash || user.Role != principal.User.Role || user.OrganizationID != principal.User.OrganizationID) {
		return nil, apperr.New(503, 1506, "账号状态已改变，请重新读取后登录")
	}

	switch loginType {
	case "sms":
		code := strings.TrimSpace(input.Code)
		if !identity.ValidSMSCode(code) {
			return nil, apperr.BadRequest("请输入 6 位验证码")
		}
		repo := s.smsRepositoryLocked(user.Phone, identity.SMSLogin, false)
		if err := s.smsVerifier.Verify(ctx, repo, user.Phone, identity.SMSLogin, user.ID, code, input.SMS); err != nil {
			if failure, ok := err.(*apperr.Error); ok && (failure.Status == 401 || failure.Status == 429) {
				s.recordUserFailureLocked(failureKey)
			}
			return nil, err
		}
	case "password":
		credential, ok := s.userCredentials[user.ID]
		if !ok || !identity.VerifyPassword(credential.Hash, input.Password) {
			s.recordUserFailureLocked(failureKey)
			return nil, apperr.Unauthorized("账号或密码不正确")
		}
	default:
		return nil, apperr.BadRequest("不支持的登录方式")
	}
	delete(s.loginFailures, failureKey)
	now := time.Now().UTC()
	user.LastLoginAt = &now
	user.UpdatedAt = now
	s.recordUserEventLocked(user.ID, "login", "auth:"+loginType)
	return s.issueUserSessionLocked(user, sessionMeta{
		Device:    input.Device,
		IP:        input.IP,
		UserAgent: input.UserAgent,
	}), nil
}

func (s *Service) recordUserFailureLocked(key string) {
	failure := s.loginFailures[key]
	failure.Count++
	if failure.Count >= 5 {
		failure.LockedAt = time.Now().UTC().Add(15 * time.Minute)
		failure.Count = 0
	}
	s.loginFailures[key] = failure
	s.markDirtyLocked()
}

func (s *Service) Refresh(refreshToken string) (*AuthSession, error) {
	return s.RefreshContext(context.Background(), refreshToken)
}

func (s *Service) RefreshContext(ctx context.Context, refreshToken string) (*AuthSession, error) {
	claims, err := s.userTokens.Parse(refreshToken)
	if err != nil || claims.Type != "refresh" {
		return nil, apperr.Unauthorized("刷新令牌无效")
	}
	if repository := s.identityRepository(); repository != nil {
		if _, err := repository.Authorize(ctx, claims); err != nil {
			return nil, identityRepositoryError(err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return nil, apperr.Unauthorized("刷新令牌已失效")
	}
	if !s.recordedSessionValidLocked(claims) {
		return nil, apperr.Unauthorized("刷新会话已失效")
	}
	user := s.users[claims.Subject]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("用户状态无效")
	}
	s.revokedTokens[claims.JTI] = time.Unix(claims.ExpiresAt, 0).UTC()
	meta := sessionMeta{}
	if record := s.revokeRecordedSessionLocked(claims.JTI); record != nil {
		meta = sessionMeta{Device: record.Device, IP: record.IP, UserAgent: record.UserAgent}
	}
	return s.issueUserSessionLocked(user, meta), nil
}

func (s *Service) ResetPassword(input ResetPasswordInput) error {
	return s.ResetPasswordContext(context.Background(), input)
}

func (s *Service) ResetPasswordContext(ctx context.Context, input ResetPasswordInput) error {
	phone := strings.TrimSpace(input.Phone)
	if !validPhone(phone) {
		return apperr.BadRequest("请输入有效的手机号")
	}
	code := strings.TrimSpace(input.Code)
	if !identity.ValidSMSCode(code) {
		return apperr.BadRequest("请输入 6 位验证码")
	}
	passwordHash, err := identity.HashPassword(input.NewPassword)
	if err != nil {
		return apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var user *identity.User
	for _, candidate := range s.users {
		if candidate.Phone == phone {
			user = candidate
			break
		}
	}
	repo := s.smsRepositoryLocked(phone, identity.SMSReset, false)
	if err := s.smsVerifier.VerifyPasswordReset(ctx, repo, phone, code, user, input.SMS); err != nil {
		return err
	}
	s.userCredentials[user.ID] = credential{Hash: passwordHash}
	delete(s.loginFailures, "user:"+phone)
	if user.Email != "" {
		delete(s.loginFailures, "user:"+strings.ToLower(user.Email))
	}
	now := time.Now().UTC()
	user.UpdatedAt = now
	user.PasswordChangeRequired = false
	user.FailedLoginAttempts = 0
	user.LockedUntil = nil
	for _, session := range s.sessionsByID {
		if session.UserID == user.ID && session.RevokedAt == nil {
			session.RevokedAt = &now
			s.revokedTokens[session.AccessJTI] = session.ExpiresAt
			s.revokedTokens[session.RefreshJTI] = session.ExpiresAt
		}
	}
	s.addNotificationLocked(user.ID, "system", "密码已更新", "如果你的密码并非本人修改，请立即联系星页客服。", "/profile")
	return nil
}

type sessionMeta struct {
	Device    string
	IP        string
	UserAgent string
}

func (s *Service) issueUserSessionLocked(user *identity.User, meta sessionMeta) *AuthSession {
	sessionID := idgen.New("ses")
	tokens, _, err := s.userTokens.IssueSessionPair(user.ID, "access", user.Role, user.OrganizationID, sessionID, 0)
	if err != nil {
		return &AuthSession{User: copyValue(*user)}
	}
	accessClaims, err := s.userTokens.Parse(tokens.AccessToken)
	if err != nil {
		return &AuthSession{User: copyValue(*user)}
	}
	refreshClaims, err := s.userTokens.Parse(tokens.RefreshToken)
	if err != nil {
		return &AuthSession{User: copyValue(*user)}
	}
	now := time.Now().UTC()
	s.pruneSessionsLocked(now)
	device := strings.TrimSpace(meta.Device)
	if device == "" {
		device = deviceLabel(meta.UserAgent)
	}
	record := &identity.SessionRecord{
		ID:             sessionID,
		Kind:           identity.PrincipalUser,
		UserID:         user.ID,
		OrganizationID: user.OrganizationID,
		AccessJTI:      accessClaims.JTI,
		RefreshJTI:     refreshClaims.JTI,
		Device:         device,
		IP:             strings.TrimSpace(meta.IP),
		UserAgent:      truncateRunes(strings.TrimSpace(meta.UserAgent), 240),
		CreatedAt:      now,
		LastActive:     now,
		ExpiresAt:      time.Unix(refreshClaims.ExpiresAt, 0).UTC(),
	}
	s.sessionsByID[record.ID] = record
	s.markDirtyLocked()
	account := copyValue(*s.accountLocked(user.ID))
	subscription, plan := s.activeSubscriptionLocked(user.ID)
	var organization *identity.Organization
	if user.OrganizationID != "" {
		if org := s.organizations[user.OrganizationID]; org != nil {
			orgCopy := copyValue(*org)
			organization = &orgCopy
		}
	}
	return &AuthSession{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		User:         copyValue(*user),
		Account:      account,
		Subscription: subscription,
		Plan:         plan,
		Organization: organization,
	}
}

func (s *Service) Profile(userID string) (*Profile, error) {
	// Account views compact point lots and recompute the expiring balance.
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	account := s.accountViewLocked(userID)
	subscription, plan := s.activeSubscriptionLocked(userID)
	var organization *identity.Organization
	if org := s.organizations[user.OrganizationID]; org != nil {
		orgCopy := copyValue(*org)
		organization = &orgCopy
	}
	stats := map[string]int64{"works": 0, "published": 0, "likes": 0, "views": 0}
	for _, work := range s.works {
		if work.OwnerID != userID || work.DeletedAt != nil {
			continue
		}
		stats["works"]++
		if work.Status == "published" {
			stats["published"]++
		}
		stats["likes"] += work.LikeCount
		stats["views"] += work.ViewCount
	}
	return &Profile{
		User:         copyValue(*user),
		Account:      account,
		Subscription: subscription,
		Plan:         plan,
		Organization: organization,
		Stats:        stats,
	}, nil
}

func (s *Service) UpdateProfile(userID string, input PatchMeInput) (*identity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	next, err := identity.PrepareProfile(*user, input, time.Now().UTC())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	*user = next
	s.markDirtyLocked()
	result := copyValue(*user)
	return &result, nil
}

func (s *Service) DailyCheckin(userID string) (*CheckinResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	now := chinaNow()
	today := now.Format("2006-01-02")
	if user.LastDailyCheckinAt != nil {
		last := user.LastDailyCheckinAt.In(now.Location())
		if last.Format("2006-01-02") == today {
			account := copyValue(*s.accountLocked(userID))
			return &CheckinResult{
				Rewarded: false,
				Points:   0,
				Streak:   user.ConsecutiveCheckinDays,
				Account:  account,
				Message:  "今天已经签到过了",
			}, nil
		}
		if last.Format("2006-01-02") == now.AddDate(0, 0, -1).Format("2006-01-02") {
			user.ConsecutiveCheckinDays++
		} else {
			user.ConsecutiveCheckinDays = 1
		}
	} else {
		user.ConsecutiveCheckinDays = 1
	}
	reward := int64(10)
	user.LastDailyCheckinAt = &now
	user.UpdatedAt = now.UTC()
	account := s.accountLocked(userID)
	account.Balance += reward
	account.LifetimeEarned += reward
	account.UpdatedAt = now.UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerGrant,
		Amount:       reward,
		BalanceAfter: account.Balance,
		Scene:        "每日签到",
		Note:         fmt.Sprintf("连续签到 %d 天", user.ConsecutiveCheckinDays),
	})
	accountCopy := copyValue(*account)
	return &CheckinResult{
		Rewarded: true,
		Points:   reward,
		Streak:   user.ConsecutiveCheckinDays,
		Account:  accountCopy,
		Message:  fmt.Sprintf("签到成功，获得 %d 积分", reward),
	}, nil
}

func (s *Service) Notifications(userID string) []identity.Notification {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]identity.Notification, 0)
	for _, notification := range s.notifications {
		if notification.UserID == userID {
			result = append(result, copyValue(*notification))
		}
	}
	sortNotifications(result)
	return result
}

func (s *Service) MarkNotificationRead(userID, notificationID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	notification := s.notifications[notificationID]
	if notification == nil || notification.UserID != userID {
		return apperr.NotFound("通知不存在")
	}
	if !notification.Read {
		notification.Read = true
		s.markDirtyLocked()
	}
	return nil
}

// MarkAllNotificationsRead clears the user's unread badge in one action.
func (s *Service) MarkAllNotificationsRead(userID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := 0
	for _, notification := range s.notifications {
		if notification.UserID == userID && !notification.Read {
			notification.Read = true
			updated++
		}
	}
	if updated > 0 {
		s.markDirtyLocked()
	}
	return updated
}

func (s *Service) SubmitFeedback(userID string, content string, contact string, images []string) (*cms.Feedback, error) {
	content = strings.TrimSpace(content)
	if len([]rune(content)) < 5 {
		return nil, apperr.BadRequest("请至少输入 5 个字符描述你的问题或建议")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	feedback := &cms.Feedback{
		ID:        idgen.New("fbk"),
		UserID:    userID,
		UserName:  user.Nickname,
		Content:   content,
		Contact:   strings.TrimSpace(contact),
		Images:    append([]string(nil), images...),
		Status:    "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.feedbacks[feedback.ID] = feedback
	result := copyValue(*feedback)
	return &result, nil
}

func (s *Service) Agreements() []identity.Agreement {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return []identity.Agreement{
		{Version: identity.AgreementVersion, Title: "星页用户协议", Summary: "账号、创作内容、社区发布与会员服务规则。", EffectiveAt: now},
		{Version: identity.AgreementVersion, Title: "星页隐私政策", Summary: "个人信息最小化收集、使用、保存与删除规则。", EffectiveAt: now},
		{Version: identity.AgreementVersion, Title: "AIGC 内容规范", Summary: "生成内容标识、版权保护与未成年人保护要求。", EffectiveAt: now},
	}
}

func (s *Service) AcceptAgreements(userID string) (*identity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	user.AgreementVersion = identity.AgreementVersion
	user.AgreementAcceptedAt = &now
	user.UpdatedAt = now
	result := copyValue(*user)
	return &result, nil
}

func (s *Service) Sessions(userID string) []identity.SessionInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	result := make([]identity.SessionInfo, 0)
	for _, record := range s.sessionsByID {
		if record.PrincipalKind() != identity.PrincipalUser || record.UserID != userID || record.RevokedAt != nil || record.ExpiresAt.Before(now) {
			continue
		}
		result = append(result, identity.SessionInfo{
			ID:         record.ID,
			Device:     record.Device,
			IP:         record.IP,
			Location:   "中国",
			UserAgent:  record.UserAgent,
			LastActive: record.LastActive,
			CreatedAt:  record.CreatedAt,
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].LastActive.After(result[j].LastActive) })
	return result
}

func (s *Service) SessionsForCurrent(userID, tokenID string) []identity.SessionInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	result := make([]identity.SessionInfo, 0)
	for _, record := range s.sessionsByID {
		if record.PrincipalKind() != identity.PrincipalUser || record.UserID != userID || record.RevokedAt != nil || record.ExpiresAt.Before(now) {
			continue
		}
		result = append(result, identity.SessionInfo{
			ID:         record.ID,
			Device:     record.Device,
			IP:         record.IP,
			Location:   "中国",
			UserAgent:  record.UserAgent,
			Current:    record.AccessJTI == tokenID,
			LastActive: record.LastActive,
			CreatedAt:  record.CreatedAt,
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Current != result[j].Current {
			return result[i].Current
		}
		return result[i].LastActive.After(result[j].LastActive)
	})
	return result
}

func (s *Service) RevokeSession(userID, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.sessionsByID[sessionID]
	if record == nil || record.PrincipalKind() != identity.PrincipalUser || record.UserID != userID || record.RevokedAt != nil {
		return apperr.NotFound("会话不存在")
	}
	now := time.Now().UTC()
	record.RevokedAt = &now
	s.revokedTokens[record.AccessJTI] = record.ExpiresAt
	s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
	s.markDirtyLocked()
	return nil
}

func (s *Service) RevokeOtherSessions(userID, currentTokenID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	count := 0
	for _, record := range s.sessionsByID {
		if record.PrincipalKind() != identity.PrincipalUser || record.UserID != userID || record.RevokedAt != nil || record.AccessJTI == currentTokenID {
			continue
		}
		record.RevokedAt = &now
		s.revokedTokens[record.AccessJTI] = record.ExpiresAt
		s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		count++
	}
	if count > 0 {
		s.markDirtyLocked()
	}
	return count
}

func deviceLabel(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "iphone"):
		return "iPhone 浏览器"
	case strings.Contains(ua, "ipad"):
		return "iPad 浏览器"
	case strings.Contains(ua, "android"):
		return "Android 设备"
	case strings.Contains(ua, "windows"):
		return "Windows 浏览器"
	case strings.Contains(ua, "macintosh") || strings.Contains(ua, "mac os"):
		return "macOS 浏览器"
	case strings.Contains(ua, "linux"):
		return "Linux 浏览器"
	default:
		return "未知设备"
	}
}

func (s *Service) pruneSessionsLocked(now time.Time) {
	for id, record := range s.sessionsByID {
		if record.ExpiresAt.Before(now.Add(-7*24*time.Hour)) || (record.RevokedAt != nil && record.RevokedAt.Before(now.Add(-7*24*time.Hour))) {
			delete(s.sessionsByID, id)
		}
	}
}

func (s *Service) newUserInviteCodeLocked(userID string) string {
	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			userID = idgen.New("invite")
		}
		code := "STAR" + strings.ToUpper(userID[max(0, len(userID)-12):])
		unique := true
		for _, existing := range s.users {
			if strings.EqualFold(existing.InviteCode, code) {
				unique = false
				break
			}
		}
		if unique {
			return code
		}
	}
	return ""
}

func (s *Service) applyInviteLocked(user *identity.User, code string, meta sessionMeta) {
	inviterID := ""
	for _, candidate := range s.users {
		if strings.EqualFold(candidate.InviteCode, code) && candidate.ID != user.ID && candidate.Status == identity.StatusActive && candidate.DeletedAt == nil {
			inviterID = candidate.ID
			break
		}
	}
	if inviterID == "" {
		return
	}
	user.InvitedBy = inviterID
	now := time.Now().UTC()
	reward := int64(50)
	invite := &billing.Invite{
		ID: idgen.New("inv"), Code: code, InviterID: inviterID, InviteeID: user.ID,
		Status: "accepted", Reward: reward, Device: strings.TrimSpace(meta.Device),
		IP: strings.TrimSpace(meta.IP), UserAgent: truncateRunes(strings.TrimSpace(meta.UserAgent), 240),
		Risk: "low", CreatedAt: now, AcceptedAt: &now,
	}
	if reason := s.inviteRiskLocked(inviterID, user.ID, meta); reason != "" {
		invite.Status = "blocked"
		invite.Reward = 0
		invite.Risk = "high"
		invite.Reason = reason
		s.invites[invite.ID] = invite
		s.addNotificationLocked(inviterID, "invite", "邀请奖励暂缓发放", "本次邀请触发风控："+reason+"。如有疑问请联系客服。", "/billing")
		s.addNotificationLocked(user.ID, "invite", "邀请奖励暂缓发放", "本次注册邀请正在人工核验，核验通过后会补发积分。", "/billing")
		return
	}
	if s.inviteDailyRewardCountLocked(inviterID, now) >= 10 {
		invite.Status = "blocked"
		invite.Reward = 0
		invite.Risk = "medium"
		invite.Reason = "邀请人当日奖励已达到 10 次上限"
		s.invites[invite.ID] = invite
		s.addNotificationLocked(inviterID, "invite", "邀请奖励暂缓发放", "今日邀请奖励已达到上限，请明日再试。", "/billing")
		return
	}
	inviterAccount := s.accountLocked(inviterID)
	inviterAccount.Balance += reward
	inviterAccount.LifetimeEarned += reward
	inviterAccount.UpdatedAt = now
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       inviterID,
		Type:         billing.LedgerGrant,
		Amount:       reward,
		BalanceAfter: inviterAccount.Balance,
		Scene:        "邀请好友",
		RefID:        user.ID,
		Note:         "好友注册成功",
	})
	inviteeAccount := s.accountLocked(user.ID)
	inviteeAccount.Balance += reward
	inviteeAccount.LifetimeEarned += reward
	inviteeAccount.UpdatedAt = now
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       user.ID,
		Type:         billing.LedgerGrant,
		Amount:       reward,
		BalanceAfter: inviteeAccount.Balance,
		Scene:        "使用邀请码",
		RefID:        inviterID,
		Note:         "受邀注册奖励",
	})
	s.invites[invite.ID] = invite
	s.addNotificationLocked(inviterID, "invite", "邀请奖励已到账", "你的好友已加入星页，50 积分已到账。", "/billing")
}

func (s *Service) inviteRiskLocked(inviterID, inviteeID string, meta sessionMeta) string {
	device := strings.ToLower(strings.TrimSpace(meta.Device))
	ip := strings.TrimSpace(meta.IP)
	for _, record := range s.sessionsByID {
		if record.UserID != inviterID || record.RevokedAt != nil {
			continue
		}
		if device != "" && strings.EqualFold(strings.TrimSpace(record.Device), device) {
			return "邀请人与受邀账号使用同一设备注册"
		}
		if ip != "" && record.IP == ip {
			return "邀请人与受邀账号使用同一网络地址"
		}
	}
	if inviterID == inviteeID {
		return "不能使用自己的邀请码"
	}
	return ""
}

func (s *Service) inviteDailyRewardCountLocked(inviterID string, now time.Time) int {
	count := 0
	for _, invite := range s.invites {
		if invite.InviterID == inviterID && invite.Status == "accepted" && invite.CreatedAt.Format("2006-01-02") == now.Format("2006-01-02") {
			count++
		}
	}
	return count
}

func (s *Service) activeSubscriptionLocked(userID string) (*billing.Subscription, *billing.Plan) {
	subscription := s.subscriptions[userID]
	if subscription == nil || subscription.Status != "active" || !subscription.ExpiresAt.After(time.Now().UTC()) {
		plan := s.plans[billing.PlanFree]
		if plan == nil {
			return nil, nil
		}
		planCopy := copyValue(*plan)
		return nil, &planCopy
	}
	plan := s.plans[subscription.PlanID]
	if plan == nil {
		return nil, nil
	}
	subscriptionCopy := copyValue(*subscription)
	planCopy := copyValue(*plan)
	return &subscriptionCopy, &planCopy
}

func sortNotifications(items []identity.Notification) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].CreatedAt.After(items[j-1].CreatedAt); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func validPhone(phone string) bool {
	if len(phone) != 11 || phone[0] != '1' {
		return false
	}
	for _, char := range phone {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func chinaNow() time.Time {
	return time.Now().In(time.FixedZone("CST", 8*60*60))
}
