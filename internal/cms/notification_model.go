package cms

import "time"

type NotificationBroadcast struct {
	CreatedAdminID  string                       `json:"createdAdminId,omitempty"`
	RequestKey      string                       `json:"requestKey,omitempty"`
	RequestHash     string                       `json:"requestHash,omitempty"`
	RequestID       string                       `json:"requestId,omitempty"`
	UpdatedAt       time.Time                    `json:"updatedAt"`
	Error           string                       `json:"error,omitempty"`
	ID              string                       `json:"id"`
	Title           string                       `json:"title"`
	Body            string                       `json:"body"`
	Link            string                       `json:"link"`
	Audience        string                       `json:"audience"`
	Recipients      int                          `json:"recipients"`
	CreatedBy       string                       `json:"createdBy"`
	CreatedAt       time.Time                    `json:"createdAt"`
	Status          string                       `json:"status"`
	ScheduledAt     *time.Time                   `json:"scheduledAt,omitempty"`
	SentAt          *time.Time                   `json:"sentAt,omitempty"`
	TemplateID      string                       `json:"templateId,omitempty"`
	UserIDs         []string                     `json:"userIds,omitempty"`
	Kind            string                       `json:"kind,omitempty"`
	Channels        []string                     `json:"channels"`
	ExternalQueued  int                          `json:"externalQueued"`
	ExternalSkipped int                          `json:"externalSkipped"`
	Delivery        *NotificationDeliverySummary `json:"delivery,omitempty"`
}

type NotificationDeliverySummary struct {
	Pending   int `json:"pending"`
	Delivered int `json:"delivered"`
	Failed    int `json:"failed"`
	Skipped   int `json:"skipped"`
}

type NotificationTemplate struct {
	CreatedAdminID string    `json:"createdAdminId,omitempty"`
	RequestKey     string    `json:"requestKey,omitempty"`
	RequestHash    string    `json:"requestHash,omitempty"`
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Link           string    `json:"link"`
	Kind           string    `json:"kind"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}
