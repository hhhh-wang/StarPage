package orgadmin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type FeaturedWork struct {
	Work     content.Work              `json:"work"`
	Featured education.OrgFeaturedWork `json:"featured"`
}

type Allocation = billing.OrgQuotaAllocation

type Quota = billing.OrgQuota

type LibraryRepository interface {
	LoadOrgWorks(context.Context, identity.Actor) ([]content.Work, error)
	LoadOrgFeaturedWorks(context.Context, identity.Actor) ([]FeaturedWork, error)
	LoadOrgWorkState(context.Context, identity.Actor, string) (*content.WorkState, error)
	LoadOrgQuota(context.Context, identity.Actor) (*Quota, error)
}
