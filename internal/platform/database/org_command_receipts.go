package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func orgCommandSubject(actor identity.Actor) string {
	if actor.AdminID != "" {
		return actor.AdminID
	}
	return actor.UserID
}

func orgCommandDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", apperr.BadRequest("机构操作输入无法编码")
	}
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:]), nil
}

func readOrgCommandReceipt(ctx context.Context, tx pgx.Tx, actor identity.Actor, key, kind, digest string) (*orgadmin.StoredOperation, error) {
	if key == "" {
		return nil, nil
	}
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM org_operation_requests source WHERE organization_id=$1 AND actor_id=$2 AND request_key=$3`, actor.OrganizationID, orgCommandSubject(actor), key).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	value, err := decodeDomainRow[orgadmin.StoredOperation](body, nil)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(bytes.TrimSpace(value.Result), []byte("null")) {
		value.Result = nil
	}
	if value.OrganizationID != actor.OrganizationID || value.ActorID != orgCommandSubject(actor) || value.RequestKey != key || kind != "" && value.Kind != kind || digest != "" && value.Digest != digest {
		return nil, apperr.Conflict("相同请求标识已用于其他机构操作，请先核对原结果")
	}
	return &value, nil
}

func writeOrgCommandReceipt(ctx context.Context, tx pgx.Tx, actor identity.Actor, key, kind, digest, resourceID, userID string, points int64, now time.Time, result ...any) (compatibilityPatch, error) {
	if key == "" {
		return compatibilityPatch{}, nil
	}
	if actor.OrganizationID == "" || orgCommandSubject(actor) == "" || len(digest) != 64 || resourceID == "" || points < 0 || len(result) > 1 {
		return compatibilityPatch{}, errors.New("institution command receipt is invalid")
	}
	value := orgadmin.StoredOperation{Operation: orgadmin.Operation{RequestKey: key, OrganizationID: actor.OrganizationID, ActorID: orgCommandSubject(actor), Kind: kind, ResourceID: resourceID, UserID: userID, Points: points, Status: "succeeded", CreatedAt: now}, Digest: digest}
	var resultBody any
	if len(result) == 1 && result[0] != nil {
		body, err := json.Marshal(result[0])
		if err != nil {
			return compatibilityPatch{}, err
		}
		value.Result = json.RawMessage(body)
		resultBody = string(body)
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,user_id,points,digest,status,created_at,result,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'succeeded',$9,$10::jsonb,$11::jsonb)`, value.OrganizationID, value.ActorID, key, kind, resourceID, userID, points, digest, now, resultBody, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"orgOperations", actor.OrganizationID + ":" + value.ActorID + ":" + key}, Value: &value, CreateParent: true}, nil
}

func orgCommandAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, action, resourceType, resourceID, summary string, before, after map[string]any, now time.Time) (compatibilityPatch, error) {
	actorType := "organization"
	if actor.OrganizationID == "" && actor.UserID != "" {
		actorType = "user"
	}
	value := admin.AuditLog{ID: idgen.New("aud"), OrganizationID: actor.OrganizationID, ActorID: orgCommandSubject(actor), ActorName: actor.DisplayName, ActorType: actorType, Action: action, ResourceType: resourceType, ResourceID: resourceID, Summary: summary, Before: before, After: after, IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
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
	var ip any
	if parsed := net.ParseIP(value.IP); parsed != nil {
		ip = parsed.String()
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(id,organization_id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11::jsonb,$12::inet,$13,$14,$15,$16::jsonb)`, value.ID, actor.OrganizationID, value.ActorID, actorType, value.ActorName, action, resourceType, resourceID, summary, string(beforeBody), string(afterBody), ip, value.IP, value.RequestID, now, string(times)); err != nil {
		return compatibilityPatch{}, err
	}
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, nil
}
