package ai

import "time"

const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
	JobCanceled  = "canceled"

	CapStory      = "story"
	CapStoryboard = "storyboard"
	CapImage      = "image"
	CapPageImage  = "page_image"
	CapCharacter  = "character"
	CapText       = "text"
	CapImageEdit  = "image_edit"
	CapVideo      = "video"
	CapTTS        = "tts"
	CapCard       = "card"
	CapExport     = "export"
	CapModeration = "moderation"
)

type Job struct {
	RequestID           string         `json:"requestId,omitempty"`
	RequestKey          string         `json:"requestKey,omitempty"`
	RequestHash         string         `json:"requestHash,omitempty"`
	CreativeSourceStamp string         `json:"creativeSourceStamp,omitempty"`
	RetryOf             string         `json:"retryOf,omitempty"`
	RetryRequestKey     string         `json:"retryRequestKey,omitempty"`
	RetryAdminID        string         `json:"retryAdminId,omitempty"`
	ID                  string         `json:"id"`
	OwnerID             string         `json:"ownerId"`
	WorkID              string         `json:"workId,omitempty"`
	Capability          string         `json:"capability"`
	Provider            string         `json:"provider"`
	Model               string         `json:"model"`
	Status              string         `json:"status"`
	Progress            int            `json:"progress"`
	Stage               string         `json:"stage"`
	Input               map[string]any `json:"input"`
	Output              map[string]any `json:"output,omitempty"`
	Cost                int64          `json:"cost"`
	OriginalCost        int64          `json:"originalCost"`
	Discount            int            `json:"discountPercent,omitempty"`
	Error               string         `json:"error,omitempty"`
	DeadLetter          bool           `json:"deadLetter,omitempty"`
	Attempts            int            `json:"attempts"`
	CostMicros          int64          `json:"costMicros,omitempty"`
	CostSource          string         `json:"costSource,omitempty"`
	AttemptHistory      []JobAttempt   `json:"attemptHistory,omitempty"`
	QueueName           string         `json:"queueName"`
	CreatedAt           time.Time      `json:"createdAt"`
	StartedAt           *time.Time     `json:"startedAt,omitempty"`
	CompletedAt         *time.Time     `json:"completedAt,omitempty"`
}

type Provider struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	BaseURL         string     `json:"baseUrl"`
	KeyConfigured   bool       `json:"keyConfigured"`
	Status          string     `json:"status"`
	Priority        int        `json:"priority"`
	Capacity        int        `json:"capacity"`
	Models          []string   `json:"models"`
	LastCheckedAt   time.Time  `json:"lastCheckedAt"`
	CircuitState    string     `json:"circuitState,omitempty"`
	CircuitFailures int        `json:"circuitFailures,omitempty"`
	CircuitOpenedAt *time.Time `json:"circuitOpenedAt,omitempty"`
	CircuitRetryAt  *time.Time `json:"circuitRetryAt,omitempty"`
}

type ModelInfo struct {
	ID                 string   `json:"id"`
	ProviderID         string   `json:"providerId"`
	Name               string   `json:"name"`
	Capabilities       []string `json:"capabilities"`
	Enabled            bool     `json:"enabled"`
	Weight             int      `json:"weight"`
	UpstreamCostMicros int64    `json:"upstreamCostMicros"`
}

type ToolDefinition struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Category     string   `json:"category"`
	Capability   string   `json:"capability"`
	Points       int64    `json:"points"`
	MemberPoints int64    `json:"memberPoints"`
	Ratio        string   `json:"ratio,omitempty"`
	Accent       string   `json:"accent"`
	Inputs       []string `json:"inputs"`
	Enabled      bool     `json:"enabled"`
	RunMode      string   `json:"runMode,omitempty"`
}

type Preset struct {
	ID          string     `json:"id"`
	OwnerID     string     `json:"ownerId,omitempty"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Prompt      string     `json:"prompt"`
	Official    bool       `json:"official"`
	ToolKey     string     `json:"toolKey,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type CreateJobInput struct {
	RequestID        string             `json:"-"`
	RequestKey       string             `json:"requestKey,omitempty"`
	AdminRetry       *AdminRetryContext `json:"-"`
	RetryOf          string             `json:"-"`
	BatchPageNumber  int                `json:"-"`
	BatchPageCount   int                `json:"-"`
	ExpectedCost     *int64             `json:"expectedCost,omitempty"`
	ExpectedRevision *int64             `json:"expectedRevision,omitempty"`
	WorkID           string             `json:"workId"`
	Capability       string             `json:"capability"`
	Tool             string             `json:"tool"`
	Prompt           string             `json:"prompt"`
	Provider         string             `json:"provider"`
	Model            string             `json:"model"`
	Parameters       map[string]any     `json:"parameters"`
}

type AdminRetryContext struct {
	RequestID    string
	JobID        string
	AdminID      string
	RequestKey   string
	ExpectedCost int64
	Reason       string
}
