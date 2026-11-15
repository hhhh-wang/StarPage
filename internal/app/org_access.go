package app

import (
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) orgActorLocked(actor identity.Actor, permission string) (identity.Actor, error) {
	subject := actor.AdminID
	if subject == "" {
		subject = actor.UserID
	}
	principal, member, err := s.resolveOrgPrincipalLocked(subject, actor.OrganizationID)
	if err != nil {
		return actor, err
	}
	if !identity.HasOrgPermission(principal.Role, permission) {
		return actor, apperr.Forbidden("当前机构角色无此操作权限")
	}
	actor.Role, actor.DisplayName = principal.Role, principal.DisplayName
	if member != nil {
		actor.AdminID, actor.UserID = "", principal.ID
	} else {
		actor.AdminID, actor.UserID = principal.ID, ""
	}
	if err := s.currentInstitutionSessionLocked(actor); err != nil {
		return actor, err
	}
	return actor, nil
}

func (s *Service) LogoutOrg(actor identity.Actor, refreshToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "")
	if err != nil {
		return err
	}
	if actor.TokenID != "" {
		s.revokedTokens[actor.TokenID] = time.Now().UTC().Add(31 * 24 * time.Hour)
		s.revokeRecordedSessionLocked(actor.TokenID)
	}
	if strings.TrimSpace(refreshToken) != "" {
		claims, parseErr := s.orgTokens.Parse(refreshToken)
		subject := firstNonEmpty(actor.AdminID, actor.UserID)
		if parseErr == nil && claims.Type == "org-refresh" && claims.Subject == subject && claims.OrganizationID == actor.OrganizationID {
			s.revokedTokens[claims.JTI] = time.Unix(claims.ExpiresAt, 0).UTC()
		}
	}
	s.markDirtyLocked()
	return nil
}
