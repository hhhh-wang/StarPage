package admin

import "time"

type AuditLog struct {
	ID             string         `json:"id"`
	OrganizationID string         `json:"organizationId,omitempty"`
	ActorID        string         `json:"actorId"`
	ActorName      string         `json:"actorName"`
	ActorType      string         `json:"actorType"`
	Action         string         `json:"action"`
	ResourceType   string         `json:"resourceType"`
	ResourceID     string         `json:"resourceId"`
	Summary        string         `json:"summary"`
	Before         map[string]any `json:"before,omitempty"`
	After          map[string]any `json:"after,omitempty"`
	IP             string         `json:"ip,omitempty"`
	RequestID      string         `json:"requestId,omitempty"`
	CreatedAt      time.Time      `json:"createdAt"`
}

type ReviewItem struct {
	ID            string     `json:"id"`
	PublicationID string     `json:"publicationId"`
	WorkID        string     `json:"workId"`
	Title         string     `json:"title"`
	CoverURL      string     `json:"coverUrl"`
	AuthorName    string     `json:"authorName"`
	Status        string     `json:"status"`
	Risk          string     `json:"risk"`
	Reason        string     `json:"reason,omitempty"`
	SubmittedAt   time.Time  `json:"submittedAt"`
	ReviewedAt    *time.Time `json:"reviewedAt,omitempty"`
	ReviewerName  string     `json:"reviewerName,omitempty"`
	MachineStatus string     `json:"machineStatus,omitempty"`
	MachineTaskID string     `json:"machineTaskId,omitempty"`
}

type DashboardJob struct {
	ID         string    `json:"id"`
	Capability string    `json:"capability"`
	Status     string    `json:"status"`
	Cost       int64     `json:"cost"`
	CreatedAt  time.Time `json:"createdAt"`
}

type DashboardAudit struct {
	ID           string    `json:"id"`
	ActorName    string    `json:"actorName"`
	ActorType    string    `json:"actorType"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resourceType"`
	Summary      string    `json:"summary"`
	CreatedAt    time.Time `json:"createdAt"`
}

type Dashboard struct {
	Users          int64            `json:"users"`
	NewUsers       int64            `json:"newUsers"`
	Works          int64            `json:"works"`
	PublishedWorks int64            `json:"publishedWorks"`
	Jobs           int64            `json:"jobs"`
	FailedJobs     int64            `json:"failedJobs"`
	SucceededJobs  int64            `json:"succeededJobs"`
	RunningJobs    int64            `json:"runningJobs"`
	QueuedJobs     int64            `json:"queuedJobs"`
	CanceledJobs   int64            `json:"canceledJobs"`
	RevenueCents   int64            `json:"revenueCents"`
	Orders         int64            `json:"orders"`
	PendingReviews int64            `json:"pendingReviews"`
	OpenReports    int64            `json:"openReports"`
	PointsSpent    int64            `json:"pointsSpent"`
	Trend          []TrendPoint     `json:"trend"`
	RecentJobs     []DashboardJob   `json:"recentJobs"`
	RecentAudits   []DashboardAudit `json:"recentAudits"`
}

type TrendPoint struct {
	Date    string `json:"date"`
	Users   int64  `json:"users"`
	Works   int64  `json:"works"`
	Revenue int64  `json:"revenueCents"`
	Jobs    int64  `json:"jobs"`
}

type CohortPoint struct {
	Date        string  `json:"date"`
	NewUsers    int64   `json:"newUsers"`
	RetainedD1  int64   `json:"retainedD1"`
	RetainedD7  int64   `json:"retainedD7"`
	RetentionD1 float64 `json:"retentionD1"`
	RetentionD7 float64 `json:"retentionD7"`
	D1Ready     bool    `json:"d1Ready"`
	D7Ready     bool    `json:"d7Ready"`
}

type ConversionFunnel struct {
	Registered   int64   `json:"registered"`
	CreatedWork  int64   `json:"createdWork"`
	Generated    int64   `json:"generated"`
	Published    int64   `json:"published"`
	Paid         int64   `json:"paid"`
	WorkRate     float64 `json:"workRate"`
	GenerateRate float64 `json:"generateRate"`
	PublishRate  float64 `json:"publishRate"`
	PayRate      float64 `json:"payRate"`
}

type CostBreakdown struct {
	Capability      string  `json:"capability"`
	Jobs            int64   `json:"jobs"`
	FailedJobs      int64   `json:"failedJobs"`
	PointsCost      int64   `json:"pointsCost"`
	CostMicros      int64   `json:"costMicros"`
	AverageMillis   float64 `json:"averageMillis"`
	DurationSamples int64   `json:"durationSamples"`
}

type AnalyticsReport struct {
	GeneratedAt      time.Time        `json:"generatedAt"`
	Cohorts          []CohortPoint    `json:"cohorts"`
	Funnel           ConversionFunnel `json:"funnel"`
	Costs            []CostBreakdown  `json:"costs"`
	TotalCostMicros  int64            `json:"totalCostMicros"`
	RevenueCents     int64            `json:"revenueCents"`
	GrossMarginCents int64            `json:"grossMarginCents"`
	GrossMarginRate  float64          `json:"grossMarginRate"`
	AverageJobMillis float64          `json:"averageJobMillis"`
	SlowJobs         int64            `json:"slowJobs"`
	EventCount7d     int64            `json:"eventCount7d"`
	ActiveUsers7d    int64            `json:"activeUsers7d"`
	DurationSamples  int64            `json:"durationSamples"`
}

type UserEvent struct {
	ID         string    `json:"id"`
	UserID     string    `json:"userId"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	OccurredAt time.Time `json:"occurredAt"`
}

type TagDefinition struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Category   string    `json:"category"`
	Color      string    `json:"color"`
	Enabled    bool      `json:"enabled"`
	Sort       int       `json:"sort"`
	UsageCount int       `json:"usageCount"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type FeatureFlag struct {
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Enabled      bool      `json:"enabled"`
	Scope        string    `json:"scope"`
	Rollout      int       `json:"rollout"`
	TenantIDs    []string  `json:"tenantIds,omitempty"`
	Environments []string  `json:"environments,omitempty"`
	UpdatedAt    time.Time `json:"updatedAt"`
	UpdatedBy    string    `json:"updatedBy"`
}

type ExportJob struct {
	CreatedAdminID   string     `json:"createdAdminId,omitempty"`
	RequestKey       string     `json:"requestKey,omitempty"`
	ID               string     `json:"id"`
	Table            string     `json:"table"`
	Status           string     `json:"status"`
	FileName         string     `json:"fileName,omitempty"`
	Size             int64      `json:"size"`
	ArtifactID       string     `json:"artifactId,omitempty"`
	ArchiveURL       string     `json:"archiveUrl,omitempty"`
	ArchiveRequested bool       `json:"archiveRequested,omitempty"`
	Error            string     `json:"error,omitempty"`
	CreatedBy        string     `json:"createdBy"`
	CreatedAt        time.Time  `json:"createdAt"`
	StartedAt        *time.Time `json:"startedAt,omitempty"`
	CompletedAt      *time.Time `json:"completedAt,omitempty"`
}

type ModerationItem struct {
	ID           string     `json:"id"`
	AssetID      string     `json:"assetId"`
	OwnerID      string     `json:"ownerId"`
	OwnerName    string     `json:"ownerName"`
	Kind         string     `json:"kind"`
	Name         string     `json:"name"`
	URL          string     `json:"url"`
	MimeType     string     `json:"mimeType"`
	Size         int64      `json:"size"`
	Risk         string     `json:"risk"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	ReviewedAt   *time.Time `json:"reviewedAt,omitempty"`
	ReviewerName string     `json:"reviewerName,omitempty"`
}
