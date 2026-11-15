package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

const MaximumNotificationAttempts = 5

type OutboundNotification struct {
	ID          string    `json:"id"`
	BroadcastID string    `json:"broadcastId"`
	UserID      string    `json:"userId"`
	Channel     string    `json:"channel"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Link        string    `json:"link"`
	RequestID   string    `json:"requestId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type DeliveryLease struct {
	Notification    OutboundNotification
	LeaseKey        string
	Attempts        int
	Phone           string
	Email           string
	RecipientActive bool
}

type NotificationDeliveryState struct {
	Status           string     `json:"status"`
	Attempts         int        `json:"attempts"`
	AvailableAt      time.Time  `json:"availableAt"`
	LeaseHash        string     `json:"leaseHash,omitempty"`
	LeaseExpiresAt   *time.Time `json:"leaseExpiresAt,omitempty"`
	SettledLeaseHash string     `json:"settledLeaseHash,omitempty"`
	Outcome          string     `json:"outcome,omitempty"`
}

func NotificationDeliveryID(broadcastID, userID, channel string) string {
	digest := sha256.Sum256([]byte(broadcastID + "\x00" + userID + "\x00" + channel))
	return "out_" + hex.EncodeToString(digest[:])
}

func (n OutboundNotification) Validate() error {
	if n.BroadcastID == "" || n.UserID == "" || n.ID != NotificationDeliveryID(n.BroadcastID, n.UserID, n.Channel) || n.CreatedAt.IsZero() {
		return errors.New("notification delivery identity is invalid")
	}
	if n.Channel != "sms" && n.Channel != "email" && n.Channel != "wechat" {
		return errors.New("notification delivery channel is invalid")
	}
	if n.Title == "" || len([]rune(n.Title)) > 60 || n.Body == "" || len([]rune(n.Body)) > 500 || !LocalLink(n.Link) || len(n.RequestID) > 128 || strings.ContainsAny(n.RequestID, "\r\n") {
		return errors.New("notification delivery content is invalid")
	}
	return nil
}

type OutboxRepository interface {
	ClaimNotification(context.Context, time.Duration) (*DeliveryLease, error)
	CompleteNotification(context.Context, string, string) error
	SkipNotification(context.Context, string, string, string) error
	RetryNotification(context.Context, string, string, string, time.Duration) error
}
