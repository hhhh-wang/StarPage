package orgadmin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type FeaturedWork struct {
	Work     content.Work              `json:"work"`
	Featured education.OrgFeaturedWork `json:"featured"`
}

type Allocation struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Balance  int64  `json:"balance"`
	Lifetime int64  `json:"lifetime"`
}

type Quota struct {
	OrganizationID string       `json:"organizationId"`
	Scope          string       `json:"scope"`
	QuotaPoints    int64        `json:"quotaPoints"`
	UsedPoints     int64        `json:"usedPoints"`
	Remaining      int64        `json:"remaining"`
	StorageQuotaMB int64        `json:"storageQuotaMb"`
	Allocations    []Allocation `json:"allocations"`
}

type LibraryRepository interface {
	LoadOrgWorks(context.Context, identity.Actor) ([]content.Work, error)
	LoadOrgFeaturedWorks(context.Context, identity.Actor) ([]FeaturedWork, error)
	LoadOrgWorkState(context.Context, identity.Actor, string) (*content.WorkState, error)
	LoadOrgQuota(context.Context, identity.Actor) (*Quota, error)
}
