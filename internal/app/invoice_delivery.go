package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

func (s *Service) invoiceChannelConfigured(channel string) bool {
	return channel == "express" && strings.TrimSpace(s.cfg.ExpressWebhookURL) != "" ||
		channel == "email" && strings.TrimSpace(s.cfg.SMTPAddr) != ""
}

func (s *Service) sendInvoiceNotice(parent context.Context, invoice billing.Invoice) error {
	if !s.invoiceChannelConfigured(invoice.DeliveryType) {
		return errors.New("invoice channel unavailable")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	id := admin.InvoiceDelivery + "." + invoice.ID
	sender := s.configuredNotificationSender()
	if invoice.DeliveryType == "email" {
		return sender.SendEmail(ctx, cms.NotificationDelivery{
			Email: invoice.Email,
			OutboundNotification: cms.OutboundNotification{
				ID: id, RequestID: id, Title: "星页发票交付",
				Body: "发票 " + invoice.Title + " 已开具。金额：" + formatCents(invoice.AmountCents) + "。",
			},
		})
	}
	return sender.PostEvent(ctx, s.cfg.ExpressWebhookURL, s.cfg.ExpressWebhookToken, id, id, map[string]any{
		"event": "starpage.invoice.express", "invoiceId": invoice.ID, "trackingNo": invoice.TrackingNo,
		"recipient": invoice.Title, "amountCents": invoice.AmountCents, "fileUrl": invoice.FileURL,
	})
}

func (s *Service) dispatchInvoice(queue admin.DispatchQueue, lease admin.DispatchLease) error {
	ctx, cancel := context.WithTimeout(s.ctx, 25*time.Second)
	defer cancel()
	release, err := s.BeginStateMutation(ctx)
	if err != nil {
		return err
	}
	s.mu.RLock()
	invoice := s.invoices[lease.TargetID]
	if invoice == nil || invoice.Status != "issued" || invoice.DeliveryNotice != "pending" || invoice.DeliveredAt == nil {
		s.mu.RUnlock()
		release()
		return errors.New("invoice registration unavailable")
	}
	snapshot := copyValue(*invoice)
	s.mu.RUnlock()
	release()
	if !lease.Recorded && lease.Attempts <= admin.MaxDispatchAttempts {
		if err := s.sendInvoiceNotice(ctx, snapshot); err != nil {
			if lease.Attempts < admin.MaxDispatchAttempts {
				return err
			}
		} else {
			if err := recordDispatch(ctx, queue, lease, ""); err != nil {
				return err
			}
			lease.Recorded = true
		}
	}
	notice, outcome := "failed", "failed"
	if lease.Recorded {
		notice, outcome = "sent", "delivered"
	}
	return s.runBackgroundStateStepContext(database.WithDispatchStep(ctx, lease, outcome), "invoice notification", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.invoices[lease.TargetID]
		if current == nil || current.DeliveryNotice != "pending" || current.Status != "issued" || current.TrackingNo != snapshot.TrackingNo || current.DeliveryType != snapshot.DeliveryType {
			return errors.New("invoice registration changed")
		}
		current.DeliveryNotice = notice
		s.markDirtyLocked()
		return nil
	})
}
