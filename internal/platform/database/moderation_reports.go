package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func applyReportModeration(ctx context.Context, tx pgx.Tx, actor identity.Actor, input community.ModerationCommand, now time.Time) (*community.ModerationCommandResult, []compatibilityPatch, []string, []string, error) {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM reports r WHERE id=$1 FOR UPDATE`, input.ReportID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, nil, apperr.NotFound("举报记录不存在")
	} else if err != nil {
		return nil, nil, nil, nil, err
	}
	current, err := decodeDomainRow[community.Report](body, map[string]string{"work_ref": "workId"})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	report, err := community.PrepareReportResolution(current, input, now)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	patches, workIDs, subjects := []compatibilityPatch{}, []string{}, []string{report.ReporterID}
	if report.WorkID != "" {
		workIDs = append(workIDs, report.WorkID)
	}
	if input.Action == "take_down" {
		if report.WorkID == "" || report.PublicationID == "" {
			return nil, nil, nil, nil, apperr.Conflict("举报关联作品或快照不存在，无法执行下架")
		}
		workInput := community.ModerationCommand{Operation: "report_takedown", WorkID: report.WorkID, PublicationID: report.PublicationID, Reason: "举报核实下架：" + input.Reason}
		_, effects, owners, err := applyWorkModeration(ctx, tx, actor, workInput, now)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		patches, subjects = append(patches, effects...), append(subjects, owners...)
	}
	fields := map[string]any{"id": report.ID, "reporter_id": report.ReporterID, "reporter_name": report.ReporterName, "publication_id": report.PublicationID, "publication_title": report.PublicationTitle, "work_ref": report.WorkID, "reason": report.Reason, "detail": report.Detail, "evidence": report.Evidence, "status": report.Status, "resolution": report.Resolution, "created_at": report.CreatedAt, "updated_at": report.UpdatedAt, "resolved_at": report.ResolvedAt}
	if err := upsertDomainFields(ctx, tx, "reports", "id", fields); err != nil {
		return nil, nil, nil, nil, err
	}
	key, err := publicationCompatibilityKey(ctx, tx, "reports", report.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		key = report.ID
	} else if err != nil {
		return nil, nil, nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"reports", key}, Value: report, CreateParent: true})
	title, message, action := "举报处理结果", "你的举报已处理："+input.Reason, "admin.report.resolve"
	if input.Action == "processing" {
		title, message, action = "举报已受理", "我们正在核实你的举报："+report.Reason, "admin.report.processing"
	}
	notifications, err := moderationNotification(ctx, tx, report.ReporterID, "report", title, message, "", report.UpdatedAt)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	audit, err := moderationAudit(ctx, tx, actor, action, "report", report.ID, "处理举报："+report.Reason, map[string]any{"status": current.Status}, map[string]any{"status": report.Status, "action": input.Action, "resolution": report.Resolution}, report.UpdatedAt)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	patches = append(patches, notifications...)
	patches = append(patches, audit)
	return &community.ModerationCommandResult{WorkID: report.WorkID, ReportID: report.ID, Report: report}, patches, workIDs, subjects, nil
}
