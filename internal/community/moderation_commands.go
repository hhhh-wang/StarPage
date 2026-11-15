package community

import (
	"context"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type WorkModerationInput struct {
	Reason            string     `json:"reason"`
	Note              string     `json:"note"`
	RequestKey        string     `json:"requestKey,omitempty"`
	PublicationID     string     `json:"publicationId,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type WorkModerationBatchInput struct {
	WorkIDs    []string `json:"workIds"`
	Reason     string   `json:"reason"`
	Note       string   `json:"note"`
	RequestKey string   `json:"requestKey,omitempty"`
}

type ReportResolutionInput struct {
	Action            string     `json:"action"`
	Resolution        string     `json:"resolution"`
	RequestKey        string     `json:"requestKey,omitempty"`
	PublicationID     string     `json:"publicationId,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type ReportResolutionBatchInput struct {
	ReportIDs  []string `json:"reportIds"`
	Action     string   `json:"action"`
	Resolution string   `json:"resolution"`
	RequestKey string   `json:"requestKey,omitempty"`
}

type ModerationBatchResult struct {
	Requested int      `json:"requested"`
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

type ModerationCommand struct {
	Operation         string     `json:"operation"`
	RequestKey        string     `json:"requestKey,omitempty"`
	WorkID            string     `json:"workId,omitempty"`
	ReportID          string     `json:"reportId,omitempty"`
	IDs               []string   `json:"ids,omitempty"`
	Reason            string     `json:"reason"`
	Action            string     `json:"action,omitempty"`
	PublicationID     string     `json:"publicationId,omitempty"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt,omitempty"`
}

type ModerationCommandResult struct {
	RequestKey string                 `json:"requestKey"`
	Operation  string                 `json:"operation"`
	TargetIDs  []string               `json:"targetIds"`
	WorkID     string                 `json:"workId,omitempty"`
	ReportID   string                 `json:"reportId,omitempty"`
	Work       *content.Work          `json:"work,omitempty"`
	Report     *Report                `json:"report,omitempty"`
	Batch      *ModerationBatchResult `json:"batch,omitempty"`
	UpdatedAt  time.Time              `json:"updatedAt"`
}

type StoredModerationCommand struct {
	ModerationCommandResult
	ActorID    string   `json:"actorId"`
	Digest     string   `json:"digest"`
	WorkIDs    []string `json:"workIds"`
	SubjectIDs []string `json:"subjectIds"`
}

type ModerationCommands interface {
	ApplyModerationCommand(context.Context, identity.Actor, ModerationCommand) (*ModerationCommandResult, error)
	LoadModerationCommand(context.Context, identity.Actor, string) (*ModerationCommandResult, error)
}

func ModerationPermission(operation string) string {
	switch operation {
	case "takedown", "restore", "batch_takedown", "batch_restore":
		return "reviews.write"
	case "report", "batch_report":
		return "reports.write"
	default:
		return ""
	}
}

func NormalizeModerationCommand(input ModerationCommand) (ModerationCommand, error) {
	if ModerationPermission(input.Operation) == "" {
		return input, apperr.BadRequest("内容处置操作无效")
	}
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: input.RequestKey})
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	input.RequestKey = options.RequestKey
	input.WorkID, input.ReportID, input.PublicationID = strings.TrimSpace(input.WorkID), strings.TrimSpace(input.ReportID), strings.TrimSpace(input.PublicationID)
	if len(input.PublicationID) > 200 || input.ExpectedUpdatedAt != nil && input.ExpectedUpdatedAt.IsZero() {
		return input, apperr.BadRequest("处置快照或条件版本无效")
	}
	input.Reason, err = identity.AdministrationReason(input.Reason)
	if err != nil {
		return input, apperr.BadRequest(err.Error())
	}
	batch := strings.HasPrefix(input.Operation, "batch_")
	reports := input.Operation == "report" || input.Operation == "batch_report"
	if reports {
		input.Action = strings.TrimSpace(input.Action)
		if input.Action == "" && batch {
			input.Action = "resolve"
		}
		switch input.Action {
		case "processing", "resolve", "take_down", "reject":
		default:
			return input, apperr.BadRequest("举报处置动作无效")
		}
	} else if input.Action != "" || input.ReportID != "" {
		return input, apperr.BadRequest("作品处置不能携带举报参数")
	}
	if batch {
		limit, noun := 50, "作品"
		if reports {
			limit, noun = 100, "举报"
		}
		input.IDs, err = NormalizeModerationIDs(input.IDs, limit, noun)
		if err != nil {
			return input, err
		}
		if input.WorkID != "" || input.ReportID != "" || input.PublicationID != "" || input.ExpectedUpdatedAt != nil {
			return input, apperr.BadRequest("批量处置不能携带单项版本参数")
		}
	} else {
		id := input.WorkID
		if reports {
			id = input.ReportID
			if input.WorkID != "" {
				return input, apperr.BadRequest("举报处置不能指定其他作品")
			}
		}
		if id == "" || len(id) > 200 || len(input.IDs) > 0 {
			return input, apperr.BadRequest("处置对象标识无效")
		}
	}
	return input, nil
}

func NormalizeModerationIDs(ids []string, limit int, noun string) ([]string, error) {
	if len(ids) == 0 || len(ids) > limit {
		return nil, apperr.BadRequest("请选择有效数量的" + noun)
	}
	result, seen := []string{}, map[string]bool{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > 200 {
			return nil, apperr.BadRequest(noun + "标识无效")
		}
		if !seen[id] {
			seen[id], result = true, append(result, id)
		}
	}
	return result, nil
}

func PrepareWorkModeration(work content.Work, publications []editor.Publication, input ModerationCommand, now time.Time) (*content.Work, []editor.Publication, string, error) {
	if work.ID == "" || work.DeletedAt != nil {
		return nil, nil, "", apperr.NotFound("作品不存在或已删除")
	}
	if input.ExpectedUpdatedAt != nil && !work.UpdatedAt.Equal(*input.ExpectedUpdatedAt) {
		return nil, nil, "", apperr.Conflict("作品已更新，请查询后再处置")
	}
	updates := []editor.Publication{}
	var target *editor.Publication
	public, pending := false, false
	for i := range publications {
		value := &publications[i]
		if value.WorkID != work.ID || value.AuthorID != work.OwnerID {
			return nil, nil, "", apperr.Conflict("发布快照与作品归属不一致")
		}
		public = public || value.Status == content.StatusPublished
		pending = pending || value.Status == content.StatusPending
		if value.Status == "unpublished" && value.PublishedAt != nil && (target == nil || value.CreatedAt.After(target.CreatedAt) || value.CreatedAt.Equal(target.CreatedAt) && value.ID > target.ID) {
			target = value
		}
	}
	now = timestamp.Next(work.UpdatedAt, now)
	if input.Operation == "restore" {
		if work.Status != content.StatusDraft || pending || public || target == nil {
			return nil, nil, "", apperr.Conflict("仅可恢复没有待审版本且曾公开的撤回快照，请重新查询或发布")
		}
		if input.PublicationID != "" && input.PublicationID != target.ID {
			return nil, nil, "", apperr.Conflict("可恢复快照与已核对对象不一致")
		}
		value := *target
		value.Status, value.ReviewNote, value.PublishedAt = content.StatusPublished, input.Reason, &now
		updates = append(updates, value)
		work.Status, work.PublishedAt, work.UpdatedAt = content.StatusPublished, &now, now
		return &work, updates, value.ID, nil
	}
	if input.Operation != "takedown" && input.Operation != "report_takedown" {
		return nil, nil, "", apperr.BadRequest("作品处置操作无效")
	}
	if input.Operation == "takedown" && !public {
		return nil, nil, "", apperr.Conflict("作品没有当前公开快照")
	}
	matched := input.PublicationID == ""
	for _, value := range publications {
		if value.ID == input.PublicationID && (input.Operation == "report_takedown" || value.Status == content.StatusPublished) {
			matched = true
		}
		if value.Status == content.StatusPublished || value.Status == content.StatusPending || input.Operation == "report_takedown" && value.ID == input.PublicationID {
			value.Status, value.ReviewNote = "unpublished", input.Reason
			if input.Operation == "report_takedown" {
				value.Status = "removed"
			}
			updates = append(updates, value)
		}
	}
	if !matched {
		return nil, nil, "", apperr.Conflict("当前处置快照不存在或已变化")
	}
	work.Status, work.PublishedAt, work.UpdatedAt = content.StatusDraft, nil, now
	if input.Operation == "report_takedown" {
		work.Status = content.StatusRejected
	}
	return &work, updates, input.PublicationID, nil
}

func PrepareReportResolution(report Report, input ModerationCommand, now time.Time) (*Report, error) {
	if report.ID == "" {
		return nil, apperr.NotFound("举报记录不存在")
	}
	if input.ExpectedUpdatedAt != nil && !report.UpdatedAt.Equal(*input.ExpectedUpdatedAt) || input.PublicationID != "" && input.PublicationID != report.PublicationID {
		return nil, apperr.Conflict("举报或已核对快照发生变化，请重新查询")
	}
	if report.Status != ReportPending && report.Status != ReportProcessing {
		return nil, apperr.Conflict("举报已处理")
	}
	if input.Action == "processing" && report.Status == ReportProcessing {
		return nil, apperr.Conflict("举报已经受理")
	}
	now = timestamp.Next(report.UpdatedAt, now)
	report.Resolution, report.UpdatedAt = input.Reason, now
	switch input.Action {
	case "processing":
		report.Status, report.ResolvedAt = ReportProcessing, nil
	case "resolve", "take_down":
		report.Status, report.ResolvedAt = ReportResolved, &now
	case "reject":
		report.Status, report.ResolvedAt = ReportRejected, &now
	default:
		return nil, apperr.BadRequest("举报处置动作无效")
	}
	return &report, nil
}
