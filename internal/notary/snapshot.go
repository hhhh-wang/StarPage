package notary

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
)

// 字段顺序和可选时间保留旧证书使用的 JSON 编码，不能重排后重新签名。
type Snapshot struct {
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

func HashPublication(publication editor.Publication) (string, error) {
	return HashSnapshot(CaptureSnapshot(publication))
}

func CaptureSnapshot(publication editor.Publication) Snapshot {
	return Snapshot{SchemaVersion: 1, WorkID: publication.WorkID, PublicationID: publication.ID,
		Title: publication.Title, Summary: publication.Summary, AuthorID: publication.AuthorID, Kind: publication.Kind,
		Revision: publication.Revision, Pages: publication.Pages, PublishedAt: publication.PublishedAt}
}

func HashSnapshot(snapshot Snapshot) (string, error) {
	body, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}

func MatchesPublication(record Record, publication editor.Publication) bool {
	return record.WorkID == publication.WorkID && record.PublicationID == publication.ID &&
		record.OwnerID == publication.AuthorID && record.Title == publication.Title && record.Kind == publication.Kind
}

func SameOriginalRecord(a, b Record) bool {
	if !a.IssuedAt.Equal(b.IssuedAt) {
		return false
	}
	a.IssuedAt, b.IssuedAt = time.Time{}, time.Time{}
	a.Status, b.Status = "", ""
	return a == b
}
