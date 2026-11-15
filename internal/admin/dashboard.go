package admin

// DashboardView keeps financial values and detailed records behind their own permissions.
func DashboardView(value *Dashboard, can func(string) bool) map[string]any {
	result := map[string]any{"users": value.Users, "newUsers": value.NewUsers, "works": value.Works, "publishedWorks": value.PublishedWorks, "jobs": value.Jobs, "failedJobs": value.FailedJobs, "succeededJobs": value.SucceededJobs, "runningJobs": value.RunningJobs, "queuedJobs": value.QueuedJobs, "canceledJobs": value.CanceledJobs, "pendingReviews": value.PendingReviews, "openReports": value.OpenReports}
	trend := make([]map[string]any, 0, len(value.Trend))
	for _, point := range value.Trend {
		row := map[string]any{"date": point.Date, "users": point.Users, "works": point.Works, "jobs": point.Jobs}
		if can("billing.read") {
			row["revenueCents"] = point.Revenue
		}
		trend = append(trend, row)
	}
	result["trend"] = trend
	if can("billing.read") {
		result["revenueCents"] = value.RevenueCents
		result["orders"] = value.Orders
		result["pointsSpent"] = value.PointsSpent
	}
	if can("jobs.read") {
		result["recentJobs"] = value.RecentJobs
	}
	if can("audit.read") {
		result["recentAudits"] = value.RecentAudits
	}
	return result
}
