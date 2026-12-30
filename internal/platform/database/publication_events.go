package database

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func publicationNotification(ctx context.Context, tx pgx.Tx, ownerID, title, body, link string, now time.Time) (compatibilityPatch, error) {
	value := identity.Notification{ID: idgen.New("ntf"), UserID: ownerID, Kind: "review", Title: title, Body: body, Link: link, CreatedAt: now}
	if _, err := tx.Exec(ctx, `INSERT INTO user_notifications(id,user_id,kind,title,body,link,is_read,created_at) VALUES($1,$2,$3,$4,$5,$6,false,$7)`, value.ID, value.UserID, value.Kind, value.Title, value.Body, value.Link, now); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"notifications", value.ID}, Value: value, CreateParent: true}, nil
}

func publicationAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, action, publicationID, summary string, now time.Time) (compatibilityPatch, error) {
	value := admin.AuditLog{ID: idgen.New("aud"), ActorID: actor.AdminID, ActorName: actor.DisplayName, ActorType: "admin", Action: action, ResourceType: "publication", ResourceID: publicationID, Summary: summary, IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
	var ip any
	if parsed := net.ParseIP(value.IP); parsed != nil {
		ip = parsed.String()
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,'admin',$3,$4,'publication',$5,$6,'null'::jsonb,'null'::jsonb,$7::inet,$8,$9,$10,$11::jsonb)`, value.ID, value.ActorID, value.ActorName, value.Action, value.ResourceID, value.Summary, ip, value.IP, value.RequestID, now, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, nil
}

func publicationUserEvent(ctx context.Context, tx pgx.Tx, ownerID, kind, source string, now time.Time) (compatibilityPatch, error) {
	value := admin.UserEvent{ID: idgen.New("evt"), UserID: ownerID, Kind: kind, Source: source, OccurredAt: now}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"occurred_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_activity_events(id,user_id,kind,source,occurred_at,source_timestamps) VALUES($1,$2,$3,$4,$5,$6::jsonb)`, value.ID, ownerID, kind, source, now, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"userEvents"}, Value: []admin.UserEvent{value}, Append: true}, nil
}
