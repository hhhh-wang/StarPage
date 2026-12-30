package database

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func preparePublicationMedia(ctx context.Context, tx pgx.Tx, user *identity.User, publication editor.Publication) ([]documentMediaReference, error) {
	document := editor.Document{SchemaVersion: 1, WorkID: publication.WorkID, Revision: publication.Revision, Pages: publication.Pages}
	references, err := prepareDocumentCommandMedia(ctx, tx, user, document, map[string]any{"coverUrl": publication.CoverURL})
	if err != nil {
		return nil, err
	}
	if err := requirePublicMediaSources(ctx, tx, user.ID, references); err != nil {
		return nil, err
	}
	return references, nil
}

func requirePublicMediaSources(ctx context.Context, tx pgx.Tx, ownerID string, references []documentMediaReference) error {
	for _, reference := range references {
		if !reference.Access {
			continue
		}
		if reference.Asset.Status != "ready" {
			return apperr.Conflict("公开内容包含未审核通过或已删除的素材，请完成审核后再发布")
		}
		if reference.Asset.OwnerID == ownerID {
			continue
		}
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT starpage_media_public_source($1,$2)`, reference.Kind, reference.Asset.ID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return apperr.Forbidden("素材当前未公开，请更换素材后重新发布")
		}
	}
	return nil
}

func addPublicationMediaReferences(ctx context.Context, tx pgx.Tx, user *identity.User, publication editor.Publication, references []documentMediaReference) error {
	if publication.Status == content.StatusPublished && publication.SeriesID != "" {
		if err := activateSeriesCover(ctx, tx, user, publication.SeriesID); err != nil {
			return err
		}
	}
	for _, reference := range references {
		if !reference.Access {
			continue
		}
		for _, scope := range []string{media.AccessUser, media.AccessAdmin, media.AccessOrg, media.AccessPublic} {
			if scope == media.AccessOrg && user.OrganizationID == "" {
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
			case media.AccessPublic:
				owner = user.ID
			}
			if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id) VALUES($1,$2,$3,$4,$5,$6,$7,'publications',$8) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, scope, subject, organization, owner, permission, publication.ID); err != nil {
				return err
			}
		}
	}
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset && reference.Protective {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,'publications',$2) ON CONFLICT DO NOTHING`, reference.Asset.ID, publication.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
