package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var adminExportTables = map[string]bool{
	"users": true, "orders": true, "ledger": true, "audits": true, "works": true, "feedback": true,
}

func (s *Service) StartAdminExportJob(actor identity.Actor, table string) (*admin.ExportJob, error) {
	return s.CreateAdminExportJob(actor, table, "")
}

func (s *Service) CreateAdminExportJob(actor identity.Actor, table, requestKey string) (*admin.ExportJob, error) {
	table = strings.ToLower(strings.TrimSpace(table))
	if !adminExportTables[table] {
		return nil, apperr.BadRequest("不支持的导出表，可选 users、orders、ledger、audits、works、feedback")
	}
	key, err := admin.RequestKey(requestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.contentAdminActorLocked(actor, "data.export")
	if err != nil {
		return nil, err
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		return nil, apperr.Internal("导出服务正在停止，请稍后重试")
	}
	for _, previous := range s.exportJobs {
		if key != "" && previous.RequestKey == key && previous.CreatedAdminID == actor.AdminID {
			if previous.Table != table {
				return nil, apperr.Conflict("请求标识已用于不同导出内容")
			}
			result := copyValue(*previous)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	job := &admin.ExportJob{
		ID: idgen.New("exp"), Table: table, Status: "queued",
		CreatedBy: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: now,
		CreatedAdminID: actor.AdminID, RequestKey: key,
		ArchiveRequested: strings.TrimSpace(s.cfg.ExportArchiveURL) != "",
	}
	s.exportJobs[job.ID] = job
	s.auditLocked(actor, "admin.export.job.create", "export_job", job.ID, "创建异步导出任务："+table)
	s.markDirtyLocked()
	result := copyValue(*job)
	if s.stateStore == nil {
		s.background.Add(1)
		go func() {
			defer s.background.Done()
			if err := s.runAdminExport(s.ctx, nil, admin.DispatchLease{TargetID: result.ID}, actor); err != nil && s.logger != nil {
				s.logger.Warn("in-memory export interrupted", "job", result.ID)
			}
		}()
	}
	return &result, nil
}

type stagedExport struct {
	job   admin.ExportJob
	actor identity.Actor
	body  []byte
}

func (s *Service) dispatchExport(queue admin.DispatchQueue, lease admin.DispatchLease) error {
	return s.runAdminExport(s.ctx, queue, lease, identity.Actor{})
}

func (s *Service) runAdminExport(ctx context.Context, queue admin.DispatchQueue, lease admin.DispatchLease, actor identity.Actor) error {
	stage := stagedExport{actor: actor}
	preparation := ctx
	if queue != nil {
		preparation = database.WithDispatchStep(ctx, lease, "")
	}
	var failure string
	err := s.runBackgroundStateStepContext(preparation, "prepare export", func() error {
		var err error
		failure, err = s.stageAdminExport(&stage, lease)
		return err
	})
	if err != nil {
		return err
	}
	if failure == "" && !lease.Recorded {
		if lease.Attempts > admin.MaxDispatchAttempts {
			failure = "导出归档结果未确认，请核对归档服务"
		} else if stage.job.ArchiveRequested {
			lease.URL, err = s.archiveExport(ctx, stage.job.ID, stage.job.Table, stage.job.FileName, stage.body)
			if err != nil {
				if queue != nil && lease.Attempts < admin.MaxDispatchAttempts {
					return err
				}
				failure = "导出产物归档失败，请联系管理员核对归档服务"
			}
		}
		if failure == "" && queue != nil {
			if err := recordDispatch(ctx, queue, lease, lease.URL); err != nil {
				return err
			}
		}
	}
	return s.finishAdminExport(ctx, lease, stage, failure)
}

// 先持久化同一份 CSV 和摘要，恢复时只读取原文件，避免同键上传两次不同内容。
func (s *Service) stageAdminExport(stage *stagedExport, lease admin.DispatchLease) (string, error) {
	s.mu.Lock()
	job := s.exportJobs[lease.TargetID]
	if job == nil || (job.Status != "queued" && job.Status != "running") {
		s.mu.Unlock()
		return "", fmt.Errorf("export job is not active")
	}
	stage.job = *job
	if stage.actor.AdminID == "" {
		stage.actor = identity.Actor{AdminID: job.CreatedAdminID, RequestID: job.ID}
	}
	actor, err := s.contentAdminActorLocked(stage.actor, "data.export")
	if err != nil || actor.AdminID != job.CreatedAdminID {
		s.mu.Unlock()
		return "导出期间权限发生变化", nil
	}
	stage.actor = actor
	if job.Status == "running" {
		defer s.mu.Unlock()
		if job.ArtifactID == "" {
			return "旧任务缺少归档凭据，请核对原结果后重新导出", nil
		}
		artifact := s.artifacts[job.ArtifactID]
		if artifact == nil || artifact.OwnerID != job.CreatedAdminID || artifact.Status != "ready" || artifact.Name != job.FileName ||
			artifact.Size != job.Size || int64(len(artifact.Body)) != job.Size || !artifact.ExpiresAt.After(time.Now()) {
			return "原导出文件已过期或不完整，请重新导出", nil
		}
		digest := sha256.Sum256(artifact.Body)
		if artifact.Hash == "" || hex.EncodeToString(digest[:]) != artifact.Hash {
			return "原导出文件校验失败，请重新导出", nil
		}
		stage.body = append([]byte(nil), artifact.Body...)
		return "", nil
	}
	s.mu.Unlock()
	body, filename, err := s.AdminExportCSV(actor, stage.job.Table)
	if err != nil {
		return "导出数据失败，请核对当前权限后重试", nil
	}
	now := time.Now().UTC()
	digest := sha256.Sum256(body)
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID: idgen.New("art"), OwnerID: actor.AdminID, Name: filename, MimeType: "text/csv; charset=utf-8",
			Size: int64(len(body)), URL: s.absoluteURL("/api/admin/v1/export-jobs/" + stage.job.ID + "/download"),
			Status: "ready", ExpiresAt: now.Add(24 * time.Hour), CreatedAt: now,
		},
		Body: body, Hash: hex.EncodeToString(digest[:]),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	job = s.exportJobs[stage.job.ID]
	if job == nil || job.Status != "queued" {
		return "", fmt.Errorf("export job changed during preparation")
	}
	if lease.Legacy {
		job.ArchiveRequested = strings.TrimSpace(s.cfg.ExportArchiveURL) != ""
	}
	job.StartedAt, job.Status = timePtr(now), "running"
	job.FileName, job.Size, job.ArtifactID = filename, artifact.Size, artifact.ID
	s.artifacts[artifact.ID] = artifact
	stage.job, stage.body = *job, body
	s.markDirtyLocked()
	return "", nil
}

func (s *Service) finishAdminExport(ctx context.Context, lease admin.DispatchLease, stage stagedExport, failure string) error {
	// 在持有写入口后重新检查权限，把最终业务状态与队列确认绑定到同一个提交。
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	release, err := s.BeginStateMutation(ctx)
	if err != nil {
		return err
	}
	defer release()
	s.mu.Lock()
	job := s.exportJobs[stage.job.ID]
	if job == nil || (job.Status != "running" && job.Status != "queued") || job.ArtifactID != stage.job.ArtifactID {
		s.mu.Unlock()
		return fmt.Errorf("staged export no longer matches the job")
	}
	actor, permissionErr := s.contentAdminActorLocked(stage.actor, "data.export")
	if permissionErr != nil {
		failure = "导出期间权限发生变化"
	}
	job.CompletedAt = timePtr(time.Now().UTC())
	outcome := "delivered"
	if failure != "" {
		outcome = "failed"
		job.Status, job.Error = "failed", failure
	} else {
		job.Status, job.ArchiveURL = "succeeded", lease.URL
		s.auditLocked(actor, "admin.export.job.complete", "export_job", job.ID,
			fmt.Sprintf("异步导出 %s 完成，%d 字节", job.Table, job.Size))
	}
	s.markDirtyLocked()
	s.mu.Unlock()
	if lease.Key != "" {
		ctx = database.WithDispatchStep(ctx, lease, outcome)
	}
	return s.Persist(ctx)
}

func (s *Service) AdminExportJobs(actor identity.Actor, status string) ([]admin.ExportJob, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.contentAdminActorLocked(actor, "data.export"); err != nil {
		return nil, err
	}
	result := make([]admin.ExportJob, 0, len(s.exportJobs))
	for _, job := range s.exportJobs {
		if status != "" && status != "all" && job.Status != status {
			continue
		}
		result = append(result, copyValue(*job))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

func (s *Service) AdminExportJob(actor identity.Actor, jobID string) (*admin.ExportJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.contentAdminActorLocked(actor, "data.export"); err != nil {
		return nil, err
	}
	job := s.exportJobs[jobID]
	if job == nil {
		return nil, apperr.NotFound("导出任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) AdminExportJobArtifact(actor identity.Actor, jobID string) (*media.Artifact, []byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.contentAdminActorLocked(actor, "data.export"); err != nil {
		return nil, nil, err
	}
	job := s.exportJobs[jobID]
	if job == nil {
		return nil, nil, apperr.NotFound("导出任务不存在")
	}
	if job.Status != "succeeded" || job.ArtifactID == "" {
		return nil, nil, apperr.Conflict("导出任务尚未完成")
	}
	artifact := s.artifacts[job.ArtifactID]
	if artifact == nil || artifact.ExpiresAt.Before(time.Now().UTC()) {
		return nil, nil, apperr.NotFound("导出产物已过期")
	}
	if artifact.Size != int64(len(artifact.Body)) || artifact.Status != "ready" {
		return nil, nil, apperr.Internal("导出产物读取不完整，请重新创建导出任务")
	}
	meta := artifact.Artifact
	return &meta, append([]byte(nil), artifact.Body...), nil
}
