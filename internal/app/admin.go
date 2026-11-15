package app

import (
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type AdminLoginInput struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	TwoFactorCode string `json:"twoFactorCode"`
	IP            string `json:"ip"`
}

type AdminSession struct {
	AccessToken  string         `json:"accessToken"`
	RefreshToken string         `json:"refreshToken"`
	ExpiresAt    time.Time      `json:"expiresAt"`
	Admin        identity.Admin `json:"admin"`
	Permissions  []string       `json:"permissions"`
}

type OrgLoginInput struct {
	OrganizationCode string `json:"organizationCode"`
	Username         string `json:"username"`
	Password         string `json:"password"`
}

type OrgSession struct {
	AccessToken  string                `json:"accessToken"`
	RefreshToken string                `json:"refreshToken"`
	ExpiresAt    time.Time             `json:"expiresAt"`
	Admin        identity.OrgAdmin     `json:"admin"`
	Organization identity.Organization `json:"organization"`
}

func (s *Service) resolveOrgPrincipalLocked(subject, organizationID string) (identity.OrgAdmin, *identity.OrgMember, *apperr.Error) {
	organization := s.organizations[organizationID]
	if organization == nil || organization.Status != identity.StatusActive {
		return identity.OrgAdmin{}, nil, apperr.Unauthorized("机构不可用")
	}
	if orgAdmin := s.orgAdmins[subject]; orgAdmin != nil {
		if orgAdmin.Status != identity.StatusActive || orgAdmin.OrganizationID != organizationID || !identity.OrgRoleCanManage(orgAdmin.Role) {
			return identity.OrgAdmin{}, nil, apperr.Unauthorized("机构账号不可用")
		}
		return copyValue(*orgAdmin), nil, nil
	}
	member := s.orgMemberLocked(organizationID, subject)
	if member == nil || member.Status != identity.StatusActive || member.Role != identity.RoleTeacher {
		return identity.OrgAdmin{}, nil, apperr.Unauthorized("机构账号不可用")
	}
	user := s.users[member.UserID]
	if user == nil || user.Status != identity.StatusActive || user.OrganizationID != organizationID || user.Role != identity.RoleTeacher {
		return identity.OrgAdmin{}, nil, apperr.Unauthorized("机构成员账号不可用")
	}
	return s.synthesizeOrgAdminLocked(member, user), member, nil
}

func (s *Service) synthesizeOrgAdminLocked(member *identity.OrgMember, user *identity.User) identity.OrgAdmin {
	return identity.OrgAdmin{
		ID: user.ID, OrganizationID: member.OrganizationID, Username: user.Phone,
		DisplayName: user.Nickname, Role: member.Role, Status: user.Status,
		LastLoginAt: user.LastLoginAt, CreatedAt: user.CreatedAt,
	}
}

type AdminUserRow = admin.UserDirectoryRow

type AdminUserSessions struct {
	Sessions []identity.SessionInfo `json:"sessions"`
}

func (s *Service) AdminUserSessions(userID string) (*AdminUserSessions, error) {
	if repository := s.identityRepository(); repository != nil {
		user, err := repository.LoadUser(context.Background(), userID)
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if user == nil {
			return nil, apperr.NotFound("用户不存在")
		}
		items, err := repository.ListUserSessions(context.Background(), userID, "")
		return &AdminUserSessions{Sessions: items}, identityRepositoryError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.users[userID] == nil {
		return nil, apperr.NotFound("用户不存在")
	}
	now := time.Now().UTC()
	result := make([]identity.SessionInfo, 0)
	for _, record := range s.sessionsByID {
		if record.PrincipalKind() != identity.PrincipalUser || record.UserID != userID || record.RevokedAt != nil || record.ExpiresAt.Before(now) {
			continue
		}
		result = append(result, identity.SessionInfo{
			ID: record.ID, Device: record.Device, IP: record.IP, Location: "中国",
			UserAgent: record.UserAgent, LastActive: record.LastActive, CreatedAt: record.CreatedAt,
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].LastActive.After(result[j].LastActive) })
	return &AdminUserSessions{Sessions: result}, nil
}

func (s *Service) AdminRevokeUserSessions(actor identity.Actor, userID, reason string) (int, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return 0, apperr.Forbidden("当前管理员无用户处置权限")
	}
	reason, err := identity.AdministrationReason(reason)
	if err != nil {
		return 0, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "users.write")
	if permissionErr != nil {
		return 0, permissionErr
	}
	if s.users[userID] == nil {
		return 0, apperr.NotFound("用户不存在")
	}
	now := time.Now().UTC()
	count := 0
	for _, record := range s.sessionsByID {
		if record.UserID != userID || record.RevokedAt != nil {
			continue
		}
		record.RevokedAt = &now
		s.revokedTokens[record.AccessJTI] = record.ExpiresAt
		s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		count++
	}
	s.addNotificationLocked(userID, "system", "登录会话已被管理员退出", "如非本人操作，请及时修改密码并联系客服。", "/profile?tab=sessions")
	s.auditLocked(actor, "admin.user.sessions.revoke", "user", userID, fmt.Sprintf("强制下线 %d 个会话：%s", count, reason))
	s.markDirtyLocked()
	return count, nil
}

type AdminAccountInput = identity.AdminAccountInput
type AdminAccountPatch = identity.AdminAccountPatch

type AdminAccountRow struct {
	Admin identity.Admin `json:"admin"`
}

type ApproveReviewInput = community.ReviewInput
type RejectReviewInput = community.ReviewInput

type ApproveModerationInput struct {
	Note string `json:"note"`
}

type RejectModerationInput struct {
	Reason string `json:"reason"`
}

type ResolveReportInput struct {
	Action     string `json:"action"`
	Resolution string `json:"resolution"`
}

type RefundOrderInput struct {
	Reason string `json:"reason"`
}

type PricingUpdateInput struct {
	ExpectedVersion  *int                            `json:"expectedVersion"`
	Capability       string                          `json:"capability"`
	Points           int64                           `json:"points"`
	MemberPoints     int64                           `json:"memberPoints"`
	Note             string                          `json:"note"`
	ModelPrices      map[string]billing.PriceVariant `json:"modelPrices"`
	ResolutionPrices map[string]billing.PriceVariant `json:"resolutionPrices"`
}

type ProviderUpdateInput struct {
	Status       string `json:"status"`
	Priority     int    `json:"priority"`
	Capacity     int    `json:"capacity"`
	ResetCircuit bool   `json:"resetCircuit"`
}

type FeatureFlagInput struct {
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
	Enabled           bool       `json:"enabled"`
	Scope             string     `json:"scope"`
	Rollout           int        `json:"rollout"`
	TenantIDs         []string   `json:"tenantIds"`
	Environments      []string   `json:"environments"`
}

type FeedbackReplyInput struct {
	Reply string `json:"reply"`
}

type InviteReviewInput struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s *Service) AdminLogin(input AdminLoginInput) (*AdminSession, error) {
	return s.AdminLoginContext(context.Background(), input)
}

func (s *Service) AdminLoginContext(ctx context.Context, input AdminLoginInput) (*AdminSession, error) {
	username := strings.ToLower(strings.TrimSpace(input.Username))
	var principal *identity.LoginPrincipal
	if repository := s.identityRepository(); repository != nil {
		var err error
		principal, err = repository.FindLogin(ctx, identity.PrincipalAdmin, username, "")
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if principal == nil || principal.Admin == nil {
			s.mu.Lock()
			s.recordAdminFailureLocked(username, time.Now().UTC())
			s.mu.Unlock()
			return nil, apperr.Unauthorized("账号、密码或动态验证码不正确")
		}
		if principal.Admin.Status != identity.StatusActive {
			return nil, apperr.Forbidden("管理员账号已停用")
		}
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	failure := s.loginFailures["admin:"+username]
	if failure.LockedAt.After(now) {
		return nil, apperr.Forbidden("登录失败次数过多，请 15 分钟后再试")
	}
	var adminUser *identity.Admin
	for _, candidate := range s.admins {
		if principal != nil && candidate.ID != principal.Admin.ID {
			continue
		}
		if strings.EqualFold(candidate.Username, username) {
			adminUser = candidate
			break
		}
	}
	if adminUser == nil {
		s.recordAdminFailureLocked(username, now)
		return nil, apperr.Unauthorized("账号、密码或动态验证码不正确")
	}
	if principal != nil && (s.adminCredentials[adminUser.ID].Hash != principal.PasswordHash || adminUser.SessionVersion != principal.Admin.SessionVersion || adminUser.Role != principal.Admin.Role || adminUser.TwoFactor != principal.Admin.TwoFactor) {
		return nil, apperr.New(503, 1506, "管理员状态已改变，请重新读取后登录")
	}
	credential, ok := s.adminCredentials[adminUser.ID]
	if !ok || !identity.VerifyPassword(credential.Hash, input.Password) {
		s.recordAdminFailureLocked(username, now)
		return nil, apperr.Unauthorized("账号、密码或动态验证码不正确")
	}
	if adminUser.TwoFactor && strings.TrimSpace(input.TwoFactorCode) != s.cfg.AdminTwoFactorCode {
		s.recordAdminFailureLocked(username, now)
		return nil, apperr.Unauthorized("动态验证码不正确")
	}
	if adminUser.Status != identity.StatusActive {
		return nil, apperr.Forbidden("管理员账号已停用")
	}
	delete(s.loginFailures, "admin:"+username)
	tokens, err := s.issuePrincipalSessionLocked(identity.PrincipalAdmin, adminUser.ID, adminUser.Role, "", adminUser.SessionVersion, sessionMeta{IP: input.IP})
	if err != nil {
		return nil, apperr.Internal("签发管理员会话失败")
	}
	adminUser.LastLoginAt = &now
	adminUser.LastLoginIP = input.IP
	s.auditLocked(identity.Actor{
		AdminID:     adminUser.ID,
		Role:        adminUser.Role,
		DisplayName: adminUser.DisplayName,
	}, "admin.login", "admin", adminUser.ID, "管理员登录")
	resultAdmin := copyValue(*adminUser)
	resultAdmin.Permissions = identity.AdminPermissions(adminUser.Role)
	return &AdminSession{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		Admin:        resultAdmin,
		Permissions:  identity.AdminPermissions(adminUser.Role),
	}, nil
}

// RefreshAdminSession rotates an admin refresh token. Revoked JTIs are recorded
// so a stolen refresh token cannot be replayed after rotation.
func (s *Service) RefreshAdminSession(refreshToken string) (*AdminSession, error) {
	return s.RefreshAdminSessionContext(context.Background(), refreshToken)
}

func (s *Service) RefreshAdminSessionContext(ctx context.Context, refreshToken string) (*AdminSession, error) {
	claims, err := s.adminTokens.Parse(strings.TrimSpace(refreshToken))
	if err != nil || claims.Type != "admin-refresh" {
		return nil, apperr.Unauthorized("管理员刷新令牌无效")
	}
	if repository := s.identityRepository(); repository != nil {
		if _, err := repository.Authorize(ctx, claims); err != nil {
			return nil, identityRepositoryError(err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return nil, apperr.Unauthorized("管理员刷新令牌已失效")
	}
	if !s.recordedSessionValidLocked(claims) {
		return nil, apperr.Unauthorized("管理员刷新会话已失效")
	}
	adminUser := s.admins[claims.Subject]
	if adminUser == nil || adminUser.Status != identity.StatusActive {
		return nil, apperr.Forbidden("管理员账号不可用")
	}
	if claims.SessionVersion != adminUser.SessionVersion {
		return nil, apperr.Unauthorized("管理员会话已失效，请重新登录")
	}
	s.revokedTokens[claims.JTI] = time.Unix(claims.ExpiresAt, 0).UTC()
	meta := sessionMeta{}
	if record := s.revokeRecordedSessionLocked(claims.JTI); record != nil {
		meta = sessionMeta{Device: record.Device, IP: record.IP, UserAgent: record.UserAgent}
	}
	tokens, err := s.issuePrincipalSessionLocked(identity.PrincipalAdmin, adminUser.ID, adminUser.Role, "", adminUser.SessionVersion, meta)
	if err != nil {
		return nil, apperr.Internal("签发管理员会话失败")
	}
	resultAdmin := copyValue(*adminUser)
	resultAdmin.Permissions = identity.AdminPermissions(adminUser.Role)
	return &AdminSession{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		Admin:        resultAdmin,
		Permissions:  identity.AdminPermissions(adminUser.Role),
	}, nil
}

func (s *Service) recordAdminFailureLocked(username string, now time.Time) {
	failure := s.loginFailures["admin:"+username]
	failure.Count++
	if failure.Count >= 5 {
		failure.LockedAt = now.Add(15 * time.Minute)
		failure.Count = 0
	}
	s.loginFailures["admin:"+username] = failure
	s.markDirtyLocked()
}

func (s *Service) OrgLogin(input OrgLoginInput) (*OrgSession, error) {
	return s.OrgLoginContext(context.Background(), input)
}

func (s *Service) OrgLoginContext(ctx context.Context, input OrgLoginInput) (*OrgSession, error) {
	code := strings.TrimSpace(input.OrganizationCode)
	username := strings.TrimSpace(input.Username)
	if len(code) < 2 || len(code) > 20 || username == "" || len(username) > 32 || input.Password == "" || len([]rune(input.Password)) > 128 {
		return nil, apperr.BadRequest("学校编码、账号或密码格式无效")
	}
	var storedPrincipal *identity.LoginPrincipal
	if repository := s.identityRepository(); repository != nil {
		var err error
		storedPrincipal, err = repository.FindLogin(ctx, "org", username, code)
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		if storedPrincipal == nil || storedPrincipal.Organization == nil || storedPrincipal.Organization.Status != identity.StatusActive {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
		if storedPrincipal.OrgAdmin != nil && (storedPrincipal.OrgAdmin.Status != identity.StatusActive || !identity.OrgRoleCanManage(storedPrincipal.OrgAdmin.Role)) {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
		if storedPrincipal.User != nil && (storedPrincipal.User.Status != identity.StatusActive || storedPrincipal.User.DeletedAt != nil || storedPrincipal.User.Role != identity.RoleTeacher || storedPrincipal.Member == nil || storedPrincipal.Member.Status != identity.StatusActive || storedPrincipal.Member.Role != identity.RoleTeacher || storedPrincipal.User.OrganizationID != storedPrincipal.Organization.ID) {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var organization *identity.Organization
	for _, candidate := range s.organizations {
		if strings.EqualFold(candidate.Code, code) {
			organization = candidate
			break
		}
	}
	if organization == nil || organization.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("机构编码或账号信息不正确")
	}
	var orgAdmin *identity.OrgAdmin
	var teacherMember *identity.OrgMember
	var teacherUser *identity.User
	for _, candidate := range s.orgAdmins {
		if candidate.OrganizationID == organization.ID && strings.EqualFold(candidate.Username, username) {
			orgAdmin = candidate
			break
		}
	}
	var principal identity.OrgAdmin
	if orgAdmin != nil {
		credential, ok := s.orgCredentials[orgAdmin.ID]
		if !ok || !identity.VerifyPassword(credential.Hash, input.Password) {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
		principal = copyValue(*orgAdmin)
	} else {
		for _, member := range s.orgMembers {
			if member.OrganizationID != organization.ID || member.Role != identity.RoleTeacher || member.Status != identity.StatusActive {
				continue
			}
			user := s.users[member.UserID]
			if user != nil && user.Status == identity.StatusActive && user.Role == identity.RoleTeacher && user.OrganizationID == organization.ID && strings.EqualFold(user.Phone, username) {
				teacherMember = member
				teacherUser = user
				break
			}
		}
		if teacherMember == nil || teacherUser == nil {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
		credential, ok := s.userCredentials[teacherUser.ID]
		if !ok || !identity.VerifyPassword(credential.Hash, input.Password) {
			return nil, apperr.Unauthorized("机构编码或账号信息不正确")
		}
		principal = s.synthesizeOrgAdminLocked(teacherMember, teacherUser)
	}
	if principal.Status != identity.StatusActive || len(identity.OrgPermissions(principal.Role)) == 0 || orgAdmin != nil && !identity.OrgRoleCanManage(principal.Role) {
		return nil, apperr.Unauthorized("机构编码或账号信息不正确")
	}
	if storedPrincipal != nil {
		storedID := ""
		if storedPrincipal.OrgAdmin != nil {
			storedID = storedPrincipal.OrgAdmin.ID
		}
		if storedPrincipal.User != nil {
			storedID = storedPrincipal.User.ID
		}
		hash := s.orgCredentials[principal.ID].Hash
		if teacherUser != nil {
			hash = s.userCredentials[principal.ID].Hash
		}
		if storedID != principal.ID || storedPrincipal.Organization.ID != organization.ID || storedPrincipal.PasswordHash != hash {
			return nil, apperr.New(503, 1506, "机构身份已改变，请重新读取后登录")
		}
	}
	now := time.Now().UTC()
	kind := identity.PrincipalOrgAdmin
	if teacherUser != nil {
		kind = identity.PrincipalOrgUser
	}
	tokens, err := s.issuePrincipalSessionLocked(kind, principal.ID, principal.Role, organization.ID, 0, sessionMeta{})
	if err != nil {
		return nil, apperr.Internal("签发机构会话失败")
	}
	if orgAdmin != nil {
		orgAdmin.LastLoginAt = &now
	} else {
		teacherUser.LastLoginAt = &now
		teacherUser.UpdatedAt = now
	}
	auditAdminID := principal.ID
	auditUserID := ""
	if teacherUser != nil {
		auditAdminID = ""
		auditUserID = teacherUser.ID
	}
	s.auditLocked(identity.Actor{
		AdminID:        auditAdminID,
		UserID:         auditUserID,
		OrganizationID: organization.ID,
		Role:           principal.Role,
		DisplayName:    principal.DisplayName,
	}, "org.login", "organization", organization.ID, "机构成员登录")
	return &OrgSession{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		Admin:        principal,
		Organization: copyValue(*organization),
	}, nil
}

// RefreshOrgSession rotates an org refresh token; the old JTI is revoked so a
// stolen token cannot be replayed. Tenant id always comes from the token.
func (s *Service) RefreshOrgSession(refreshToken string) (*OrgSession, error) {
	return s.RefreshOrgSessionContext(context.Background(), refreshToken)
}

func (s *Service) RefreshOrgSessionContext(ctx context.Context, refreshToken string) (*OrgSession, error) {
	claims, err := s.orgTokens.Parse(strings.TrimSpace(refreshToken))
	if err != nil || claims.Type != "org-refresh" {
		return nil, apperr.Unauthorized("机构刷新令牌无效")
	}
	if repository := s.identityRepository(); repository != nil {
		if _, err := repository.Authorize(ctx, claims); err != nil {
			return nil, identityRepositoryError(err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, revoked := s.revokedTokens[claims.JTI]; revoked {
		return nil, apperr.Unauthorized("机构刷新令牌已失效")
	}
	if !s.recordedSessionValidLocked(claims) {
		return nil, apperr.Unauthorized("机构刷新会话已失效")
	}
	organization := s.organizations[claims.OrganizationID]
	if organization == nil || organization.Status != identity.StatusActive {
		return nil, apperr.Forbidden("机构不可用")
	}
	principal, _, principalErr := s.resolveOrgPrincipalLocked(claims.Subject, organization.ID)
	if principalErr != nil {
		return nil, principalErr
	}
	s.revokedTokens[claims.JTI] = time.Unix(claims.ExpiresAt, 0).UTC()
	meta := sessionMeta{}
	if record := s.revokeRecordedSessionLocked(claims.JTI); record != nil {
		meta = sessionMeta{Device: record.Device, IP: record.IP, UserAgent: record.UserAgent}
	}
	kind := identity.PrincipalOrgAdmin
	if s.orgAdmins[principal.ID] == nil {
		kind = identity.PrincipalOrgUser
	}
	tokens, err := s.issuePrincipalSessionLocked(kind, principal.ID, principal.Role, organization.ID, 0, meta)
	if err != nil {
		return nil, apperr.Internal("签发机构会话失败")
	}
	s.markDirtyLocked()
	return &OrgSession{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		ExpiresAt:    tokens.ExpiresAt,
		Admin:        principal,
		Organization: copyValue(*organization),
	}, nil
}

func (s *Service) AdminProfile(adminID string) (*identity.Admin, error) {
	if repository := s.identityRepository(); repository != nil {
		admin, err := repository.LoadAdmin(context.Background(), adminID)
		return admin, identityRepositoryError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	adminUser := s.admins[adminID]
	if adminUser == nil {
		return nil, apperr.NotFound("管理员不存在")
	}
	result := copyValue(*adminUser)
	result.Permissions = identity.AdminPermissions(adminUser.Role)
	return &result, nil
}

func roundPercent(value float64) float64 {
	return math.Round(value*10) / 10
}

func (s *Service) AdminUsers(query, status string) []AdminUserRow {
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]AdminUserRow, 0)
	for _, user := range s.users {
		if status != "" && status != "all" && user.Status != status {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(user.Nickname+" "+user.Phone+" "+user.ID), query) {
			continue
		}
		account := billing.Account{UserID: user.ID}
		if current := s.accounts[user.ID]; current != nil {
			account = billing.AccountView(*current, time.Now().UTC())
		}
		row := AdminUserRow{User: copyValue(*user), Account: account}
		row.Subscription, row.Plan = s.activeSubscriptionLocked(user.ID)
		for _, work := range s.works {
			if work.OwnerID == user.ID && work.DeletedAt == nil {
				row.WorkCount++
				if s.workHasPublicSnapshotLocked(work) {
					row.Published++
				}
			}
		}
		result = append(result, row)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if !result[i].User.CreatedAt.Equal(result[j].User.CreatedAt) {
			return result[i].User.CreatedAt.After(result[j].User.CreatedAt)
		}
		return result[i].User.ID < result[j].User.ID
	})
	return result
}

func (s *Service) AdminUser(userID string) (*AdminUserRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user := s.users[userID]
	if user == nil {
		return nil, apperr.NotFound("用户不存在")
	}
	account := billing.Account{UserID: userID}
	if current := s.accounts[userID]; current != nil {
		account = billing.AccountView(*current, time.Now().UTC())
	}
	row := &AdminUserRow{User: copyValue(*user), Account: account}
	row.Subscription, row.Plan = s.activeSubscriptionLocked(userID)
	for _, work := range s.works {
		if work.OwnerID == userID && work.DeletedAt == nil {
			row.WorkCount++
			if s.workHasPublicSnapshotLocked(work) {
				row.Published++
			}
		}
	}
	return row, nil
}

func (s *Service) AdminUpdateUserStatus(actor identity.Actor, userID, status, reason string) (*identity.User, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return nil, apperr.Forbidden("当前管理员无用户处置权限")
	}
	if status != identity.StatusActive && status != identity.StatusDisabled {
		return nil, apperr.BadRequest("用户状态无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil {
		return nil, apperr.NotFound("用户不存在")
	}
	before := map[string]any{"status": user.Status}
	reason, err := identity.ValidateStatusChange(*user, status, reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	user.Status = status
	user.UpdatedAt = time.Now().UTC()
	if status == identity.StatusDisabled {
		for _, record := range s.sessionsByID {
			if record.UserID == userID && record.RevokedAt == nil {
				revoked := user.UpdatedAt
				record.RevokedAt = &revoked
				s.revokedTokens[record.AccessJTI] = record.ExpiresAt
				s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
			}
		}
	}
	s.auditChangeLocked(actor, "admin.user.status", "user", userID, fmt.Sprintf("用户状态调整为 %s：%s", status, reason),
		before, map[string]any{"status": status, "reason": reason})
	result := copyValue(*user)
	return &result, nil
}

type AdminUserBatchStatusInput struct {
	UserIDs []string `json:"userIds"`
	Status  string   `json:"status"`
	Reason  string   `json:"reason"`
}

type AdminBatchResult struct {
	Requested int      `json:"requested"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

// AdminBatchUpdateUserStatus keeps per-account validation and audit while
// reporting partial failures so one stale selection cannot hide other updates.
func (s *Service) AdminBatchUpdateUserStatus(actor identity.Actor, input AdminUserBatchStatusInput) (*AdminBatchResult, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return nil, apperr.Forbidden("当前管理员无用户处置权限")
	}
	status := strings.TrimSpace(input.Status)
	if status != identity.StatusActive && status != identity.StatusDisabled {
		return nil, apperr.BadRequest("用户状态无效")
	}
	reason, reasonErr := identity.AdministrationReason(input.Reason)
	if reasonErr != nil {
		return nil, apperr.BadRequest(reasonErr.Error())
	}
	if len(input.UserIDs) == 0 {
		return nil, apperr.BadRequest("请选择至少一个用户")
	}
	if len(input.UserIDs) > 100 {
		return nil, apperr.BadRequest("单次最多操作 100 个用户")
	}
	seen := map[string]bool{}
	userIDs := make([]string, 0, len(input.UserIDs))
	for _, raw := range input.UserIDs {
		userID := strings.TrimSpace(raw)
		if userID == "" || seen[userID] {
			continue
		}
		seen[userID] = true
		userIDs = append(userIDs, userID)
	}
	if len(userIDs) == 0 {
		return nil, apperr.BadRequest("请选择至少一个有效用户")
	}
	result := &AdminBatchResult{Requested: len(userIDs), Errors: make([]string, 0)}
	for _, userID := range userIDs {
		if _, err := s.AdminUpdateUserStatus(actor, userID, status, reason); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, userID+"："+err.Error())
			continue
		}
		result.Succeeded++
	}
	s.mu.Lock()
	s.auditLocked(actor, "admin.user.batch_status", "user", strings.Join(userIDs, ","),
		fmt.Sprintf("批量调整用户状态为 %s：成功 %d，失败 %d，原因：%s", status, result.Succeeded, result.Failed, reason))
	s.mu.Unlock()
	return result, nil
}

type AdminRateLimitInput struct {
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

// AdminRateLimitUser temporarily blocks expensive write actions. The account
// stays active so the user can read content, review the reason, and contact
// support; only generation, upload and export paths consult this deadline.
func (s *Service) AdminRateLimitUser(actor identity.Actor, userID string, input AdminRateLimitInput) (*identity.User, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return nil, apperr.Forbidden("当前管理员无用户处置权限")
	}
	reason, err := identity.AdministrationReason(input.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if input.Minutes < 1 || input.Minutes > 60*24*30 {
		return nil, apperr.BadRequest("限流时长需在 1 分钟到 30 天之间")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil {
		return nil, apperr.NotFound("用户不存在")
	}
	now := time.Now().UTC()
	until := now.Add(time.Duration(input.Minutes) * time.Minute)
	before := map[string]any{"rateLimitedUntil": user.RateLimitedUntil, "rateLimitReason": user.RateLimitReason}
	user.RateLimitedUntil = &until
	user.RateLimitReason = reason
	user.UpdatedAt = now
	s.addNotificationLocked(userID, "system", "账号创作功能已临时限流", "限流至 "+until.In(chinaNow().Location()).Format("2006-01-02 15:04")+"："+reason, "/profile")
	s.auditChangeLocked(actor, "admin.user.rate_limit", "user", userID, fmt.Sprintf("用户限流 %d 分钟：%s", input.Minutes, reason),
		before, map[string]any{"rateLimitedUntil": until, "rateLimitReason": reason})
	result := copyValue(*user)
	return &result, nil
}

func (s *Service) AdminClearUserRateLimit(actor identity.Actor, userID, reason string) (*identity.User, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return nil, apperr.Forbidden("当前管理员无用户处置权限")
	}
	reason, err := identity.AdministrationReason(reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user := s.users[userID]
	if user == nil {
		return nil, apperr.NotFound("用户不存在")
	}
	before := map[string]any{"rateLimitedUntil": user.RateLimitedUntil, "rateLimitReason": user.RateLimitReason}
	user.RateLimitedUntil = nil
	user.RateLimitReason = ""
	user.UpdatedAt = time.Now().UTC()
	s.addNotificationLocked(userID, "system", "账号创作功能已恢复", reason, "/profile")
	s.auditChangeLocked(actor, "admin.user.rate_limit_clear", "user", userID, "解除用户限流："+reason,
		before, map[string]any{"rateLimitedUntil": nil, "rateLimitReason": ""})
	result := copyValue(*user)
	return &result, nil
}

func (s *Service) checkUserWriteAllowedLocked(userID string) error {
	user := s.users[userID]
	if user == nil || user.Status != identity.StatusActive {
		return apperr.Forbidden("账号不可用")
	}
	if user.RateLimitedUntil != nil && user.RateLimitedUntil.After(time.Now().UTC()) {
		until := user.RateLimitedUntil.In(chinaNow().Location()).Format("2006-01-02 15:04")
		return apperr.New(429, 1006, fmt.Sprintf("账号创作功能已临时限流至 %s：%s", until, firstNonEmpty(user.RateLimitReason, "请联系客服")))
	}
	return nil
}

func (s *Service) AdminWorks(query, status, workType string) []content.Work {
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]content.Work, 0)
	for _, work := range s.works {
		if work.DeletedAt != nil {
			continue
		}
		if status != "" && status != "all" && work.Status != status {
			continue
		}
		if workType != "" && workType != "all" && work.Type != workType {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(work.Title+" "+work.OwnerName+" "+work.ID), query) {
			continue
		}
		result = append(result, copyValue(*work))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

// AdminDeletedWorks lists soft-deleted works so operators can recover or purge
// them. Author-facing list endpoints intentionally hide these rows.
func (s *Service) AdminDeletedWorks(query string) []content.Work {
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]content.Work, 0)
	for _, work := range s.works {
		if work.DeletedAt == nil {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(work.Title+" "+work.OwnerName+" "+work.ID), query) {
			continue
		}
		result = append(result, copyValue(*work))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].DeletedAt.After(*result[j].DeletedAt) })
	return result
}

// AdminRestoreDeletedWork reverses a soft delete and returns the work to draft.
// Publication snapshots stay archived so the author must re-publish explicitly.
func (s *Service) AdminRestoreDeletedWork(actor identity.Actor, workID string) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return nil, apperr.Conflict("作品未在回收站中")
	}
	now := time.Now().UTC()
	work.DeletedAt = nil
	work.Status = content.StatusDraft
	work.PublishedAt = nil
	work.UpdatedAt = now
	s.removePublicationsLocked(workID, "archived", "从回收站恢复为草稿，需重新发布")
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	s.auditChangeLocked(actor, "admin.work.restore_deleted", "work", workID, "从回收站恢复《"+work.Title+"》",
		map[string]any{"deleted": true}, map[string]any{"deleted": false, "status": work.Status})
	result := copyValue(*work)
	return &result, nil
}

// AdminPurgeWork permanently deletes a trashed work and its dependent content.
// Assets are untouched because they may be referenced by other works.
func (s *Service) AdminPurgeWork(actor identity.Actor, workID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return err
	}
	work := s.works[workID]
	if work == nil {
		return apperr.NotFound("作品不存在")
	}
	if work.DeletedAt == nil {
		return apperr.Conflict("请先将作品移入回收站再彻底删除")
	}
	if err := s.validateWorkRemovalLocked(workID); err != nil {
		return err
	}
	title := work.Title
	s.removeWorkLocked(workID)
	s.auditChangeLocked(actor, "admin.work.purge", "work", workID, "彻底删除《"+title+"》",
		map[string]any{"title": title, "deleted": true}, nil)
	return nil
}

func (s *Service) AdminWork(workID string) (*AdminWorkDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.adminWorkLocked(workID, true)
}

func (s *Service) adminWorkLocked(workID string, preview bool) (*AdminWorkDetail, error) {
	work := s.works[workID]
	if work == nil {
		return nil, apperr.NotFound("作品不存在")
	}
	result := &AdminWorkDetail{WorkDetail: WorkDetail{Work: copyValue(*work)}}
	if book := s.books[workID]; preview && book != nil {
		item := copyValue(*book)
		result.Book = &item
	}
	if document := s.documents[workID]; preview && document != nil {
		item := copyValue(*document)
		result.Document = &item
	}
	if project := s.videos[workID]; preview && project != nil {
		item := copyValue(*project)
		result.Video = &item
	}
	if preview {
		if project := s.cardProjectLocked(workID); project != nil {
			item := copyValue(*project)
			result.CardSet = &item
		}
	}
	var latest, public, restorable *editor.Publication
	for _, publication := range s.publications {
		if publication.WorkID == workID && publication.AuthorID == work.OwnerID {
			if latest == nil || editor.NewerPublication(*publication, *latest) {
				latest = publication
			}
			if s.publicationVisibleLocked(publication) && (public == nil || editor.NewerPublication(*publication, *public)) {
				public = publication
			}
			if publication.Status == "unpublished" && publication.PublishedAt != nil && (restorable == nil || editor.NewerPublication(*publication, *restorable)) {
				restorable = publication
			}
		}
	}
	if latest != nil {
		item := *latest
		if !preview {
			item.Pages, item.Summary = nil, ""
		}
		item = copyValue(item)
		result.Publication = &item
	}
	if public != nil && work.DeletedAt == nil {
		result.PublicPublicationID = public.ID
	}
	if restorable != nil && work.Status == content.StatusDraft && work.DeletedAt == nil {
		result.RestorablePublicationID = restorable.ID
	}
	return result, nil
}

// AdminTakeDownWork withdraws a published work without touching the author's
// draft: the publication snapshot is marked unpublished so the public reader
// stops serving it, while the work returns to draft for the author to fix.
func (s *Service) AdminTakeDownWork(actor identity.Actor, workID, reason string) (*content.Work, error) {
	reason, reasonErr := identity.AdministrationReason(reason)
	if reasonErr != nil {
		return nil, apperr.BadRequest(reasonErr.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	public := false
	for _, publication := range s.publications {
		if publication.WorkID == workID && publication.Status == content.StatusPublished {
			public = true
		}
	}
	if !public {
		return nil, apperr.Conflict("作品没有当前公开快照")
	}
	now := time.Now().UTC()
	s.removePublicationsLocked(workID, "unpublished", reason)
	before := map[string]any{"status": work.Status}
	work.Status = content.StatusDraft
	work.PublishedAt = nil
	work.UpdatedAt = now
	s.addNotificationLocked(work.OwnerID, "review", "作品已被下架", "《"+work.Title+"》已下架："+reason, "/works")
	s.auditChangeLocked(actor, "admin.work.takedown", "work", workID, "下架《"+work.Title+"》："+reason,
		before, map[string]any{"status": work.Status, "reason": reason})
	result := copyValue(*work)
	return &result, nil
}

// AdminRestoreWork re-publishes a previously taken-down work. It only touches
// works whose publication snapshot still exists, so a work that never passed
// review must go through the normal publish flow again.
func (s *Service) AdminRestoreWork(actor identity.Actor, workID, note string) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adminRestoreWorkLocked(actor, workID, note)
}

func (s *Service) adminRestoreWorkLocked(actor identity.Actor, workID, note string) (*content.Work, error) {
	actor, err := s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	note, noteErr := identity.AdministrationReason(note)
	if noteErr != nil {
		return nil, apperr.BadRequest(noteErr.Error())
	}
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if work.Status != content.StatusDraft {
		return nil, apperr.Conflict("仅可恢复下架后的草稿，待审或被驳回内容需重新审核")
	}
	target := s.restorablePublicationLocked(workID)
	if target == nil {
		return nil, apperr.Conflict("该作品没有可恢复的发布快照，请作者重新发布")
	}
	for _, publication := range s.publications {
		if publication.WorkID == workID && publication.Status == content.StatusPending {
			return nil, apperr.Conflict("作品有待审快照，不能恢复旧版本")
		}
	}
	if target.AuthorID != work.OwnerID {
		return nil, apperr.Conflict("快照归属与作品不一致")
	}
	if err := s.ensurePublicationAssetsApprovedLocked(&content.Work{CoverURL: target.CoverURL}, target.Pages); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	before := map[string]any{"status": work.Status}
	target.Status = content.StatusPublished
	target.PublishedAt = &now
	target.ReviewNote = strings.TrimSpace(note)
	work.Status = content.StatusPublished
	work.PublishedAt = &now
	work.UpdatedAt = now
	s.addNotificationLocked(work.OwnerID, "review", "作品已恢复公开", "《"+work.Title+"》已重新上架。", "/read/"+target.ID)
	s.auditChangeLocked(actor, "admin.work.restore", "work", workID, "恢复《"+work.Title+"》",
		before, map[string]any{"status": work.Status, "note": strings.TrimSpace(note)})
	result := copyValue(*work)
	return &result, nil
}

type AdminWorkBatchInput struct {
	WorkIDs []string `json:"workIds"`
	Reason  string   `json:"reason"`
	Note    string   `json:"note"`
}

type AdminWorkBatchResult struct {
	Requested int      `json:"requested"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

// AdminBatchTakeDownWorks applies the same per-work domain rules as a single
// take-down and reports partial failures instead of rolling back valid items.
func (s *Service) AdminBatchTakeDownWorks(actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	s.mu.RLock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "reviews.write")
	s.mu.RUnlock()
	if permissionErr != nil {
		return nil, permissionErr
	}
	ids, err := normalizeBatchWorkIDs(input.WorkIDs)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, apperr.BadRequest("请填写批量下架原因")
	}
	result := &AdminWorkBatchResult{Requested: len(ids), Errors: make([]string, 0)}
	for _, workID := range ids {
		if _, appErr := s.AdminTakeDownWork(actor, workID, reason); appErr != nil {
			result.Failed++
			result.Errors = append(result.Errors, workID+"："+appErr.Error())
			continue
		}
		result.Succeeded++
	}
	s.mu.Lock()
	s.auditLocked(actor, "admin.work.batch_takedown", "work", strings.Join(ids, ","),
		fmt.Sprintf("批量下架 %d 个作品：成功 %d，失败 %d，原因：%s", result.Requested, result.Succeeded, result.Failed, reason))
	s.mu.Unlock()
	return result, nil
}

// AdminBatchRestoreWorks only restores works that still have an unpublished
// publication snapshot. Works that never passed review must be re-published by
// the author, so they are reported individually rather than silently skipped.
func (s *Service) AdminBatchRestoreWorks(actor identity.Actor, input AdminWorkBatchInput) (*AdminWorkBatchResult, error) {
	s.mu.RLock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "reviews.write")
	s.mu.RUnlock()
	if permissionErr != nil {
		return nil, permissionErr
	}
	ids, err := normalizeBatchWorkIDs(input.WorkIDs)
	if err != nil {
		return nil, err
	}
	note, noteErr := identity.AdministrationReason(input.Note)
	if noteErr != nil {
		return nil, apperr.BadRequest(noteErr.Error())
	}
	result := &AdminWorkBatchResult{Requested: len(ids), Errors: make([]string, 0)}
	for _, workID := range ids {
		if _, appErr := s.AdminRestoreWork(actor, workID, note); appErr != nil {
			result.Failed++
			result.Errors = append(result.Errors, workID+"："+appErr.Error())
			continue
		}
		result.Succeeded++
	}
	s.mu.Lock()
	s.auditLocked(actor, "admin.work.batch_restore", "work", strings.Join(ids, ","),
		fmt.Sprintf("批量恢复 %d 个作品：成功 %d，失败 %d", result.Requested, result.Succeeded, result.Failed))
	s.mu.Unlock()
	return result, nil
}

func normalizeBatchWorkIDs(workIDs []string) ([]string, error) {
	if len(workIDs) == 0 {
		return nil, apperr.BadRequest("请选择至少一个作品")
	}
	if len(workIDs) > 50 {
		return nil, apperr.BadRequest("单次最多操作 50 个作品")
	}
	seen := make(map[string]struct{}, len(workIDs))
	result := make([]string, 0, len(workIDs))
	for _, raw := range workIDs {
		workID := strings.TrimSpace(raw)
		if workID == "" {
			return nil, apperr.BadRequest("作品 ID 不能为空")
		}
		if _, exists := seen[workID]; exists {
			continue
		}
		seen[workID] = struct{}{}
		result = append(result, workID)
	}
	return result, nil
}

type AdminWorkPatch = content.CurationPatch

// AdminPatchWork edits platform-level metadata only. Title, pages and document
// content stay with the author; operators can retag, reclassify or move a work
// between series for curation purposes.
func (s *Service) AdminPatchWork(actor identity.Actor, workID string, input AdminWorkPatch) (*content.Work, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if work == nil || work.DeletedAt != nil {
		return nil, apperr.NotFound("作品不存在")
	}
	if input.ExpectedUpdatedAt != nil && !input.ExpectedUpdatedAt.Equal(work.UpdatedAt) {
		return nil, apperr.Conflict("作品资料已变化，请重新读取后核对")
	}
	next, err := content.PrepareCuration(*work, input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.SeriesID != "" {
		series := s.series[next.SeriesID]
		if series == nil || series.OwnerID != work.OwnerID {
			return nil, apperr.BadRequest("只能加入同一作者的系列")
		}
	}
	before := map[string]any{
		"tags": append([]string(nil), work.Tags...), "style": work.Style,
		"ageRange": work.AgeRange, "seriesId": work.SeriesID,
	}
	oldSeries := work.SeriesID
	next.UpdatedAt = time.Now().UTC()
	if !next.UpdatedAt.After(work.UpdatedAt) {
		next.UpdatedAt = work.UpdatedAt.Add(time.Nanosecond)
	}
	*work = next
	if oldSeries != "" {
		s.refreshSeriesCountLocked(oldSeries)
	}
	if work.SeriesID != "" {
		s.refreshSeriesCountLocked(work.SeriesID)
	}
	s.auditChangeLocked(actor, "admin.work.patch", "work", workID, "更新作品标签与分类",
		before, map[string]any{
			"tags": append([]string(nil), work.Tags...), "style": work.Style,
			"ageRange": work.AgeRange, "seriesId": work.SeriesID,
		})
	result := copyValue(*work)
	return &result, nil
}

func (s *Service) AdminSeries() []AdminSeriesRow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows := make([]AdminSeriesRow, 0, len(s.series))
	for _, series := range s.series {
		item := copyValue(*series)
		published, drafts := 0, 0
		for _, work := range s.works {
			if work.SeriesID != series.ID || work.DeletedAt != nil {
				continue
			}
			if s.workHasPublicSnapshotLocked(work) {
				published++
			} else {
				drafts++
			}
		}
		rows = append(rows, AdminSeriesRow{Series: item, Published: published, Drafts: drafts})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Series.Sort != rows[j].Series.Sort {
			return rows[i].Series.Sort < rows[j].Series.Sort
		}
		return rows[i].Series.UpdatedAt.After(rows[j].Series.UpdatedAt)
	})
	return rows
}

type AdminSeriesRow = content.AdministrationSeries

type AdminSeriesPatch struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
	Status      *string   `json:"status"`
	Featured    *bool     `json:"featured"`
	Sort        *int      `json:"sort"`
}

func (s *Service) AdminPatchSeries(actor identity.Actor, seriesID string, input AdminSeriesPatch) (*content.Series, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	series := s.series[seriesID]
	if series == nil {
		return nil, apperr.NotFound("系列不存在")
	}
	prepared := copyValue(*series)
	series = &prepared
	before := map[string]any{"title": series.Title, "status": series.Status, "tags": append([]string(nil), series.Tags...), "featured": series.Featured, "sort": series.Sort}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" || len([]rune(title)) > 40 {
			return nil, apperr.BadRequest("系列名称需为 1-40 个字符")
		}
		series.Title = title
	}
	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if len([]rune(description)) > 300 {
			return nil, apperr.BadRequest("系列说明最多 300 字")
		}
		series.Description = description
	}
	if input.Tags != nil {
		if len(*input.Tags) > 8 {
			return nil, apperr.BadRequest("系列最多 8 个标签")
		}
		series.Tags = sanitizeTags(*input.Tags)
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "draft" && status != "published" && status != "archived" {
			return nil, apperr.BadRequest("系列状态需为 draft、published 或 archived")
		}
		series.Status = status
	}
	if input.Featured != nil {
		series.Featured = *input.Featured
	}
	if input.Sort != nil {
		if *input.Sort < 0 || *input.Sort > 9999 {
			return nil, apperr.BadRequest("系列排序需在 0-9999 之间")
		}
		series.Sort = *input.Sort
	}
	series.UpdatedAt = time.Now().UTC()
	s.series[seriesID] = series
	s.auditChangeLocked(actor, "admin.series.patch", "series", seriesID, "更新系列「"+series.Title+"」",
		before, map[string]any{"title": series.Title, "status": series.Status, "tags": append([]string(nil), series.Tags...), "featured": series.Featured, "sort": series.Sort})
	result := copyValue(*series)
	return &result, nil
}

func (s *Service) AdminReviews(status string) []admin.ReviewItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.ReviewItem, 0)
	for _, review := range s.reviews {
		if status != "" && status != "all" && review.Status != status {
			continue
		}
		result = append(result, copyValue(*review))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].SubmittedAt.After(result[j].SubmittedAt) })
	return result
}

func (s *Service) ModerationItems(status string) []admin.ModerationItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.ModerationItem, 0)
	for _, item := range s.moderation {
		if status != "" && status != "all" && item.Status != status {
			continue
		}
		result = append(result, copyValue(*item))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) ApproveModeration(actor identity.Actor, itemID string, input ApproveModerationInput) (*admin.ModerationItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	note, noteErr := identity.AdministrationReason(input.Note)
	if noteErr != nil {
		return nil, apperr.BadRequest(noteErr.Error())
	}
	item := s.moderation[itemID]
	if item == nil {
		return nil, apperr.NotFound("素材审核记录不存在")
	}
	if item.Status != "pending" {
		return nil, apperr.Conflict("该素材审核已处理")
	}
	asset := s.assets[item.AssetID]
	if asset == nil || asset.Status == "deleted" || asset.OwnerID != item.OwnerID {
		return nil, apperr.NotFound("素材不存在或已删除")
	}
	now := time.Now().UTC()
	statusReason := note
	item.Status = "approved"
	item.Reason = statusReason
	item.ReviewedAt = &now
	item.ReviewerName = actor.DisplayName
	asset.Status = "ready"
	s.addNotificationLocked(item.OwnerID, "review", "素材审核通过", "《"+item.Name+"》已可用于公开作品。", "/works")
	s.auditLocked(actor, "admin.moderation.approve", "asset", item.AssetID, "素材审核通过《"+item.Name+"》")
	result := copyValue(*item)
	return &result, nil
}

func (s *Service) RejectModeration(actor identity.Actor, itemID string, input RejectModerationInput) (*admin.ModerationItem, error) {
	reason, err := identity.AdministrationReason(input.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	item := s.moderation[itemID]
	if item == nil {
		return nil, apperr.NotFound("素材审核记录不存在")
	}
	if item.Status != "pending" {
		return nil, apperr.Conflict("该素材审核已处理")
	}
	asset := s.assets[item.AssetID]
	if asset == nil || asset.Status == "deleted" || asset.OwnerID != item.OwnerID {
		return nil, apperr.NotFound("素材不存在或已删除")
	}
	now := time.Now().UTC()
	item.Status = "rejected"
	item.Reason = reason
	item.ReviewedAt = &now
	item.ReviewerName = actor.DisplayName
	asset.Status = "rejected"
	s.addNotificationLocked(item.OwnerID, "review", "素材审核未通过", "《"+item.Name+"》审核未通过："+reason, "/works")
	s.auditLocked(actor, "admin.moderation.reject", "asset", item.AssetID, "素材审核驳回《"+item.Name+"》："+reason)
	result := copyValue(*item)
	return &result, nil
}

func (s *Service) ApproveReview(actor identity.Actor, reviewID string, input ApproveReviewInput) (*admin.ReviewItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.ReviewPublicationContext(ctx, actor, reviewID, true, input)
}

func (s *Service) approveReviewMemory(actor identity.Actor, reviewID string, input ApproveReviewInput) (*admin.ReviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	note, err := identity.AdministrationReason(input.Note)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	review := s.reviews[reviewID]
	if review == nil {
		return nil, apperr.NotFound("审核记录不存在")
	}
	if review.Status != "pending" {
		return nil, apperr.Conflict("该审核已处理")
	}
	publication, work, err := s.reviewTargetLocked(review)
	if err != nil {
		return nil, err
	}
	if err = s.ensurePublicationAssetsApprovedLocked(&content.Work{ID: publication.WorkID, OwnerID: publication.AuthorID, CoverURL: publication.CoverURL}, publication.Pages); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for _, old := range s.publications {
		if old.WorkID == work.ID && old.ID != publication.ID && old.Status == content.StatusPublished {
			old.Status = "superseded"
		}
	}
	review.Status = "approved"
	review.ReviewedAt = &now
	review.ReviewerName = actor.DisplayName
	review.Reason = note
	publication.Status = content.StatusPublished
	publication.PublishedAt = &now
	publication.ReviewNote = review.Reason
	if work := s.works[publication.WorkID]; work != nil {
		work.Status = content.StatusPublished
		work.PublishedAt = &now
		work.UpdatedAt = now
	}
	s.addNotificationLocked(publication.AuthorID, "review", "作品审核通过", "《"+publication.Title+"》已经在广场发布。", "/read/"+publication.ID)
	s.auditLocked(actor, "admin.review.approve", "publication", publication.ID, "审核通过《"+publication.Title+"》")
	s.markDirtyLocked()
	result := copyValue(*review)
	return &result, nil
}

func (s *Service) RejectReview(actor identity.Actor, reviewID string, input RejectReviewInput) (*admin.ReviewItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.ReviewPublicationContext(ctx, actor, reviewID, false, input)
}

func (s *Service) rejectReviewMemory(actor identity.Actor, reviewID string, input RejectReviewInput) (*admin.ReviewItem, error) {
	reason, err := identity.AdministrationReason(input.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "reviews.write")
	if err != nil {
		return nil, err
	}
	review := s.reviews[reviewID]
	if review == nil {
		return nil, apperr.NotFound("审核记录不存在")
	}
	if review.Status != "pending" {
		return nil, apperr.Conflict("该审核已处理")
	}
	publication, _, err := s.reviewTargetLocked(review)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	review.Status = "rejected"
	review.ReviewedAt = &now
	review.ReviewerName = actor.DisplayName
	review.Reason = reason
	publication.Status = content.StatusRejected
	publication.ReviewNote = reason
	if work := s.works[publication.WorkID]; work != nil {
		work.Status = content.StatusRejected
		work.UpdatedAt = now
	}
	s.addNotificationLocked(publication.AuthorID, "review", "作品审核未通过", "原因："+reason, "/works")
	s.auditLocked(actor, "admin.review.reject", "publication", publication.ID, "驳回《"+publication.Title+"》："+reason)
	s.markDirtyLocked()
	result := copyValue(*review)
	return &result, nil
}

func (s *Service) AdminReports(status string) []community.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]community.Report, 0)
	for _, report := range s.reports {
		if status != "" && status != "all" && report.Status != status {
			continue
		}
		result = append(result, copyValue(*report))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) ResolveReport(actor identity.Actor, reportID string, input ResolveReportInput) (*community.Report, error) {
	action := strings.TrimSpace(input.Action)
	switch action {
	case "processing", "resolve", "take_down", "reject":
	default:
		return nil, apperr.BadRequest("举报处置动作无效")
	}
	resolution, err := identity.AdministrationReason(input.Resolution)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.Resolution = resolution
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "reports.write")
	if err != nil {
		return nil, err
	}
	report := s.reports[reportID]
	if report == nil {
		return nil, apperr.NotFound("举报记录不存在")
	}
	if report.Status == community.ReportResolved || report.Status == community.ReportRejected {
		return nil, apperr.Conflict("举报已处理")
	}
	if action == "processing" && report.Status == community.ReportProcessing {
		return nil, apperr.Conflict("举报已经受理")
	}
	if action == "take_down" {
		publication := s.publications[report.PublicationID]
		if publication == nil || publication.WorkID != report.WorkID || s.works[report.WorkID] == nil {
			return nil, apperr.Conflict("举报关联作品或快照不存在，无法执行下架")
		}
	}
	previousStatus := report.Status
	now := time.Now().UTC()
	switch action {
	case "reject":
		report.Status = community.ReportRejected
	case "processing":
		report.Status = community.ReportProcessing
		report.Resolution = strings.TrimSpace(input.Resolution)
		report.UpdatedAt = now
		s.addNotificationLocked(report.ReporterID, "report", "举报已受理", "我们正在核实你的举报："+report.Reason, "")
		s.auditChangeLocked(actor, "admin.report.processing", "report", report.ID, "受理举报："+report.Reason,
			map[string]any{"status": previousStatus}, map[string]any{"status": report.Status})
		s.markDirtyLocked()
		result := copyValue(*report)
		return &result, nil
	case "take_down":
		report.Status = community.ReportResolved
		s.removePublicationsLocked(report.WorkID, "removed", "举报核实下架："+resolution)
		if publication := s.publications[report.PublicationID]; publication != nil {
			publication.Status = "removed"
			publication.ReviewNote = "举报核实下架：" + firstNonEmpty(strings.TrimSpace(input.Resolution), report.Reason)
			if work := s.works[publication.WorkID]; work != nil {
				work.Status = content.StatusRejected
				work.PublishedAt = nil
				work.UpdatedAt = now
				s.addNotificationLocked(work.OwnerID, "review", "作品已下架", "《"+work.Title+"》因举报核实被下架："+firstNonEmpty(strings.TrimSpace(input.Resolution), report.Reason), "/works")
			}
		}
	default:
		report.Status = community.ReportResolved
	}
	report.Resolution = strings.TrimSpace(input.Resolution)
	report.UpdatedAt = now
	report.ResolvedAt = &now
	s.addNotificationLocked(report.ReporterID, "report", "举报处理结果", "你的举报已处理："+firstNonEmpty(report.Resolution, "感谢你的反馈。"), "")
	s.auditChangeLocked(actor, "admin.report.resolve", "report", report.ID, "处理举报："+report.Reason,
		map[string]any{"status": previousStatus},
		map[string]any{"status": report.Status, "action": action, "resolution": report.Resolution})
	s.markDirtyLocked()
	result := copyValue(*report)
	return &result, nil
}

type BatchReportResolveInput struct {
	ReportIDs  []string `json:"reportIds"`
	Action     string   `json:"action"`
	Resolution string   `json:"resolution"`
}

type BatchReportResolveResult struct {
	Requested int      `json:"requested"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

// BatchResolveReports applies the normal report state machine to each selected
// report. A single invalid item is reported back without rolling back valid
// decisions, and the batch itself leaves one aggregate audit entry.
func (s *Service) BatchResolveReports(actor identity.Actor, input BatchReportResolveInput) (*BatchReportResolveResult, error) {
	s.mu.RLock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "reports.write")
	s.mu.RUnlock()
	if permissionErr != nil {
		return nil, permissionErr
	}
	if len(input.ReportIDs) == 0 {
		return nil, apperr.BadRequest("请选择至少一条举报")
	}
	if len(input.ReportIDs) > 100 {
		return nil, apperr.BadRequest("单次最多处理 100 条举报")
	}
	action := strings.TrimSpace(input.Action)
	if action == "" {
		action = "resolve"
	}
	switch action {
	case "processing", "resolve", "take_down", "reject":
	default:
		return nil, apperr.BadRequest("批量举报动作需为 processing、resolve、take_down 或 reject")
	}
	if action != "reject" && strings.TrimSpace(input.Resolution) == "" {
		return nil, apperr.BadRequest("请填写处理说明")
	}
	if _, err := identity.AdministrationReason(input.Resolution); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	seen := make(map[string]struct{}, len(input.ReportIDs))
	ids := make([]string, 0, len(input.ReportIDs))
	for _, raw := range input.ReportIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, apperr.BadRequest("举报 ID 不能为空")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	result := &BatchReportResolveResult{Requested: len(ids), Errors: make([]string, 0)}
	for _, reportID := range ids {
		if _, appErr := s.ResolveReport(actor, reportID, ResolveReportInput{Action: action, Resolution: input.Resolution}); appErr != nil {
			result.Failed++
			result.Errors = append(result.Errors, reportID+"："+appErr.Error())
			continue
		}
		result.Succeeded++
	}
	s.mu.Lock()
	s.auditLocked(actor, "admin.report.batch", "report", strings.Join(ids, ","),
		fmt.Sprintf("批量处理举报 %d 条：动作 %s，成功 %d，失败 %d", result.Requested, action, result.Succeeded, result.Failed))
	s.mu.Unlock()
	return result, nil
}

func (s *Service) AdminOrders(status string) []billing.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Order, 0)
	for _, order := range s.orders {
		if status != "" && status != "all" && order.Status != status {
			continue
		}
		result = append(result, copyValue(*order))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) RefundOrder(actor identity.Actor, orderID string, input RefundOrderInput) (*billing.Order, error) {
	reason, err := identity.AdministrationReason(input.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	order := s.orders[orderID]
	if order == nil {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status != billing.OrderPaid {
		return nil, apperr.Conflict("仅已支付订单可以退款")
	}
	if err := s.validateAdminRefundLocked(order); err != nil {
		return nil, err
	}
	if err := s.markOrderRefundedLocked(order, reason); err != nil {
		return nil, err
	}
	s.auditChangeLocked(actor, "admin.order.refund", "order", order.ID, "退款 "+fmt.Sprintf("%.2f 元：%s", float64(order.AmountCents)/100, reason),
		map[string]any{"status": billing.OrderPaid, "amountCents": order.AmountCents},
		map[string]any{"status": order.Status, "reason": reason})
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) AdminPlans() []billing.Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Plan, 0, len(s.plans))
	for _, plan := range s.plans {
		result = append(result, copyValue(*plan))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Level < result[j].Level })
	return result
}

func (s *Service) UpdatePlan(actor identity.Actor, input billing.Plan) (*billing.Plan, error) {
	next, err := billing.PreparePlan(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	plan := s.plans[input.ID]
	if plan == nil {
		return nil, apperr.NotFound("套餐不存在")
	}
	before := copyValue(*plan)
	*plan = next
	s.plans[plan.ID] = plan
	s.auditChangeLocked(actor, "admin.plan.update", "plan", plan.ID, "更新套餐 "+plan.Name, map[string]any{"plan": before}, map[string]any{"plan": copyValue(*plan)})
	result := copyValue(*plan)
	return &result, nil
}

func (s *Service) UpdatePricing(actor identity.Actor, input PricingUpdateInput) (*billing.PricingRule, error) {
	if input.Points < 0 || input.MemberPoints < 0 || input.Points > billing.MaxAdminAmount || input.MemberPoints > billing.MaxAdminAmount {
		return nil, apperr.BadRequest("积分价格需在 0–1000000000 之间")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	note, err := identity.AdministrationReason(input.Note)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.Note = note
	rule, ok := s.pricing[input.Capability]
	if !ok {
		return nil, apperr.NotFound("价格项不存在")
	}
	if input.ExpectedVersion != nil && *input.ExpectedVersion != rule.Version {
		return nil, apperr.Conflict("价格已被修改，请重新读取后核对")
	}
	before := map[string]any{"points": rule.Points, "memberPoints": rule.MemberPoints, "version": rule.Version, "modelPrices": copyValue(rule.ModelPrices), "resolutionPrices": copyValue(rule.ResolutionPrices)}
	modelPrices, err := s.normalizePricingVariantsLocked(input.ModelPrices, false)
	if err != nil {
		return nil, err
	}
	resolutionPrices, err := s.normalizePricingVariantsLocked(input.ResolutionPrices, true)
	if err != nil {
		return nil, err
	}
	rule.Points = input.Points
	rule.MemberPoints = input.MemberPoints
	if modelPrices != nil {
		rule.ModelPrices = modelPrices
	}
	if resolutionPrices != nil {
		rule.ResolutionPrices = resolutionPrices
	}
	rule.Version++
	rule.UpdatedAt = time.Now().UTC()
	rule.UpdatedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	s.pricing[input.Capability] = rule
	version := &billing.PricingVersion{
		ID: idgen.New("prv"), Capability: input.Capability, Version: rule.Version,
		Points: rule.Points, MemberPoints: rule.MemberPoints,
		Note: strings.TrimSpace(input.Note), CreatedBy: rule.UpdatedBy, CreatedAt: rule.UpdatedAt,
		ModelPrices: copyValue(rule.ModelPrices), ResolutionPrices: copyValue(rule.ResolutionPrices),
	}
	s.pricingVersions = append([]*billing.PricingVersion{version}, s.pricingVersions...)
	s.auditChangeLocked(actor, "admin.pricing.update", "pricing", input.Capability,
		fmt.Sprintf("调整价格为 %d/%d（版本 %d）", input.Points, input.MemberPoints, rule.Version),
		before, map[string]any{"points": rule.Points, "memberPoints": rule.MemberPoints, "version": rule.Version, "note": version.Note, "modelPrices": copyValue(rule.ModelPrices), "resolutionPrices": copyValue(rule.ResolutionPrices)})
	result := copyValue(rule)
	return &result, nil
}

func (s *Service) normalizePricingVariantsLocked(values map[string]billing.PriceVariant, resolution bool) (map[string]billing.PriceVariant, error) {
	if values == nil {
		return nil, nil
	}
	result := make(map[string]billing.PriceVariant, len(values))
	for rawKey, variant := range values {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if key == "" {
			return nil, apperr.BadRequest("价格维度键不能为空")
		}
		if variant.Points < 0 || variant.MemberPoints < 0 || variant.Points > billing.MaxAdminAmount || variant.MemberPoints > billing.MaxAdminAmount {
			return nil, apperr.BadRequest("维度价格不能为负数")
		}
		if _, exists := result[key]; exists {
			return nil, apperr.BadRequest("价格维度键重复：" + key)
		}
		if resolution {
			switch key {
			case "720p", "1080p", "2k", "4k":
			default:
				return nil, apperr.BadRequest("分辨率价格仅支持 720p、1080p、2k、4k")
			}
		} else if s.models[key] == nil {
			return nil, apperr.BadRequest("模型价格包含不存在的模型：" + key)
		}
		result[key] = variant
	}
	return result, nil
}

func (s *Service) PricingVersions(capability string) []billing.PricingVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.PricingVersion, 0)
	for _, version := range s.pricingVersions {
		if capability != "" && version.Capability != capability {
			continue
		}
		result = append(result, copyValue(*version))
	}
	return result
}

func (s *Service) AdminProviders() ([]ai.Provider, []ai.ModelInfo) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	providers := make([]ai.Provider, 0, len(s.providers))
	for _, provider := range s.providers {
		providers = append(providers, copyValue(*provider))
	}
	sort.Slice(providers, func(i, j int) bool {
		if providers[i].Priority != providers[j].Priority {
			return providers[i].Priority < providers[j].Priority
		}
		return providers[i].ID < providers[j].ID
	})
	models := make([]ai.ModelInfo, 0, len(s.models))
	for _, model := range s.models {
		models = append(models, copyValue(*model))
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return providers, models
}

func (s *Service) UpdateProvider(actor identity.Actor, providerID string, input ProviderUpdateInput) (*ai.Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "ai.write")
	if err != nil {
		return nil, err
	}
	if input.Priority < 0 || input.Priority > 1000 || input.Capacity < 0 || input.Capacity > 100000 {
		return nil, apperr.BadRequest("优先级需为 1–1000，容量需为 1–100000；0 表示不修改")
	}
	provider := s.providers[providerID]
	if provider == nil {
		return nil, apperr.NotFound("供应商不存在")
	}
	if input.Status != "" {
		switch input.Status {
		case "healthy", "degraded", "down", "disabled":
		default:
			return nil, apperr.BadRequest("供应商状态无效")
		}
	}
	before := map[string]any{
		"status": provider.Status, "priority": provider.Priority, "capacity": provider.Capacity,
		"circuitState": provider.CircuitState, "circuitFailures": provider.CircuitFailures,
	}
	if input.Status != "" {
		provider.Status = input.Status
	}
	if input.Priority > 0 {
		provider.Priority = input.Priority
	}
	if input.Capacity > 0 {
		provider.Capacity = input.Capacity
	}
	if input.ResetCircuit {
		provider.CircuitState = "closed"
		provider.CircuitFailures = 0
		provider.CircuitOpenedAt = nil
		provider.CircuitRetryAt = nil
	}
	s.auditChangeLocked(actor, "admin.ai.provider", "provider", providerID, "更新供应商配置",
		before, map[string]any{
			"status": provider.Status, "priority": provider.Priority, "capacity": provider.Capacity,
			"circuitState": provider.CircuitState, "circuitFailures": provider.CircuitFailures,
		})
	s.markDirtyLocked()
	result := copyValue(*provider)
	return &result, nil
}

type ModelUpdateInput = ai.ModelPatch

// UpdateModel lets operators re-weight or disable a model. Disabling the last
// enabled model for a capability is rejected so routing never silently falls
// back without an operator noticing.
func (s *Service) UpdateModel(actor identity.Actor, modelID string, input ModelUpdateInput) (*ai.ModelInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "ai.write")
	if err != nil {
		return nil, err
	}
	model := s.models[modelID]
	if model == nil {
		return nil, apperr.NotFound("模型不存在")
	}
	next, err := ai.PrepareModel(*model, input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if s.providers[next.ProviderID] == nil {
		return nil, apperr.BadRequest("目标供应商不存在")
	}
	if model.Enabled {
		for _, capability := range model.Capabilities {
			covered := false
			if next.Enabled {
				for _, value := range next.Capabilities {
					if value == capability {
						covered = true
					}
				}
			}
			for _, candidate := range s.models {
				if candidate.ID != model.ID && candidate.Enabled {
					for _, value := range candidate.Capabilities {
						if value == capability {
							covered = true
						}
					}
				}
			}
			if !covered {
				return nil, apperr.Conflict("能力 " + capability + " 仅由该模型提供，需先启用替代模型")
			}
		}
	}
	before := map[string]any{
		"name": model.Name, "providerId": model.ProviderID, "weight": model.Weight,
		"enabled": model.Enabled, "capabilities": append([]string(nil), model.Capabilities...),
		"upstreamCostMicros": model.UpstreamCostMicros,
	}
	model = &next
	s.auditChangeLocked(actor, "admin.ai.model", "model", modelID, "更新模型映射",
		before, map[string]any{
			"name": model.Name, "providerId": model.ProviderID, "weight": model.Weight,
			"enabled": model.Enabled, "capabilities": append([]string(nil), model.Capabilities...),
			"upstreamCostMicros": model.UpstreamCostMicros,
		})
	s.models[modelID] = model
	for _, provider := range s.providers {
		provider.Models = []string{}
		for _, candidate := range s.models {
			if candidate.ProviderID == provider.ID {
				provider.Models = append(provider.Models, candidate.ID)
			}
		}
		sort.Strings(provider.Models)
	}
	result := copyValue(*model)
	return &result, nil
}

func (s *Service) AdminJobs(status, capability string) []ai.Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ai.Job, 0)
	for _, job := range s.jobsByID {
		if status != "" && status != "all" && job.Status != status {
			continue
		}
		if capability != "" && capability != "all" && job.Capability != capability {
			continue
		}
		result = append(result, copyValue(*job))
	}
	sortJobs(result)
	if len(result) > 200 {
		result = result[:200]
	}
	return result
}

func (s *Service) AdminCancelJob(actor identity.Actor, jobID, reason string) (*ai.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "jobs.write")
	if err != nil {
		return nil, err
	}
	reason, err = identity.AdministrationReason(reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	job := s.jobsByID[jobID]
	if job == nil {
		return nil, apperr.NotFound("任务不存在")
	}
	if job.Status == ai.JobCanceled {
		value := copyValue(*job)
		return &value, nil
	}
	ownerID := job.OwnerID
	result, err := s.cancelJobLocked(ownerID, jobID)
	if err != nil {
		return nil, err
	}
	s.auditLocked(actor, "admin.job.cancel", "job", jobID, "取消生成任务："+reason)
	return result, nil
}

func (s *Service) Audits(actionPrefix string) []admin.AuditLog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.AuditLog, 0)
	for _, audit := range s.audits {
		if actionPrefix != "" && !strings.HasPrefix(audit.Action, actionPrefix) {
			continue
		}
		result = append(result, copyValue(*audit))
		if len(result) >= 300 {
			break
		}
	}
	return result
}

func (s *Service) FeatureFlags() []admin.FeatureFlag {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.FeatureFlag, 0, len(s.featureFlags))
	for _, flag := range s.featureFlags {
		result = append(result, copyValue(*flag))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	return result
}

func (s *Service) UpdateFeatureFlag(actor identity.Actor, key string, input FeatureFlagInput) (*admin.FeatureFlag, error) {
	if input.Rollout < 0 || input.Rollout > 100 {
		return nil, apperr.BadRequest("灰度比例需在 0-100 之间")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "system.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	flag := s.featureFlags[key]
	if flag == nil {
		return nil, apperr.NotFound("功能开关不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, flag.UpdatedAt) {
		return nil, apperr.Conflict("功能开关已变化，请重新读取核对")
	}
	if err := s.normalizeFeatureFlagInputLocked(&input); err != nil {
		return nil, err
	}
	before := featureFlagAuditValue(flag)
	prepared := copyValue(*flag)
	flag = &prepared
	flag.Enabled = input.Enabled
	flag.Scope = input.Scope
	flag.TenantIDs = input.TenantIDs
	flag.Environments = input.Environments
	flag.Rollout = input.Rollout
	flag.UpdatedAt = cms.NextSubmissionTime(flag.UpdatedAt, time.Now().UTC())
	flag.UpdatedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	s.featureFlags[key] = flag
	s.auditChangeLocked(actor, "admin.flag.update", "feature_flag", key, "更新功能开关 "+key,
		before, featureFlagAuditValue(flag))
	s.markDirtyLocked()
	result := copyValue(*flag)
	return &result, nil
}

func featureFlagAuditValue(flag *admin.FeatureFlag) map[string]any {
	return map[string]any{
		"enabled": flag.Enabled, "scope": flag.Scope, "rollout": flag.Rollout,
		"tenantIds": flag.TenantIDs, "environments": flag.Environments,
	}
}

func (s *Service) AdminFeedbacks(status string) []cms.Feedback {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]cms.Feedback, 0)
	for _, feedback := range s.feedbacks {
		if status != "" && status != "all" && feedback.Status != status {
			continue
		}
		result = append(result, copyValue(*feedback))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) ReplyFeedback(actor identity.Actor, feedbackID string, input FeedbackReplyInput) (*cms.Feedback, error) {
	if strings.TrimSpace(input.Reply) == "" {
		return nil, apperr.BadRequest("回复内容不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	if len([]rune(input.Reply)) > 2000 {
		return nil, apperr.BadRequest("回复最多 2000 字")
	}
	feedback, err := legacyRecord(s.feedbacks, feedbackID, func(value *cms.Feedback) string { return value.ID })
	if err != nil {
		return nil, err
	}
	if feedback == nil {
		return nil, apperr.NotFound("反馈不存在")
	}
	previous := feedback.Status
	if len(feedback.Replies) == 0 && feedback.Reply != "" {
		feedback.Replies = append(feedback.Replies, cms.FeedbackReply{Body: feedback.Reply, ActorName: "历史回复", CreatedAt: feedback.UpdatedAt})
	}
	feedback.Reply = strings.TrimSpace(input.Reply)
	feedback.Status = "resolved"
	feedback.UpdatedAt = cms.NextSubmissionTime(feedback.UpdatedAt, time.Now().UTC())
	feedback.Replies = append(feedback.Replies, cms.FeedbackReply{
		Body: feedback.Reply, ActorName: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: feedback.UpdatedAt,
	})
	s.addNotificationLocked(feedback.UserID, "feedback", "反馈已回复", feedback.Reply, "/profile")
	s.auditChangeLocked(actor, "admin.feedback.reply", "feedback", feedbackID, "回复用户反馈",
		map[string]any{"status": previous, "replyCount": len(feedback.Replies) - 1},
		map[string]any{"status": feedback.Status, "replyCount": len(feedback.Replies)})
	s.markDirtyLocked()
	result := copyValue(*feedback)
	return &result, nil
}

// UpdateFeedbackStatus moves a ticket through the support workflow without
// sending a reply. Resolved tickets can be reopened to pending.
func (s *Service) UpdateFeedbackStatus(actor identity.Actor, feedbackID, status string) (*cms.Feedback, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "pending", "processing", "resolved", "rejected":
	default:
		return nil, apperr.BadRequest("反馈状态需为 pending、processing、resolved 或 rejected")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "cms.write")
	if err != nil {
		return nil, err
	}
	feedback, err := legacyRecord(s.feedbacks, feedbackID, func(value *cms.Feedback) string { return value.ID })
	if err != nil {
		return nil, err
	}
	if feedback == nil {
		return nil, apperr.NotFound("反馈不存在")
	}
	previous := feedback.Status
	if previous == status {
		result := copyValue(*feedback)
		return &result, nil
	}
	feedback.Status = status
	feedback.UpdatedAt = cms.NextSubmissionTime(feedback.UpdatedAt, time.Now().UTC())
	label := map[string]string{"pending": "待处理", "processing": "处理中", "resolved": "已处理", "rejected": "不予受理"}[status]
	s.addNotificationLocked(feedback.UserID, "feedback", "反馈状态更新", "你的反馈状态已更新为："+label, "/profile")
	s.auditChangeLocked(actor, "admin.feedback.status", "feedback", feedbackID, "反馈状态调整为 "+label,
		map[string]any{"status": previous}, map[string]any{"status": status})
	s.markDirtyLocked()
	result := copyValue(*feedback)
	return &result, nil
}

func (s *Service) AdminOrganizations() []identity.Organization {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]identity.Organization, 0, len(s.organizations))
	for _, organization := range s.organizations {
		result = append(result, copyValue(*organization))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) AdminConsultations() []education.Consultation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.Consultation, 0, len(s.consultations))
	for _, consultation := range s.consultations {
		result = append(result, copyValue(*consultation))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) AdminInvoices() []billing.Invoice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Invoice, 0, len(s.invoices))
	for _, invoice := range s.invoices {
		result = append(result, copyValue(*invoice))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) IssueInvoice(actor identity.Actor, invoiceID string) (*billing.Invoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "billing.write")
	if err != nil {
		return nil, err
	}
	invoice := s.invoices[invoiceID]
	if invoice == nil {
		return nil, apperr.NotFound("发票不存在")
	}
	if invoice.Status != "processing" {
		return nil, apperr.Conflict("仅待开具发票可开具")
	}
	order := s.orders[invoice.OrderID]
	if order == nil || order.UserID != invoice.UserID || order.Status != billing.OrderPaid || order.AmountCents != invoice.AmountCents {
		return nil, apperr.Conflict("关联订单不可开票或金额不一致")
	}
	now := time.Now().UTC()
	invoice.Status = "issued"
	invoice.IssuedAt = &now
	// 开具记录尚未对接税务文件存储，不能返回不存在的下载地址。
	invoice.FileURL = ""
	s.auditLocked(actor, "admin.invoice.issue", "invoice", invoice.ID, "开具发票")
	result := copyValue(*invoice)
	return &result, nil
}

// AdminDataExport returns a redacted snapshot. Bulk exports are high-risk, so
// phone numbers are masked and the operation is written to the audit log; the
// masked value still lets finance reconcile rows by suffix.
func (s *Service) AdminDataExport(actor identity.Actor) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.contentAdminActorLocked(actor, "data.export")
	if err != nil {
		return nil, err
	}
	users := make([]identity.User, 0, len(s.users))
	for _, user := range s.users {
		item := copyValue(*user)
		item.Phone = maskPhone(item.Phone)
		users = append(users, item)
	}
	sort.SliceStable(users, func(i, j int) bool { return users[i].CreatedAt.After(users[j].CreatedAt) })
	orders := make([]billing.Order, 0, len(s.orders))
	for _, order := range s.orders {
		orders = append(orders, copyValue(*order))
	}
	sort.SliceStable(orders, func(i, j int) bool { return orders[i].CreatedAt.After(orders[j].CreatedAt) })
	ledger := make([]billing.LedgerEntry, 0, len(s.ledger))
	for _, entry := range s.ledger {
		ledger = append(ledger, copyValue(*entry))
	}
	s.auditLocked(actor, "admin.export.data", "export", "admin-export", fmt.Sprintf("导出用户 %d、订单 %d、积分流水 %d 条", len(users), len(orders), len(ledger)))
	return map[string]any{
		"exportedAt":   time.Now().UTC(),
		"exportedBy":   firstNonEmpty(actor.DisplayName, actor.AdminID),
		"users":        users,
		"orders":       orders,
		"ledger":       ledger,
		"audits":       copyValue(s.audits),
		"maskedFields": []string{"users[].phone"},
	}, nil
}

// AdminExportCSV renders one export table as CSV so finance can work in a
// spreadsheet. Only whitelisted tables are exported; unknown names are rejected.
func (s *Service) AdminExportCSV(actor identity.Actor, table string) ([]byte, string, error) {
	normalized := strings.ToLower(strings.TrimSpace(table))
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "data.export")
	if permissionErr != nil {
		return nil, "", permissionErr
	}
	var header []string
	var rows [][]string
	switch normalized {
	case "users":
		header = []string{"用户ID", "昵称", "手机号", "角色", "状态", "组织", "注册时间", "最近登录"}
		users := make([]identity.User, 0, len(s.users))
		for _, user := range s.users {
			users = append(users, copyValue(*user))
		}
		sort.SliceStable(users, func(i, j int) bool { return users[i].CreatedAt.After(users[j].CreatedAt) })
		for _, user := range users {
			lastLogin := ""
			if user.LastLoginAt != nil {
				lastLogin = user.LastLoginAt.In(chinaNow().Location()).Format("2006-01-02 15:04")
			}
			rows = append(rows, []string{
				user.ID, user.Nickname, maskPhone(user.Phone), user.Role, user.Status,
				user.OrganizationID, user.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"), lastLogin,
			})
		}
	case "orders":
		header = []string{"订单ID", "用户ID", "商品", "类型", "金额(分)", "状态", "支付时间", "创建时间"}
		orders := make([]billing.Order, 0, len(s.orders))
		for _, order := range s.orders {
			orders = append(orders, copyValue(*order))
		}
		sort.SliceStable(orders, func(i, j int) bool { return orders[i].CreatedAt.After(orders[j].CreatedAt) })
		for _, order := range orders {
			paidAt := ""
			if order.PaidAt != nil {
				paidAt = order.PaidAt.In(chinaNow().Location()).Format("2006-01-02 15:04")
			}
			rows = append(rows, []string{
				order.ID, order.UserID, order.ProductName, order.Kind, fmt.Sprintf("%d", order.AmountCents),
				order.Status, paidAt, order.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
			})
		}
	case "ledger":
		header = []string{"流水ID", "用户ID", "类型", "金额", "余额快照", "冻结快照", "场景", "时间"}
		entries := make([]billing.LedgerEntry, 0, len(s.ledger))
		for _, entry := range s.ledger {
			entries = append(entries, *entry)
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].CreatedAt.After(entries[j].CreatedAt) })
		for _, entry := range entries {
			rows = append(rows, []string{
				entry.ID, entry.UserID, entry.Type, fmt.Sprintf("%d", entry.Amount),
				fmt.Sprintf("%d", entry.BalanceAfter), fmt.Sprintf("%d", entry.HeldAfter),
				entry.Scene, entry.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
			})
		}
	case "audits":
		header = []string{"时间", "操作者", "角色", "动作", "对象类型", "对象ID", "摘要"}
		for _, entry := range s.audits {
			rows = append(rows, []string{
				entry.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
				entry.ActorName, entry.ActorType, entry.Action, entry.ResourceType, entry.ResourceID, entry.Summary,
			})
		}
	case "works":
		header = []string{
			"作品ID", "标题", "副标题", "类型", "作者ID", "作者", "作者手机号", "状态",
			"系列ID", "系列名称", "页数", "风格", "比例", "适龄", "标签",
			"喜欢", "收藏", "阅读", "发布时间", "创建时间", "更新时间", "回收站",
		}
		works := make([]content.Work, 0, len(s.works))
		for _, work := range s.works {
			works = append(works, copyValue(*work))
		}
		sort.SliceStable(works, func(i, j int) bool { return works[i].CreatedAt.After(works[j].CreatedAt) })
		for _, work := range works {
			authorPhone := ""
			if author := s.users[work.OwnerID]; author != nil {
				authorPhone = maskPhone(author.Phone)
			}
			seriesName := ""
			if series := s.series[work.SeriesID]; series != nil {
				seriesName = series.Title
			}
			publishedAt := ""
			if work.PublishedAt != nil {
				publishedAt = work.PublishedAt.In(chinaNow().Location()).Format("2006-01-02 15:04")
			}
			rows = append(rows, []string{
				work.ID, work.Title, work.Subtitle, work.Type, work.OwnerID, work.OwnerName, authorPhone,
				work.Status, work.SeriesID, seriesName, fmt.Sprintf("%d", work.PageCount), work.Style,
				work.Ratio, work.AgeRange, strings.Join(work.Tags, "、"),
				fmt.Sprintf("%d", work.LikeCount), fmt.Sprintf("%d", work.FavoriteCount), fmt.Sprintf("%d", work.ViewCount),
				publishedAt, work.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
				work.UpdatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
				fmt.Sprintf("%t", work.DeletedAt != nil),
			})
		}
	case "feedback":
		header = []string{
			"反馈ID", "用户ID", "用户", "状态", "联系方式", "内容", "图片数",
			"首次回复", "回复次数", "最近回复", "创建时间", "更新时间",
		}
		feedbacks := make([]cms.Feedback, 0, len(s.feedbacks))
		for _, feedback := range s.feedbacks {
			feedbacks = append(feedbacks, copyValue(*feedback))
		}
		sort.SliceStable(feedbacks, func(i, j int) bool { return feedbacks[i].CreatedAt.After(feedbacks[j].CreatedAt) })
		for _, feedback := range feedbacks {
			firstReply := feedback.Reply
			latestReply := feedback.Reply
			if len(feedback.Replies) > 0 {
				firstReply = feedback.Replies[0].Body
				latest := feedback.Replies[len(feedback.Replies)-1]
				latestReply = latest.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04") + " " + latest.ActorName + "：" + latest.Body
			}
			row := []string{
				feedback.ID, feedback.UserID, feedback.UserName, feedback.Status, feedback.Contact,
				feedback.Content, fmt.Sprintf("%d", len(feedback.Images)), firstReply,
				fmt.Sprintf("%d", len(feedback.Replies)), latestReply,
				feedback.CreatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
				feedback.UpdatedAt.In(chinaNow().Location()).Format("2006-01-02 15:04"),
			}
			for i := range row {
				row[i] = csvLiteral(row[i])
			}
			rows = append(rows, row)
		}
	default:
		return nil, "", apperr.BadRequest("不支持的导出表，可选 users、orders、ledger、audits、works、feedback")
	}
	var builder strings.Builder
	builder.WriteString("")
	writer := csv.NewWriter(&builder)
	_ = writer.Write(header)
	for _, row := range rows {
		_ = writer.Write(row)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	s.auditLocked(actor, "admin.export."+normalized, "export", normalized, fmt.Sprintf("导出 %s CSV %d 行", normalized, len(rows)))
	return []byte(builder.String()), fmt.Sprintf("starpage-%s-%s.csv", normalized, time.Now().Format("20060102")), nil
}
