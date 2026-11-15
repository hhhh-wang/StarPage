package identity

import "context"

type LoginPrincipal struct {
	Kind         string
	User         *User
	Admin        *Admin
	OrgAdmin     *OrgAdmin
	Organization *Organization
	Member       *OrgMember
	PasswordHash string
}

type MemberProfile struct {
	Member OrgMember `json:"member"`
	User   User      `json:"user"`
}

type Repository interface {
	FindLogin(context.Context, string, string, string) (*LoginPrincipal, error)
	Authorize(context.Context, Claims) (Actor, error)
	LoadUser(context.Context, string) (*User, error)
	LoadAdmin(context.Context, string) (*Admin, error)
	LoadOrganization(context.Context, string) (*Organization, error)
	ListUserSessions(context.Context, string, string) ([]SessionInfo, error)
	ListOrganizationMembers(context.Context, Actor, string, string) ([]MemberProfile, error)
	LoadDeletionRequest(context.Context, Actor) (*DeletionRequest, error)
	LoadGuardianConsent(context.Context, Actor) (*GuardianConsent, error)
}
