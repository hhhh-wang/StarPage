package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ admin.OperationsRepository = (*StateStore)(nil)
var _ cms.NotificationRepository = (*StateStore)(nil)
var _ orgadmin.OperationRepository = (*StateStore)(nil)

func (s *StateStore) LoadSettings(ctx context.Context) (*admin.SiteSettings, error) {
	var result admin.SiteSettings
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var payload []byte
		if err := tx.QueryRow(ctx, `SELECT payload FROM site_settings WHERE id='site' AND schema_version=1`).Scan(&payload); err != nil {
			return err
		}
		return json.Unmarshal(payload, &result)
	})
	return &result, err
}

func (s *StateStore) LoadFeatureFlags(ctx context.Context, actor identity.Actor) ([]admin.FeatureFlag, error) {
	var result []admin.FeatureFlag
	err := s.readPlatform(ctx, actor, "operations", "audit.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[admin.FeatureFlag](ctx, tx, `SELECT to_jsonb(source) FROM feature_flags source ORDER BY key`, map[string]string{"updated_by": "", "updated_by_label": "updatedBy"})
		return err
	})
	return result, err
}

var auditRowRenames = map[string]string{"before_value": "before", "after_value": "after", "ip_text": "", "ip": ""}

func loadAuditRows(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]admin.AuditLog, error) {
	return queryDomainRows[admin.AuditLog](ctx, tx, `SELECT to_jsonb(source)||jsonb_build_object('IP',COALESCE(NULLIF(ip_text,''),host(ip),'')) FROM audit_logs source WHERE `+where+` ORDER BY created_at DESC,id DESC LIMIT 300`, auditRowRenames, args...)
}

func (s *StateStore) LoadAuditLogs(ctx context.Context, actor identity.Actor, prefix string) ([]admin.AuditLog, error) {
	var result []admin.AuditLog
	err := s.readPlatform(ctx, actor, "operations", "audit.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = loadAuditRows(ctx, tx, `($1='' OR starts_with(action,$1))`, prefix)
		return err
	})
	return result, err
}

func (s *StateStore) LoadOrgAuditLogs(ctx context.Context, actor identity.Actor) ([]admin.AuditLog, error) {
	var result []admin.AuditLog
	err := s.readSchool(ctx, actor, "audit.read", func(tx pgx.Tx, _ identity.Organization, _ identity.OrgAdmin, _ *identity.OrgMember) error {
		var err error
		result, err = loadAuditRows(ctx, tx, `starts_with(action,'org.') AND (organization_id=$1 OR organization_id IS NULL AND
			(EXISTS(SELECT 1 FROM org_admins a WHERE a.id=source.actor_id AND a.organization_id=$1) OR
			 EXISTS(SELECT 1 FROM org_members m WHERE m.user_id=source.actor_id AND m.organization_id=$1)))`, actor.OrganizationID)
		return err
	})
	return result, err
}

var exportJobRenames = map[string]string{"export_table": "table", "size_bytes": "size", "error_message": "error"}

func (s *StateStore) LoadExportJobs(ctx context.Context, actor identity.Actor, status string) ([]admin.ExportJob, error) {
	var result []admin.ExportJob
	err := s.readPlatform(ctx, actor, "operations", "data.export", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[admin.ExportJob](ctx, tx, `SELECT to_jsonb(source) FROM admin_export_jobs source WHERE ($1='' OR $1='all' OR status=$1) ORDER BY created_at DESC,id DESC`, exportJobRenames, status)
		return err
	})
	return result, err
}

func (s *StateStore) LoadExportJob(ctx context.Context, actor identity.Actor, id string) (*admin.ExportJob, error) {
	var result admin.ExportJob
	err := s.readPlatform(ctx, actor, "operations", "data.export", func(tx pgx.Tx, _ identity.Admin) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM admin_export_jobs source WHERE id=$1`, id).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[admin.ExportJob](body, exportJobRenames)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("导出任务不存在")
	}
	return &result, err
}

func (s *StateStore) LoadNotifications(ctx context.Context, userID string) ([]identity.Notification, error) {
	var result []identity.Notification
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, userID, ""); err != nil {
			return err
		}
		user, _, _, err := readIdentityUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		if user.Status != identity.StatusActive || user.DeletedAt != nil {
			return apperr.Unauthorized("用户不可用")
		}
		result, err = queryDomainRows[identity.Notification](ctx, tx, `SELECT to_jsonb(source) FROM user_notifications source WHERE user_id=$1 ORDER BY created_at DESC,id DESC`, map[string]string{"is_read": "read", "read_at": ""}, userID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Unauthorized("用户不可用")
	}
	return result, err
}

func (s *StateStore) LoadNotificationTemplates(ctx context.Context, actor identity.Actor) ([]cms.NotificationTemplate, error) {
	var result []cms.NotificationTemplate
	err := s.readPlatform(ctx, actor, "operations", "cms.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.NotificationTemplate](ctx, tx, `SELECT to_jsonb(source) FROM notification_templates source ORDER BY updated_at DESC,id DESC`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadNotificationBroadcasts(ctx context.Context, actor identity.Actor) ([]cms.NotificationBroadcast, error) {
	var result []cms.NotificationBroadcast
	err := s.readPlatform(ctx, actor, "operations", "cms.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[cms.NotificationBroadcast](ctx, tx, `WITH deliveries AS (
			SELECT aggregate_id,count(*) FILTER(WHERE status IN ('pending','processing')) AS pending,
			count(*) FILTER(WHERE delivery_outcome='delivered') AS delivered,count(*) FILTER(WHERE status='failed') AS failed,
			count(*) FILTER(WHERE delivery_outcome='skipped') AS skipped FROM outbox_events WHERE topic='notification.delivery' GROUP BY aggregate_id
		) SELECT to_jsonb(source)||CASE WHEN d.aggregate_id IS NOT NULL THEN jsonb_build_object('delivery',jsonb_build_object('pending',d.pending,'delivered',d.delivered,'failed',d.failed,'skipped',d.skipped+source.external_skipped)) ELSE '{}'::jsonb END
		FROM notification_broadcasts source LEFT JOIN deliveries d ON d.aggregate_id=source.id ORDER BY source.created_at DESC,source.id DESC`, map[string]string{"error_message": "error"})
		return err
	})
	return result, err
}

func (s *StateStore) LoadOperation(ctx context.Context, actor identity.Actor, key string) (*orgadmin.Operation, error) {
	var result orgadmin.Operation
	err := s.readSchool(ctx, actor, "", func(tx pgx.Tx, _ identity.Organization, principal identity.OrgAdmin, _ *identity.OrgMember) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM org_operation_requests source WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, actor.OrganizationID, principal.ID, key).Scan(&body); err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[orgadmin.Operation](body, nil)
		if err != nil {
			return err
		}
		permission := orgadmin.OperationPermission(result.Kind)
		if permission == "" || !identity.HasOrgPermission(principal.Role, permission) {
			return apperr.Forbidden("当前角色无此操作记录权限")
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("尚未找到该请求记录，请继续核对当前结果")
	}
	return &result, err
}
