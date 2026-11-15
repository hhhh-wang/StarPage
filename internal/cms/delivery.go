package cms

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type NotificationDelivery struct {
	OutboundNotification
	Email string
	Phone string
}

type NotificationSender interface {
	Deliver(context.Context, NotificationDelivery) error
}

type ConfiguredNotificationSender struct {
	SMSURL       string
	SMSToken     string
	WeChatURL    string
	WeChatToken  string
	SMTPAddress  string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	PrivateHosts []string
}

func (s *ConfiguredNotificationSender) Deliver(ctx context.Context, notification NotificationDelivery) error {
	if err := notification.OutboundNotification.Validate(); err != nil {
		return err
	}
	switch notification.Channel {
	case "sms":
		return s.postWebhook(ctx, s.SMSURL, s.SMSToken, notification, map[string]any{
			"event": "starpage.notification.sms", "phone": notification.Phone,
		})
	case "wechat":
		return s.postWebhook(ctx, s.WeChatURL, s.WeChatToken, notification, map[string]any{
			"event": "starpage.notification.wechat", "userId": notification.UserID, "link": notification.Link,
		})
	case "email":
		return s.SendEmail(ctx, notification)
	default:
		return errors.New("notification channel is unsupported")
	}
}

func (s *ConfiguredNotificationSender) postWebhook(ctx context.Context, endpoint, token string, notification NotificationDelivery, payload map[string]any) error {
	target, err := url.Parse(endpoint)
	if err != nil || (upstream.Policy{PrivateHosts: s.PrivateHosts}).CheckURL(target) != nil {
		return errors.New("notification webhook address is unavailable")
	}
	requestID := notification.RequestID
	if requestID == "" {
		requestID = notification.ID
	}
	payload["title"], payload["body"] = notification.Title, notification.Body
	return s.PostEvent(ctx, endpoint, token, requestID, notification.ID, payload)
}

func (s *ConfiguredNotificationSender) PostEvent(ctx context.Context, endpoint, token, requestID, idempotencyKey string, payload map[string]any) error {
	target, err := url.Parse(endpoint)
	if err != nil || (upstream.Policy{PrivateHosts: s.PrivateHosts}).CheckURL(target) != nil || len(requestID) > 128 || len(idempotencyKey) > 128 || strings.ContainsAny(requestID+idempotencyKey, "\r\n") {
		return errors.New("notification webhook address or request identity is unavailable")
	}
	copy := make(map[string]any, len(payload)+2)
	for key, value := range payload {
		copy[key] = value
	}
	payload = copy
	if requestID != "" {
		payload["requestId"] = requestID
	}
	if idempotencyKey != "" {
		payload["idempotencyKey"] = idempotencyKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("notification webhook request could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("notification webhook request is invalid")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", requestID)
	request.Header.Set("Idempotency-Key", idempotencyKey)
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	client := upstream.NewClient(s.PrivateHosts, 10*time.Second)
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("notification webhook request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("notification webhook returned HTTP %d", response.StatusCode)
	}
	return nil
}

func safeMailbox(value string) (*mail.Address, error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, errors.New("notification email address is invalid")
	}
	address, err := mail.ParseAddress(strings.TrimSpace(value))
	if err != nil {
		return nil, errors.New("notification email address is invalid")
	}
	return address, nil
}

func (s *ConfiguredNotificationSender) emailMessage(notification NotificationDelivery) ([]byte, string, string, error) {
	from := s.SMTPFrom
	if strings.TrimSpace(from) == "" {
		from = s.SMTPUsername
	}
	sender, err := safeMailbox(from)
	if err != nil {
		return nil, "", "", err
	}
	recipient, err := safeMailbox(notification.Email)
	if err != nil {
		return nil, "", "", err
	}
	subject := mime.BEncoding.Encode("UTF-8", strings.NewReplacer("\r", " ", "\n", " ").Replace(notification.Title))
	body := strings.ReplaceAll(strings.ReplaceAll(notification.Body, "\r\n", "\n"), "\n", "\r\n")
	message := []byte("From: " + sender.String() + "\r\nTo: " + recipient.String() + "\r\nSubject: " + subject +
		"\r\nMessage-ID: <" + notification.ID + "@starpage.invalid>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + body + "\r\n")
	return message, sender.Address, recipient.Address, nil
}

func (s *ConfiguredNotificationSender) SendEmail(ctx context.Context, notification NotificationDelivery) error {
	if notification.ID == "" || len(notification.ID) > 128 || strings.ContainsAny(notification.ID, "\r\n<>") {
		return errors.New("notification email identity is invalid")
	}
	message, from, to, err := s.emailMessage(notification)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(s.SMTPAddress))
	if err != nil || host == "" || port == "" {
		return errors.New("notification email channel is not configured")
	}
	connection, err := (upstream.Policy{PrivateHosts: s.PrivateHosts}).DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return errors.New("notification email connection failed")
	}
	defer connection.Close()
	deadline := time.Now().Add(10 * time.Second)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return errors.New("notification email timeout could not be configured")
	}
	rawConnection := connection
	stop := context.AfterFunc(ctx, func() { _ = rawConnection.Close() })
	defer stop()
	secure := port == "465"
	if secure {
		encrypted := tls.Client(connection, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err := encrypted.HandshakeContext(ctx); err != nil {
			return errors.New("notification email TLS handshake failed")
		}
		connection = encrypted
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("notification email server is unavailable")
	}
	defer client.Close()
	if !secure {
		if available, _ := client.Extension("STARTTLS"); !available {
			return errors.New("notification email server requires TLS support")
		}
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return errors.New("notification email TLS handshake failed")
		}
	}
	if s.SMTPUsername != "" {
		if err := client.Auth(smtp.PlainAuth("", s.SMTPUsername, s.SMTPPassword, host)); err != nil {
			return errors.New("notification email authentication failed")
		}
	}
	if err := client.Mail(from); err != nil {
		return errors.New("notification email sender was rejected")
	}
	if err := client.Rcpt(to); err != nil {
		return errors.New("notification email recipient was rejected")
	}
	writer, err := client.Data()
	if err != nil {
		return errors.New("notification email transfer failed")
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return errors.New("notification email transfer failed")
	}
	if err := writer.Close(); err != nil {
		return errors.New("notification email acknowledgement failed")
	}
	// DATA 的成功响应即为已接收；QUIT 断线不能触发重发已确认的消息。
	_ = client.Quit()
	return nil
}
