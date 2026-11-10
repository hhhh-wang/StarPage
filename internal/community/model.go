package community

import "time"

const (
	ReportPending    = "pending"
	ReportResolved   = "resolved"
	ReportRejected   = "rejected"
	ReportProcessing = "processing"
)

type Like struct {
	PublicationID string    `json:"publicationId"`
	UserID        string    `json:"userId"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Favorite struct {
	PublicationID string    `json:"publicationId"`
	UserID        string    `json:"userId"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Report struct {
	ID               string     `json:"id"`
	ReporterID       string     `json:"reporterId"`
	ReporterName     string     `json:"reporterName"`
	PublicationID    string     `json:"publicationId"`
	PublicationTitle string     `json:"publicationTitle"`
	WorkID           string     `json:"workId"`
	Reason           string     `json:"reason"`
	Detail           string     `json:"detail"`
	Evidence         []string   `json:"evidence,omitempty"`
	Status           string     `json:"status"`
	Resolution       string     `json:"resolution,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	ResolvedAt       *time.Time `json:"resolvedAt,omitempty"`
}

type Comment struct {
	ID            string    `json:"id"`
	PublicationID string    `json:"publicationId"`
	UserID        string    `json:"userId"`
	UserName      string    `json:"userName"`
	UserAvatar    string    `json:"userAvatar,omitempty"`
	Content       string    `json:"content"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
}

type ToggleResult struct {
	Active bool  `json:"active"`
	Count  int64 `json:"count"`
}
