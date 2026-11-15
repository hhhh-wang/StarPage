package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) moderationActorLocked(actor identity.Actor, permission string) (identity.Actor, error) {
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return actor, apperr.Forbidden("平台管理员身份无效")
	}
	account := s.admins[actor.AdminID]
	if account == nil || account.Status != identity.StatusActive || permission != "" && !identity.HasAdminPermission(account.Role, permission) {
		return actor, apperr.Forbidden("当前管理员无此内容操作权限")
	}
	if actor.TokenID != "" {
		valid := false
		if _, revoked := s.revokedTokens[actor.TokenID]; !revoked {
			for _, record := range s.sessionsByID {
				valid = valid || record.PrincipalKind() == identity.PrincipalAdmin && record.AdminID == actor.AdminID && record.AccessJTI == actor.TokenID && record.RevokedAt == nil && record.ExpiresAt.After(time.Now().UTC())
			}
		}
		if !valid {
			return actor, apperr.Unauthorized("管理员会话已失效，请重新登录")
		}
	}
	actor.Role, actor.DisplayName = account.Role, account.DisplayName
	return actor, nil
}

func (s *Service) moderationCommandMemory(actor identity.Actor, input community.ModerationCommand) (*community.ModerationCommandResult, error) {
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
	body, err := json.Marshal(input)
	if err != nil {
		return nil, apperr.BadRequest("内容处置输入无效")
	}
	digest := sha256.Sum256(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.moderationActorLocked(actor, community.ModerationPermission(input.Operation))
	if err != nil {
		return nil, err
	}
	key := actor.AdminID + ":" + input.RequestKey
	if saved, ok := s.moderationCommands[key]; ok {
		if saved.Operation != input.Operation || saved.Digest != hex.EncodeToString(digest[:]) {
			return nil, apperr.Conflict("原请求标识已用于其他内容处置，请查询原结果")
		}
		value := copyValue(saved.ModerationCommandResult)
		return &value, nil
	}
	now := time.Now().UTC()
	targetIDs := append([]string{}, input.IDs...)
	if input.Operation == "report" {
		targetIDs = []string{input.ReportID}
	} else if input.Operation == "takedown" || input.Operation == "restore" {
		targetIDs = []string{input.WorkID}
	}
	value := community.StoredModerationCommand{ModerationCommandResult: community.ModerationCommandResult{RequestKey: input.RequestKey, Operation: input.Operation, TargetIDs: targetIDs, UpdatedAt: now}, ActorID: actor.AdminID, Digest: hex.EncodeToString(digest[:]), WorkIDs: []string{}, SubjectIDs: []string{}}
	if strings.HasPrefix(input.Operation, "batch_") {
		value.Batch = &community.ModerationBatchResult{Requested: len(input.IDs), Errors: []string{}}
		for _, id := range input.IDs {
			item := input
			item.IDs, item.Operation = nil, strings.TrimPrefix(input.Operation, "batch_")
			if item.Operation == "report" {
				item.ReportID = id
			} else {
				item.WorkID = id
			}
			_, workIDs, subjects, err := s.applyModerationMemoryLocked(actor, item, now)
			if err != nil {
				var business *apperr.Error
				if !errors.As(err, &business) {
					return nil, err
				}
				value.Batch.Failed++
				value.Batch.Errors = append(value.Batch.Errors, id+"："+business.Message)
				continue
			}
			value.Batch.Succeeded++
			value.WorkIDs, value.SubjectIDs = append(value.WorkIDs, workIDs...), append(value.SubjectIDs, subjects...)
		}
		resourceType, action := "work", "admin.work."+input.Operation
		if input.Operation == "batch_report" {
			resourceType, action = "report", "admin.report.batch"
		}
		s.auditChangeLocked(actor, action, resourceType, strings.Join(input.IDs, ","), "批量内容处置", nil, map[string]any{"operation": input.Operation, "action": input.Action, "requested": value.Batch.Requested, "succeeded": value.Batch.Succeeded, "failed": value.Batch.Failed, "reason": input.Reason})
	} else {
		outcome, workIDs, subjects, err := s.applyModerationMemoryLocked(actor, input, now)
		if err != nil {
			return nil, err
		}
		value.WorkID, value.ReportID, value.Work, value.Report = outcome.WorkID, outcome.ReportID, outcome.Work, outcome.Report
		value.WorkIDs, value.SubjectIDs = workIDs, subjects
	}
	sort.Strings(value.WorkIDs)
	sort.Strings(value.SubjectIDs)
	value.WorkIDs, value.SubjectIDs = slices.Compact(value.WorkIDs), slices.Compact(value.SubjectIDs)
	s.moderationCommands[key] = copyValue(value)
	s.markDirtyLocked()
	result := copyValue(value.ModerationCommandResult)
	return &result, nil
}

func (s *Service) applyModerationMemoryLocked(actor identity.Actor, input community.ModerationCommand, now time.Time) (*community.ModerationCommandResult, []string, []string, error) {
	if input.Operation != "report" {
		work, err := s.applyWorkModerationMemoryLocked(actor, input, now)
		if err != nil {
			return nil, nil, nil, err
		}
		return &community.ModerationCommandResult{WorkID: work.ID, Work: work}, []string{work.ID}, []string{work.OwnerID}, nil
	}
	current := s.reports[input.ReportID]
	if current == nil {
		return nil, nil, nil, apperr.NotFound("举报记录不存在")
	}
	report, err := community.PrepareReportResolution(*current, input, now)
	if err != nil {
		return nil, nil, nil, err
	}
	workIDs, subjects := []string{}, []string{report.ReporterID}
	if report.WorkID != "" {
		workIDs = append(workIDs, report.WorkID)
	}
	if input.Action == "take_down" {
		if report.WorkID == "" || report.PublicationID == "" {
			return nil, nil, nil, apperr.Conflict("举报关联作品或快照不存在，无法执行下架")
		}
		work, err := s.applyWorkModerationMemoryLocked(actor, community.ModerationCommand{Operation: "report_takedown", WorkID: report.WorkID, PublicationID: report.PublicationID, Reason: "举报核实下架：" + input.Reason}, now)
		if err != nil {
			return nil, nil, nil, err
		}
		subjects = append(subjects, work.OwnerID)
	}
	s.reports[report.ID] = report
	title, message, action := "举报处理结果", "你的举报已处理："+input.Reason, "admin.report.resolve"
	if input.Action == "processing" {
		title, message, action = "举报已受理", "我们正在核实你的举报："+report.Reason, "admin.report.processing"
	}
	s.moderationNotificationMemoryLocked(report.ReporterID, "report", title, message, "")
	s.auditChangeLocked(actor, action, "report", report.ID, "处理举报："+report.Reason, map[string]any{"status": current.Status}, map[string]any{"status": report.Status, "action": input.Action, "resolution": input.Reason})
	return &community.ModerationCommandResult{WorkID: report.WorkID, ReportID: report.ID, Report: report}, workIDs, subjects, nil
}

func (s *Service) applyWorkModerationMemoryLocked(actor identity.Actor, input community.ModerationCommand, now time.Time) (*content.Work, error) {
	current := s.works[input.WorkID]
	if current == nil {
		return nil, apperr.NotFound("作品不存在或已删除")
	}
	publications := []editor.Publication{}
	for _, publication := range s.publications {
		if publication.WorkID == current.ID {
			publications = append(publications, *publication)
		}
	}
	work, updates, targetID, err := community.PrepareWorkModeration(*current, publications, input, now)
	if err != nil {
		return nil, err
	}
	if input.Operation == "restore" {
		user := s.users[work.OwnerID]
		if user == nil {
			return nil, apperr.Forbidden("作品作者当前不可用")
		}
		policy := s.minorPolicyLocked(user)
		if err := community.RequirePublicationRights(*user, s.activeGuardianConsentLocked(user.ID), &policy, now); err != nil {
			return nil, err
		}
		risk, reason := community.PublicationRisk(*user, community.PublicationText(updates[0]))
		if protectedMinor(user) && ai.ModerationRiskRank(risk) >= ai.ModerationRiskRank("high") {
			return nil, apperr.Forbidden("儿童安全审核未通过：" + reason)
		}
		for _, review := range s.reviews {
			if review.PublicationID != targetID {
				continue
			}
			job := s.jobsByID[review.MachineTaskID]
			if review.Status != "approved" || review.Risk == "blocked" || review.WorkID != work.ID || review.MachineStatus != "" && review.MachineStatus != ai.JobSucceeded || review.MachineTaskID != "" && (job == nil || job.Status != ai.JobSucceeded || !moderationJobMatchesReview(job, review, work.OwnerID)) {
				return nil, apperr.Conflict("原快照未通过有效审核，请作者重新发布")
			}
		}
		if err := s.ensurePublicationAssetsApprovedLocked(&content.Work{ID: work.ID, OwnerID: work.OwnerID, CoverURL: updates[0].CoverURL}, updates[0].Pages); err != nil {
			return nil, err
		}
	} else {
		for _, review := range s.reviews {
			if review.WorkID != work.ID || review.Status != "pending" {
				continue
			}
			review.Status, review.Reason, review.ReviewedAt = "canceled", input.Reason, &work.UpdatedAt
			if job := s.jobsByID[review.MachineTaskID]; job != nil && !ai.IsTerminal(job.Status) && moderationJobMatchesReview(job, review, work.OwnerID) {
				job.Status, job.CompletedAt = ai.JobCanceled, &work.UpdatedAt
				review.MachineStatus = ai.JobCanceled
				s.jobCanceled[job.ID] = true
			}
		}
	}
	for _, publication := range updates {
		value := publication
		s.publications[value.ID] = &value
	}
	s.works[work.ID] = work
	title, body, link, action := "作品已被下架", "《"+work.Title+"》已下架："+input.Reason, "/works", "admin.work.takedown"
	if input.Operation == "restore" {
		title, body, link, action = "作品已恢复公开", "《"+work.Title+"》已重新上架。", "/read/"+targetID, "admin.work.restore"
	} else if input.Operation == "report_takedown" {
		title, action = "作品已下架", "admin.work.report_takedown"
	}
	s.moderationNotificationMemoryLocked(work.OwnerID, "review", title, body, link)
	s.auditChangeLocked(actor, action, "work", work.ID, title+"《"+work.Title+"》："+input.Reason, map[string]any{"status": current.Status}, map[string]any{"status": work.Status, "reason": input.Reason, "publicationId": targetID})
	return work, nil
}

func moderationJobMatchesReview(job *ai.Job, review *admin.ReviewItem, ownerID string) bool {
	parameters, ok := job.Input["parameters"].(map[string]any)
	return ok && job.Capability == "moderation" && job.Cost == 0 && job.OwnerID == ownerID && job.WorkID == review.WorkID && job.Input["systemKind"] == "publication_moderation" && parameters["publicationId"] == review.PublicationID && parameters["reviewId"] == review.ID
}

func (s *Service) moderationNotificationMemoryLocked(userID, kind, title, body, link string) {
	if user := s.users[userID]; user != nil && user.DeletedAt == nil {
		s.addNotificationLocked(userID, kind, title, body, link)
	}
}

func (s *Service) loadModerationCommandMemory(actor identity.Actor, key string) (*community.ModerationCommandResult, error) {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: key})
	if err != nil || options.RequestKey == "" {
		return nil, apperr.BadRequest("请提供有效的原请求标识")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err = s.moderationActorLocked(actor, "")
	if err != nil {
		return nil, err
	}
	if !identity.HasAdminPermission(actor.Role, "reviews.write") && !identity.HasAdminPermission(actor.Role, "reports.write") {
		return nil, apperr.Forbidden("当前管理员无此内容操作权限")
	}
	value, ok := s.moderationCommands[actor.AdminID+":"+options.RequestKey]
	if !ok {
		return nil, nil
	}
	if !identity.HasAdminPermission(actor.Role, community.ModerationPermission(value.Operation)) {
		return nil, apperr.Forbidden("当前管理员无此原操作权限")
	}
	result := copyValue(value.ModerationCommandResult)
	return &result, nil
}
