package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func registerContentCommandArtwork(ctx context.Context, tx pgx.Tx, user *identity.User, runtime content.CommandRuntime) (string, []compatibilityPatch, error) {
	value := runtime.Artwork
	if value == nil || value.OwnerID != user.ID || value.OrganizationID != user.OrganizationID || value.MimeType != "image/svg+xml" || value.CreatedAt.IsZero() {
		return "", nil, apperr.BadRequest("作品封面尚未准备或不属于当前账号")
	}
	file := media.GeneratedFile{StorageKey: value.StorageKey, Kind: "artwork", ResourceID: value.ID, OwnerID: value.OwnerID, URL: value.URL, Hash: value.Hash, Size: value.Size}
	if !validGeneratedFile(file) {
		return "", nil, apperr.BadRequest("作品封面登记信息无效")
	}
	var hash, kind, id, owner, url, status string
	var size int64
	if err := tx.QueryRow(ctx, `SELECT sha256,kind,resource_id,owner_id,resource_url,status,size_bytes FROM generated_file_intents WHERE storage_key=$1 FOR UPDATE`, value.StorageKey).Scan(&hash, &kind, &id, &owner, &url, &status, &size); errors.Is(err, pgx.ErrNoRows) {
		return "", nil, apperr.Conflict("作品封面未完成受保护文件登记")
	} else if err != nil {
		return "", nil, err
	}
	if hash != value.Hash || kind != "artwork" || id != value.ID || owner != user.ID || url != value.URL || size != value.Size || status == "deleting" || status == "deleted" {
		return "", nil, apperr.Conflict("作品封面登记已改变或正在清理，请重新准备")
	}
	asset := media.Asset{ID: value.ID, OwnerID: user.ID, OrganizationID: user.OrganizationID, Name: "starpage-" + value.ID + ".svg", URL: value.URL, MimeType: value.MimeType, Hash: value.Hash, Size: value.Size, Status: "ready", CreatedAt: value.CreatedAt.UTC()}
	body, err := json.Marshal(asset)
	if err != nil {
		return "", nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO media_access_resources(kind,id,owner_id,organization_id,status,metadata,storage_key) VALUES('artwork',$1,$2,$3,'ready',$4::jsonb,$5)`, value.ID, user.ID, user.OrganizationID, string(body), value.StorageKey); err != nil {
		return "", nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id) VALUES('artwork',$1,'user',$2,'',$2,'','resource',$1) ON CONFLICT DO NOTHING`, value.ID, user.ID); err != nil {
		return "", nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET status='committed',available_at=clock_timestamp()+interval '1 day' WHERE storage_key=$1`, value.StorageKey); err != nil {
		return "", nil, err
	}
	compatibility := struct {
		ID             string    `json:"id"`
		OwnerID        string    `json:"ownerId"`
		OrganizationID string    `json:"organizationId,omitempty"`
		URL            string    `json:"url"`
		MimeType       string    `json:"mimeType"`
		Hash           string    `json:"hash"`
		Size           int64     `json:"size"`
		CreatedAt      time.Time `json:"createdAt"`
	}{value.ID, user.ID, user.OrganizationID, value.URL, value.MimeType, value.Hash, value.Size, value.CreatedAt.UTC()}
	return value.URL, []compatibilityPatch{{Path: []string{"artworks", value.ID}, Value: compatibility, CreateParent: true}}, nil
}
