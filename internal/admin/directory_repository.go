package admin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type UserDirectoryRow struct {
	User         identity.User         `json:"user"`
	Account      billing.Account       `json:"account"`
	Subscription *billing.Subscription `json:"subscription,omitempty"`
	Plan         *billing.Plan         `json:"plan,omitempty"`
	WorkCount    int                   `json:"workCount"`
	Published    int                   `json:"publishedWorks"`
}

type DirectoryRepository interface {
	LoadAdminUsers(context.Context, identity.Actor, string, string) ([]UserDirectoryRow, error)
	LoadAdminUser(context.Context, identity.Actor, string) (*UserDirectoryRow, error)
	LoadAdminUserSessions(context.Context, identity.Actor, string) ([]identity.SessionInfo, error)
	LoadAdminAccounts(context.Context, identity.Actor) ([]identity.Admin, error)
	LoadAdminOrganizations(context.Context, identity.Actor, string) ([]identity.Organization, error)
}
