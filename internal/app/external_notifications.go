package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type externalNotification struct {
	Channel string
	UserID  string
	Email   string
	Phone   string
	Title   string
	Body    string
	Link    string
}

func (s *Service) externalNotificationLoop() {
	defer s.background.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case notification := <-s.externalNotifications:
			if err := s.deliverExternalNotification(notification); err != nil {
				s.logger.Warn("external notification delivery failed", "channel", notification.Channel, "user_id", notification.UserID, "error", err)
			}
		}
	}
}

func (s *Service) enqueueExternalNotificationLocked(notification externalNotification) bool {
	select {
	case s.externalNotifications <- notification:
		return true
	default:
		return false
	}
}

func (s *Service) deliverExternalNotification(notification externalNotification) error {
	switch notification.Channel {
	case "sms":
		return s.postNotificationWebhook(s.cfg.SMSWebhookURL, s.cfg.SMSWebhookToken, map[string]any{
			"event": "starpage.notification.sms", "requestId": idgen.New("out"),
			"phone": notification.Phone, "title": notification.Title, "body": notification.Body,
		})
	case "wechat":
		return s.postNotificationWebhook(s.cfg.WeChatWebhookURL, s.cfg.WeChatWebhookToken, map[string]any{
			"event": "starpage.notification.wechat", "requestId": idgen.New("out"),
			"userId": notification.UserID, "title": notification.Title, "body": notification.Body,
			"link": notification.Link,
		})
	case "email":
		return s.sendNotificationEmail(notification)
	default:
		return fmt.Errorf("unsupported external notification channel %q", notification.Channel)
	}
}

func (s *Service) postNotificationWebhook(endpoint, token string, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("notification webhook returned %d", response.StatusCode)
	}
	return nil
}

func (s *Service) sendNotificationEmail(notification externalNotification) error {
	address := strings.TrimSpace(s.cfg.SMTPAddr)
	from := firstNonEmpty(strings.TrimSpace(s.cfg.SMTPFrom), strings.TrimSpace(s.cfg.SMTPUsername))
	to := strings.TrimSpace(notification.Email)
	if address == "" || from == "" || to == "" {
		return fmt.Errorf("email channel is not configured")
	}
	subject := mime.BEncoding.Encode("UTF-8", strings.ReplaceAll(strings.ReplaceAll(notification.Title, "\r", " "), "\n", " "))
	body := strings.ReplaceAll(notification.Body, "\n", "\r\n")
	message := []byte(
		"From: " + from + "\r\n" +
			"To: " + to + "\r\n" +
			"Subject: " + subject + "\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"Content-Transfer-Encoding: 8bit\r\n\r\n" +
			body + "\r\n",
	)
	var auth smtp.Auth
	if strings.TrimSpace(s.cfg.SMTPUsername) != "" {
		auth = smtp.PlainAuth("", s.cfg.SMTPUsername, s.cfg.SMTPPassword, hostnameFromAddress(address))
	}
	return smtp.SendMail(address, auth, from, []string{to}, message)
}

func hostnameFromAddress(value string) string {
	host := strings.TrimSpace(value)
	if index := strings.LastIndex(host, ":"); index > 0 {
		host = host[:index]
	}
	return strings.Trim(host, "[]")
}
