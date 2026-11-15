package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) AdminExportJobArtifactContext(ctx context.Context, actor identity.Actor, jobID string) (*media.Artifact, []byte, error) {
	s.mu.RLock()
	repository := s.artifactStore
	s.mu.RUnlock()
	if repository == nil {
		return s.AdminExportJobArtifact(actor, jobID)
	}
	job, err := s.AdminExportJobContext(ctx, actor, jobID)
	if err != nil {
		return nil, nil, err
	}
	if job.Status != "succeeded" || job.ArtifactID == "" {
		return nil, nil, apperr.Conflict("导出任务尚未完成")
	}
	stored, err := repository.LoadAdminArtifact(ctx, actor, job.ArtifactID)
	if err != nil {
		return nil, nil, repositoryReadError(err)
	}
	if stored.ID != job.ArtifactID || stored.Size != job.Size || stored.Name != job.FileName {
		return nil, nil, apperr.ServiceUnavailable("导出产物与已提交任务不一致")
	}
	body, err := s.readStoredArtifact(stored)
	return &stored.Artifact, body, err
}
