package admin

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type RuntimeMetrics struct {
	GeneratedAt        time.Time
	Users              int
	ActiveUsers        int
	Works              int
	Publications       int
	Assets             int
	PendingReviews     int
	PendingModerations int
	JobsByStatus       map[string]int
	JobsByCapability   map[string]int
	JobsByProvider     map[string]int
	QueueDepth         int
	FailedJobs         int
	DeadLetterJobs     int
	RetriedJobs        int
	StuckJobs          int
	OpenCircuits       int
	PointsBalance      int64
	PointsHeld         int64
	AuditEntries       int
}

func (m RuntimeMetrics) PrometheusText() string {
	var builder strings.Builder
	writeMetric := func(name, help string, value any) {
		fmt.Fprintf(&builder, "# HELP %s %s\n# TYPE %s gauge\n%s %v\n", name, help, name, name, value)
	}
	writeMetric("starpage_users_total", "Registered users", m.Users)
	writeMetric("starpage_users_active", "Active users", m.ActiveUsers)
	writeMetric("starpage_works_total", "Nondeleted works", m.Works)
	writeMetric("starpage_publications_total", "Currently readable publication snapshots", m.Publications)
	writeMetric("starpage_assets_total", "Nondeleted media assets", m.Assets)
	writeMetric("starpage_reviews_pending", "Publications awaiting review", m.PendingReviews)
	writeMetric("starpage_moderation_pending", "Assets awaiting moderation", m.PendingModerations)
	writeMetric("starpage_jobs_queue_depth", "Persistent generation tasks waiting for a worker", m.QueueDepth)
	writeMetric("starpage_jobs_failed", "Failed generation jobs", m.FailedJobs)
	writeMetric("starpage_jobs_dead_letter", "Jobs in the dead-letter queue", m.DeadLetterJobs)
	writeMetric("starpage_jobs_retried", "Generation jobs retried at least once", m.RetriedJobs)
	writeMetric("starpage_jobs_stuck", "Jobs queued or running for more than 10 minutes", m.StuckJobs)
	writeMetric("starpage_provider_circuits_open", "AI provider circuits currently open", m.OpenCircuits)
	writeMetric("starpage_points_balance", "Total point balance across accounts", m.PointsBalance)
	writeMetric("starpage_points_held", "Total held points across accounts", m.PointsHeld)
	writeMetric("starpage_audit_entries", "Audit log entries retained", m.AuditEntries)
	writeLabeled := func(name, help, label string, values map[string]int) {
		normalized := map[string]int{}
		for key, count := range values {
			normalized[metricLabel(key)] += count
		}
		keys := make([]string, 0, len(normalized))
		for key := range normalized {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&builder, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		for _, key := range keys {
			fmt.Fprintf(&builder, "%s{%s=%q} %d\n", name, label, key, normalized[key])
		}
	}
	writeLabeled("starpage_jobs_by_status", "Generation jobs by status", "status", m.JobsByStatus)
	writeLabeled("starpage_jobs_by_capability", "Generation jobs by capability", "capability", m.JobsByCapability)
	writeLabeled("starpage_jobs_by_provider", "Generation jobs by provider", "provider", m.JobsByProvider)
	return builder.String()
}

func metricLabel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var builder strings.Builder
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '_' || char == '-' || char == '.' {
			builder.WriteRune(char)
		} else {
			builder.WriteByte('_')
		}
	}
	return builder.String()
}
