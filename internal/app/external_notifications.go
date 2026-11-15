package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type externalNotification struct {
	ID          string
	BroadcastID string
	RequestID   string
	Channel     string
	UserID      string
	Email       string
	Phone       string
	Title       string
	Body        string
	Link        string
}

func (s *Service) externalNotificationLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			repository := s.outboxStore
			s.mu.RUnlock()
			if repository != nil {
				s.deliverOutboxNotification(repository)
			} else {
				s.deliverMemoryNotification()
			}
		}
	}
}

func (s *Service) enqueueExternalNotificationLocked(notification externalNotification) bool {
	notification.ID = cms.NotificationDeliveryID(notification.BroadcastID, notification.UserID, notification.Channel)
	if s.outboundNotifications == nil {
		s.outboundNotifications = map[string]cms.OutboundNotification{}
	}
	if _, exists := s.outboundNotifications[notification.ID]; exists {
		return true
	}
	s.outboundNotifications[notification.ID] = cms.OutboundNotification{ID: notification.ID, BroadcastID: notification.BroadcastID, UserID: notification.UserID, Channel: notification.Channel,
		Title: notification.Title, Body: notification.Body, Link: notification.Link, RequestID: notification.RequestID, CreatedAt: time.Now().UTC()}
	s.markDirtyLocked()
	return true
}

func notificationRetryDelay(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 6 {
		attempts = 6
	}
	return time.Duration(1<<uint(attempts-1)) * time.Second
}

func (s *Service) notificationDeliverySender() cms.NotificationSender {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.notificationSender
}

func (s *Service) deliverOutboxNotification(repository cms.OutboxRepository) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	lease, err := repository.ClaimNotification(ctx, 30*time.Second)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Warn("notification outbox claim failed")
		}
		return
	}
	if lease == nil {
		return
	}
	message := lease.Notification
	skipped := !lease.RecipientActive || message.Channel == "email" && lease.Email == "" || message.Channel == "sms" && lease.Phone == ""
	if !skipped {
		err = s.notificationDeliverySender().Deliver(ctx, cms.NotificationDelivery{OutboundNotification: message, Email: lease.Email, Phone: lease.Phone})
	}
	settle, settleCancel := context.WithTimeout(context.WithoutCancel(s.ctx), 5*time.Second)
	defer settleCancel()
	var settleErr error
	if skipped {
		settleErr = repository.SkipNotification(settle, message.ID, lease.LeaseKey, "收件账号不可用或缺少渠道信息")
	} else if err != nil {
		settleErr = repository.RetryNotification(settle, message.ID, lease.LeaseKey, "外部通知投递失败", notificationRetryDelay(lease.Attempts))
	} else {
		settleErr = repository.CompleteNotification(settle, message.ID, lease.LeaseKey)
	}
	if settleErr != nil {
		s.logger.Warn("notification outbox acknowledgement unconfirmed")
	}
}

func memoryNotificationLeaseHash(key string) string {
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])
}

func (s *Service) deliverMemoryNotification() {
	var lease *cms.DeliveryLease
	err := s.runBackgroundStateStep("notification delivery claim", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.outboundDeliveryState == nil {
			s.outboundDeliveryState = map[string]cms.NotificationDeliveryState{}
		}
		now := time.Now().UTC()
		ids := make([]string, 0, len(s.outboundNotifications))
		for id := range s.outboundNotifications {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			message := s.outboundNotifications[id]
			state := s.outboundDeliveryState[id]
			if state.Status == "published" || state.Status == "failed" || state.AvailableAt.After(now) || state.Status == "processing" && state.LeaseExpiresAt != nil && state.LeaseExpiresAt.After(now) {
				continue
			}
			if message.Validate() != nil || state.Attempts >= cms.MaximumNotificationAttempts {
				state.Status, state.Outcome = "failed", "failed"
				state.LeaseHash, state.LeaseExpiresAt = "", nil
				s.outboundDeliveryState[id] = state
				s.markDirtyLocked()
				continue
			}
			user := s.users[message.UserID]
			if user == nil || user.Status != identity.StatusActive || user.DeletedAt != nil || message.Channel == "email" && user.Email == "" || message.Channel == "sms" && user.Phone == "" {
				state.Status, state.Outcome = "published", "skipped"
				state.LeaseHash, state.LeaseExpiresAt = "", nil
				s.outboundDeliveryState[id] = state
				s.markDirtyLocked()
				continue
			}
			key := idgen.New("lease")
			expires := now.Add(30 * time.Second)
			state.Status, state.LeaseHash, state.LeaseExpiresAt = "processing", memoryNotificationLeaseHash(key), &expires
			state.Attempts++
			s.outboundDeliveryState[id] = state
			s.markDirtyLocked()
			lease = &cms.DeliveryLease{Notification: message, LeaseKey: key, Attempts: state.Attempts, Email: user.Email, Phone: user.Phone, RecipientActive: true}
			break
		}
		return nil
	})
	if err != nil || lease == nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	deliveryErr := s.notificationDeliverySender().Deliver(ctx, cms.NotificationDelivery{OutboundNotification: lease.Notification, Email: lease.Email, Phone: lease.Phone})
	cancel()
	settle, settleCancel := context.WithTimeout(context.WithoutCancel(s.ctx), 5*time.Second)
	defer settleCancel()
	err = s.runStateStep(settle, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		state := s.outboundDeliveryState[lease.Notification.ID]
		if state.Status != "processing" || state.LeaseHash != memoryNotificationLeaseHash(lease.LeaseKey) || state.LeaseExpiresAt == nil || !state.LeaseExpiresAt.After(time.Now().UTC()) {
			return nil
		}
		state.SettledLeaseHash = state.LeaseHash
		state.LeaseHash, state.LeaseExpiresAt = "", nil
		state.Status, state.Outcome = "published", "delivered"
		if deliveryErr != nil {
			state.Status, state.Outcome = "pending", ""
			state.AvailableAt = time.Now().UTC().Add(notificationRetryDelay(state.Attempts))
			if state.Attempts >= cms.MaximumNotificationAttempts {
				state.Status, state.Outcome = "failed", "failed"
			}
		}
		s.outboundDeliveryState[lease.Notification.ID] = state
		s.markDirtyLocked()
		return nil
	})
	if err != nil {
		s.logger.Warn("notification delivery acknowledgement unconfirmed")
	}
}

func (s *Service) configuredNotificationSender() *cms.ConfiguredNotificationSender {
	return &cms.ConfiguredNotificationSender{SMSURL: s.cfg.SMSWebhookURL, SMSToken: s.cfg.SMSWebhookToken, WeChatURL: s.cfg.WeChatWebhookURL, WeChatToken: s.cfg.WeChatWebhookToken,
		SMTPAddress: s.cfg.SMTPAddr, SMTPUsername: s.cfg.SMTPUsername, SMTPPassword: s.cfg.SMTPPassword, SMTPFrom: s.cfg.SMTPFrom, PrivateHosts: s.cfg.NotificationPrivateHosts}
}

func (s *Service) postNotificationWebhook(endpoint, token string, payload map[string]any) error {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	return s.configuredNotificationSender().PostEvent(ctx, endpoint, token, "", "", payload)
}

func (s *Service) sendNotificationEmail(notification externalNotification) error {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	id := notification.ID
	if id == "" {
		id = idgen.New("mail")
	}
	return s.configuredNotificationSender().SendEmail(ctx, cms.NotificationDelivery{OutboundNotification: cms.OutboundNotification{ID: id, Title: notification.Title, Body: notification.Body}, Email: notification.Email})
}
