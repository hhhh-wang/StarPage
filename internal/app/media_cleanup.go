package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
)

func (s *Service) assetCleanupLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			for range 10 {
				processed, err := s.processAssetCleanup(s.ctx)
				if err != nil {
					s.logger.Error("asset cleanup failed", "error", "storage cleanup could not be confirmed")
					break
				}
				if !processed {
					break
				}
			}
		}
	}
}

func (s *Service) processAssetCleanup(parent context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	job, err := s.mediaStore.ClaimAssetCleanup(ctx, time.Minute)
	if err != nil || job == nil {
		return false, err
	}
	failure := ""
	if strings.HasPrefix(job.StorageKey, "object:") {
		err = s.deleteStorageKey(job.StorageKey)
	} else {
		err = s.removeUploadFile(job.StorageKey)
	}
	if err == nil {
		for _, extension := range []string{".avif", ".webp", ".jpg"} {
			if err = s.removeUploadFile(filepath.Join(s.cfg.UploadDir, "generated-thumbnails", job.AssetID+"-thumb"+extension)); err != nil {
				break
			}
		}
	}
	if err != nil {
		failure = "文件清理失败，将保留记录并重试"
	}
	if finishErr := s.mediaStore.FinishAssetCleanup(ctx, *job, failure); finishErr != nil {
		return true, finishErr
	}
	return true, err
}

func (s *Service) removeUploadFile(path string) error {
	return (media.LocalFiles{Directory: s.cfg.UploadDir}).Remove(path)
}
