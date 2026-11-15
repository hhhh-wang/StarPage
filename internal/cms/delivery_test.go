package cms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureNotification() NotificationDelivery {
	return NotificationDelivery{OutboundNotification: OutboundNotification{
		ID: NotificationDeliveryID("fixture-broadcast", "fixture-user", "sms"), BroadcastID: "fixture-broadcast", UserID: "fixture-user", Channel: "sms",
		Title: "星页通知", Body: "隔离消息内容", RequestID: "original-fixture-request", CreatedAt: time.Now().UTC(),
	}, Email: "recipient@notification.invalid", Phone: "1" + strings.Repeat("0", 10)}
}

func TestNotificationWebhookKeepsOriginalTraceAndDeliveryIdentity(t *testing.T) {
	notification := fixtureNotification()
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(secret)
	var received atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error("隔离供应商没有收到有效 JSON")
		}
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Request-ID") != notification.RequestID || r.Header.Get("Idempotency-Key") != notification.ID || payload["idempotencyKey"] != notification.ID || payload["requestId"] != notification.RequestID || payload["body"] != notification.Body {
			t.Error("重试改变了原请求、正文或渠道去重标识")
		}
		received.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer fixture.Close()
	sender := &ConfiguredNotificationSender{SMSURL: fixture.URL, SMSToken: key, PrivateHosts: []string{"127.0.0.1"}}
	for i := 0; i < 2; i++ {
		if err := sender.Deliver(context.Background(), notification); err != nil {
			t.Fatal(err)
		}
	}
	if received.Load() != 2 {
		t.Fatal("隔离供应商没有收到两次协议验证请求")
	}
}

func TestNotificationWebhookRejectsPrivateAddressesRedirectsAndErrorBodies(t *testing.T) {
	notification := fixtureNotification()
	var reached atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached.Add(1) }))
	defer foreign.Close()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, foreign.URL, http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "private-response-sentinel")
	}))
	defer fixture.Close()
	blocked := &ConfiguredNotificationSender{SMSURL: fixture.URL}
	if err := blocked.Deliver(context.Background(), notification); err == nil {
		t.Fatal("默认配置访问了本机上游")
	}
	sender := &ConfiguredNotificationSender{SMSURL: fixture.URL + "/redirect", PrivateHosts: []string{"127.0.0.1"}}
	if err := sender.Deliver(context.Background(), notification); err == nil || reached.Load() != 0 {
		t.Fatal("通知去重标识被发送到其他来源")
	}
	sender.SMSURL = fixture.URL
	if err := sender.Deliver(context.Background(), notification); err == nil || strings.Contains(err.Error(), "private-response-sentinel") || strings.Contains(err.Error(), fixture.URL) {
		t.Fatal("失败消息暴露了供应商正文或地址")
	}
	for _, value := range []string{fixture.URL + "?credential=fixture", "http://user@notification.invalid/hook"} {
		sender.SMSURL = value
		if err := sender.Deliver(context.Background(), notification); err == nil {
			t.Fatal("URL 凭据或查询参数被允许")
		}
	}
}

func TestNotificationWebhookCancellationAndInputIsolation(t *testing.T) {
	started := make(chan struct{})
	serverCanceled := make(chan struct{})
	release := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
			close(serverCanceled)
		case <-release:
		}
	}))
	defer fixture.Close()
	defer close(release)
	sender := &ConfiguredNotificationSender{SMSURL: fixture.URL, PrivateHosts: []string{"127.0.0.1"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- sender.Deliver(ctx, fixtureNotification()) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("通知请求没有到达隔离供应商")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("通知没有响应取消", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("外部等待阻止通知 Worker 停止")
	}
	select {
	case <-serverCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("取消请求没有关闭供应商连接")
	}
	finished := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer finished.Close()
	payload := map[string]any{"event": "fixture-event"}
	if err := sender.PostEvent(context.Background(), finished.URL, "", "request", "delivery", payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 1 {
		t.Fatal("供应商适配器修改了调用方请求")
	}
}

func TestNotificationEmailSafeHeadersStableIdentityAndSocketCancellation(t *testing.T) {
	notification := fixtureNotification()
	notification.Channel = "email"
	notification.ID = NotificationDeliveryID(notification.BroadcastID, notification.UserID, notification.Channel)
	notification.Title = "星页通知\r\n独立标题"
	notification.Body = "第一行\n第二行"
	sender := &ConfiguredNotificationSender{SMTPFrom: "sender@notification.invalid", PrivateHosts: []string{"127.0.0.1"}}
	message, from, to, err := sender.emailMessage(notification)
	if err != nil || from != "sender@notification.invalid" || to != notification.Email {
		t.Fatal("邮件信封资料错误", err)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(string(message)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != "星页通知  独立标题" || parsed.Header.Get("Message-ID") != "<"+notification.ID+"@starpage.invalid>" {
		t.Fatal("中文标题或稳定邮件标识错误", err)
	}
	notification.Email = "recipient@notification.invalid\r\nBcc: other@notification.invalid"
	if _, _, _, err := sender.emailMessage(notification); err == nil {
		t.Fatal("收件人可注入邮件头")
	}
	notification.Email = "recipient@notification.invalid"
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{})
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		close(accepted)
		_, _ = io.Copy(io.Discard, connection)
	}()
	sender.SMTPAddress = listener.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- sender.SendEmail(ctx, notification) }()
	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP 没有连接隔离端口")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("SMTP 读取没有响应取消", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP 握手无限等待")
	}
	select {
	case <-serverDone:
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP 取消没有关闭底层连接")
	}
}
