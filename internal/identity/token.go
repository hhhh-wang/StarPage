package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

type Claims struct {
	Subject        string `json:"sub"`
	Type           string `json:"typ"`
	Role           string `json:"role,omitempty"`
	OrganizationID string `json:"org,omitempty"`
	JTI            string `json:"jti"`
	SessionID      string `json:"sid,omitempty"`
	IssuedAt       int64  `json:"iat"`
	ExpiresAt      int64  `json:"exp"`
	SessionVersion int64  `json:"sv,omitempty"`
}

type TokenPair struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

type TokenManager struct {
	secret     []byte
	ttl        time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(secret string, ttl, refreshTTL time.Duration) *TokenManager {
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl, refreshTTL: refreshTTL}
}

func (m *TokenManager) IssuePair(subject, actorType, role, organizationID string) (TokenPair, Claims, error) {
	return m.IssueSessionPair(subject, actorType, role, organizationID, "", 0)
}

func (m *TokenManager) IssueSessionPair(subject, actorType, role, organizationID, sessionID string, sessionVersion int64) (TokenPair, Claims, error) {
	return m.IssueSessionPairAt(subject, actorType, role, organizationID, sessionID, sessionVersion, time.Now().UTC())
}

func (m *TokenManager) IssueSessionPairAt(subject, actorType, role, organizationID, sessionID string, sessionVersion int64, now time.Time) (TokenPair, Claims, error) {
	accessType, refreshType := "access", "refresh"
	switch actorType {
	case "", "user", "access":
	case "admin":
		accessType, refreshType = "admin", "admin-refresh"
	case "org":
		accessType, refreshType = "org", "org-refresh"
	default:
		return TokenPair{}, Claims{}, ErrInvalidToken
	}
	access := Claims{
		Subject:        subject,
		Type:           accessType,
		Role:           role,
		OrganizationID: organizationID,
		JTI:            idgen.New("ses"),
		SessionID:      sessionID,
		SessionVersion: sessionVersion,
		IssuedAt:       now.Unix(),
		ExpiresAt:      now.Add(m.ttl).Unix(),
	}
	refresh := Claims{
		Subject:        subject,
		Type:           refreshType,
		Role:           role,
		OrganizationID: organizationID,
		JTI:            idgen.New("rfs"),
		SessionID:      sessionID,
		SessionVersion: sessionVersion,
		IssuedAt:       now.Unix(),
		ExpiresAt:      now.Add(m.refreshTTL).Unix(),
	}
	accessToken, err := m.Sign(access)
	if err != nil {
		return TokenPair{}, Claims{}, err
	}
	refreshToken, err := m.Sign(refresh)
	if err != nil {
		return TokenPair{}, Claims{}, err
	}
	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    time.Unix(access.ExpiresAt, 0).UTC(),
	}, access, nil
}

func (m *TokenManager) Issue(subject, actorType, role, organizationID string, ttl time.Duration) (string, Claims, error) {
	return m.IssueVersioned(subject, actorType, role, organizationID, ttl, 0)
}

func (m *TokenManager) IssueVersioned(subject, actorType, role, organizationID string, ttl time.Duration, sessionVersion int64) (string, Claims, error) {
	now := time.Now().UTC()
	claims := Claims{
		Subject:        subject,
		Type:           actorType,
		Role:           role,
		OrganizationID: organizationID,
		JTI:            idgen.New("tok"),
		IssuedAt:       now.Unix(),
		ExpiresAt:      now.Add(ttl).Unix(),
		SessionVersion: sessionVersion,
	}
	token, err := m.Sign(claims)
	return token, claims, err
}

func (m *TokenManager) Sign(claims Claims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := m.sign(encodedPayload)
	return encodedPayload + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (m *TokenManager) Parse(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return Claims{}, ErrInvalidToken
	}
	expected := m.sign(parts[0])
	actual, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(expected, actual) {
		return Claims{}, ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if claims.Subject == "" || claims.JTI == "" || claims.Type == "" || claims.ExpiresAt <= claims.IssuedAt {
		return Claims{}, ErrInvalidToken
	}
	if claims.ExpiresAt <= time.Now().UTC().Unix() {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}

func (m *TokenManager) sign(payload string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}
