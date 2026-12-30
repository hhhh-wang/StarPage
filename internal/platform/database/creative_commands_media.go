package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func registerGlobalCardThemeArtwork(ctx context.Context, tx pgx.Tx, actor identity.Actor, runtime content.CommandRuntime) (string, []compatibilityPatch, error) {
	value := runtime.Artwork
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "ai.write") || value == nil || value.OwnerID != "" || value.OrganizationID != "" || value.MimeType != "image/svg+xml" || value.CreatedAt.IsZero() {
		return "", nil, apperr.BadRequest("卡牌主题封面尚未完成平台素材准备")
	}
	file := media.GeneratedFile{StorageKey: value.StorageKey, Kind: "artwork", ResourceID: value.ID, URL: value.URL, Hash: value.Hash, Size: value.Size}
	if !validGeneratedFile(file) {
		return "", nil, apperr.BadRequest("卡牌主题封面登记信息无效")
	}
	var hash, kind, id, owner, url, status string
	var size int64
	if err := tx.QueryRow(ctx, `SELECT sha256,kind,resource_id,owner_id,resource_url,status,size_bytes FROM generated_file_intents WHERE storage_key=$1 FOR UPDATE`, value.StorageKey).Scan(&hash, &kind, &id, &owner, &url, &status, &size); errors.Is(err, pgx.ErrNoRows) {
		return "", nil, apperr.Conflict("卡牌主题封面未完成受保护文件登记")
	} else if err != nil {
		return "", nil, err
	}
	if hash != value.Hash || kind != "artwork" || id != value.ID || owner != "" || url != value.URL || size != value.Size || status != "staging" && status != "committed" {
		return "", nil, apperr.Conflict("卡牌主题封面登记已改变或正在清理，请重新准备")
	}
	// 只有服务端本次准备的本地 SVG 可直接就绪，上传和生成供应商素材沿用原审核状态。
	asset := media.Asset{ID: value.ID, Name: "starpage-" + value.ID + ".svg", URL: value.URL, MimeType: "image/svg+xml", Hash: value.Hash, Size: value.Size, Status: "ready", CreatedAt: value.CreatedAt.UTC()}
	body, err := json.Marshal(asset)
	if err != nil {
		return "", nil, err
	}
	var existing []byte
	var storedOwner, organization, storedStatus, storageKey string
	err = tx.QueryRow(ctx, `SELECT metadata,owner_id,organization_id,status,storage_key FROM media_access_resources WHERE kind='artwork' AND id=$1 FOR UPDATE`, value.ID).Scan(&existing, &storedOwner, &organization, &storedStatus, &storageKey)
	if err == nil {
		var stored media.Asset
		if json.Unmarshal(existing, &stored) != nil || storedOwner != "" || organization != "" || storedStatus != "ready" || storageKey != value.StorageKey || !projectionEqual(stored, asset) {
			return "", nil, apperr.Conflict("平台素材的元数据或归属已改变")
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_resources(kind,id,owner_id,organization_id,status,metadata,storage_key) VALUES('artwork',$1,'','','ready',$2::jsonb,$3)`, value.ID, string(body), value.StorageKey); err != nil {
			return "", nil, err
		}
	} else {
		return "", nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE generated_file_intents SET status='committed',available_at=clock_timestamp()+interval '1 day' WHERE storage_key=$1`, value.StorageKey); err != nil {
		return "", nil, err
	}
	return value.URL, []compatibilityPatch{{Path: []string{"artworks", value.ID}, Value: *value, CreateParent: true}}, nil
}

func syncGlobalCardThemeMedia(ctx context.Context, tx pgx.Tx, actor identity.Actor, sourceType, sourceID string, theme cards.Theme, public, replace bool, trustedArtworkID string) error {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "ai.write") {
		return apperr.Forbidden("当前管理员无平台素材使用权限")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.media_principal','admin',true),set_config('app.media_permissions',$1,true)`, strings.Join(identity.AdminPermissions(actor.Role), ",")); err != nil {
		return err
	}
	assets, err := queryDomainRows[media.Asset](ctx, tx, `SELECT metadata||jsonb_build_object('id',id,'ownerId',owner_id,'organizationId',COALESCE(organization_id,''),'status',CASE WHEN deleted_at IS NOT NULL THEN 'deleted' ELSE status END) FROM assets`, nil)
	if err != nil {
		return err
	}
	artworks, err := queryDomainRows[media.Asset](ctx, tx, `SELECT metadata||jsonb_build_object('id',id,'ownerId',owner_id,'organizationId',organization_id,'status',status) FROM media_access_resources WHERE kind='artwork'`, nil)
	if err != nil {
		return err
	}
	values := map[string]any{"coverUrl": theme.CoverURL}
	references := []documentMediaReference{}
	for _, source := range []struct {
		kind string
		rows []media.Asset
	}{{media.ResourceAsset, assets}, {media.ResourceArtwork, artworks}} {
		for _, asset := range source.rows {
			if !media.ReferencesAsset(values, asset) {
				continue
			}
			// 命令已持有状态提交锁。锁定媒体投影核对归属及审核状态，避免要求管理员能更新作者的上传行。
			var status string
			err := tx.QueryRow(ctx, `SELECT status FROM media_access_resources
 WHERE kind=$1 AND id=$2 AND owner_id=$3 AND organization_id=$4 FOR SHARE`, source.kind, asset.ID, asset.OwnerID, asset.OrganizationID).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && status != asset.Status {
				return apperr.Conflict("卡牌主题封面状态或归属已变化，请重新选择素材")
			}
			if err != nil {
				return err
			}
			if asset.Status != "ready" {
				return apperr.Conflict("卡牌主题封面尚未审核通过或已删除，请重新选择素材")
			}
			// 主题及其历史的上传保护引用仅允许素材所有者写入，后台预览权限只授权读取。
			if source.kind == media.ResourceAsset && asset.OwnerID != actor.UserID {
				return apperr.Forbidden("当前管理员无权将该上传素材用作卡牌主题封面")
			}
			trusted := source.kind == media.ResourceArtwork && asset.ID == trustedArtworkID && asset.OwnerID == "" && asset.MimeType == "image/svg+xml"
			if !trusted {
				var allowed bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_access_references r WHERE r.resource_kind=$1 AND r.resource_id=$2 AND starpage_media_reference_visible(r) AND r.scope IN ('admin','public'))`, source.kind, asset.ID).Scan(&allowed); err != nil {
					return err
				}
				if !allowed {
					return apperr.Forbidden("当前管理员无权使用该私有封面素材")
				}
			}
			references = append(references, documentMediaReference{Kind: source.kind, Asset: asset, Protective: true, Access: true})
		}
	}
	files, err := tx.Query(ctx, `SELECT resource_id,resource_url FROM generated_file_intents WHERE status IN ('deleting','deleted')`)
	if err != nil {
		return err
	}
	for files.Next() {
		var asset media.Asset
		if err := files.Scan(&asset.ID, &asset.URL); err != nil {
			files.Close()
			return err
		}
		if media.ReferencesAsset(values, asset) {
			files.Close()
			return apperr.Conflict("卡牌主题包含已清理的文件，请重新选择素材")
		}
	}
	err = files.Err()
	files.Close()
	if err != nil {
		return err
	}
	if replace {
		if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type=$1 AND resource_id=$2`, sourceType, sourceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type=$1 AND source_id=$2`, sourceType, sourceID); err != nil {
			return err
		}
	}
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, reference.Asset.ID, sourceType, sourceID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,permission,source_type,source_id) VALUES($1,$2,'admin','ai.read',$3,$4) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, sourceType, sourceID); err != nil {
			return err
		}
		if public {
			if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,source_type,source_id) VALUES($1,$2,'public',$3,$4) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, sourceType, sourceID); err != nil {
				return err
			}
		}
	}
	return nil
}
