package admin

import "testing"

func TestDashboardViewDoesNotExposeRestrictedRecords(t *testing.T) {
	d := &Dashboard{RevenueCents: 12345, Orders: 4, PointsSpent: 17, RecentJobs: []DashboardJob{{ID: "job"}}, RecentAudits: []DashboardAudit{{ID: "audit"}}, Trend: []TrendPoint{{Revenue: 12345}}, SucceededJobs: 3, FailedJobs: 1}
	view := DashboardView(d, func(string) bool { return false })
	for _, field := range []string{"revenueCents", "orders", "pointsSpent", "recentJobs", "recentAudits"} {
		if _, ok := view[field]; ok {
			t.Fatalf("无权限响应包含字段 %s", field)
		}
	}
	if _, exists := view["trend"].([]map[string]any)[0]["revenueCents"]; exists {
		t.Fatal("趋势泄露收入")
	}
	full := DashboardView(d, func(string) bool { return true })
	if full["revenueCents"] != int64(12345) || full["succeededJobs"] != int64(3) || d.RevenueCents != 12345 {
		t.Fatal("视图数据错误或修改源数据")
	}
}
