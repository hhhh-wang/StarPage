package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

type storedMediaAsset struct {
	media.Asset `json:"asset"`
	StorageKey  string `json:"storageKey"`
}

type mediaProjection struct {
	editorProjection
	Assets         map[string]storedMediaAsset     `json:"assets"`
	AssetFavorites map[string]map[string]time.Time `json:"assetFavorites"`
}

func syncMediaProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous mediaProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return errors.New("media compatibility snapshot is invalid")
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return errors.New("previous media snapshot is invalid")
		}
	}
	if current.Users == nil {
		return nil
	}
	hasCreativeHistory, err := creativeTableExists(ctx, tx, "card_theme_versions")
	if err != nil {
		return err
	}
	for id := range current.AssetFavorites {
		if _, exists := current.Assets[id]; !exists {
			return errors.New("media favorite references a missing asset")
		}
	}
	for _, ownerID := range sortedIDs(current.Users) {
		owner := current.Users[ownerID]
		if owner == nil {
			return errors.New("media owner record is invalid")
		}
		if err := setOwnerContext(ctx, tx, ownerID, owner.OrganizationID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id,COALESCE(metadata->>'url',''),COALESCE(metadata->>'thumbUrl','') FROM assets WHERE owner_id=$1 AND status='deleted'", ownerID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var asset media.Asset
			if err := rows.Scan(&asset.ID, &asset.URL, &asset.ThumbURL); err != nil {
				rows.Close()
				return err
			}
			if references, err := media.FindSnapshotReferences(payload, asset); err != nil || len(references) > 0 {
				rows.Close()
				return apperr.BadRequest("作品包含已经删除的素材引用，请重新选择素材")
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Assets) {
		asset := current.Assets[id]
		owner := current.Users[asset.OwnerID]
		if asset.ID != id || owner == nil || asset.StorageKey == "" || asset.OrganizationID != "" && current.Organizations[asset.OrganizationID] == nil {
			return errors.New("media asset ownership or storage key is invalid")
		}
		if err := setOwnerContext(ctx, tx, owner.ID, asset.OrganizationID); err != nil {
			return err
		}
		metadata, err := json.Marshal(map[string]any{"url": asset.URL, "thumbUrl": asset.ThumbURL})
		if err != nil {
			return err
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "assets", id, map[string]any{
				"owner_id": asset.OwnerID, "organization_id": nullableValue(asset.OrganizationID), "kind": asset.Kind, "name": asset.Name,
				"storage_key": asset.StorageKey, "mime_type": asset.MimeType, "size_bytes": asset.Size, "status": asset.Status,
				"width": nullableDimension(asset.Width), "height": nullableDimension(asset.Height), "sha256": nullableValue(asset.Hash),
				"created_at": asset.CreatedAt, "deleted_at": nil,
			})
			if err != nil {
				return err
			}
			if matches {
				var savedMetadata []byte
				if err := tx.QueryRow(ctx, "SELECT metadata FROM assets WHERE id=$1", id).Scan(&savedMetadata); err != nil {
					return err
				}
				var values map[string]any
				if json.Unmarshal(savedMetadata, &values) != nil || values["url"] != nil && values["url"] != asset.URL || values["thumbUrl"] != nil && values["thumbUrl"] != asset.ThumbURL {
					return errors.New("saved media metadata differs from initial snapshot")
				}
			}
		}
		if initial || !projectionEqual(asset, previous.Assets[id]) {
			command, err := tx.Exec(ctx, `INSERT INTO assets(id,owner_id,organization_id,kind,name,storage_key,mime_type,size_bytes,width,height,sha256,status,metadata,created_at)
				VALUES($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14)
				ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,storage_key=EXCLUDED.storage_key,mime_type=EXCLUDED.mime_type,size_bytes=EXCLUDED.size_bytes,width=EXCLUDED.width,height=EXCLUDED.height,sha256=EXCLUDED.sha256,status=EXCLUDED.status,metadata=assets.metadata || EXCLUDED.metadata WHERE assets.owner_id=EXCLUDED.owner_id AND assets.deleted_at IS NULL`,
				id, asset.OwnerID, asset.OrganizationID, asset.Kind, asset.Name, asset.StorageKey, asset.MimeType, asset.Size, nullableDimension(asset.Width), nullableDimension(asset.Height), nullableValue(asset.Hash), asset.Status, string(metadata), asset.CreatedAt)
			if err != nil {
				return fmt.Errorf("save media asset: %w", err)
			}
			if command.RowsAffected() != 1 {
				return errors.New("media asset belongs to another owner or was deleted")
			}
		}
		if err := syncAssetReferences(ctx, tx, payload, asset.Asset, hasCreativeHistory); err != nil {
			return err
		}
		if initial {
			rows, err := tx.Query(ctx, "SELECT user_id,created_at FROM asset_favorites WHERE asset_id=$1", id)
			if err != nil {
				return err
			}
			for rows.Next() {
				var userID string
				var savedAt time.Time
				if err := rows.Scan(&userID, &savedAt); err != nil {
					rows.Close()
					return err
				}
				if expected, exists := current.AssetFavorites[id][userID]; !exists || !savedAt.Equal(expected.Truncate(time.Microsecond)) {
					rows.Close()
					return errors.New("initial media snapshot differs from saved favorites")
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM asset_favorites WHERE asset_id=$1", id); err != nil {
			return err
		}
		for userID, createdAt := range current.AssetFavorites[id] {
			if userID != asset.OwnerID {
				return errors.New("private media favorite belongs to another owner")
			}
			if _, err := tx.Exec(ctx, "INSERT INTO asset_favorites(asset_id,user_id,created_at) VALUES($1,$2,$3)", id, userID, createdAt); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Assets) {
		if _, exists := current.Assets[id]; exists {
			continue
		}
		asset := previous.Assets[id]
		if err := setOwnerContext(ctx, tx, asset.OwnerID, asset.OrganizationID); err != nil {
			return err
		}
		if err := syncAssetReferences(ctx, tx, payload, asset.Asset, hasCreativeHistory); err != nil {
			return err
		}
		var referenced bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM asset_references WHERE asset_id=$1)", id).Scan(&referenced); err != nil {
			return err
		}
		if referenced {
			return apperr.Conflict("素材仍被已保存内容或历史版本引用，不能删除")
		}
		if _, err := tx.Exec(ctx, "UPDATE assets SET status='deleted',deleted_at=now() WHERE id=$1 AND owner_id=$2", id, asset.OwnerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM asset_favorites WHERE asset_id=$1", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_cleanup_jobs(id,asset_id,storage_key) VALUES($1,$2,$3) ON CONFLICT(asset_id) DO NOTHING`, idgen.New("cleanup"), id, asset.StorageKey); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE application_state SET media_projection_version=1 WHERE id=$1", applicationStateID)
	return err
}

func nullableDimension(value int) any {
	if value == 0 {
		return nil
	}
	return value
}

func syncAssetReferences(ctx context.Context, tx pgx.Tx, payload []byte, asset media.Asset, hasCreativeHistory bool) error {
	references, err := media.FindSnapshotReferences(payload, asset)
	if err != nil {
		return err
	}
	for _, source := range []struct {
		table, column, kind string
	}{
		{"editor_documents", "document", "editor_documents"}, {"editor_revisions", "document", "editor_revisions"}, {"library_character_versions", "snapshot", "library_character_versions"},
		{"card_theme_versions", "snapshot", "card_theme_versions"},
	} {
		if source.table == "card_theme_versions" && !hasCreativeHistory {
			continue
		}
		key := "id"
		if source.table == "editor_documents" {
			key = "work_id"
		}
		rows, err := tx.Query(ctx, "SELECT "+key+","+source.column+" FROM "+source.table)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var body []byte
			if err := rows.Scan(&id, &body); err != nil {
				rows.Close()
				return err
			}
			var value any
			if err := json.Unmarshal(body, &value); err != nil {
				rows.Close()
				return err
			}
			if media.ReferencesAsset(value, asset) {
				references = append(references, media.Reference{ResourceType: source.kind, ResourceID: id})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "DELETE FROM asset_references WHERE asset_id=$1", asset.ID); err != nil {
		return err
	}
	for _, reference := range references {
		if _, err := tx.Exec(ctx, "INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", asset.ID, reference.ResourceType, reference.ResourceID); err != nil {
			return err
		}
	}
	return nil
}
