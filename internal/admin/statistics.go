package admin

import (
	"errors"
	"math"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
)

type UserFact struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Deleted   bool      `json:"deleted"`
}

type WorkFact struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	CreatedAt time.Time `json:"createdAt"`
	Deleted   bool      `json:"deleted"`
	Published bool      `json:"published"`
}

type JobFact struct {
	ID          string     `json:"id"`
	OwnerID     string     `json:"ownerId"`
	Capability  string     `json:"capability"`
	Provider    string     `json:"provider"`
	Status      string     `json:"status"`
	Cost        int64      `json:"cost"`
	CostMicros  int64      `json:"costMicros"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt"`
	Deleted     bool       `json:"deleted"`
}

type OrderFact struct {
	UserID      string     `json:"userId"`
	Status      string     `json:"status"`
	AmountCents int64      `json:"amountCents"`
	CreatedAt   time.Time  `json:"createdAt"`
	PaidAt      *time.Time `json:"paidAt"`
}

type StatisticsInput struct {
	Now            time.Time
	Users          []UserFact
	Works          []WorkFact
	Jobs           []JobFact
	Orders         []OrderFact
	Ledger         []billing.LedgerEntry
	Events         []UserEvent
	PendingReviews int64
	OpenReports    int64
	RecentAudits   []AuditLog
}

func addStatistic(target *int64, amount int64) error {
	if amount < 0 || *target > math.MaxInt64-amount {
		return errors.New("统计数值超出范围")
	}
	*target += amount
	return nil
}

func paidOrder(order OrderFact, now time.Time) bool {
	return order.Status == billing.OrderPaid && !order.CreatedAt.After(now) && (order.PaidAt == nil || !order.PaidAt.After(now))
}

func BuildDashboard(input StatisticsInput) (*Dashboard, error) {
	now := input.Now.UTC()
	result := &Dashboard{PendingReviews: input.PendingReviews, OpenReports: input.OpenReports, Trend: []TrendPoint{}, RecentJobs: []DashboardJob{}, RecentAudits: []DashboardAudit{}}
	users, works, jobs, revenue := map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
	for _, user := range input.Users {
		if user.Deleted || user.CreatedAt.After(now) {
			continue
		}
		result.Users++
		if !user.CreatedAt.IsZero() && !user.CreatedAt.Before(now.AddDate(0, 0, -7)) {
			result.NewUsers++
		}
		users[user.CreatedAt.UTC().Format("2006-01-02")]++
	}
	for _, work := range input.Works {
		if work.Deleted || work.CreatedAt.After(now) {
			continue
		}
		result.Works++
		if work.Published {
			result.PublishedWorks++
		}
		works[work.CreatedAt.UTC().Format("2006-01-02")]++
	}
	recent := []DashboardJob{}
	for _, job := range input.Jobs {
		if job.Deleted || job.CreatedAt.After(now) {
			continue
		}
		result.Jobs++
		switch job.Status {
		case ai.JobSucceeded:
			result.SucceededJobs++
		case ai.JobFailed:
			result.FailedJobs++
		case ai.JobRunning:
			result.RunningJobs++
		case ai.JobQueued:
			result.QueuedJobs++
		case ai.JobCanceled:
			result.CanceledJobs++
		}
		jobs[job.CreatedAt.UTC().Format("2006-01-02")]++
		recent = append(recent, DashboardJob{ID: job.ID, Capability: job.Capability, Status: job.Status, Cost: job.Cost, CreatedAt: job.CreatedAt})
	}
	sort.Slice(recent, func(i, j int) bool {
		return recent[i].CreatedAt.After(recent[j].CreatedAt) || recent[i].CreatedAt.Equal(recent[j].CreatedAt) && recent[i].ID < recent[j].ID
	})
	if len(recent) > 8 {
		recent = recent[:8]
	}
	result.RecentJobs = recent
	for _, order := range input.Orders {
		if !paidOrder(order, now) {
			continue
		}
		result.Orders++
		if err := addStatistic(&result.RevenueCents, order.AmountCents); err != nil {
			return nil, err
		}
		if order.PaidAt != nil {
			key := order.PaidAt.UTC().Format("2006-01-02")
			amount := revenue[key]
			if err := addStatistic(&amount, order.AmountCents); err != nil {
				return nil, err
			}
			revenue[key] = amount
		}
	}
	settled, err := billing.SumSettled(input.Ledger, now)
	if err != nil {
		return nil, err
	}
	result.PointsSpent = settled.Amount
	for day := 6; day >= 0; day-- {
		date := now.AddDate(0, 0, -day)
		key := date.Format("2006-01-02")
		result.Trend = append(result.Trend, TrendPoint{Date: date.Format("01-02"), Users: users[key], Works: works[key], Jobs: jobs[key], Revenue: revenue[key]})
	}
	audits := []DashboardAudit{}
	for _, audit := range input.RecentAudits {
		if !audit.CreatedAt.After(now) {
			audits = append(audits, DashboardAudit{ID: audit.ID, ActorName: audit.ActorName, ActorType: audit.ActorType, Action: audit.Action, ResourceType: audit.ResourceType, Summary: audit.Summary, CreatedAt: audit.CreatedAt})
		}
	}
	sort.Slice(audits, func(i, j int) bool {
		return audits[i].CreatedAt.After(audits[j].CreatedAt) || audits[i].CreatedAt.Equal(audits[j].CreatedAt) && audits[i].ID < audits[j].ID
	})
	if len(audits) > 8 {
		audits = audits[:8]
	}
	result.RecentAudits = audits
	return result, nil
}

func statisticPercent(value float64) float64 { return math.Round(value*10) / 10 }

func statisticJobDuration(job JobFact, now time.Time) (float64, bool) {
	if job.Status != ai.JobSucceeded && job.Status != ai.JobFailed && job.Status != ai.JobCanceled {
		return 0, false
	}
	if job.StartedAt == nil || job.CompletedAt == nil || job.StartedAt.IsZero() || job.CompletedAt.After(now) || job.CompletedAt.Before(*job.StartedAt) {
		return 0, false
	}
	if !job.CreatedAt.IsZero() && job.StartedAt.Before(job.CreatedAt) {
		return 0, false
	}
	return float64(job.CompletedAt.Sub(*job.StartedAt)) / float64(time.Millisecond), true
}

func BuildAnalytics(input StatisticsInput) (*AnalyticsReport, error) {
	now := input.Now.UTC()
	result := &AnalyticsReport{GeneratedAt: now, Cohorts: []CohortPoint{}, Costs: []CostBreakdown{}}
	users := map[string]UserFact{}
	for _, user := range input.Users {
		if user.ID != "" && !user.Deleted && !user.CreatedAt.After(now) {
			users[user.ID] = user
		}
	}
	eventDays := map[string]map[string]bool{}
	activeWeek := map[string]bool{}
	for _, event := range input.Events {
		user, exists := users[event.UserID]
		if !exists || event.OccurredAt.IsZero() || event.OccurredAt.After(now) || event.OccurredAt.Before(user.CreatedAt) {
			continue
		}
		if eventDays[user.ID] == nil {
			eventDays[user.ID] = map[string]bool{}
		}
		eventDays[user.ID][event.OccurredAt.UTC().Format("2006-01-02")] = true
		if !event.OccurredAt.Before(now.AddDate(0, 0, -7)) {
			result.EventCount7d++
			activeWeek[user.ID] = true
		}
	}
	result.ActiveUsers7d = int64(len(activeWeek))
	for offset := 13; offset >= 0; offset-- {
		date := now.AddDate(0, 0, -offset)
		start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
		point := CohortPoint{Date: start.Format("2006-01-02"), D1Ready: !now.Before(start.AddDate(0, 0, 2)), D7Ready: !now.Before(start.AddDate(0, 0, 8))}
		for _, user := range users {
			if user.CreatedAt.IsZero() || user.CreatedAt.Before(start) || !user.CreatedAt.Before(start.AddDate(0, 0, 1)) {
				continue
			}
			point.NewUsers++
			if point.D1Ready && eventDays[user.ID][start.AddDate(0, 0, 1).Format("2006-01-02")] {
				point.RetainedD1++
			}
			if point.D7Ready && eventDays[user.ID][start.AddDate(0, 0, 7).Format("2006-01-02")] {
				point.RetainedD7++
			}
		}
		if point.NewUsers > 0 {
			point.RetentionD1 = statisticPercent(float64(point.RetainedD1) / float64(point.NewUsers) * 100)
			point.RetentionD7 = statisticPercent(float64(point.RetainedD7) / float64(point.NewUsers) * 100)
		}
		result.Cohorts = append(result.Cohorts, point)
	}
	created, generated, published, paid := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, work := range input.Works {
		if _, exists := users[work.OwnerID]; !exists || work.Deleted || work.CreatedAt.After(now) {
			continue
		}
		created[work.OwnerID] = true
		if work.Published {
			published[work.OwnerID] = true
		}
	}
	settled, err := billing.SumSettled(input.Ledger, now)
	if err != nil {
		return nil, err
	}
	byCapability := map[string]*CostBreakdown{}
	var totalMillis float64
	for _, job := range input.Jobs {
		if job.CreatedAt.After(now) {
			continue
		}
		if _, exists := users[job.OwnerID]; exists {
			generated[job.OwnerID] = true
		}
		item := byCapability[job.Capability]
		if item == nil {
			item = &CostBreakdown{Capability: job.Capability}
			byCapability[job.Capability] = item
		}
		item.Jobs++
		if err := addStatistic(&item.PointsCost, settled.ByRef[job.ID]); err != nil {
			return nil, err
		}
		if err := addStatistic(&item.CostMicros, job.CostMicros); err != nil {
			return nil, err
		}
		if err := addStatistic(&result.TotalCostMicros, job.CostMicros); err != nil {
			return nil, err
		}
		if job.Status == ai.JobFailed {
			item.FailedJobs++
		}
		if millis, valid := statisticJobDuration(job, now); valid {
			item.AverageMillis += millis
			item.DurationSamples++
			totalMillis += millis
			result.DurationSamples++
			if millis > 60000 {
				result.SlowJobs++
			}
		}
	}
	for _, order := range input.Orders {
		if !paidOrder(order, now) {
			continue
		}
		if _, exists := users[order.UserID]; exists {
			paid[order.UserID] = true
		}
		if err := addStatistic(&result.RevenueCents, order.AmountCents); err != nil {
			return nil, err
		}
	}
	result.Funnel = ConversionFunnel{Registered: int64(len(users)), CreatedWork: int64(len(created)), Generated: int64(len(generated)), Published: int64(len(published)), Paid: int64(len(paid))}
	if result.Funnel.Registered > 0 {
		denominator := float64(result.Funnel.Registered)
		result.Funnel.WorkRate = statisticPercent(float64(result.Funnel.CreatedWork) / denominator * 100)
		result.Funnel.GenerateRate = statisticPercent(float64(result.Funnel.Generated) / denominator * 100)
		result.Funnel.PublishRate = statisticPercent(float64(result.Funnel.Published) / denominator * 100)
		result.Funnel.PayRate = statisticPercent(float64(result.Funnel.Paid) / denominator * 100)
	}
	result.GrossMarginCents = result.RevenueCents - result.TotalCostMicros/10000
	if result.RevenueCents > 0 {
		result.GrossMarginRate = statisticPercent(float64(result.GrossMarginCents) / float64(result.RevenueCents) * 100)
	}
	for _, item := range byCapability {
		if item.DurationSamples > 0 {
			item.AverageMillis = statisticPercent(item.AverageMillis / float64(item.DurationSamples))
		}
		result.Costs = append(result.Costs, *item)
	}
	sort.Slice(result.Costs, func(i, j int) bool {
		if result.Costs[i].CostMicros != result.Costs[j].CostMicros {
			return result.Costs[i].CostMicros > result.Costs[j].CostMicros
		}
		if result.Costs[i].Jobs != result.Costs[j].Jobs {
			return result.Costs[i].Jobs > result.Costs[j].Jobs
		}
		return result.Costs[i].Capability < result.Costs[j].Capability
	})
	if result.DurationSamples > 0 {
		result.AverageJobMillis = statisticPercent(totalMillis / float64(result.DurationSamples))
	}
	return result, nil
}
