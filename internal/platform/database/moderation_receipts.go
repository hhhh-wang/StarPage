package database

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

type moderationCommandProjection struct {
	identityProjection
	Commands map[string]community.StoredModerationCommand `json:"moderationCommands"`
}

func validModerationReceipt(value community.StoredModerationCommand) bool {
	if value.ActorID == "" || len(value.Digest) != 64 || value.RequestKey == "" || value.UpdatedAt.IsZero() || value.WorkIDs == nil || value.SubjectIDs == nil {
		return false
	}
	limit := 50
	if value.Operation == "report" || value.Operation == "batch_report" {
		limit = 100
	}
	ids, err := community.NormalizeModerationIDs(value.TargetIDs, limit, "处置对象")
	if err != nil || !slices.Equal(ids, value.TargetIDs) {
		return false
	}
	switch value.Operation {
	case "takedown", "restore":
		return value.Work != nil && value.WorkID == value.Work.ID && len(ids) == 1 && ids[0] == value.WorkID && value.Report == nil && value.ReportID == "" && value.Batch == nil && slices.Contains(value.WorkIDs, value.WorkID) && slices.Contains(value.SubjectIDs, value.Work.OwnerID)
	case "report":
		return value.Report != nil && value.ReportID == value.Report.ID && len(ids) == 1 && ids[0] == value.ReportID && value.WorkID == value.Report.WorkID && value.Work == nil && value.Batch == nil && slices.Contains(value.SubjectIDs, value.Report.ReporterID)
	case "batch_takedown", "batch_restore", "batch_report":
		return value.Work == nil && value.Report == nil && value.WorkID == "" && value.ReportID == "" && value.Batch != nil && value.Batch.Requested == len(ids) && value.Batch.Succeeded >= 0 && value.Batch.Failed >= 0 && value.Batch.Requested == value.Batch.Succeeded+value.Batch.Failed && len(value.Batch.Errors) == value.Batch.Failed
	default:
		return false
	}
}

func loadModerationReceipt(ctx context.Context, tx pgx.Tx, actorID, key string) (*community.StoredModerationCommand, error) {
	var value community.StoredModerationCommand
	var body []byte
	var created time.Time
	err := tx.QueryRow(ctx, `SELECT actor_id,operation,input_hash,work_ids,subject_ids,result,created_at FROM content_moderation_command_receipts WHERE actor_id=$1 AND request_key=$2`, actorID, key).Scan(&value.ActorID, &value.Operation, &value.Digest, &value.WorkIDs, &value.SubjectIDs, &body, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result community.ModerationCommandResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	if result.Operation != value.Operation || result.RequestKey != key || !result.UpdatedAt.Truncate(time.Microsecond).Equal(created) {
		return nil, errors.New("moderation command receipt identity differs from original result")
	}
	value.ModerationCommandResult = result
	if !validModerationReceipt(value) {
		return nil, errors.New("moderation command receipt is invalid")
	}
	return &value, nil
}

func insertModerationReceipt(ctx context.Context, tx pgx.Tx, value community.StoredModerationCommand) error {
	if !validModerationReceipt(value) {
		return errors.New("moderation command receipt is invalid")
	}
	if original, err := loadModerationReceipt(ctx, tx, value.ActorID, value.RequestKey); err != nil {
		return err
	} else if original != nil {
		if !projectionEqual(*original, value) {
			return errors.New("original moderation command result cannot change")
		}
		return nil
	}
	body, err := json.Marshal(value.ModerationCommandResult)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO content_moderation_command_receipts(actor_id,request_key,operation,input_hash,work_ids,subject_ids,result,created_at) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`, value.ActorID, value.RequestKey, value.Operation, value.Digest, value.WorkIDs, value.SubjectIDs, string(body), value.UpdatedAt)
	return err
}

func moderationReceiptPurge(value community.StoredModerationCommand, current, previous moderationCommandProjection) (string, string) {
	for _, id := range value.WorkIDs {
		if previous.Works[id] != nil && current.Works[id] == nil {
			return id, ""
		}
	}
	for _, id := range value.SubjectIDs {
		before, after := previous.Users[id], current.Users[id]
		if before != nil && before.DeletedAt == nil && (after == nil || after.DeletedAt != nil) {
			return "", id
		}
	}
	return "", ""
}

func syncModerationCommandProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous moderationCommandProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	keys := []string{}
	for _, key := range sortedIDs(current.Commands) {
		value := current.Commands[key]
		if !validModerationReceipt(value) || key != value.ActorID+":"+value.RequestKey || current.Admins[value.ActorID] == nil {
			return errors.New("moderation original receipt has inconsistent compatibility identity")
		}
		if original, ok := previous.Commands[key]; ok && !projectionEqual(original, value) {
			return errors.New("original moderation command result cannot change")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.moderation_command_actor',$1,true)`, value.ActorID); err != nil {
			return err
		}
		if err := insertModerationReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key, value := range previous.Commands {
		if _, ok := current.Commands[key]; ok {
			continue
		}
		work, subject := moderationReceiptPurge(value, current, previous)
		if work == "" && subject == "" {
			return errors.New("original moderation command result cannot disappear")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_purge_work',$1,true),set_config('app.moderation_purge_subject',$2,true)`, work, subject); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM content_moderation_command_receipts WHERE actor_id=$1 AND request_key=$2`, value.ActorID, value.RequestKey); err != nil {
			return err
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM content_moderation_command_receipts WHERE NOT(actor_id||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial moderation commands would discard original SQL evidence")
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET moderation_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func (s *StateStore) LoadModerationCommand(ctx context.Context, actor identity.Actor, key string) (*community.ModerationCommandResult, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: key})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return nil, apperr.Forbidden("平台管理员身份无效")
	}
	var result *community.ModerationCommandResult
	err = s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, actor.AdminID, ""); err != nil {
			return err
		}
		account, _, _, err := readIdentityAdmin(ctx, tx, actor.AdminID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Forbidden("平台管理员不可用")
		}
		if err != nil {
			return err
		}
		if account.Status != identity.StatusActive || !identity.HasAdminPermission(account.Role, "reviews.write") && !identity.HasAdminPermission(account.Role, "reports.write") {
			return apperr.Forbidden("当前管理员无此内容操作权限")
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
			return err
		}
		value, err := loadModerationReceipt(ctx, tx, actor.AdminID, options.RequestKey)
		if err != nil || value == nil {
			return err
		}
		if !identity.HasAdminPermission(account.Role, community.ModerationPermission(value.Operation)) {
			return apperr.Forbidden("当前管理员无此原操作权限")
		}
		result = &value.ModerationCommandResult
		return nil
	})
	return result, err
}
