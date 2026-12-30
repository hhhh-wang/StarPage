package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

type documentMediaReference struct {
	Kind       string
	Asset      media.Asset
	Protective bool
	Access     bool
}

func prepareDocumentCommandMedia(ctx context.Context, tx pgx.Tx, user *identity.User, document editor.Document, extras ...any) ([]documentMediaReference, error) {
	values := append([]any{document}, extras...)
	body, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	var structured any
	if err := json.Unmarshal(body, &structured); err != nil {
		return nil, err
	}
	assets, err := queryDomainRows[media.Asset](ctx, tx, `SELECT metadata||jsonb_build_object('id',id,'ownerId',owner_id,'organizationId',COALESCE(organization_id,''),'status',CASE WHEN deleted_at IS NOT NULL THEN 'deleted' ELSE status END) FROM assets`, nil)
	if err != nil {
		return nil, err
	}
	artworks, err := queryDomainRows[media.Asset](ctx, tx, `SELECT metadata||jsonb_build_object('id',id,'ownerId',owner_id,'organizationId',organization_id,'status',status) FROM media_access_resources WHERE kind='artwork'`, nil)
	if err != nil {
		return nil, err
	}
	mediaValues := media.HistoricalMediaValues(structured)
	result := []documentMediaReference{}
	for _, source := range []struct {
		kind string
		rows []media.Asset
	}{{media.ResourceAsset, assets}, {media.ResourceArtwork, artworks}} {
		for _, asset := range source.rows {
			protective := media.ReferencesAsset(structured, asset)
			access := media.ReferencesAsset(mediaValues, asset)
			if !access && (!protective || asset.OwnerID != user.ID) {
				continue
			}
			// 领域命令已持有状态提交锁。跨作者素材只锁定供读取的资源投影，不要求作者对原文件具备写权限。
			if source.kind == media.ResourceAsset && asset.OwnerID == user.ID {
				if err := tx.QueryRow(ctx, `SELECT CASE WHEN deleted_at IS NOT NULL THEN 'deleted' ELSE status END
 FROM assets WHERE id=$1 AND owner_id=$2 FOR SHARE`, asset.ID, user.ID).Scan(&asset.Status); err != nil {
					return nil, err
				}
			} else {
				var status string
				err := tx.QueryRow(ctx, `SELECT status FROM media_access_resources
 WHERE kind=$1 AND id=$2 AND owner_id=$3 FOR SHARE`, source.kind, asset.ID, asset.OwnerID).Scan(&status)
				if errors.Is(err, pgx.ErrNoRows) || err == nil && status != asset.Status {
					return nil, apperr.Conflict("素材状态已变化，请重新选择素材")
				}
				if err != nil {
					return nil, err
				}
			}
			if asset.Status == "deleted" {
				return nil, apperr.Conflict("文档包含已删除素材，请重新选择素材")
			}
			if access && asset.OwnerID != user.ID {
				var allowed bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_access_references r WHERE r.resource_kind=$1 AND r.resource_id=$2
 AND starpage_media_reference_visible(r) AND (r.scope='user' OR r.scope='public' AND $3='ready'))`, source.kind, asset.ID, asset.Status).Scan(&allowed); err != nil {
					return nil, err
				}
				if !allowed {
					return nil, apperr.Forbidden("文档包含无权使用的私有媒体，请重新选择素材")
				}
			}
			result = append(result, documentMediaReference{Kind: source.kind, Asset: asset, Protective: protective, Access: access})
		}
	}
	files, err := tx.Query(ctx, `SELECT resource_id,resource_url FROM generated_file_intents WHERE status IN ('deleting','deleted')`)
	if err != nil {
		return nil, err
	}
	defer files.Close()
	for files.Next() {
		var file media.Asset
		if err := files.Scan(&file.ID, &file.URL); err != nil {
			return nil, err
		}
		if media.ReferencesAsset(structured, file) {
			return nil, apperr.Conflict("文档包含已清理的文件，请重新选择素材")
		}
	}
	if err := files.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func syncDocumentCommandMedia(ctx context.Context, tx pgx.Tx, user *identity.User, workID string, references []documentMediaReference, revisionID string, replaceCurrent bool) error {
	if replaceCurrent {
		if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type IN ('documents','editor_documents') AND resource_id=$1`, workID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type='documents' AND source_id=$1`, workID); err != nil {
			return err
		}
	}
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset && reference.Protective {
			for _, source := range []struct{ kind, id string }{{"documents", workID}, {"editor_documents", workID}, {"revisions", workID}, {"editor_revisions", revisionID}} {
				if !replaceCurrent && (source.kind == "documents" || source.kind == "editor_documents") {
					continue
				}
				if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, reference.Asset.ID, source.kind, source.id); err != nil {
					return err
				}
			}
		}
		if !reference.Access {
			continue
		}
		for _, source := range []struct{ kind, id string }{{"documents", workID}, {"revisions", revisionID}, {"editor_history", revisionID}} {
			if !replaceCurrent && source.kind == "documents" {
				continue
			}
			for _, scope := range []string{media.AccessUser, media.AccessAdmin, media.AccessOrg} {
				if scope == media.AccessOrg && (user.OrganizationID == "" || source.kind == "editor_history") {
					continue
				}
				subject, organization, owner, permission := "", "", "", ""
				switch scope {
				case media.AccessUser:
					subject, owner = user.ID, user.ID
				case media.AccessAdmin:
					permission = "works.preview"
				case media.AccessOrg:
					organization, owner, permission = user.OrganizationID, user.ID, "works.read"
				default:
					return errors.New("invalid document media scope")
				}
				_, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, scope, subject, organization, owner, permission, source.kind, source.id)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}
