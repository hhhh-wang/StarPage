package database

import (
	"context"
	"encoding/json"
	"errors"
	"net"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

type operationsProjection struct {
	identityProjection
	Settings              *admin.SiteSettings                  `json:"settings"`
	FeatureFlags          map[string]*admin.FeatureFlag        `json:"featureFlags"`
	Audits                []*admin.AuditLog                    `json:"audits"`
	UserEvents            []*admin.UserEvent                   `json:"userEvents"`
	Notifications         map[string]*identity.Notification    `json:"notifications"`
	NotificationTemplates map[string]*cms.NotificationTemplate `json:"notificationTemplates"`
	Broadcasts            []*cms.NotificationBroadcast         `json:"broadcasts"`
	ExportJobs            map[string]*admin.ExportJob          `json:"exportJobs"`
	OrgOperations         map[string]*orgadmin.StoredOperation `json:"orgOperations"`
	OutboundNotifications map[string]cms.OutboundNotification  `json:"outboundNotifications"`
}

func nonNilStrings(value []string) []string {
	if value == nil {
		return []string{}
	}
	return value
}

func syncOperationsProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous operationsProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	initialFlag := "0"
	if initial {
		initialFlag = "1"
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.operations_initial_projection',$1,true)`, initialFlag); err != nil {
		return err
	}
	if current.Settings != nil && (initial || !projectionEqual(current.Settings, previous.Settings)) {
		fields := map[string]any{"id": "site", "schema_version": 1, "payload": current.Settings, "updated_at": current.Settings.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "site_settings", "site", fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "site_settings", "id", fields); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(current.FeatureFlags) {
		value := current.FeatureFlags[key]
		if value == nil || value.Key != key {
			return errors.New("operations feature flag is invalid")
		}
		if !initial && projectionEqual(value, previous.FeatureFlags[key]) {
			continue
		}
		fields := map[string]any{"key": key, "name": value.Name, "description": value.Description, "enabled": value.Enabled, "scope": value.Scope,
			"rollout": value.Rollout, "tenant_ids": nonNilStrings(value.TenantIDs), "environments": nonNilStrings(value.Environments), "updated_by_label": value.UpdatedBy, "updated_at": value.UpdatedAt}
		if initial {
			base := map[string]any{}
			for name, field := range fields {
				if name != "updated_by_label" {
					base[name] = field
				}
			}
			if exists, err := existingProjectionRowByKey(ctx, tx, "feature_flags", "key", key, base); err != nil {
				return err
			} else if exists {
				var label string
				if err := tx.QueryRow(ctx, `SELECT updated_by_label FROM feature_flags WHERE key=$1`, key).Scan(&label); err != nil {
					return err
				}
				if label != "" && label != value.UpdatedBy {
					return errors.New("initial feature flag actor conflicts with SQL")
				}
			}
		}
		if err := upsertDomainFields(ctx, tx, "feature_flags", "key", fields); err != nil {
			return err
		}
	}
	if err := syncOperationsHistory(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if err := syncOperationsNotifications(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if err := syncOperationsExports(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if err := syncOperationsRequests(ctx, tx, current); err != nil {
		return err
	}
	if err := syncNotificationOutbox(ctx, tx, current); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET operations_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncOperationsHistory(ctx context.Context, tx pgx.Tx, current, previous operationsProjection, initial bool) error {
	priorAudits := map[string]*admin.AuditLog{}
	for _, value := range previous.Audits {
		if value != nil {
			priorAudits[value.ID] = value
		}
	}
	seen := map[string]bool{}
	for _, value := range current.Audits {
		if value == nil || value.ID == "" || seen[value.ID] {
			return errors.New("operations audit identity is invalid")
		}
		seen[value.ID] = true
		if original := priorAudits[value.ID]; !initial && original != nil {
			if !projectionEqual(original, value) {
				return errors.New("committed audit history cannot be changed")
			}
			continue
		}
		var ip any
		if parsed := net.ParseIP(value.IP); parsed != nil {
			ip = parsed.String()
		}
		fields := map[string]any{"actor_id": value.ActorID, "actor_type": value.ActorType, "actor_name": value.ActorName, "organization_id": nullableValue(value.OrganizationID),
			"action": value.Action, "resource_type": value.ResourceType, "resource_id": value.ResourceID, "summary": value.Summary,
			"before_value": value.Before, "after_value": value.After, "ip": ip, "ip_text": value.IP, "request_id": value.RequestID, "created_at": value.CreatedAt}
		var fillDefaults map[string]any
		if initial {
			fillDefaults = map[string]any{"ip_text": ""}
		}
		if err := validateIdentityInitial(ctx, tx, "audit_logs", value.ID, fields, fillDefaults, false); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM audit_logs WHERE id=$1)`, value.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			if initial && value.IP != "" {
				if _, err := tx.Exec(ctx, `UPDATE audit_logs SET ip_text=$2 WHERE id=$1 AND ip_text=''`, value.ID, value.IP); err != nil {
					return err
				}
			}
			continue
		}
		before, err := json.Marshal(value.Before)
		if err != nil {
			return err
		}
		after, err := json.Marshal(value.After)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,organization_id,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11::jsonb,$12::inet,$13,$14,$15)`, value.ID, value.ActorID, value.ActorType, value.ActorName, nullableValue(value.OrganizationID),
			value.Action, value.ResourceType, value.ResourceID, value.Summary, string(before), string(after), ip, value.IP, value.RequestID, value.CreatedAt); err != nil {
			return err
		}
	}
	priorEvents := map[string]*admin.UserEvent{}
	for _, value := range previous.UserEvents {
		if value != nil {
			priorEvents[value.ID] = value
		}
	}
	seen = map[string]bool{}
	for _, value := range current.UserEvents {
		if value == nil || value.ID == "" || seen[value.ID] || current.Users[value.UserID] == nil {
			return errors.New("operations user event is invalid")
		}
		seen[value.ID] = true
		if original := priorEvents[value.ID]; !initial && original != nil {
			if !projectionEqual(original, value) {
				return errors.New("committed user event cannot be changed")
			}
			continue
		}
		fields := map[string]any{"user_id": value.UserID, "kind": value.Kind, "source": value.Source, "occurred_at": value.OccurredAt}
		if exists, err := existingProjectionRow(ctx, tx, "user_activity_events", value.ID, fields); err != nil {
			return err
		} else if exists {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_activity_events(id,user_id,kind,source,occurred_at) VALUES($1,$2,$3,$4,$5)`, value.ID, value.UserID, value.Kind, value.Source, value.OccurredAt); err != nil {
			return err
		}
	}
	return nil
}

func syncOperationsNotifications(ctx context.Context, tx pgx.Tx, current, previous operationsProjection, initial bool) error {
	for _, id := range sortedIDs(current.Notifications) {
		value := current.Notifications[id]
		if value == nil || value.ID != id || current.Users[value.UserID] == nil {
			return errors.New("operations notification ownership is invalid")
		}
		if !initial && projectionEqual(value, previous.Notifications[id]) {
			continue
		}
		if original := previous.Notifications[id]; !initial && original != nil {
			before, after := *original, *value
			before.Read, after.Read = false, false
			if !projectionEqual(before, after) || original.Read && !value.Read {
				return errors.New("notification content or read state cannot be replaced")
			}
		}
		fields := map[string]any{"id": id, "user_id": value.UserID, "kind": value.Kind, "title": value.Title, "body": value.Body, "link": value.Link, "is_read": value.Read, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "user_notifications", id, fields, map[string]any{"is_read": false}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "user_notifications", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.Notifications) {
		if current.Notifications[id] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM user_notifications WHERE id=$1`, id); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.NotificationTemplates) {
		value := current.NotificationTemplates[id]
		if value == nil || value.ID != id {
			return errors.New("notification template identity is invalid")
		}
		if !initial && projectionEqual(value, previous.NotificationTemplates[id]) {
			continue
		}
		fields := map[string]any{"id": id, "name": value.Name, "title": value.Title, "body": value.Body, "link": value.Link, "kind": value.Kind,
			"created_by": value.CreatedBy, "created_admin_id": value.CreatedAdminID, "request_key": value.RequestKey, "request_hash": value.RequestHash, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "notification_templates", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "notification_templates", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.NotificationTemplates) {
		if current.NotificationTemplates[id] == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM notification_templates WHERE id=$1`, id); err != nil {
				return err
			}
		}
	}
	prior := map[string]*cms.NotificationBroadcast{}
	for _, value := range previous.Broadcasts {
		if value != nil {
			prior[value.ID] = value
		}
	}
	seen := map[string]bool{}
	for _, value := range current.Broadcasts {
		if value == nil || value.ID == "" || seen[value.ID] {
			return errors.New("notification broadcast identity is invalid")
		}
		seen[value.ID] = true
		if !initial && projectionEqual(value, prior[value.ID]) {
			continue
		}
		fields := map[string]any{"id": value.ID, "title": value.Title, "body": value.Body, "link": value.Link, "audience": value.Audience, "kind": value.Kind,
			"status": value.Status, "recipients": value.Recipients, "channels": nonNilStrings(value.Channels), "user_ids": nonNilStrings(value.UserIDs), "template_id": value.TemplateID,
			"created_by": value.CreatedBy, "created_admin_id": value.CreatedAdminID, "request_key": value.RequestKey, "request_hash": value.RequestHash, "request_id": value.RequestID,
			"external_queued": value.ExternalQueued, "external_skipped": value.ExternalSkipped, "error_message": value.Error,
			"scheduled_at": value.ScheduledAt, "sent_at": value.SentAt, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "notification_broadcasts", value.ID, fields, map[string]any{"request_id": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "notification_broadcasts", "id", fields); err != nil {
			return err
		}
	}
	return nil
}

func syncOperationsExports(ctx context.Context, tx pgx.Tx, current, previous operationsProjection, initial bool) error {
	for _, id := range sortedIDs(current.ExportJobs) {
		value := current.ExportJobs[id]
		if value == nil || value.ID != id {
			return errors.New("operations export identity is invalid")
		}
		if !initial && projectionEqual(value, previous.ExportJobs[id]) {
			continue
		}
		fields := map[string]any{"id": id, "export_table": value.Table, "status": value.Status, "file_name": value.FileName, "size_bytes": value.Size,
			"artifact_id": nullableValue(value.ArtifactID), "archive_url": value.ArchiveURL, "error_message": value.Error, "created_by": value.CreatedBy,
			"created_admin_id": value.CreatedAdminID, "request_key": value.RequestKey, "created_at": value.CreatedAt, "started_at": value.StartedAt, "completed_at": value.CompletedAt}
		if value.ArchiveRequested {
			fields["archive_requested"] = true
		}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "admin_export_jobs", id, fields, map[string]any{"archive_url": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "admin_export_jobs", "id", fields); err != nil {
			return err
		}
		if (value.Status == "queued" || value.Status == "running") && (initial || previous.ExportJobs[id] == nil) {
			if err := enqueueDispatch(ctx, tx, admin.ExportDispatch, "export_job", id); err != nil {
				return err
			}
		}
	}
	return nil
}

func syncOperationsRequests(ctx context.Context, tx pgx.Tx, current operationsProjection) error {
	orgSchema, err := orgCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	for _, key := range sortedIDs(current.OrgOperations) {
		value := current.OrgOperations[key]
		if value == nil || value.RequestKey == "" || key != value.OrganizationID+":"+value.ActorID+":"+value.RequestKey || current.Organizations[value.OrganizationID] == nil {
			return errors.New("institution operation identity is invalid")
		}
		if err := setOwnerContext(ctx, tx, value.ActorID, value.OrganizationID); err != nil {
			return err
		}
		var existing []byte
		err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM org_operation_requests source WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, value.OrganizationID, value.ActorID, value.RequestKey).Scan(&existing)
		if err == nil {
			var row map[string]any
			if err := json.Unmarshal(existing, &row); err != nil {
				return err
			}
			fields := map[string]any{"organization_id": value.OrganizationID, "actor_id": value.ActorID, "request_key": value.RequestKey, "kind": value.Kind,
				"resource_id": value.ResourceID, "user_id": value.UserID, "points": value.Points, "digest": value.Digest, "status": value.Status, "created_at": value.CreatedAt}
			if orgSchema {
				var result any
				if len(value.Result) > 0 && string(value.Result) != "null" {
					if err := json.Unmarshal(value.Result, &result); err != nil {
						return err
					}
				}
				fields["result"] = result
				if err := validateSourceTimestampFields("org_operation_requests", row, fields); err != nil {
					return err
				}
			}
			if err := compareProjectionFields("org_operation_requests", row, fields); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if orgSchema {
			var result any
			if len(value.Result) > 0 && string(value.Result) != "null" {
				result = string(value.Result)
			}
			times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": value.CreatedAt}))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,user_id,points,digest,status,created_at,result,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12::jsonb)`, value.OrganizationID, value.ActorID, value.RequestKey, value.Kind, value.ResourceID, value.UserID, value.Points, value.Digest, value.Status, value.CreatedAt, result, string(times)); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,user_id,points,digest,status,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, value.OrganizationID, value.ActorID, value.RequestKey, value.Kind, value.ResourceID, value.UserID, value.Points, value.Digest, value.Status, value.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

func syncNotificationOutbox(ctx context.Context, tx pgx.Tx, current operationsProjection) error {
	broadcasts := map[string]*cms.NotificationBroadcast{}
	for _, value := range current.Broadcasts {
		if value != nil {
			broadcasts[value.ID] = value
		}
	}
	for _, id := range sortedIDs(current.OutboundNotifications) {
		value := current.OutboundNotifications[id]
		if value.ID != id || value.Validate() != nil || current.Users[value.UserID] == nil {
			return errors.New("notification delivery identity is invalid")
		}
		if value.Channel != "sms" && value.Channel != "email" && value.Channel != "wechat" {
			return errors.New("notification delivery channel is invalid")
		}
		fields := map[string]any{"topic": "notification.delivery", "aggregate_type": "notification.broadcast", "aggregate_id": value.BroadcastID, "payload": value, "created_at": value.CreatedAt}
		if exists, err := existingProjectionRow(ctx, tx, "outbox_events", id, fields); err != nil {
			return err
		} else if exists {
			continue
		}
		broadcast := broadcasts[value.BroadcastID]
		if broadcast == nil || broadcast.Status != "sent" || broadcast.Title != value.Title || broadcast.Body != value.Body {
			return errors.New("notification delivery does not match its committed broadcast")
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_events(id,topic,aggregate_type,aggregate_id,payload,status,available_at,created_at)
			VALUES($1,'notification.delivery','notification.broadcast',$2,$3::jsonb,'pending',$4,$4)`, id, value.BroadcastID, string(encoded), value.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}
