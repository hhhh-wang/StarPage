package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) ArtifactContext(ctx context.Context, ownerID, id string) (*media.Artifact, []byte, error) {
	s.mu.RLock()
	repository := s.artifactStore
	s.mu.RUnlock()
	if repository != nil {
		stored, err := repository.LoadUserArtifact(ctx, ownerID, id)
		if err != nil {
			return nil, nil, repositoryReadError(err)
		}
		body, err := s.readStoredArtifact(stored)
		return &stored.Artifact, body, err
	}
	s.mu.RLock()
	_, err := s.currentUserLocked(ownerID)
	s.mu.RUnlock()
	if err != nil {
		return nil, nil, err
	}
	meta, body, found := s.Artifact(id)
	if !found || meta.OwnerID != ownerID {
		return nil, nil, apperr.NotFound("导出产物不存在或无权访问")
	}
	if meta.Size != int64(len(body)) || len(body) == 0 {
		return nil, nil, apperr.ServiceUnavailable("导出产物文件读取不完整")
	}
	return meta, body, nil
}

func (s *Service) readStoredArtifact(stored *media.StoredArtifact) ([]byte, error) {
	body, err := s.readUploadFile(filepath.Join(s.cfg.UploadDir, filepath.FromSlash(stored.StorageKey)), 128<<20)
	if err != nil || int64(len(body)) != stored.Size || len(body) == 0 {
		return nil, apperr.ServiceUnavailable("导出产物文件缺失或读取不完整")
	}
	if stored.Hash != "" {
		digest := sha256.Sum256(body)
		if hex.EncodeToString(digest[:]) != stored.Hash {
			return nil, apperr.ServiceUnavailable("导出产物内容与已提交记录不符")
		}
	}
	return body, nil
}
