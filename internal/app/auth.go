package app

import (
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
	Type      string `json:"type"`
	Account   string `json:"account"`
	Phone     string `json:"phone"`
	Password  string `json:"password"`
	Code      string `json:"code"`
	Device    string `json:"device"`
	IP        string `json:"ip"`
	UserAgent string `json:"userAgent"`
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
	Phone       string `json:"phone"`
	Code        string `json:"code"`
	NewPassword string `json:"newPassword"`
}

type Profile struct {
	User         identity.User          `json:"user"`
	Account      billing.Account        `json:"account"`
	Subscription *billing.Subscription  `json:"subscription,omitempty"`
	Plan         *billing.Plan          `json:"plan,omitempty"`
	Organization *identity.Organization `json:"organization,omitempty"`
	Stats        map[string]int64       `json:"stats"`
}

type PatchMeInput struct {
	Nickname        *string `json:"nickname"`
	AvatarURL       *string `json:"avatarUrl"`
	Bio             *string `json:"bio"`
	Email           *string `json:"email"`
	KidMode         *bool   `json:"kidMode"`
	PreferredLang   *string `json:"preferredContentLanguage"`
	ExportWatermark *string `json:"exportWatermark"`
}

type CheckinResult struct {
	Rewarded bool            `json:"rewarded"`
	Points   int64           `json:"points"`
	Streak   int             `json:"streak"`
	Account  billing.Account `json:"account"`
	Message  string          `json:"message"`
}

func (s *Service) SendSMSCode(phone, purpose string) (map[string]any, error) {
	phone = strings.TrimSpace(phone)
	if !validPhone(phone) {
		return nil, apperr.BadRequest("请输入有效的手机号")
	}
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		purpose = "login"
	}
	key := phone + ":" + purpose
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.smsCodes[key]; ok && existing.ExpiresAt.Add(-4*time.Minute).After(now) {
		return nil, apperr.TooManyRequests("验证码发送过于频繁，请稍后再试")
	}
	code := fmt.Sprintf("%06d", 100000+int(now.UnixNano()%900000))
	if s.cfg.Environment == "development" || s.cfg.Environment == "test" {
		code = "123456"
	}
	s.smsCodes[key] = verificationCode{
		Code:      code,
		Purpose:   purpose,
		ExpiresAt: now.Add(5 * time.Minute),
	}
	response := map[string]any{
		"expiresIn": 300,
		"message":   "验证码已发送",
	}
	if s.cfg.Environment == "development" || s.cfg.Environment == "test" {
		response["devCode"] = code
	}
	return response, nil
}

func (s *Service) Register(input RegisterInput) (*AuthSession, error) {
	phone := strings.TrimSpace(input.Phone)
	if !validPhone(phone) {
		return nil, apperr.BadRequest("请输入有效的手机号")
	}
	if strings.TrimSpace(input.Nickname) == "" {
		input.Nickname = "小星星"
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
		InviteCode:               strings.ToUpper(strings.TrimSpace(input.InviteCode)),
		ChannelID:                channelIDValue,
		AgreementVersion:         identity.AgreementVersion,
		AgreementAcceptedAt:      &now,
		CreatedAt:                now,
		UpdatedAt:                now,
		PreferredContentLanguage: "zh-CN",
	}
	if user.InviteCode == "" {
		user.InviteCode = "STAR" + strings.ToUpper(user.ID[len(user.ID)-6:])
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
	loginType := input.Type
	if loginType == "" {
		loginType = "password"
	}
	account := strings.TrimSpace(firstNonEmpty(input.Account, input.Phone))

	s.mu.Lock()
	defer s.mu.Unlock()
	failureKey := "user:" + strings.ToLower(account)
	if failure := s.loginFailures[failureKey]; failure.LockedAt.After(time.Now().UTC()) {
		return nil, apperr.TooManyRequests("登录失败次数过多，请 15 分钟后再试")
	}
	var user *identity.User
	for _, candidate := range s.users {
		if candidate.Phone == account || candidate.Email == account {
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

	switch loginType {
	case "sms":
		code := strings.TrimSpace(input.Code)
		record, ok := s.smsCodes[user.Phone+":login"]
		if !ok || record.Code != code || record.ExpiresAt.Before(time.Now().UTC()) {
			s.recordUserFailureLocked(failureKey)
			return nil, apperr.Unauthorized("验证码无效或已过期")
		}
		delete(s.smsCodes, user.Phone+":login")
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
}

func (s *Service) Refresh(refreshToken string) (*AuthSession, error) {
	claims, err := s.userTokens.Parse(refreshToken)
	if err != nil || claims.Type != "refresh" {
		return nil, apperr.Unauthorized("刷新令牌无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return nil, apperr.Unauthorized("刷新令牌已失效")
	}
	user := s.users[claims.Subject]
	if user == nil || user.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("用户状态无效")
	}
	s.revokedTokens[claims.JTI] = time.Unix(claims.ExpiresAt, 0).UTC()
	meta := sessionMeta{}
	for _, record := range s.sessionsByID {
		if record.UserID == user.ID && record.RefreshJTI == claims.JTI && record.RevokedAt == nil {
			meta = sessionMeta{Device: record.Device, IP: record.IP, UserAgent: record.UserAgent}
			record.RevokedAt = timePtr(time.Now().UTC())
			break
		}
	}
	return s.issueUserSessionLocked(user, meta), nil
}

func (s *Service) ResetPassword(input ResetPasswordInput) error {
	phone := strings.TrimSpace(input.Phone)
	if !validPhone(phone) {
		return apperr.BadRequest("请输入有效的手机号")
	}
	code := strings.TrimSpace(input.Code)
	if len(code) != 6 {
		return apperr.BadRequest("请输入 6 位验证码")
	}
	passwordHash, err := identity.HashPassword(input.NewPassword)
	if err != nil {
		return apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.smsCodes[phone+":reset"]
	if !ok || record.Code != code || record.ExpiresAt.Before(time.Now().UTC()) {
		return apperr.Unauthorized("验证码无效或已过期")
	}
	var user *identity.User
	for _, candidate := range s.users {
		if candidate.Phone == phone {
			user = candidate
			break
		}
	}
	if user == nil {
		return apperr.NotFound("账号不存在")
	}
	s.userCredentials[user.ID] = credential{Hash: passwordHash}
	delete(s.smsCodes, phone+":reset")
	user.UpdatedAt = time.Now().UTC()
	s.addNotificationLocked(user.ID, "system", "密码已更新", "如果你的密码并非本人修改，请立即联系星页客服。", "/profile")
	return nil
}

type sessionMeta struct {
	Device    string
	IP        string
	UserAgent string
}

func (s *Service) issueUserSessionLocked(user *identity.User, meta sessionMeta) *AuthSession {
	tokens, _, err := s.userTokens.IssuePair(user.ID, "access", user.Role, user.OrganizationID)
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
	sessionID := idgen.New("ses")
	device := strings.TrimSpace(meta.Device)
	if device == "" {
		device = deviceLabel(meta.UserAgent)
	}
	record := &identity.SessionRecord{
		ID:         sessionID,
		UserID:     user.ID,
		AccessJTI:  accessClaims.JTI,
		RefreshJTI: refreshClaims.JTI,
		Device:     device,
		IP:         strings.TrimSpace(meta.IP),
		UserAgent:  truncateRunes(strings.TrimSpace(meta.UserAgent), 240),
		CreatedAt:  now,
		LastActive: now,
		ExpiresAt:  time.Unix(refreshClaims.ExpiresAt, 0).UTC(),
	}
	s.sessionsByID[record.ID] = record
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
	s.mu.RLock()
	defer s.mu.RUnlock()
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
	if input.Nickname != nil {
		nickname := strings.TrimSpace(*input.Nickname)
		if nickname == "" || len([]rune(nickname)) > 24 {
			return nil, apperr.BadRequest("昵称长度需在 1-24 个字符之间")
		}
		user.Nickname = nickname
	}
	if input.AvatarURL != nil {
		user.AvatarURL = strings.TrimSpace(*input.AvatarURL)
	}
	if input.Bio != nil {
		if len([]rune(*input.Bio)) > 160 {
			return nil, apperr.BadRequest("个人简介不能超过 160 个字符")
		}
		user.Bio = strings.TrimSpace(*input.Bio)
	}
	if input.Email != nil {
		user.Email = strings.TrimSpace(*input.Email)
	}
	if input.KidMode != nil {
		user.KidMode = *input.KidMode
	}
	if input.PreferredLang != nil && strings.TrimSpace(*input.PreferredLang) != "" {
		user.PreferredContentLanguage = strings.TrimSpace(*input.PreferredLang)
	}
	if input.ExportWatermark != nil {
		watermark := strings.Join(strings.Fields(*input.ExportWatermark), " ")
		if len([]rune(watermark)) > 30 {
			return nil, apperr.BadRequest("自定义水印不能超过 30 个字符")
		}
		user.ExportWatermark = watermark
	}
	user.UpdatedAt = time.Now().UTC()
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
	notification.Read = true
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
		if record.UserID != userID || record.RevokedAt != nil || record.ExpiresAt.Before(now) {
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
		if record.UserID != userID || record.RevokedAt != nil || record.ExpiresAt.Before(now) {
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
	if record == nil || record.UserID != userID || record.RevokedAt != nil {
		return apperr.NotFound("会话不存在")
	}
	now := time.Now().UTC()
	record.RevokedAt = &now
	s.revokedTokens[record.AccessJTI] = record.ExpiresAt
	s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
	return nil
}

func (s *Service) RevokeOtherSessions(userID, currentTokenID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	count := 0
	for _, record := range s.sessionsByID {
		if record.UserID != userID || record.RevokedAt != nil || record.AccessJTI == currentTokenID {
			continue
		}
		record.RevokedAt = &now
		s.revokedTokens[record.AccessJTI] = record.ExpiresAt
		s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		count++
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

func (s *Service) applyInviteLocked(user *identity.User, code string, meta sessionMeta) {
	inviterID := ""
	for _, candidate := range s.users {
		if strings.EqualFold(candidate.InviteCode, code) && candidate.ID != user.ID {
			inviterID = candidate.ID
			break
		}
	}
	if inviterID == "" {
		return
	}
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
	if subscription == nil || subscription.Status != "active" || subscription.ExpiresAt.Before(time.Now().UTC()) {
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
