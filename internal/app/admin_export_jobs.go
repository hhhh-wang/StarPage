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
	table = strings.ToLower(strings.TrimSpace(table))
	if !adminExportTables[table] {
		return nil, apperr.BadRequest("不支持的导出表，可选 users、orders、ledger、audits、works、feedback")
	}
	now := time.Now().UTC()
	job := &admin.ExportJob{
		ID: idgen.New("exp"), Table: table, Status: "queued",
		CreatedBy: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: now,
	}
	s.mu.Lock()
	s.exportJobs[job.ID] = job
	s.auditLocked(actor, "admin.export.job.create", "export_job", job.ID, "创建异步导出任务："+table)
	s.markDirtyLocked()
	result := copyValue(*job)
	s.background.Add(1)
	go s.runAdminExportJob(job.ID, table, actor)
	s.mu.Unlock()
	return &result, nil
}

func (s *Service) runAdminExportJob(jobID, table string, actor identity.Actor) {
	defer s.background.Done()
	now := time.Now().UTC()
	s.mu.Lock()
	job := s.exportJobs[jobID]
	if job == nil {
		s.mu.Unlock()
		return
	}
	job.Status = "running"
	job.StartedAt = &now
	s.markDirtyLocked()
	s.mu.Unlock()

	body, filename, err := s.AdminExportCSV(actor, table)
	if err != nil {
		s.mu.Lock()
		if latest := s.exportJobs[jobID]; latest != nil {
			latest.Status = "failed"
			latest.Error = err.Error()
			latest.CompletedAt = timePtr(time.Now().UTC())
			s.markDirtyLocked()
		}
		s.mu.Unlock()
		return
	}
	archiveURL := ""
	if strings.TrimSpace(s.cfg.ExportArchiveURL) != "" {
		archiveURL, err = s.archiveExport(s.ctx, jobID, table, filename, body)
		if err != nil {
			s.mu.Lock()
			if latest := s.exportJobs[jobID]; latest != nil {
				latest.Status = "failed"
				latest.Error = "导出产物归档失败：" + err.Error()
				latest.CompletedAt = timePtr(time.Now().UTC())
				s.markDirtyLocked()
			}
			s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.artifacts[artifactID] = artifact
	if latest := s.exportJobs[jobID]; latest != nil {
		latest.Status = "succeeded"
		latest.FileName = filename
		latest.Size = int64(len(body))
		latest.ArtifactID = artifactID
		latest.ArchiveURL = archiveURL
		latest.CompletedAt = &completedAt
	}
	s.auditLocked(actor, "admin.export.job.complete", "export_job", jobID,
		fmt.Sprintf("异步导出 %s 完成，%d 字节", table, len(body)))
	s.markDirtyLocked()
}

func (s *Service) AdminExportJobs(status string) []admin.ExportJob {
	status = strings.ToLower(strings.TrimSpace(status))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]admin.ExportJob, 0, len(s.exportJobs))
	for _, job := range s.exportJobs {
		if status != "" && status != "all" && job.Status != status {
			continue
		}
		result = append(result, copyValue(*job))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) AdminExportJob(jobID string) (*admin.ExportJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job := s.exportJobs[jobID]
	if job == nil {
		return nil, apperr.NotFound("导出任务不存在")
	}
	result := copyValue(*job)
	return &result, nil
}

func (s *Service) AdminExportJobArtifact(jobID string) (*media.Artifact, []byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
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
	meta := artifact.Artifact
	return &meta, append([]byte(nil), artifact.Body...), nil
}
