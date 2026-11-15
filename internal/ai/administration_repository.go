package ai

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type AdministrationJobQuery struct {
	Status, Capability, Query, RequestKey string
	Page, PageSize                        int
}

type AdministrationRepository interface {
	LoadAdminJobs(context.Context, identity.Actor, string, string) ([]Job, error)
	LoadAdminJobPage(context.Context, identity.Actor, AdministrationJobQuery) (*JobPage, error)
	LoadAdminJob(context.Context, identity.Actor, string) (*Job, error)
}
