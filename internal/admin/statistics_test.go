package admin

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
)

func TestStatisticsRetentionRequiresObservedDayAndRejectsFutureOrRemovedUsers(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	registered := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	input := StatisticsInput{Now: now, Users: []UserFact{{ID: "observed", CreatedAt: registered}, {ID: "unknown-history", CreatedAt: registered}, {ID: "today", CreatedAt: now.Add(-time.Hour)}, {ID: "removed", CreatedAt: registered, Deleted: true}, {ID: "future", CreatedAt: now.Add(time.Hour)}}, Events: []UserEvent{
		{UserID: "observed", OccurredAt: registered.AddDate(0, 0, 1)},
		{UserID: "observed", OccurredAt: registered.AddDate(0, 0, 7)},
		{UserID: "observed", OccurredAt: registered.AddDate(0, 0, 7).Add(time.Hour)},
		{UserID: "removed", OccurredAt: now.Add(-time.Hour)},
		{UserID: "future", OccurredAt: now.Add(time.Hour)},
		{UserID: "today", OccurredAt: now.Add(time.Hour)},
	}}
	report, err := BuildAnalytics(input)
	if err != nil || report.Funnel.Registered != 3 || report.ActiveUsers7d != 1 || report.EventCount7d != 2 || len(report.Cohorts) != 14 {
		t.Fatal("留存或活跃统计包含未来/注销用户、无效事件", report, err)
	}
	for _, cohort := range report.Cohorts {
		if cohort.Date == "2026-03-10" && (!cohort.D1Ready || !cohort.D7Ready || cohort.NewUsers != 2 || cohort.RetainedD1 != 1 || cohort.RetainedD7 != 1 || cohort.RetentionD7 != 50) {
			t.Fatal("已有同日多事件或未知历史扭曲了成熟留存", cohort)
		}
		if cohort.Date == "2026-03-20" && (cohort.D1Ready || cohort.D7Ready || cohort.RetainedD1 != 0 || cohort.RetainedD7 != 0) {
			t.Fatal("尚未观察到的留存日期被当成有效结果", cohort)
		}
	}
	input.Events = nil
	missing, err := BuildAnalytics(input)
	if err != nil || missing.Cohorts[3].RetainedD1 != 0 || missing.ActiveUsers7d != 0 {
		t.Fatal("缺少事件历史被补造活跃或留存", err)
	}
}

func TestStatisticsCostsUseSettledLedgerAndTimedTerminalSamples(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	start, end, future := now.Add(-time.Minute), now.Add(-time.Minute+2*time.Second), now.Add(time.Minute)
	input := StatisticsInput{Now: now, Jobs: []JobFact{
		{ID: "success", Capability: "image", Status: ai.JobSucceeded, Cost: 10, CostMicros: 1500000, CreatedAt: start, StartedAt: &start, CompletedAt: &end},
		{ID: "failed", Capability: "image", Status: ai.JobFailed, Cost: 20, CreatedAt: start},
		{ID: "running", Capability: "image", Status: ai.JobRunning, Cost: 30, CreatedAt: start, StartedAt: &start, CompletedAt: &end},
		{ID: "future-time", Capability: "image", Status: ai.JobSucceeded, Cost: 40, CreatedAt: start, StartedAt: &start, CompletedAt: &future},
		{ID: "invalid-start", Capability: "image", Status: ai.JobSucceeded, CreatedAt: end, StartedAt: &start, CompletedAt: &end},
	}, Ledger: []billing.LedgerEntry{
		{UserID: "owner", RefID: "success", Type: billing.LedgerReserve, Amount: -10, HeldAfter: 10, CreatedAt: start},
		{UserID: "owner", RefID: "success", Type: billing.LedgerSettle, Amount: 0, HeldAfter: 0, CreatedAt: end},
		{UserID: "owner", RefID: "failed", Type: billing.LedgerReserve, Amount: -20, HeldAfter: 20, CreatedAt: start},
		{UserID: "owner", RefID: "failed", Type: billing.LedgerRelease, Amount: 20, HeldAfter: 0, CreatedAt: end},
	}, Orders: []OrderFact{{Status: billing.OrderPaid, AmountCents: 10000, PaidAt: &end}, {Status: billing.OrderRefunded, AmountCents: 20000, PaidAt: &end}, {Status: billing.OrderPaid, AmountCents: 30000, PaidAt: &future}}}
	report, err := BuildAnalytics(input)
	if err != nil || report.DurationSamples != 1 || report.AverageJobMillis != 2000 || report.Costs[0].DurationSamples != 1 || report.Costs[0].AverageMillis != 2000 || report.Costs[0].PointsCost != 10 || report.RevenueCents != 10000 || report.GrossMarginCents != 9850 {
		t.Fatal("成本/预扣或耗时分母口径错误", report, err)
	}
	input.Orders = []OrderFact{{Status: billing.OrderPaid, AmountCents: math.MaxInt64}, {Status: billing.OrderPaid, AmountCents: 1}}
	if _, err := BuildAnalytics(input); err == nil {
		t.Fatal("收入溢出未拒绝")
	}
}

func TestStatisticsD7ObservationClosesAtUTCMidnight(t *testing.T) {
	registered := time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC)
	boundary := time.Date(2026, 3, 18, 8, 0, 0, 0, time.FixedZone("test-east", 8*60*60))
	input := StatisticsInput{Users: []UserFact{{ID: "observed", CreatedAt: registered}}, Events: []UserEvent{{UserID: "observed", OccurredAt: registered.AddDate(0, 0, 7)}}}
	for _, step := range []struct {
		now   time.Time
		ready bool
	}{{boundary.Add(-time.Nanosecond), false}, {boundary, true}} {
		input.Now = step.now
		report, err := BuildAnalytics(input)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, cohort := range report.Cohorts {
			if cohort.Date != "2026-03-10" {
				continue
			}
			found = true
			if cohort.D7Ready != step.ready || step.ready && cohort.RetentionD7 != 100 || !step.ready && cohort.RetainedD7 != 0 {
				t.Fatal("按本地时间或尚未结束的 UTC 观察日统计了留存", cohort)
			}
		}
		if !found {
			t.Fatal("14 个注册批次中遗漏观察边界样本")
		}
	}
}

func TestStatisticsDashboardPublicFactAndPermissionSummaryHaveNoPrivatePayload(t *testing.T) {
	now := time.Now().UTC()
	input := StatisticsInput{Now: now, Users: []UserFact{{ID: "owner", CreatedAt: now}, {ID: "removed", Deleted: true}}, Works: []WorkFact{{ID: "public", Published: true}, {ID: "draft"}, {ID: "removed", Deleted: true, Published: true}}, Jobs: []JobFact{{ID: "job", OwnerID: "private-owner", Provider: "private-provider", Capability: "image", Status: ai.JobSucceeded, CreatedAt: now}}, RecentAudits: []AuditLog{{ID: "audit", ActorID: "private-owner", ResourceID: "private-target", Summary: "隔离审计", Before: map[string]any{"secret": "private-original"}, CreatedAt: now}}}
	dashboard, err := BuildDashboard(input)
	if err != nil || dashboard.Users != 1 || dashboard.Works != 2 || dashboard.PublishedWorks != 1 {
		t.Fatal("概览公开/注销/删除范围错误", dashboard, err)
	}
	data := DashboardView(dashboard, func(permission string) bool { return permission == "jobs.read" || permission == "audit.read" })
	body, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"private-owner", "private-provider", "private-target", "private-original", "revenueCents", "pointsSpent"} {
		if strings.Contains(string(body), hidden) {
			t.Fatal("概览泄露无关身份、原内容或财务字段", hidden)
		}
	}
	for _, privateField := range []string{"\"ownerId\"", "\"actorId\"", "\"resourceId\"", "\"before\"", "\"after\"", "\"ip\"", "\"requestId\""} {
		if strings.Contains(string(body), privateField) {
			t.Fatal("摘要仍使用包含私有字段的完整领域模型", privateField)
		}
	}
}
