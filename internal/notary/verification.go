package notary

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// Signature preserves the existing certificate signing format.
func Signature(record Record, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(strings.Join([]string{record.CertificateNo, record.ContentHash, record.IssuedAt.UTC().Format(time.RFC3339Nano), record.Issuer, record.OwnerID, record.PublicationID}, "|")))
	return hex.EncodeToString(mac.Sum(nil))
}

func Verify(record Record, key, snapshotHash string, snapshotAvailable, metadataMatches, readable bool) Verification {
	actual, err := hex.DecodeString(record.Signature)
	expected, _ := hex.DecodeString(Signature(record, key))
	algorithmValid := record.HashAlgorithm == "SHA-256" && record.SignatureMethod == "HMAC-SHA256"
	signatureValid := strings.TrimSpace(key) != "" && algorithmValid && err == nil && len(actual) == sha256.Size && hmac.Equal(actual, expected)
	contentMatches := snapshotAvailable && len(record.ContentHash) == sha256.Size*2 && record.ContentHash == snapshotHash
	statusValid := record.Status == "active"
	valid := signatureValid && contentMatches && metadataMatches && statusValid
	message := "存证签名与发布快照哈希一致"
	switch {
	case !statusValid:
		message = "存证证书已撤销或不处于有效状态"
	case !signatureValid:
		message = "存证签名或算法校验失败"
	case !snapshotAvailable:
		message = "签名有效，但存证对应的发布快照暂不可读取"
	case !contentMatches:
		message = "发布快照与存证哈希不一致"
	case !metadataMatches:
		message = "证书作品或作者信息与发布快照不一致"
	}
	return Verification{Valid: valid, ContentHashMatches: contentMatches, SignatureValid: signatureValid, StatusValid: statusValid, SnapshotAvailable: snapshotAvailable, MetadataMatches: metadataMatches, PublicationReadable: valid && readable, Message: message, Certificate: record}
}
