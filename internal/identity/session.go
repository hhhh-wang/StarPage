package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

const (
	PrincipalUser     = "user"
	PrincipalAdmin    = "admin"
	PrincipalOrgAdmin = "org_admin"
	PrincipalOrgUser  = "org_user"
)

func LoginAliasKey(value string) string {
	digest := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(value))))
	return hex.EncodeToString(digest[:])
}

func (r SessionRecord) PrincipalKind() string {
	if r.Kind == "" && r.UserID != "" {
		return PrincipalUser
	}
	return r.Kind
}

func (r SessionRecord) Subject() string {
	switch r.PrincipalKind() {
	case PrincipalUser, PrincipalOrgUser:
		return r.UserID
	case PrincipalAdmin:
		return r.AdminID
	case PrincipalOrgAdmin:
		return r.OrgAdminID
	}
	return ""
}

func (r SessionRecord) Matches(claims Claims, now time.Time) bool {
	if r.Subject() != claims.Subject || r.RevokedAt != nil || !r.ExpiresAt.After(now) || claims.SessionID != "" && claims.SessionID != r.ID {
		return false
	}
	accessType, refreshType := "", ""
	switch r.PrincipalKind() {
	case PrincipalUser:
		accessType, refreshType = "access", "refresh"
	case PrincipalAdmin:
		accessType, refreshType = "admin", "admin-refresh"
	case PrincipalOrgAdmin, PrincipalOrgUser:
		if r.OrganizationID != claims.OrganizationID {
			return false
		}
		accessType, refreshType = "org", "org-refresh"
	default:
		return false
	}
	return claims.Type == accessType && claims.JTI == r.AccessJTI || claims.Type == refreshType && claims.JTI == r.RefreshJTI
}
