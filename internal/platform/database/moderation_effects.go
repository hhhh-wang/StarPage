package database

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func moderationNotification(ctx context.Context, tx pgx.Tx, userID, kind, title, body, link string, now time.Time) ([]compatibilityPatch, error) {
	var active bool
	if err := tx.QueryRow(ctx, `SELECT deleted_at IS NULL FROM users WHERE id=$1 FOR SHARE`, userID).Scan(&active); err != nil {
		return nil, err
	}
	if !active {
		return nil, nil
	}
	value := identity.Notification{ID: idgen.New("ntf"), UserID: userID, Kind: kind, Title: title, Body: body, Link: link, CreatedAt: now}
	if _, err := tx.Exec(ctx, `INSERT INTO user_notifications(id,user_id,kind,title,body,link,is_read,created_at) VALUES($1,$2,$3,$4,$5,$6,false,$7)`, value.ID, userID, kind, title, body, link, now); err != nil {
		return nil, err
	}
	return []compatibilityPatch{{Path: []string{"notifications", value.ID}, Value: value, CreateParent: true}}, nil
}

func moderationAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, action, resourceType, resourceID, summary string, before, after map[string]any, now time.Time) (compatibilityPatch, error) {
	value := admin.AuditLog{ID: idgen.New("aud"), ActorID: actor.AdminID, ActorName: actor.DisplayName, ActorType: "admin", Action: action, ResourceType: resourceType, ResourceID: resourceID, Summary: summary, Before: before, After: after, IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
	var ip any
	if parsed := net.ParseIP(value.IP); parsed != nil {
		ip = parsed.String()
	}
	beforeBody, err := json.Marshal(before)
	if err != nil {
		return compatibilityPatch{}, err
	}
	afterBody, err := json.Marshal(after)
	if err != nil {
		return compatibilityPatch{}, err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,'admin',$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10::inet,$11,$12,$13,$14::jsonb)`, value.ID, value.ActorID, value.ActorName, value.Action, resourceType, resourceID, summary, string(beforeBody), string(afterBody), ip, value.IP, value.RequestID, now, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, nil
}

// 同一作品可被多条举报处置，兼容字段保留最后状态，审计保留每次决定和批量总回执。
func coalesceModerationPatches(patches []compatibilityPatch) ([]compatibilityPatch, error) {
	result, positions := []compatibilityPatch{}, map[string]int{}
	for _, patch := range patches {
		key := strings.Join(patch.Path, "\x00")
		if index, ok := positions[key]; ok {
			if key == "audits" {
				prior, priorOK := result[index].Value.([]admin.AuditLog)
				current, currentOK := patch.Value.([]admin.AuditLog)
				if !priorOK || !currentOK || !patch.Prepend || !result[index].Prepend {
					return nil, errors.New("moderation audit patches are invalid")
				}
				patch.Value = append(current, prior...)
			} else if patch.Append || patch.Prepend || result[index].Append || result[index].Prepend {
				return nil, errors.New("moderation array patches cannot replace original entries")
			}
			result[index] = patch
		} else {
			positions[key], result = len(result), append(result, patch)
		}
	}
	return result, nil
}
