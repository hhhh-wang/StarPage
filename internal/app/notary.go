package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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

type notarizedSnapshot struct {
	SchemaVersion int           `json:"schemaVersion"`
	WorkID        string        `json:"workId"`
	PublicationID string        `json:"publicationId"`
	Title         string        `json:"title"`
	Summary       string        `json:"summary"`
	AuthorID      string        `json:"authorId"`
	Kind          string        `json:"kind"`
	Revision      int64         `json:"revision"`
	Pages         []editor.Page `json:"pages"`
	PublishedAt   *time.Time    `json:"publishedAt,omitempty"`
}

func (s *Service) CreateNotary(userID, workID string) (*notary.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	snapshot := notarizedSnapshot{
		SchemaVersion: 1,
		WorkID:        publication.WorkID,
		PublicationID: publication.ID,
		Title:         publication.Title,
		Summary:       publication.Summary,
		AuthorID:      publication.AuthorID,
		Kind:          publication.Kind,
		Revision:      publication.Revision,
		Pages:         copyValue(publication.Pages),
		PublishedAt:   publication.PublishedAt,
	}
	body, err := json.Marshal(snapshot)
	if err != nil {
		return nil, apperr.Internal("生成存证快照失败")
	}
	hash := sha256.Sum256(body)
	contentHash := hex.EncodeToString(hash[:])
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
	result := copyValue(*record)
	return &result, nil
}

func (s *Service) GetNotary(userID, workID string) (*notary.Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	for _, record := range s.notaries {
		if record.WorkID == workID && record.Status == "active" {
			result := copyValue(*record)
			return &result, nil
		}
	}
	return nil, nil
}

func (s *Service) VerifyNotary(certificateNo string) (*notary.Verification, error) {
	certificateNo = strings.TrimSpace(certificateNo)
	s.mu.RLock()
	defer s.mu.RUnlock()
	record := s.notaries[certificateNo]
	if record == nil {
		return nil, apperr.NotFound("存证证书不存在")
	}
	signatureValid := hmac.Equal([]byte(record.Signature), []byte(s.notarySignature(*record)))
	contentMatches := false
	message := "签名有效，但当前无法读取发布快照"
	if publication := s.publications[record.PublicationID]; publication != nil {
		body, err := json.Marshal(notarizedSnapshot{
			SchemaVersion: 1,
			WorkID:        publication.WorkID,
			PublicationID: publication.ID,
			Title:         publication.Title,
			Summary:       publication.Summary,
			AuthorID:      publication.AuthorID,
			Kind:          publication.Kind,
			Revision:      publication.Revision,
			Pages:         publication.Pages,
			PublishedAt:   publication.PublishedAt,
		})
		if err == nil {
			hash := sha256.Sum256(body)
			contentMatches = hex.EncodeToString(hash[:]) == record.ContentHash
		}
	}
	valid := signatureValid && contentMatches
	if valid {
		message = "存证签名与发布快照哈希一致"
	} else if !signatureValid {
		message = "存证签名校验失败"
	} else if !contentMatches {
		message = "发布快照与存证哈希不一致"
	}
	recordCopy := copyValue(*record)
	return &notary.Verification{
		Valid:              valid,
		ContentHashMatches: contentMatches,
		SignatureValid:     signatureValid,
		Message:            message,
		Certificate:        recordCopy,
	}, nil
}

func (s *Service) DownloadNotaryCertificate(userID, workID string) (*media.Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentWorkLocked(userID, workID); appErr != nil {
		return nil, appErr
	}
	var record *notary.Record
	for _, candidate := range s.notaries {
		if candidate.WorkID == workID && candidate.Status == "active" {
			record = candidate
			break
		}
	}
	if record == nil {
		return nil, apperr.NotFound("请先申请数字存证")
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
			Name:      record.CertificateNo + "-数字存证.json",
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
	result := copyValue(artifact.Artifact)
	return &result, nil
}

func (s *Service) notarySignature(record notary.Record) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.NotarySigningKey))
	_, _ = mac.Write([]byte(strings.Join([]string{
		record.CertificateNo,
		record.ContentHash,
		record.IssuedAt.UTC().Format(time.RFC3339Nano),
		record.Issuer,
		record.OwnerID,
		record.PublicationID,
	}, "|")))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) latestPublishedLocked(workID string) *editor.Publication {
	var latest *editor.Publication
	for _, publication := range s.publications {
		if publication.WorkID != workID || publication.Status != content.StatusPublished {
			continue
		}
		if latest == nil || publication.Revision > latest.Revision {
			latest = publication
		}
	}
	return latest
}

func actorFromUser(userID, displayName string) identity.Actor {
	return identity.Actor{UserID: userID, DisplayName: displayName}
}
