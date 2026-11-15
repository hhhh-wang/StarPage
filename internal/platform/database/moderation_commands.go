package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

var _ community.ModerationCommands = (*StateStore)(nil)

func (s *StateStore) ApplyModerationCommand(ctx context.Context, actor identity.Actor, input community.ModerationCommand) (*community.ModerationCommandResult, error) {
	input, err := community.NormalizeModerationCommand(input)
	if err != nil {
		return nil, err
	}
	if input.RequestKey == "" {
		options, validation := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: actor.RequestID})
		if actor.RequestID == "" {
			input.RequestKey = idgen.New("moderation")
		} else if validation == nil {
			input.RequestKey = options.RequestKey
		} else {
			digest := sha256.Sum256([]byte(actor.RequestID))
			input.RequestKey = "moderation-" + hex.EncodeToString(digest[:])
		}
	}
	digest, err := publicationCommandDigest(input)
	if err != nil {
		return nil, err
	}
	var result *community.ModerationCommandResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		actor, err = authorizeContentAdmin(ctx, tx, actor, community.ModerationPermission(input.Operation))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.moderation_command_actor',$1,true)`, actor.AdminID); err != nil {
			return nil, err
		}
		if saved, err := loadModerationReceipt(ctx, tx, actor.AdminID, input.RequestKey); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.Operation != input.Operation || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他内容处置，请查询原结果")
			}
			result = &saved.ModerationCommandResult
			return nil, nil
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, err
		}
		targetIDs := append([]string{}, input.IDs...)
		if input.Operation == "report" {
			targetIDs = []string{input.ReportID}
		} else if input.Operation == "takedown" || input.Operation == "restore" {
			targetIDs = []string{input.WorkID}
		}
		value := community.StoredModerationCommand{ModerationCommandResult: community.ModerationCommandResult{RequestKey: input.RequestKey, Operation: input.Operation, TargetIDs: targetIDs, UpdatedAt: now.UTC()}, ActorID: actor.AdminID, Digest: digest, WorkIDs: []string{}, SubjectIDs: []string{}}
		patches := []compatibilityPatch{}
		if strings.HasPrefix(input.Operation, "batch_") {
			batch := &community.ModerationBatchResult{Requested: len(input.IDs), Errors: []string{}}
			for _, id := range input.IDs {
				item := input
				item.IDs, item.Operation = nil, strings.TrimPrefix(input.Operation, "batch_")
				if item.Operation == "report" {
					item.ReportID = id
				} else {
					item.WorkID = id
				}
				step, err := tx.Begin(ctx)
				if err != nil {
					return nil, err
				}
				_, effects, workIDs, subjects, err := applyModerationItem(ctx, step, actor, item, now)
				if err != nil {
					if rollback := step.Rollback(ctx); rollback != nil {
						return nil, rollback
					}
					var business *apperr.Error
					if !errors.As(err, &business) || business.Status >= 500 || business.Status == 401 {
						return nil, err
					}
					batch.Failed++
					batch.Errors = append(batch.Errors, id+"："+business.Message)
					continue
				}
				if err := step.Commit(ctx); err != nil {
					return nil, err
				}
				batch.Succeeded++
				patches = append(patches, effects...)
				value.WorkIDs, value.SubjectIDs = append(value.WorkIDs, workIDs...), append(value.SubjectIDs, subjects...)
			}
			value.Batch = batch
			resourceType, auditAction := "work", "admin.work."+input.Operation
			if input.Operation == "batch_report" {
				resourceType, auditAction = "report", "admin.report.batch"
			}
			audit, err := moderationAudit(ctx, tx, actor, auditAction, resourceType, strings.Join(input.IDs, ","), fmt.Sprintf("批量内容处置 %d 项：成功 %d，失败 %d", batch.Requested, batch.Succeeded, batch.Failed), nil, map[string]any{"operation": input.Operation, "action": input.Action, "requested": batch.Requested, "succeeded": batch.Succeeded, "failed": batch.Failed, "reason": input.Reason}, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, audit)
		} else {
			outcome, effects, workIDs, subjects, err := applyModerationItem(ctx, tx, actor, input, now)
			if err != nil {
				return nil, err
			}
			value.WorkID, value.ReportID, value.Work, value.Report = outcome.WorkID, outcome.ReportID, outcome.Work, outcome.Report
			value.WorkIDs, value.SubjectIDs = workIDs, subjects
			patches = append(patches, effects...)
		}
		value.WorkIDs, value.SubjectIDs = uniqueModerationIDs(value.WorkIDs), uniqueModerationIDs(value.SubjectIDs)
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
			return nil, err
		}
		if err := insertModerationReceipt(ctx, tx, value); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"moderationCommands", actor.AdminID + ":" + input.RequestKey}, Value: value, CreateParent: true})
		result = &value.ModerationCommandResult
		return coalesceModerationPatches(patches)
	})
	return result, err
}

func uniqueModerationIDs(ids []string) []string {
	result := append([]string{}, ids...)
	sort.Strings(result)
	return slices.Compact(result)
}

func applyModerationItem(ctx context.Context, tx pgx.Tx, actor identity.Actor, input community.ModerationCommand, now time.Time) (*community.ModerationCommandResult, []compatibilityPatch, []string, []string, error) {
	if input.Operation == "report" {
		return applyReportModeration(ctx, tx, actor, input, now)
	}
	work, effects, subjects, err := applyWorkModeration(ctx, tx, actor, input, now)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return &community.ModerationCommandResult{WorkID: work.ID, Work: work}, effects, []string{work.ID}, subjects, nil
}
