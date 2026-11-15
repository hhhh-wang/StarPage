package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) identityRepository() identity.Repository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.identityStore
}

func (s *Service) requireReadUser(actor identity.Actor) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if actor.AdminID != "" {
		return apperr.Unauthorized("请先登录用户账号")
	}
	_, err := s.currentUserLocked(actor.UserID)
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) AccountDeletionContext(ctx context.Context, actor identity.Actor) (*identity.DeletionRequest, error) {
	if repository := s.identityRepository(); repository != nil {
		result, err := repository.LoadDeletionRequest(ctx, actor)
		return result, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.AccountDeletion(actor.UserID), nil
}

func (s *Service) GuardianConsentContext(ctx context.Context, actor identity.Actor) (*identity.GuardianConsent, error) {
	if repository := s.identityRepository(); repository != nil {
		result, err := repository.LoadGuardianConsent(ctx, actor)
		return result, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.GuardianConsent(actor.UserID), nil
}

func identityRepositoryError(err error) error {
	if err == nil {
		return nil
	}
	var businessError *apperr.Error
	if errors.As(err, &businessError) {
		return err
	}
	return apperr.New(503, 1506, "账号与会话暂时无法核验，请稍后重试")
}

func (s *Service) rejectUserLogin(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordUserFailureLocked("user:" + strings.ToLower(account))
	return apperr.Unauthorized("账号或密码不正确")
}

func (s *Service) recordedSessionValidLocked(claims identity.Claims) bool {
	if claims.SessionID != "" {
		record := s.sessionsByID[claims.SessionID]
		return record != nil && record.Matches(claims, time.Now().UTC())
	}
	for _, record := range s.sessionsByID {
		if record.AccessJTI == claims.JTI || record.RefreshJTI == claims.JTI {
			return record.Matches(claims, time.Now().UTC())
		}
	}
	return s.identityStore == nil
}

func (s *Service) revokeRecordedSessionLocked(jti string) *identity.SessionRecord {
	for _, record := range s.sessionsByID {
		if record.AccessJTI != jti && record.RefreshJTI != jti {
			continue
		}
		if record.RevokedAt == nil {
			record.RevokedAt = timePtr(time.Now().UTC())
		}
		s.revokedTokens[record.AccessJTI] = record.ExpiresAt
		s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		return record
	}
	return nil
}

func (s *Service) issuePrincipalSessionLocked(kind, subject, role, organizationID string, version int64, meta sessionMeta) (identity.TokenPair, error) {
	manager, actorType := s.orgTokens, "org"
	if kind == identity.PrincipalAdmin {
		manager, actorType = s.adminTokens, "admin"
	}
	sessionID := idgen.New("ses")
	tokens, access, err := manager.IssueSessionPair(subject, actorType, role, organizationID, sessionID, version)
	if err != nil {
		return identity.TokenPair{}, apperr.Internal("签发登录会话失败")
	}
	refresh, err := manager.Parse(tokens.RefreshToken)
	if err != nil {
		return identity.TokenPair{}, apperr.Internal("签发刷新令牌失败")
	}
	now := time.Now().UTC()
	record := &identity.SessionRecord{ID: sessionID, Kind: kind, OrganizationID: organizationID, AccessJTI: access.JTI, RefreshJTI: refresh.JTI,
		Device: strings.TrimSpace(meta.Device), IP: strings.TrimSpace(meta.IP), UserAgent: truncateRunes(strings.TrimSpace(meta.UserAgent), 240), CreatedAt: now, LastActive: now, ExpiresAt: time.Unix(refresh.ExpiresAt, 0).UTC()}
	if record.Device == "" {
		record.Device = deviceLabel(meta.UserAgent)
	}
	switch kind {
	case identity.PrincipalAdmin:
		record.AdminID = subject
	case identity.PrincipalOrgAdmin:
		record.OrgAdminID = subject
	case identity.PrincipalOrgUser:
		record.UserID = subject
	}
	s.sessionsByID[record.ID] = record
	s.markDirtyLocked()
	return tokens, nil
}

func (s *Service) UserSessionsContext(ctx context.Context, userID, currentJTI string) ([]identity.SessionInfo, error) {
	if repository := s.identityRepository(); repository != nil {
		items, err := repository.ListUserSessions(ctx, userID, currentJTI)
		return items, identityRepositoryError(err)
	}
	return s.SessionsForCurrent(userID, currentJTI), nil
}

func (s *Service) OrgMembersContext(ctx context.Context, actor identity.Actor, role, query string) ([]OrgMemberView, error) {
	if repository := s.identityRepository(); repository != nil {
		items, err := repository.ListOrganizationMembers(ctx, actor, role, query)
		if err != nil {
			return nil, identityRepositoryError(err)
		}
		result := make([]OrgMemberView, 0, len(items))
		for _, item := range items {
			result = append(result, OrgMemberView{Member: item.Member, User: item.User})
		}
		return result, nil
	}
	if err := s.RequireOrgPermission(actor, "members.read"); err != nil {
		return nil, err
	}
	return s.OrgMembers(actor, role, query), nil
}
