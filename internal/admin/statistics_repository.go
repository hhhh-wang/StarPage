package admin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type StatisticsRepository interface {
	LoadAdminDashboard(context.Context, identity.Actor) (map[string]any, error)
	LoadAdminAnalytics(context.Context, identity.Actor) (*AnalyticsReport, error)
	LoadAdminLearning(context.Context, identity.Actor, string) (*LearningAnalytics, error)
	LoadRuntimeMetrics(context.Context) (*RuntimeMetrics, error)
}
