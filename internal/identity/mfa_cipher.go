package identity

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

type MFACipher struct {
	aead      cipher.AEAD
	digestKey []byte
}

func NewMFACipher(master string) (*MFACipher, error) {
	if len(master) < 32 {
		return nil, errors.New("管理员动态验证加密密钥不足32字节")
	}
	mac := hmac.New(sha256.New, []byte(master))
	_, _ = mac.Write([]byte("starpage.admin.totp.encryption.v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	digestMAC := hmac.New(sha256.New, []byte(master))
	_, _ = digestMAC.Write([]byte("starpage.admin.authentication.receipts.v1"))
	return &MFACipher{aead: aead, digestKey: digestMAC.Sum(nil)}, nil
}

func (c *MFACipher) RequestDigest(value any) (string, error) {
	if c == nil || len(c.digestKey) == 0 {
		return "", errors.New("动态验证加密服务不可用")
	}
	body, err := json.Marshal(value)
	if err != nil {
		return "", errors.New("身份请求无法规范化")
	}
	mac := hmac.New(sha256.New, c.digestKey)
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func mfaAAD(adminID string) ([]byte, error) {
	if adminID == "" || len(adminID) > 200 || strings.TrimSpace(adminID) != adminID {
		return nil, errors.New("动态验证账号标识无效")
	}
	return []byte("starpage.admin:" + adminID + ":totp.v1"), nil
}

func (c *MFACipher) Seal(adminID, secret string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("动态验证加密服务不可用")
	}
	if _, err := totpKey(secret); err != nil {
		return "", err
	}
	aad, err := mfaAAD(adminID)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(secret), aad)
	return "v1:" + base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (c *MFACipher) Open(adminID, ciphertext string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("动态验证加密服务不可用")
	}
	aad, err := mfaAAD(adminID)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(ciphertext, "v1:") || len(ciphertext) > 2048 {
		return "", errors.New("动态验证密钥无法解密")
	}
	body, err := base64.RawURLEncoding.DecodeString(ciphertext[3:])
	if err != nil || len(body) < c.aead.NonceSize()+c.aead.Overhead() {
		return "", errors.New("动态验证密钥无法解密")
	}
	secret, err := c.aead.Open(nil, body[:c.aead.NonceSize()], body[c.aead.NonceSize():], aad)
	if err != nil {
		return "", errors.New("动态验证密钥无法解密")
	}
	if _, err := totpKey(string(secret)); err != nil {
		return "", errors.New("动态验证密钥无法解密")
	}
	return string(secret), nil
}
