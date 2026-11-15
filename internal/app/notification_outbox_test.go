package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

type fixtureNotificationSender struct {
	mu       sync.Mutex
	messages []cms.NotificationDelivery
	err      error
	entered  chan struct{}
	release  chan struct{}
}

func (s *fixtureNotificationSender) Deliver(ctx context.Context, message cms.NotificationDelivery) error {
	s.mu.Lock()
	s.messages = append(s.messages, message)
	err, entered, release := s.err, s.entered, s.release
	s.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func (s *fixtureNotificationSender) snapshot() []cms.NotificationDelivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]cms.NotificationDelivery(nil), s.messages...)
}

func notificationMemoryFixture(t *testing.T) (*Service, cms.OutboundNotification, *fixtureNotificationSender) {
	t.Helper()
	s := newService(config.Config{UploadDir: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(s.Close)
	s.users["recipient"] = &identity.User{ID: "recipient", Status: identity.StatusActive, Role: identity.RoleUser, Email: "recipient@notification.invalid"}
	message := cms.OutboundNotification{ID: cms.NotificationDeliveryID("broadcast", "recipient", "email"), BroadcastID: "broadcast", UserID: "recipient", Channel: "email", Title: "原通知", Body: "原通知内容", RequestID: "original-request", CreatedAt: time.Now().UTC()}
	s.outboundNotifications[message.ID] = message
	s.broadcasts = []*NotificationBroadcast{{ID: "broadcast", Title: message.Title, Body: message.Body, ExternalQueued: 1}}
	sender := &fixtureNotificationSender{}
	s.notificationSender = sender
	return s, message, sender
}

func TestNotificationMemoryCommitBeforeSendAndRestartWithoutResending(t *testing.T) {
	s, message, sender := notificationMemoryFixture(t)
	fail := true
	var saved persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, payload []byte) error {
		if fail {
			return errors.New("isolated snapshot unavailable")
		}
		return json.Unmarshal(payload, &saved)
	}}
	s.deliverMemoryNotification()
	if len(sender.messages) != 0 {
		t.Fatal("认领提交失败后仍发送了通知")
	}
	fail = false
	state := s.outboundDeliveryState[message.ID]
	expired := time.Now().Add(-time.Second)
	state.LeaseExpiresAt = &expired
	s.outboundDeliveryState[message.ID] = state
	s.deliverMemoryNotification()
	if len(sender.messages) != 1 || saved.OutboundDeliveryState[message.ID].Outcome != "delivered" {
		t.Fatal("通知未在提交之后发送和保存终态")
	}
	restored, _, restoredSender := notificationMemoryFixture(t)
	if err := restored.applyPersistedStateMode(saved, false); err != nil {
		t.Fatal(err)
	}
	restored.deliverMemoryNotification()
	if len(restoredSender.messages) != 0 {
		t.Fatal("重启重复发送了已经确认的通知")
	}
	if summaries := restored.AdminBroadcasts(); len(summaries) != 1 || summaries[0].Delivery == nil || summaries[0].Delivery.Delivered != 1 {
		t.Fatal("内存开发模式丢失了真实投递结果")
	}
}

func TestNotificationMemoryWaitReleasesMutationGateAndCurrentRecipientIsUsed(t *testing.T) {
	s, message, sender := notificationMemoryFixture(t)
	s.users[message.UserID].Email = "current-recipient@notification.invalid"
	sender.entered = make(chan struct{}, 1)
	sender.release = make(chan struct{})
	done := make(chan struct{})
	s.background.Add(1)
	go func() { defer s.background.Done(); s.deliverMemoryNotification(); close(done) }()
	select {
	case <-sender.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("通知没有进入隔离外部等待")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		s.settings.SiteName = "等待期间可以保存"
		s.markDirtyLocked()
		s.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal("外部等待持有了共享提交入口", err)
	}
	close(sender.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("通知无法结束隔离等待")
	}
	if sender.messages[0].Email != "current-recipient@notification.invalid" || sender.messages[0].RequestID != message.RequestID || sender.messages[0].ID != message.ID {
		t.Fatal("投递使用旧收件资料或改写了原请求")
	}
}

func TestNotificationMemoryBoundedRetryAndDisabledRecipientSkip(t *testing.T) {
	s, message, sender := notificationMemoryFixture(t)
	sender.err = errors.New("isolated sender unavailable")
	for i := 0; i < cms.MaximumNotificationAttempts; i++ {
		state := s.outboundDeliveryState[message.ID]
		state.AvailableAt = time.Now().Add(-time.Second)
		s.outboundDeliveryState[message.ID] = state
		s.deliverMemoryNotification()
	}
	s.deliverMemoryNotification()
	if len(sender.messages) != cms.MaximumNotificationAttempts || s.outboundDeliveryState[message.ID].Status != "failed" {
		t.Fatal("内存开发模式没有有限重试或失败终态")
	}
	skip, skippedMessage, skippedSender := notificationMemoryFixture(t)
	skip.users[skippedMessage.UserID].Status = identity.StatusDisabled
	skip.deliverMemoryNotification()
	if len(skippedSender.messages) != 0 || skip.outboundDeliveryState[skippedMessage.ID].Outcome != "skipped" {
		t.Fatal("停用收件人仍被投递或伪记为送达")
	}
}

func TestPostgresNotificationOutboxRollbackCrossInstanceAndReplay(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	sender := &fixtureNotificationSender{}
	s.mu.Lock()
	s.notificationSender = sender
	s.cfg.WeChatWebhookURL = "https://notification.invalid/webhook"
	s.mu.Unlock()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	actor.RequestID = "original-http-request"
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_notification_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated delivery transaction failure'; END $$;
		CREATE TRIGGER fail_notification_insert BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION fail_notification_insert()`); err != nil {
		t.Fatal(err)
	}
	input := NotificationBroadcastInput{Title: "原通知", Body: "原消息正文", Audience: "selected", UserIDs: []string{session.User.ID}, Channels: []string{"wechat"}, RequestKey: "original-broadcast-key"}
	if err := s.runStateStep(ctx, func() error { _, err := s.BroadcastNotification(actor, input); return err }); err == nil {
		t.Fatal("通知入队失败没有回滚")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM notification_broadcasts WHERE request_key=$1`, input.RequestKey).Scan(&count); err != nil || count != 0 {
		t.Fatal("入队失败仍提交了发送记录", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM user_notifications WHERE user_id=$1 AND title=$2`, session.User.ID, input.Title).Scan(&count); err != nil || count != 0 {
		t.Fatal("入队失败仍写入站内通知", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_notification_insert ON outbox_events`); err != nil {
		t.Fatal(err)
	}
	var broadcast *NotificationBroadcast
	if err := s.runStateStep(ctx, func() error { var err error; broadcast, err = s.BroadcastNotification(actor, input); return err }); err != nil {
		t.Fatal(err)
	}
	replica := newService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	replica.notificationSender = sender
	if err := replica.bootstrap(ctx, true); err != nil {
		replica.cancel()
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	replica.deliverOutboxNotification(replica.outboxStore)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := connection.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE topic='notification.delivery' AND aggregate_id=$1 AND delivery_outcome='delivered'`, broadcast.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	messages := sender.snapshot()
	if count != 1 || len(messages) != 1 || messages[0].RequestID != actor.RequestID || messages[0].BroadcastID != broadcast.ID {
		t.Fatal("另一实例没有恢复原投递及请求 ID")
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.BroadcastNotification(actor, input); return err }); err != nil {
		t.Fatal(err)
	}
	replica.deliverOutboxNotification(replica.outboxStore)
	if len(sender.snapshot()) != 1 {
		t.Fatal("原请求重放重复发送通知")
	}
	items, err := replica.NotificationsContext(ctx, session.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	notifications := 0
	for _, item := range items {
		if item.Title == input.Title {
			notifications++
		}
	}
	if notifications != 1 {
		t.Fatal("通知重放重复写入站内消息")
	}
	summaries, err := s.AdminBroadcastsContext(ctx, actor)
	if err != nil || len(summaries) != 1 || summaries[0].Delivery == nil || summaries[0].Delivery.Delivered != 1 {
		t.Fatal("真实投递结果未跨实例读取", err)
	}
}
