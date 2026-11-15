package orgadmin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type LearningReport struct {
	Overview Overview
	Balances map[string]int64
	Actor    identity.Actor
}

type StatisticsRepository interface {
	LoadOrgOverview(context.Context, identity.Actor, string) (*LearningReport, error)
}
