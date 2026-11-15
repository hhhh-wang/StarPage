package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/notary"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type notarizedSnapshot = notary.Snapshot

func (s *Service) CreateNotary(userID, workID string) (*notary.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.cfg.NotarySigningKey) == "" {
		return nil, apperr.Internal("存证签名服务尚未配置")
	}
	work, appErr := s.currentWorkLocked(userID, workID)
	if appErr != nil {
		return nil, appErr
	}
	if work.Status != content.StatusPublished {
		return nil, apperr.BadRequest("只有已发布作品可以申请数字存证")
	}
	publication := s.latestPublishedLocked(workID)
	if publication == nil {
		return nil, apperr.NotFound("未找到可存证的发布快照")
	}
	for _, record := range s.notaries {
		if record.PublicationID == publication.ID && record.Status == "active" {
			result := copyValue(*record)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	certificateNo := "SP-" + now.Format("2006") + "-" + strings.ToUpper(strings.ReplaceAll(idgen.New("cert"), "-", ""))
	contentHash, err := notary.HashPublication(*publication)
	if err != nil {
		return nil, apperr.Internal("生成存证快照失败")
	}
	record := &notary.Record{
		ID:              idgen.New("ntr"),
		CertificateNo:   certificateNo,
		WorkID:          workID,
		PublicationID:   publication.ID,
		OwnerID:         userID,
		OwnerName:       work.OwnerName,
		Title:           publication.Title,
		Kind:            publication.Kind,
		ContentHash:     contentHash,
		HashAlgorithm:   "SHA-256",
		SignatureMethod: "HMAC-SHA256",
		Issuer:          "StarPage 星页数字作品存证",
		Status:          "active",
		IssuedAt:        now,
		VerificationURL: s.absoluteURL("/api/public/v1/notary/" + certificateNo),
	}
	record.Signature = s.notarySignature(*record)
	s.notaries[certificateNo] = record
	s.addNotificationLocked(userID, "system", "作品数字存证已生成", "《"+publication.Title+"》已生成可验证的数字存证证书。", "/works")
	s.auditLocked(actorFromUser(userID, work.OwnerName), "notary.create", "publication", publication.ID, "生成数字存证 "+certificateNo)
	s.markDirtyLocked()
	result := copyValue(*record)
	return &result, nil
}

func (s *Service) cachedNotary(userID, workID string) (*notary.Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	if record := s.latestNotaryLocked(workID); record != nil {
		result := copyValue(*record)
		return &result, nil
	}
	return nil, nil
}

func (s *Service) cachedNotaryVerification(certificateNo string) (*notary.Verification, error) {
	certificateNo = strings.TrimSpace(certificateNo)
	s.mu.RLock()
	defer s.mu.RUnlock()
	record := s.notaries[certificateNo]
	if record == nil {
		return nil, apperr.NotFound("存证证书不存在")
	}
	snapshotHash := ""
	available, metadataMatches, readable := false, false, false
	if publication := s.publications[record.PublicationID]; publication != nil {
		hash, err := notary.HashPublication(*publication)
		if err == nil {
			snapshotHash = hash
			available = true
		}
		metadataMatches = notary.MatchesPublication(*record, *publication)
		readable = s.publicationVisibleLocked(publication)
	}
	result := notary.Verify(copyValue(*record), s.cfg.NotarySigningKey, snapshotHash, available, metadataMatches, readable)
	return &result, nil
}

func (s *Service) DownloadNotaryCertificate(userID, workID string) (*media.Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	record := s.latestNotaryLocked(workID)
	if record == nil {
		return nil, apperr.NotFound("请先申请数字存证")
	}
	name := record.CertificateNo + "-数字存证.json"
	for _, existing := range s.artifacts {
		if existing.Artifact.OwnerID == userID && existing.Artifact.Name == name && existing.Artifact.Status == "ready" && existing.Artifact.ExpiresAt.After(time.Now()) {
			result := copyValue(existing.Artifact)
			return &result, nil
		}
	}
	payload, err := json.MarshalIndent(map[string]any{
		"schemaVersion": 1,
		"certificate":   record,
		"verification": map[string]any{
			"url":              record.VerificationURL,
			"hashAlgorithm":    record.HashAlgorithm,
			"signatureMethod":  record.SignatureMethod,
			"instruction":      "调用验证接口后，服务端会重新计算发布快照哈希并验证签名。",
			"generatedLocally": true,
		},
	}, "", "  ")
	if err != nil {
		return nil, apperr.Internal("生成存证证书失败")
	}
	now := time.Now().UTC()
	artifactID := idgen.New("art")
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID:        artifactID,
			OwnerID:   userID,
			Name:      name,
			MimeType:  "application/json; charset=utf-8",
			Size:      int64(len(payload)),
			URL:       s.absoluteURL("/api/v1/artifacts/" + artifactID + "/download"),
			Status:    "ready",
			ExpiresAt: now.Add(30 * 24 * time.Hour),
			CreatedAt: now,
		},
		Body: payload,
	}
	s.artifacts[artifactID] = artifact
	s.markDirtyLocked()
	result := copyValue(artifact.Artifact)
	return &result, nil
}

func (s *Service) notarySignature(record notary.Record) string {
	return notary.Signature(record, s.cfg.NotarySigningKey)
}

func (s *Service) latestNotaryLocked(workID string) *notary.Record {
	var latest *notary.Record
	for _, record := range s.notaries {
		if record.WorkID != workID || record.Status != "active" {
			continue
		}
		if latest == nil || record.IssuedAt.After(latest.IssuedAt) || record.IssuedAt.Equal(latest.IssuedAt) && record.CertificateNo < latest.CertificateNo {
			latest = record
		}
	}
	return latest
}

func (s *Service) latestPublishedLocked(workID string) *editor.Publication {
	var latest *editor.Publication
	for _, publication := range s.publications {
		if publication.WorkID != workID || publication.Status != content.StatusPublished {
			continue
		}
		if latest == nil || editor.NewerPublication(*publication, *latest) {
			latest = publication
		}
	}
	return latest
}

func actorFromUser(userID, displayName string) identity.Actor {
	return identity.Actor{UserID: userID, DisplayName: displayName}
}
