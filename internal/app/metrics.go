package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
)

// RuntimeMetrics is a small, dependency-free snapshot used by the /metrics
// endpoint. It intentionally exposes counts only: no user ids, prompts or
// provider secrets may ever leak through observability output.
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

func (s *Service) RuntimeMetrics() RuntimeMetrics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	metrics := RuntimeMetrics{
		GeneratedAt:      time.Now().UTC(),
		Users:            len(s.users),
		Works:            len(s.works),
		Publications:     len(s.publications),
		Assets:           len(s.assets),
		JobsByStatus:     map[string]int{},
		JobsByCapability: map[string]int{},
		JobsByProvider:   map[string]int{},
		QueueDepth:       len(s.jobs),
		AuditEntries:     len(s.audits),
	}
	for _, user := range s.users {
		if user.Status == "active" {
			metrics.ActiveUsers++
		}
	}
	for _, review := range s.reviews {
		if review.Status == "pending" {
			metrics.PendingReviews++
		}
	}
	for _, item := range s.moderation {
		if item.Status == "pending" {
			metrics.PendingModerations++
		}
	}
	for _, job := range s.jobsByID {
		metrics.JobsByStatus[job.Status]++
		metrics.JobsByCapability[job.Capability]++
		metrics.JobsByProvider[firstNonEmpty(job.Provider, "unknown")]++
		if job.Status == ai.JobFailed {
			metrics.FailedJobs++
		}
		if job.DeadLetter {
			metrics.DeadLetterJobs++
		}
		if job.Attempts > 1 {
			metrics.RetriedJobs++
		}
		if (job.Status == ai.JobQueued || job.Status == ai.JobRunning) && time.Since(job.CreatedAt) > 10*time.Minute {
			metrics.StuckJobs++
		}
	}
	for _, account := range s.accounts {
		metrics.PointsBalance += account.Balance
		metrics.PointsHeld += account.Held
	}
	for _, provider := range s.providers {
		if provider.CircuitState == "open" {
			metrics.OpenCircuits++
		}
	}
	return metrics
}

// PrometheusText renders the snapshot in the text exposition format. Label
// values are sanitized so a provider name cannot break the scrape payload.
func (m RuntimeMetrics) PrometheusText() string {
	var builder strings.Builder
	writeMetric := func(name, help, metricType string, value any) {
		fmt.Fprintf(&builder, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, metricType, name, value)
	}
	writeMetric("starpage_users_total", "Registered users", "gauge", m.Users)
	writeMetric("starpage_users_active", "Active users", "gauge", m.ActiveUsers)
	writeMetric("starpage_works_total", "Works in the system", "gauge", m.Works)
	writeMetric("starpage_publications_total", "Publication snapshots", "gauge", m.Publications)
	writeMetric("starpage_assets_total", "Uploaded media assets", "gauge", m.Assets)
	writeMetric("starpage_reviews_pending", "Publications awaiting review", "gauge", m.PendingReviews)
	writeMetric("starpage_moderation_pending", "Assets awaiting moderation", "gauge", m.PendingModerations)
	writeMetric("starpage_jobs_queue_depth", "In-process job queue depth", "gauge", m.QueueDepth)
	writeMetric("starpage_jobs_failed", "Failed generation jobs", "gauge", m.FailedJobs)
	writeMetric("starpage_jobs_dead_letter", "Jobs in the dead-letter queue", "gauge", m.DeadLetterJobs)
	writeMetric("starpage_jobs_retried", "Generation jobs retried at least once", "gauge", m.RetriedJobs)
	writeMetric("starpage_jobs_stuck", "Jobs queued or running for more than 10 minutes", "gauge", m.StuckJobs)
	writeMetric("starpage_provider_circuits_open", "AI provider circuits currently open", "gauge", m.OpenCircuits)
	writeMetric("starpage_points_balance", "Total point balance across accounts", "gauge", m.PointsBalance)
	writeMetric("starpage_points_held", "Total held points across accounts", "gauge", m.PointsHeld)
	writeMetric("starpage_audit_entries", "Audit log entries retained", "gauge", m.AuditEntries)
	writeLabeled := func(name, help, label string, values map[string]int) {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fmt.Fprintf(&builder, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		for _, key := range keys {
			fmt.Fprintf(&builder, "%s{%s=%q} %d\n", name, label, sanitizeLabelValue(key), values[key])
		}
	}
	writeLabeled("starpage_jobs_by_status", "Generation jobs by status", "status", m.JobsByStatus)
	writeLabeled("starpage_jobs_by_capability", "Generation jobs by capability", "capability", m.JobsByCapability)
	writeLabeled("starpage_jobs_by_provider", "Generation jobs by provider", "provider", m.JobsByProvider)
	return builder.String()
}

func sanitizeLabelValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	var builder strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '_', char == '-', char == '.':
			builder.WriteRune(char)
		default:
			builder.WriteByte('_')
		}
	}
	return builder.String()
}
