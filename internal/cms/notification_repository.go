package cms

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type NotificationRepository interface {
	LoadNotifications(context.Context, string) ([]identity.Notification, error)
	LoadNotificationTemplates(context.Context, identity.Actor) ([]NotificationTemplate, error)
	LoadNotificationBroadcasts(context.Context, identity.Actor) ([]NotificationBroadcast, error)
}
