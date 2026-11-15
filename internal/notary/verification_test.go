package notary

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func signedRecord(t *testing.T) (Record, string) {
	t.Helper()
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(keyBytes)
	record := Record{CertificateNo: "certificate-test", ContentHash: strings.Repeat("a", 64), HashAlgorithm: "SHA-256", SignatureMethod: "HMAC-SHA256", Status: "active", OwnerID: "owner", PublicationID: "publication", IssuedAt: time.Now().UTC(), Issuer: "测试签发者"}
	record.Signature = Signature(record, key)
	return record, key
}

func TestVerificationRequiresActiveStatusAndCompleteBindings(t *testing.T) {
	record, key := signedRecord(t)
	valid := Verify(record, key, record.ContentHash, true, true, true)
	if !valid.Valid || !valid.PublicationReadable {
		t.Fatal("合法存证校验失败")
	}
	for _, tc := range []struct {
		name                          string
		mutate                        func(*Record)
		available, metadata, readable bool
	}{
		{"revoked", func(r *Record) { r.Status = "revoked" }, true, true, true},
		{"algorithm", func(r *Record) { r.HashAlgorithm = "MD5" }, true, true, true},
		{"signature", func(r *Record) { r.Signature = "" }, true, true, true},
		{"missing", func(*Record) {}, false, true, true},
		{"binding", func(*Record) {}, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := record
			tc.mutate(&copy)
			result := Verify(copy, key, record.ContentHash, tc.available, tc.metadata, tc.readable)
			if result.Valid || result.PublicationReadable {
				t.Fatal("无效记录被当成通过")
			}
			if tc.name == "missing" && !strings.Contains(result.Message, "不可读取") {
				t.Fatal("缺失快照未区分")
			}
		})
	}
	private := Verify(record, key, record.ContentHash, true, true, false)
	if !private.Valid || private.PublicationReadable {
		t.Fatal("作品公开状态错误改变证书有效性")
	}
	if result := Verify(record, "", record.ContentHash, true, true, true); result.Valid {
		t.Fatal("空签名密钥被接受")
	}
}
