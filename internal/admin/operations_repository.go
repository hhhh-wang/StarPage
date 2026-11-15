package admin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type OperationsRepository interface {
	LoadSettings(context.Context) (*SiteSettings, error)
	LoadFeatureFlags(context.Context, identity.Actor) ([]FeatureFlag, error)
	LoadAuditLogs(context.Context, identity.Actor, string) ([]AuditLog, error)
	LoadOrgAuditLogs(context.Context, identity.Actor) ([]AuditLog, error)
	LoadExportJobs(context.Context, identity.Actor, string) ([]ExportJob, error)
	LoadExportJob(context.Context, identity.Actor, string) (*ExportJob, error)
	LoadModerationItems(context.Context, identity.Actor, string) ([]ModerationItem, error)
	LoadTags(context.Context, identity.Actor) ([]TagDefinition, error)
	LoadTagSuggestedWorks(context.Context, identity.Actor, string, int) ([]content.Work, error)
}
