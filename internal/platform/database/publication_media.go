package database

import (
	"context"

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
	for _, reference := range references {
		if reference.Access && reference.Asset.Status != "ready" {
			return nil, apperr.Conflict("发布快照包含未审核通过或已删除的素材，请完成审核后再发布")
		}
	}
	return references, nil
}

func addPublicationMediaReferences(ctx context.Context, tx pgx.Tx, user *identity.User, publication editor.Publication, references []documentMediaReference) error {
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset && reference.Protective {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,'publications',$2) ON CONFLICT DO NOTHING`, reference.Asset.ID, publication.ID); err != nil {
				return err
			}
		}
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
	return nil
}
