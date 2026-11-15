package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
)

func (s *Service) generatedFileCleanupLoop() {
	defer s.background.Done()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.cleanupGeneratedFile()
		}
	}
}

func (s *Service) cleanupGeneratedFile() {
	repository, ok := s.stateStore.(media.GeneratedFileRepository)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	file, err := repository.ClaimGeneratedFileCleanup(ctx, time.Minute)
	if err != nil || file == nil {
		return
	}
	if err := s.runStateStep(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if file.Kind == "artifact" {
			for id, artifact := range s.artifacts {
				if artifact != nil && !artifact.ExpiresAt.After(time.Now().UTC()) {
					delete(s.artifacts, id)
					s.markDirtyLocked()
				}
			}
		}
		return nil
	}); err != nil {
		return
	}
	name := filepath.Join(s.cfg.UploadDir, filepath.FromSlash(file.StorageKey))
	body, err := s.readUploadFile(name, 128<<20)
	if err == nil {
		digest := sha256.Sum256(body)
		if int64(len(body)) != file.Size || hex.EncodeToString(digest[:]) != file.Hash {
			err = errors.New("registered file content differs")
		} else {
			err = s.removeUploadFile(name)
		}
	} else if os.IsNotExist(err) {
		err = nil
	}
	failure := ""
	if err != nil {
		failure = "文件清理失败，已保留重试记录"
	}
	settle, settleCancel := context.WithTimeout(context.WithoutCancel(s.ctx), 5*time.Second)
	defer settleCancel()
	if repository.FinishGeneratedFileCleanup(settle, *file, failure) != nil && s.logger != nil {
		s.logger.Warn("generated file cleanup acknowledgement unconfirmed")
	}
}

func (s *Service) writeLocalGeneratedFile(ownerID, assetID, kind, name, url string, body []byte) error {
	root, err := filepath.Abs(s.cfg.UploadDir)
	if err != nil {
		return err
	}
	target, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(body)
	record := media.GeneratedFile{StorageKey: filepath.ToSlash(relative), Kind: kind, OwnerID: ownerID, ResourceID: assetID, URL: url, Hash: hex.EncodeToString(digest[:]), Size: int64(len(body))}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.writeGeneratedFile(ctx, record, target, body)
}

func (s *Service) writeGeneratedFile(ctx context.Context, record media.GeneratedFile, name string, body []byte) error {
	write := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		files := media.LocalFiles{Directory: s.cfg.UploadDir}
		current, err := files.Read(name, 128<<20)
		if err == nil {
			digest := sha256.Sum256(current)
			if int64(len(current)) != record.Size || hex.EncodeToString(digest[:]) != record.Hash {
				return errors.New("registered file content differs")
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		return files.Write(name, body)
	}
	if repository, ok := s.stateStore.(media.GeneratedFileRepository); ok {
		return repository.WriteGeneratedFile(ctx, record, write)
	}
	return write()
}
