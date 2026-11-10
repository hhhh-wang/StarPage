package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

// uploadTicketClaim is the signed payload of a direct-upload ticket. Keeping the
// limits inside the signature means the server never trusts client-declared
// type or size when the ticket is redeemed.
type uploadTicketClaim struct {
	TicketID     string   `json:"tid"`
	OwnerID      string   `json:"sub"`
	MaxBytes     int64    `json:"max"`
	ContentTypes []string `json:"cty"`
	ContentType  string   `json:"ct,omitempty"`
	ObjectKey    string   `json:"key,omitempty"`
	AssetID      string   `json:"aid,omitempty"`
	Filename     string   `json:"fn,omitempty"`
	DeclaredSize int64    `json:"size,omitempty"`
	ExpiresAt    int64    `json:"exp"`
}

type uploadTicketManager struct {
	mu      sync.Mutex
	secret  []byte
	ttl     time.Duration
	claimed map[string]time.Time
}

func newUploadTicketManager(secret string, ttl time.Duration) *uploadTicketManager {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &uploadTicketManager{secret: []byte(secret), ttl: ttl, claimed: map[string]time.Time{}}
}

func (m *uploadTicketManager) issue(ownerID, uploadURL string) *media.UploadTicket {
	now := time.Now().UTC()
	claim := uploadTicketClaim{
		TicketID:     idgen.New("upt"),
		OwnerID:      ownerID,
		MaxBytes:     10 * 1024 * 1024,
		ContentTypes: allowedUploadContentTypes(),
		ExpiresAt:    now.Add(m.ttl).Unix(),
	}
	body, _ := json.Marshal(claim)
	ticketID := "upt." + base64.RawURLEncoding.EncodeToString(body)
	signature := m.sign(claim)
	return &media.UploadTicket{
		UploadURL: uploadURL,
		Method:    "POST",
		Headers:   map[string]string{"X-Upload-Ticket": ticketID, "X-Upload-Signature": signature},
		AssetID:   "",
		MaxBytes:  claim.MaxBytes,
		ExpiresAt: time.Unix(claim.ExpiresAt, 0).UTC(),
	}
}

func (m *uploadTicketManager) issueDirect(ownerID, filename, contentType string, size int64, objectKey, assetID string) (string, string) {
	now := time.Now().UTC()
	claim := uploadTicketClaim{
		TicketID: idgen.New("upt"), OwnerID: ownerID, MaxBytes: size,
		ContentTypes: []string{contentType}, ContentType: contentType,
		ObjectKey: objectKey, AssetID: assetID, Filename: filename, DeclaredSize: size,
		ExpiresAt: now.Add(m.ttl).Unix(),
	}
	body, _ := json.Marshal(claim)
	ticketID := "upt." + base64.RawURLEncoding.EncodeToString(body)
	signature := m.sign(claim)
	return ticketID, signature
}

func (m *uploadTicketManager) consume(ticketID, signature string) (*uploadTicketClaim, *apperr.Error) {
	ticketID = strings.TrimSpace(ticketID)
	signature = strings.TrimSpace(signature)
	if ticketID == "" || signature == "" {
		return nil, apperr.Unauthorized("缺少上传凭证")
	}
	claim, err := m.verify(ticketID, signature)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, expiresAt := range m.claimed {
		if expiresAt.Before(now) {
			delete(m.claimed, id)
		}
	}
	if _, used := m.claimed[claim.TicketID]; used {
		return nil, apperr.Conflict("上传凭证已使用，请重新获取")
	}
	m.claimed[claim.TicketID] = time.Unix(claim.ExpiresAt, 0).UTC()
	return claim, nil
}

func (m *uploadTicketManager) sign(claim uploadTicketClaim) string {
	body, _ := json.Marshal(claim)
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(body)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *uploadTicketManager) verify(ticketID, signature string) (*uploadTicketClaim, *apperr.Error) {
	decoded, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || len(decoded) != sha256.Size {
		return nil, apperr.Unauthorized("上传凭证无效")
	}
	// 签名载荷由服务端在签发时编码进凭证编号，避免为每个凭证保存额外状态。
	claim, decodeErr := decodeTicketID(ticketID)
	if decodeErr != nil {
		return nil, apperr.Unauthorized("上传凭证无效")
	}
	expected := m.sign(*claim)
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return nil, apperr.Unauthorized("上传凭证签名不匹配")
	}
	if time.Now().UTC().After(time.Unix(claim.ExpiresAt, 0).UTC()) {
		return nil, apperr.Unauthorized("上传凭证已过期")
	}
	return claim, nil
}

func decodeTicketID(ticketID string) (*uploadTicketClaim, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(ticketID, "upt."))
	if err != nil {
		return nil, err
	}
	var claim uploadTicketClaim
	if err := json.Unmarshal(raw, &claim); err != nil {
		return nil, err
	}
	if claim.TicketID == "" || claim.OwnerID == "" {
		return nil, fmt.Errorf("incomplete ticket")
	}
	return &claim, nil
}

func allowedUploadContentTypes() []string {
	types := make([]string, 0, len(allowedUploadTypes))
	for contentType := range allowedUploadTypes {
		types = append(types, contentType)
	}
	sort.Strings(types)
	return types
}
