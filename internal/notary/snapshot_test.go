package notary

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func TestNotarySnapshotPreservesOriginalJSONEncoding(t *testing.T) {
	publication := editor.Publication{ID: "publication", WorkID: "work", Title: "原作品", Summary: "原摘要", AuthorID: "author", Kind: "book", Revision: 3}
	legacy := `{"schemaVersion":1,"workId":"work","publicationId":"publication","title":"原作品","summary":"原摘要","authorId":"author","kind":"book","revision":3,"pages":null}`
	expected := sha256.Sum256([]byte(legacy))
	actual, err := HashPublication(publication)
	if err != nil || actual != hex.EncodeToString(expected[:]) {
		t.Fatal("旧字段顺序、未知页面或可选时间编码发生变化", actual, err)
	}
	publication.Status, publication.ViewCount, publication.LikeCount = "unpublished", 100, 12
	after, err := HashPublication(publication)
	if err != nil || after != actual {
		t.Fatal("作品下架或互动改变了存证原内容哈希", err)
	}
	publication.Pages = []editor.Page{}
	empty, err := HashPublication(publication)
	if err != nil || empty == actual {
		t.Fatal("未知页面与原显式空页面被合并", err)
	}
}

func TestNotaryOriginalSignatureTimestampCannotBeRewritten(t *testing.T) {
	original := Record{CertificateNo: "original", IssuedAt: time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.UTC), Signature: "original-signature", OwnerID: "original-author"}
	changed := original
	changed.Status = "revoked"
	if !SameOriginalRecord(original, changed) {
		t.Fatal("撤销被当成原签名内容变化")
	}
	changed.IssuedAt = changed.IssuedAt.Add(time.Nanosecond)
	if SameOriginalRecord(original, changed) {
		t.Fatal("签发时间的纳秒变化没有被保护")
	}
}
