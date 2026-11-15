package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

func operationsFixtureBody(t *testing.T) (map[string]any, cms.OutboundNotification) {
	t.Helper()
	body, _ := identityFixtureBody(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	body["settings"] = &admin.SiteSettings{SiteName: "原站点配置", AgreementVersion: "fixture-version", UpdatedAt: now, UpdatedBy: "原配置操作者", PaymentMethods: []string{"wechat"}, ShareChannels: []string{"link"}}
	body["featureFlags"] = map[string]*admin.FeatureFlag{"feature": {Key: "feature", Name: "保留零比例", Scope: "global", Enabled: true, Rollout: 0, UpdatedAt: now, UpdatedBy: "原灰度操作者"}}
	body["audits"] = []*admin.AuditLog{
		{ID: "audit-a", ActorID: "org-admin", ActorType: "organization", ActorName: "机构原操作者", OrganizationID: "org-a", Action: "org.settings.update", ResourceType: "organization", ResourceID: "org-a", Before: map[string]any{"enabled": false}, After: map[string]any{"enabled": true}, IP: "fixture-ip", RequestID: "original-request", CreatedAt: now},
		{ID: "audit-old", ActorID: "org-admin", ActorType: "organization", Action: "org.member.create", ResourceType: "member", ResourceID: "teacher-member", CreatedAt: now},
		{ID: "audit-b", ActorID: "foreign", ActorType: "organization", OrganizationID: "org-b", Action: "org.settings.update", ResourceType: "organization", ResourceID: "org-b", CreatedAt: now},
	}
	body["userEvents"] = []*admin.UserEvent{{ID: "event-a", UserID: "owner", Kind: "login", Source: "fixture", OccurredAt: now}}
	body["notifications"] = map[string]*identity.Notification{
		"notification-a": {ID: "notification-a", UserID: "owner", Kind: "system", Title: "原通知标题", Body: "原通知内容", CreatedAt: now},
		"notification-b": {ID: "notification-b", UserID: "foreign", Kind: "system", Title: "其他用户通知", Body: "其他用户内容", CreatedAt: now},
	}
	body["notificationTemplates"] = map[string]*cms.NotificationTemplate{"template": {ID: "template", Name: "原模板", Title: "原标题", Body: "原正文", Kind: "system", CreatedAdminID: "admin", RequestKey: "template-request", RequestHash: strings.Repeat("a", 64), CreatedAt: now, UpdatedAt: now}}
	body["broadcasts"] = []*cms.NotificationBroadcast{{ID: "broadcast", Title: "原消息", Body: "原消息正文", Audience: "selected", Status: "sent", Kind: "system", Channels: []string{"email"}, UserIDs: []string{"owner"}, CreatedAdminID: "admin", RequestKey: "broadcast-request", RequestHash: strings.Repeat("b", 64), RequestID: "original-broadcast-request", Recipients: 1, ExternalQueued: 1, CreatedAt: now, UpdatedAt: now, SentAt: &now}}
	body["exportJobs"] = map[string]*admin.ExportJob{"export": {ID: "export", Table: "users", Status: "queued", RequestKey: "export-request", CreatedAdminID: "admin", CreatedBy: "原导出操作者", CreatedAt: now}}
	operation := &orgadmin.StoredOperation{Operation: orgadmin.Operation{OrganizationID: "org-a", ActorID: "org-admin", RequestKey: "member-request", Kind: "member.create", ResourceID: "teacher-member", UserID: "teacher", Status: "succeeded", CreatedAt: now}, Digest: strings.Repeat("c", 64)}
	body["orgOperations"] = map[string]*orgadmin.StoredOperation{"org-a:org-admin:member-request": operation}
	notification := cms.OutboundNotification{ID: cms.NotificationDeliveryID("broadcast", "owner", "email"), BroadcastID: "broadcast", UserID: "owner", Channel: "email", Title: "原消息", Body: "原消息正文", RequestID: "original-broadcast-request", CreatedAt: now}
	body["outboundNotifications"] = map[string]cms.OutboundNotification{notification.ID: notification}
	return body, notification
}

func openOperationsFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any, cms.OutboundNotification) {
	t.Helper()
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	first, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	if _, _, err := first.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body, notification := operationsFixtureBody(t)
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	second, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	if _, _, err := second.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return first, second, connection, body, notification
}

func TestOperationsRepositoryRoundTripScopeAndHistory(t *testing.T) {
	first, second, connection, body, notification := openOperationsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "super_admin"}
	settings, err := second.LoadSettings(ctx)
	if err != nil || settings.SiteName != "原站点配置" || settings.UpdatedBy != "原配置操作者" {
		t.Fatal("配置未完整保留", err)
	}
	flags, err := second.LoadFeatureFlags(ctx, actor)
	if err != nil || len(flags) != 1 || flags[0].Rollout != 0 || flags[0].UpdatedBy != "原灰度操作者" {
		t.Fatal("灰度字段或原操作者未保留", err)
	}
	audits, err := second.LoadAuditLogs(ctx, actor, "org.settings")
	if err != nil || len(audits) != 2 {
		t.Fatal("审计前缀筛选失败", err)
	}
	for _, value := range audits {
		if value.ID == "audit-a" && (value.IP != "fixture-ip" || value.RequestID != "original-request" || value.Before["enabled"] != false) {
			t.Fatal("原审计字段丢失")
		}
	}
	inside := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", Role: "owner"}
	orgAudits, err := second.LoadOrgAuditLogs(ctx, inside)
	if err != nil || len(orgAudits) != 2 {
		t.Fatal("机构审计没有保留可追溯历史", err)
	}
	for _, value := range orgAudits {
		if value.ID == "audit-b" {
			t.Fatal("机构审计越过租户边界")
		}
	}
	items, err := second.LoadNotifications(ctx, "owner")
	if err != nil || len(items) != 1 || items[0].ID != "notification-a" || items[0].Read {
		t.Fatal("用户通知归属或读取状态错误", err)
	}
	operation, err := second.LoadOperation(ctx, inside, "member-request")
	if err != nil || operation.ResourceID != "teacher-member" {
		t.Fatal("机构原请求未从仓储读取", err)
	}
	if _, err := second.LoadOperation(ctx, identity.Actor{UserID: "teacher", OrganizationID: "org-a", Role: "owner"}, "member-request"); err == nil {
		t.Fatal("教师通过伪造角色读取其他操作者的请求")
	}
	templates, err := second.LoadNotificationTemplates(ctx, actor)
	if err != nil || len(templates) != 1 || templates[0].Body != "原正文" {
		t.Fatal("原模板未完整往返", err)
	}
	broadcasts, err := second.LoadNotificationBroadcasts(ctx, actor)
	if err != nil || len(broadcasts) != 1 || broadcasts[0].Delivery == nil || broadcasts[0].Delivery.Pending != 1 || broadcasts[0].RequestID != notification.RequestID {
		t.Fatal("队列统计或原请求 ID 丢失", err)
	}
	if _, err := second.LoadExportJob(ctx, actor, "export"); err == nil {
		t.Fatal("当前 SQL 中没有导出权限的操作者通过伪造角色访问导出")
	}
	body["notifications"].(map[string]*identity.Notification)["notification-a"].Read = true
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	items, err = second.LoadNotifications(ctx, "owner")
	if err != nil || !items[0].Read {
		t.Fatal("已读状态未跨连接生效", err)
	}
	for _, statement := range []string{`UPDATE audit_logs SET summary='changed' WHERE id='audit-a'`, `DELETE FROM user_activity_events WHERE id='event-a'`, `UPDATE org_operation_requests SET points=2 WHERE request_key='member-request'`, `UPDATE outbox_events SET payload='{}'::jsonb WHERE id=$1`} {
		args := []any{}
		if strings.Contains(statement, "$1") {
			args = append(args, notification.ID)
		}
		if _, err := connection.Exec(ctx, statement, args...); err == nil {
			t.Fatal("已提交历史或外部投递请求可以改写")
		}
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET status='disabled' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	if _, err := second.LoadNotificationTemplates(ctx, actor); err == nil {
		t.Fatal("仓储未检查当前停用状态")
	}
}

func TestOperationsProjectionOutboxRollbackReplayAndInitialConflict(t *testing.T) {
	first, second, connection, body, notification := openOperationsFixture(t)
	ctx := context.Background()
	lease, err := second.ClaimNotification(ctx, time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	if err := second.CompleteNotification(ctx, lease.Notification.ID, lease.LeaseKey); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("已交付消息在快照重放时被改写", err)
	}
	if lease, err := first.ClaimNotification(ctx, time.Minute); err != nil || lease != nil {
		t.Fatal("快照重放重排了已交付消息", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_outbox_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated outbox failure'; END $$;
		CREATE TRIGGER fail_outbox_insert BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION fail_outbox_insert()`); err != nil {
		t.Fatal(err)
	}
	next := notification
	next.BroadcastID = "second-broadcast"
	next.ID = cms.NotificationDeliveryID(next.BroadcastID, next.UserID, next.Channel)
	body["outboundNotifications"].(map[string]cms.OutboundNotification)[next.ID] = next
	nextBroadcast := *body["broadcasts"].([]*cms.NotificationBroadcast)[0]
	nextBroadcast.ID, nextBroadcast.RequestKey = next.BroadcastID, "second-broadcast-request"
	body["broadcasts"] = append(body["broadcasts"].([]*cms.NotificationBroadcast), &nextBroadcast)
	body["settings"].(*admin.SiteSettings).SiteName = "未提交站点配置"
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err == nil {
		t.Fatal("Outbox 入队故障未回滚业务事务")
	}
	settings, err := second.LoadSettings(ctx)
	if err != nil || settings.SiteName != "原站点配置" {
		t.Fatal("投递入队失败仍推进了站点配置", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM outbox_events`).Scan(&count); err != nil || count != 1 {
		t.Fatal("回滚仍保留了新投递", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_outbox_insert ON outbox_events`); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE site_settings SET payload=jsonb_set(payload,'{siteName}','"已有 SQL 配置"') WHERE id='site'; UPDATE application_state SET operations_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, payload, err := first.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.InitializeEditorProjection(ctx, version, payload); err == nil {
		t.Fatal("初次回填覆盖了冲突的既有运营配置")
	}
	settings, err = second.LoadSettings(ctx)
	if err != nil || settings.SiteName != "已有 SQL 配置" {
		t.Fatal("冲突回填修改了原 SQL 数据", err)
	}
}

func TestOutboxConcurrentLeaseFenceRetryAndMalformedRecord(t *testing.T) {
	first, second, connection, _, notification := openOperationsFixture(t)
	ctx := context.Background()
	leases := make(chan *cms.DeliveryLease, 2)
	errorsFound := make(chan error, 2)
	for _, store := range []*StateStore{first, second} {
		go func(store *StateStore) {
			lease, err := store.ClaimNotification(ctx, time.Minute)
			leases <- lease
			errorsFound <- err
		}(store)
	}
	var claimed *cms.DeliveryLease
	for i := 0; i < 2; i++ {
		if err := <-errorsFound; err != nil {
			t.Fatal(err)
		}
		if lease := <-leases; lease != nil {
			if claimed != nil {
				t.Fatal("双连接同时认领了一条消息")
			}
			claimed = lease
		}
	}
	if claimed == nil || claimed.Attempts != 1 || !claimed.RecipientActive || claimed.Email != "owner@identity.invalid" {
		t.Fatal("首次认领未读取当前收件资料")
	}
	if _, err := connection.Exec(ctx, `UPDATE outbox_events SET lease_expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, notification.ID); err != nil {
		t.Fatal(err)
	}
	replacement, err := second.ClaimNotification(ctx, time.Minute)
	if err != nil || replacement == nil || replacement.Attempts != 2 || replacement.LeaseKey == claimed.LeaseKey {
		t.Fatal("过期投递没有恢复为新认领", err)
	}
	if err := first.CompleteNotification(ctx, notification.ID, claimed.LeaseKey); !errors.Is(err, ErrOutboxLeaseLost) {
		t.Fatal("旧 Worker 确认了新一轮投递", err)
	}
	if err := second.RetryNotification(ctx, notification.ID, replacement.LeaseKey, "隔离供应商失败", 0); err != nil {
		t.Fatal(err)
	}
	if err := second.RetryNotification(ctx, notification.ID, replacement.LeaseKey, "隔离供应商失败", 0); err != nil {
		t.Fatal("重排响应重放未核对原租约回执", err)
	}
	for attempt := 3; attempt <= cms.MaximumNotificationAttempts; attempt++ {
		lease, err := first.ClaimNotification(ctx, time.Minute)
		if err != nil || lease == nil || lease.Attempts != attempt {
			t.Fatal("投递尝试次数错误", err)
		}
		if err := first.RetryNotification(ctx, notification.ID, lease.LeaseKey, "隔离供应商失败", 0); err != nil {
			t.Fatal(err)
		}
	}
	if lease, err := second.ClaimNotification(ctx, time.Minute); err != nil || lease != nil {
		t.Fatal("耗尽重试后仍自动投递", err)
	}
	var status, outcome string
	if err := connection.QueryRow(ctx, `SELECT status,delivery_outcome FROM outbox_events WHERE id=$1`, notification.ID).Scan(&status, &outcome); err != nil || status != "failed" || outcome != "failed" {
		t.Fatal("失败终态没有持久化", err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO outbox_events(id,topic,aggregate_type,aggregate_id,payload,status) VALUES('malformed','notification.delivery','notification.broadcast','invalid','{}','pending')`); err != nil {
		t.Fatal(err)
	}
	if lease, err := first.ClaimNotification(ctx, time.Minute); err != nil || lease != nil {
		t.Fatal("损坏载荷没有安全终止", err)
	}
	if err := connection.QueryRow(ctx, `SELECT status FROM outbox_events WHERE id='malformed'`).Scan(&status); err != nil || status != "failed" {
		t.Fatal("损坏载荷永久阻塞队列", err)
	}
}

func TestOutboxAcknowledgementRollbackAndTerminalReplay(t *testing.T) {
	first, second, connection, _, notification := openOperationsFixture(t)
	ctx := context.Background()
	lease, err := first.ClaimNotification(ctx, time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_outbox_ack() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated acknowledgement failure'; END $$;
		CREATE TRIGGER fail_outbox_ack BEFORE UPDATE ON outbox_events FOR EACH ROW WHEN (NEW.status='published') EXECUTE FUNCTION fail_outbox_ack()`); err != nil {
		t.Fatal(err)
	}
	if err := first.CompleteNotification(ctx, notification.ID, lease.LeaseKey); err == nil {
		t.Fatal("确认故障仍返回成功")
	}
	if lease, err := second.ClaimNotification(ctx, time.Minute); err != nil || lease != nil {
		t.Fatal("确认回滚重置了仍有效的租约", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_outbox_ack ON outbox_events`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := first.CompleteNotification(ctx, notification.ID, lease.LeaseKey); err != nil {
			t.Fatal("原确认不能恢复或重放", err)
		}
	}
	if err := second.SkipNotification(ctx, notification.ID, lease.LeaseKey, "different outcome"); !errors.Is(err, ErrOutboxLeaseLost) {
		t.Fatal("同一租约可替换已交付终态", err)
	}
	broadcasts, err := second.LoadNotificationBroadcasts(ctx, identity.Actor{AdminID: "admin"})
	if err != nil || broadcasts[0].Delivery.Delivered != 1 || broadcasts[0].Delivery.Pending != 0 {
		t.Fatal("终态统计未读取已提交的真实结果", err)
	}
	encoded, err := json.Marshal(broadcasts)
	if err != nil || strings.Contains(string(encoded), lease.LeaseKey) || strings.Contains(string(encoded), "leaseHash") || strings.Contains(string(encoded), "owner@identity.invalid") {
		t.Fatal("通知历史暴露私有租约或收件资料")
	}
}

func TestOperationsRLSSeparatesPublicOwnerTenantAndReadOnlyPlatform(t *testing.T) {
	first, _, connection, _, notification := openOperationsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_operations"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("operations role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"feature_flags", "audit_logs", "user_activity_events", "user_notifications", "notification_templates", "notification_broadcasts", "admin_export_jobs", "org_operation_requests", "outbox_events"} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			t.Fatal("无上下文读取运营数据", table, err)
		}
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM site_settings`).Scan(&count); err != nil || count != 1 {
		t.Fatal("公开配置不可读", err)
	}
	if result, err := tx.Exec(ctx, `DELETE FROM site_settings`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("公开读取策略允许删除配置", err)
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, "owner", ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_notifications`).Scan(&count); err != nil || count != 1 {
		t.Fatal("用户通知没有按归属隔离", err)
	}
	if result, err := tx.Exec(ctx, `UPDATE user_notifications SET is_read=true`); err != nil || result.RowsAffected() != 0 {
		t.Fatal("只读仓储上下文可直接修改通知", err)
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalOrgAdmin, "org-admin", "org-a"); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&count); err != nil || count != 2 {
		t.Fatal("机构审计的租户范围错误", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM org_operation_requests`).Scan(&count); err != nil || count != 1 {
		t.Fatal("机构请求没有带租户上下文", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','operations',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"feature_flags", "notification_templates", "notification_broadcasts", "admin_export_jobs", "outbox_events"} {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil || count != 1 {
			t.Fatal("平台运营读取策略错误", table, err)
		}
		if result, err := tx.Exec(ctx, `DELETE FROM `+table); err != nil || result.RowsAffected() != 0 {
			t.Fatal("平台只读策略允许删除运营数据", table, err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if lease, err := first.ClaimNotification(ctx, time.Minute); err != nil || lease == nil || lease.Notification.ID != notification.ID {
		t.Fatal("只读 RLS 验证改变了投递队列", err)
	}
}
