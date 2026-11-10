package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type DirectUploadTicket struct {
	TicketID  string            `json:"ticketId"`
	Signature string            `json:"signature"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expiresAt"`
	MaxBytes  int64             `json:"maxBytes"`
}

type objectStoragePresignResponse struct {
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

func (s *Service) CreateDirectUploadTicket(ownerID, filename, contentType string, size int64) (*DirectUploadTicket, error) {
	if strings.TrimSpace(s.cfg.ObjectStorageBrokerURL) == "" {
		return nil, apperr.BadRequest("对象存储直传尚未配置")
	}
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	extension, allowed := allowedUploadTypes[contentType]
	if !allowed {
		return nil, apperr.BadRequest("不支持的文件类型")
	}
	if size <= 0 {
		return nil, apperr.BadRequest("文件大小无效")
	}
	maxBytes := s.uploadMaxBytes()
	if size > maxBytes {
		return nil, apperr.BadRequest(fmt.Sprintf("单个文件不能超过 %dMB", maxBytes/(1024*1024)))
	}
	s.mu.RLock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		s.mu.RUnlock()
		return nil, appErr
	}
	organizationID := user.OrganizationID
	s.mu.RUnlock()
	assetID := idgen.New("ast")
	keyParts := []string{"assets"}
	if organizationID != "" {
		keyParts = append(keyParts, "organizations", organizationID)
	} else {
		keyParts = append(keyParts, "users")
	}
	keyParts = append(keyParts, ownerID, assetID+extension)
	objectKey := path.Join(keyParts...)
	payload, err := s.requestObjectStorage(context.Background(), http.MethodPost, "/v1/direct-uploads", map[string]any{
		"key": objectKey, "filename": strings.TrimSpace(filename), "contentType": contentType,
		"size": size, "ownerId": ownerID, "organizationId": organizationID,
	})
	if err != nil {
		return nil, apperr.Internal("对象存储直传签名失败：" + err.Error())
	}
	var signed objectStoragePresignResponse
	if err := json.Unmarshal(payload, &signed); err != nil || strings.TrimSpace(signed.UploadURL) == "" {
		return nil, apperr.Internal("对象存储直传签名响应无效")
	}
	if signed.Method == "" {
		signed.Method = http.MethodPut
	}
	if signed.Method != http.MethodPut && signed.Method != http.MethodPost {
		return nil, apperr.Internal("对象存储直传方法不受支持")
	}
	if signed.ExpiresAt.IsZero() {
		signed.ExpiresAt = time.Now().UTC().Add(10 * time.Minute)
	}
	ticketID, signature := s.uploadTickets.issueDirect(ownerID, filename, contentType, size, objectKey, assetID)
	return &DirectUploadTicket{
		TicketID: ticketID, Signature: signature, UploadURL: signed.UploadURL,
		Method: signed.Method, Headers: signed.Headers, ExpiresAt: signed.ExpiresAt,
		MaxBytes: size,
	}, nil
}

func (s *Service) CompleteDirectUpload(ownerID, ticketID, signature string, declaredSize int64) (*media.Asset, error) {
	claim, err := s.uploadTickets.consume(ticketID, signature)
	if err != nil {
		return nil, err
	}
	if claim.OwnerID != ownerID {
		return nil, apperr.Forbidden("上传凭证不属于当前账号")
	}
	if claim.ObjectKey == "" || claim.AssetID == "" || claim.ContentType == "" {
		return nil, apperr.Unauthorized("上传凭证无效")
	}
	body, readErr := s.fetchStoredObject(claim.ObjectKey)
	if readErr != nil {
		return nil, apperr.BadRequest("对象存储文件尚不可用：" + readErr.Error())
	}
	if len(body) == 0 || int64(len(body)) > claim.MaxBytes {
		return nil, apperr.BadRequest("上传文件大小超出凭证限制")
	}
	if declaredSize > 0 && int64(len(body)) != declaredSize {
		return nil, apperr.BadRequest("上传文件大小与声明不一致")
	}
	kind := uploadMediaKind(claim.ContentType)
	externalRisk, externalReason, moderationErr := s.moderateExternal(kind, "", "", claim.ContentType, body)
	if moderationErr != nil {
		s.logger.Warn("external media moderation unavailable", "error", moderationErr, "storage", "object")
	}
	if externalRisk == "blocked" {
		_ = s.deleteStoredObject(claim.ObjectKey)
		return nil, apperr.Forbidden("内容安全审核未通过：" + firstNonEmpty(externalReason, "文件已被安全策略拒绝"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(ownerID)
	if appErr != nil {
		return nil, appErr
	}
	if err := s.checkUserWriteAllowedLocked(ownerID); err != nil {
		return nil, err
	}
	if err := s.requireGuardianScopeLocked(user, "data_processing", "素材上传与数据处理"); err != nil {
		return nil, err
	}
	if protectedMinor(user) && !s.minorPolicyLocked(user).AllowUpload {
		return nil, apperr.Forbidden("学校当前未成年人策略不允许学生自行上传素材")
	}
	if protectedMinor(user) && moderationRiskRank(externalRisk) >= moderationRiskRank("high") {
		return nil, apperr.Forbidden("儿童安全审核未通过：" + firstNonEmpty(externalReason, "供应商检测到高风险素材"))
	}
	return s.createUploadedAssetLocked(user, claim.AssetID, claim.Filename, "object:"+claim.ObjectKey, claim.ContentType, body, externalRisk, externalReason)
}

func (s *Service) uploadMaxBytes() int64 {
	if s.settings != nil && s.settings.UploadMaxMB > 0 {
		return int64(s.settings.UploadMaxMB) * 1024 * 1024
	}
	return 10 * 1024 * 1024
}

func uploadMediaKind(contentType string) string {
	switch {
	case strings.HasPrefix(contentType, "image/"):
		return media.KindImage
	case strings.HasPrefix(contentType, "audio/"):
		return media.KindAudio
	case strings.HasPrefix(contentType, "video/"):
		return media.KindVideo
	default:
		return media.KindFile
	}
}

func (s *Service) requestObjectStorage(ctx context.Context, method, requestPath string, payload any) ([]byte, error) {
	endpoint := strings.TrimRight(s.cfg.ObjectStorageBrokerURL, "/") + requestPath
	var reader io.Reader
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token := strings.TrimSpace(s.cfg.ObjectStorageBrokerToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("object storage broker returned %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	return io.ReadAll(io.LimitReader(response.Body, 16<<20))
}

func (s *Service) fetchStoredObject(key string) ([]byte, error) {
	query := url.Values{"key": []string{key}}
	return s.requestObjectStorage(context.Background(), http.MethodGet, "/v1/objects?"+query.Encode(), nil)
}

func (s *Service) deleteStoredObject(key string) error {
	query := url.Values{"key": []string{key}}
	_, err := s.requestObjectStorage(context.Background(), http.MethodDelete, "/v1/objects?"+query.Encode(), nil)
	return err
}

func (s *Service) readStorageKey(key string) ([]byte, error) {
	if objectKey, ok := strings.CutPrefix(key, "object:"); ok {
		return s.fetchStoredObject(objectKey)
	}
	return os.ReadFile(filepath.Clean(key))
}

func (s *Service) deleteStorageKey(key string) error {
	if objectKey, ok := strings.CutPrefix(key, "object:"); ok {
		return s.deleteStoredObject(objectKey)
	}
	return os.Remove(filepath.Clean(key))
}
