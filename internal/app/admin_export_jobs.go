package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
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
	}
	s.exportJobs[job.ID] = job
	s.auditLocked(actor, "admin.export.job.create", "export_job", job.ID, "创建异步导出任务："+table)
	s.markDirtyLocked()
	result := copyValue(*job)
	s.background.Add(1)
	go s.runAdminExportJob(job.ID, table, actor)
	return &result, nil
}

func (s *Service) runAdminExportJob(jobID, table string, actor identity.Actor) {
	defer s.background.Done()
	var body []byte
	var filename string
	var exportErr error
	started := false
	if err := s.runBackgroundStateStep("admin export start", func() error {
		s.mu.Lock()
		job := s.exportJobs[jobID]
		if job == nil || job.Status != "queued" {
			s.mu.Unlock()
			return nil
		}
		now := time.Now().UTC()
		job.Status, job.StartedAt = "running", &now
		s.markDirtyLocked()
		s.mu.Unlock()
		started = true
		body, filename, exportErr = s.AdminExportCSV(actor, table)
		if exportErr != nil {
			s.mu.Lock()
			if latest := s.exportJobs[jobID]; latest != nil {
				latest.Status, latest.Error = "failed", "导出数据失败，请核对当前权限后重试"
				latest.CompletedAt = timePtr(time.Now().UTC())
				s.markDirtyLocked()
			}
			s.mu.Unlock()
		}
		return nil
	}); err != nil || !started || exportErr != nil {
		return
	}
	archiveURL := ""
	if strings.TrimSpace(s.cfg.ExportArchiveURL) != "" {
		var err error
		archiveURL, err = s.archiveExport(s.ctx, jobID, table, filename, body)
		if err != nil {
			_ = s.runBackgroundStateStep("admin export archive failure", func() error {
				s.mu.Lock()
				defer s.mu.Unlock()
				if latest := s.exportJobs[jobID]; latest != nil && latest.Status == "running" {
					latest.Status, latest.Error = "failed", "导出产物归档失败，请联系管理员核对归档服务"
					latest.CompletedAt = timePtr(time.Now().UTC())
					s.markDirtyLocked()
				}
				return nil
			})
			return
		}
	}
	completedAt := time.Now().UTC()
	artifactID := idgen.New("art")
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID: artifactID, OwnerID: firstNonEmpty(actor.AdminID, actor.UserID),
			Name: filename, MimeType: "text/csv; charset=utf-8", Size: int64(len(body)),
			URL:    s.absoluteURL("/api/admin/v1/export-jobs/" + jobID + "/download"),
			Status: "ready", ExpiresAt: completedAt.Add(24 * time.Hour), CreatedAt: completedAt,
		},
		Body: body,
	}
	_ = s.runBackgroundStateStep("admin export result", func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		latest := s.exportJobs[jobID]
		if latest == nil || latest.Status != "running" {
			return nil
		}
		actor, permissionErr := s.contentAdminActorLocked(actor, "data.export")
		if permissionErr != nil {
			latest.Status, latest.Error, latest.CompletedAt = "failed", "导出期间权限发生变化", &completedAt
			s.markDirtyLocked()
			return nil
		}
		s.artifacts[artifactID] = artifact
		latest.Status, latest.FileName, latest.Size = "succeeded", filename, int64(len(body))
		latest.ArtifactID, latest.ArchiveURL, latest.CompletedAt = artifactID, archiveURL, &completedAt
		s.auditLocked(actor, "admin.export.job.complete", "export_job", jobID,
			fmt.Sprintf("异步导出 %s 完成，%d 字节", table, len(body)))
		s.markDirtyLocked()
		return nil
	})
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
