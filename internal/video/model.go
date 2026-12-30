package video

import "time"

const (
	StepStory      = 1
	StepShots      = 2
	StepCover      = 3
	StepPreview    = 4
	ShotDraft      = "draft"
	ShotReady      = "ready"
	TransitionFade = "fade"

	DefaultTransitionDuration = 0.5
	MinTransitionDuration     = 0.2
	MaxTransitionDuration     = 1.5
)

type Project struct {
	WorkID              string     `json:"workId"`
	OwnerID             string     `json:"ownerId"`
	Step                int        `json:"step"`
	Theme               string     `json:"theme"`
	Genre               string     `json:"genre"`
	Script              string     `json:"script"`
	Summary             string     `json:"summary"`
	Moral               string     `json:"moral"`
	Style               string     `json:"style"`
	Ratio               string     `json:"ratio"`
	Duration            float64    `json:"duration"`
	Voice               string     `json:"voice"`
	MusicID             string     `json:"musicId,omitempty"`
	MusicTitle          string     `json:"musicTitle,omitempty"`
	SubtitleStyle       string     `json:"subtitleStyle"`
	SubtitleFontSize    int        `json:"subtitleFontSize"`
	SubtitlePosition    string     `json:"subtitlePosition"`
	CoverTitle          string     `json:"coverTitle"`
	CoverSubtitle       string     `json:"coverSubtitle"`
	CoverURL            string     `json:"coverUrl"`
	AgreementVersion    string     `json:"agreementVersion,omitempty"`
	AgreementAcceptedAt *time.Time `json:"agreementAcceptedAt,omitempty"`
	Shots               []Shot     `json:"shots"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

type Shot struct {
	ID                 string  `json:"id"`
	Index              int     `json:"index"`
	Title              string  `json:"title"`
	Narration          string  `json:"narration"`
	Visual             string  `json:"visual"`
	Prompt             string  `json:"prompt"`
	ImageURL           string  `json:"imageUrl"`
	ClipURL            string  `json:"clipUrl,omitempty"`
	Duration           float64 `json:"duration"`
	Transition         string  `json:"transition"`
	TransitionDuration float64 `json:"transitionDuration"`
	Subtitle           string  `json:"subtitle"`
	Status             string  `json:"status"`
}

type CreateProjectInput struct {
	Title             string `json:"title"`
	Theme             string `json:"theme"`
	Genre             string `json:"genre"`
	Style             string `json:"style"`
	Ratio             string `json:"ratio"`
	AgreementAccepted bool   `json:"agreementAccepted"`
	AgreementVersion  string `json:"agreementVersion"`
}

type PatchProjectInput struct {
	Step              *int     `json:"step"`
	Theme             *string  `json:"theme"`
	Genre             *string  `json:"genre"`
	Script            *string  `json:"script"`
	Summary           *string  `json:"summary"`
	Moral             *string  `json:"moral"`
	Style             *string  `json:"style"`
	Ratio             *string  `json:"ratio"`
	Duration          *float64 `json:"duration"`
	Voice             *string  `json:"voice"`
	MusicID           *string  `json:"musicId"`
	MusicTitle        *string  `json:"musicTitle"`
	SubtitleStyle     *string  `json:"subtitleStyle"`
	SubtitleFontSize  *int     `json:"subtitleFontSize"`
	SubtitlePosition  *string  `json:"subtitlePosition"`
	CoverTitle        *string  `json:"coverTitle"`
	CoverSubtitle     *string  `json:"coverSubtitle"`
	CoverURL          *string  `json:"coverUrl"`
	AgreementAccepted *bool    `json:"agreementAccepted"`
	AgreementVersion  *string  `json:"agreementVersion"`
	Shots             *[]Shot  `json:"shots"`
}

// ExportSource 只保存入队时的结构化项目和素材身份，渲染进程另行核验读取权限。
type ExportSource struct {
	SchemaVersion int          `json:"schemaVersion"`
	JobID         string       `json:"jobId"`
	Title         string       `json:"title"`
	Project       Project      `json:"project"`
	Width         int          `json:"width"`
	Height        int          `json:"height"`
	Watermark     bool         `json:"watermark"`
	FreeQuota     bool         `json:"freeQuota"`
	Narration     *AudioSource `json:"narration,omitempty"`
	Music         *AudioSource `json:"music,omitempty"`
	CapturedAt    time.Time    `json:"capturedAt"`
}

type AudioSource struct {
	AssetID string `json:"assetId"`
	Hash    string `json:"hash"`
}

type BrowserExport struct {
	OwnerID     string     `json:"ownerId"`
	WorkID      string     `json:"workId"`
	Version     time.Time  `json:"version"`
	Watermark   bool       `json:"watermark"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type ExportOptions struct {
	Server bool          `json:"server"`
	Audio  []AudioOption `json:"audio"`
}

type AudioOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ExportTicket struct {
	TicketID  string       `json:"ticketId"`
	Allowed   bool         `json:"allowed"`
	Format    string       `json:"format"`
	Width     int          `json:"width"`
	Height    int          `json:"height"`
	Watermark bool         `json:"watermark"`
	Remaining int          `json:"remaining"`
	ExpiresAt time.Time    `json:"expiresAt"`
	Project   Project      `json:"project"`
	Shots     []ExportShot `json:"shots"`
}

type ExportShot struct {
	ID                 string  `json:"id"`
	ImageURL           string  `json:"imageUrl"`
	Narration          string  `json:"narration"`
	Subtitle           string  `json:"subtitle"`
	Duration           float64 `json:"duration"`
	Transition         string  `json:"transition"`
	TransitionDuration float64 `json:"transitionDuration"`
}
