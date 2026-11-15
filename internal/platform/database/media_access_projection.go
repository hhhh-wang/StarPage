package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func syncMediaAccessProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	current, err := media.BuildAccessProjection(payload)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	if err := addHistoricalMediaAccess(ctx, tx, current); err != nil {
		return err
	}
	previous := &media.AccessProjection{}
	if len(previousPayload) > 0 {
		previous, err = media.BuildAccessProjection(previousPayload)
		if err != nil {
			return err
		}
	}
	if !initial {
		if err := validateMediaAccessChanges(current, previous); err != nil {
			return err
		}
	}
	keys := []string{}
	for _, resource := range current.Resources {
		body, err := json.Marshal(resource.Asset)
		if err != nil {
			return err
		}
		if initial {
			var stored []byte
			err := tx.QueryRow(ctx, `SELECT metadata FROM media_access_resources WHERE kind=$1 AND id=$2`, resource.Kind, resource.Asset.ID).Scan(&stored)
			if err == nil && !jsonEqual(stored, body) {
				return errors.New("initial media metadata differs from committed SQL")
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_resources(kind,id,owner_id,organization_id,status,metadata,storage_key)
		 VALUES($1,$2,$3,$4,$5,$6::jsonb,$7) ON CONFLICT(kind,id) DO UPDATE SET owner_id=EXCLUDED.owner_id,organization_id=EXCLUDED.organization_id,status=EXCLUDED.status,metadata=EXCLUDED.metadata,storage_key=EXCLUDED.storage_key`,
			resource.Kind, resource.Asset.ID, resource.Asset.OwnerID, resource.Asset.OrganizationID, resource.Asset.Status, string(body), resource.StorageKey); err != nil {
			return err
		}
		keys = append(keys, resource.Kind+":"+resource.Asset.ID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_references`); err != nil {
		return err
	}
	for _, ref := range current.References {
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, ref.Kind, ref.ID, ref.Scope, ref.SubjectID, ref.OrganizationID, ref.OwnerID, ref.Permission, ref.SourceType, ref.SourceID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_resources WHERE NOT(kind||':'||id=ANY($1::text[]))`, keys); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE application_state SET media_access_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func validateMediaAccessChanges(current, previous *media.AccessProjection) error {
	resources := map[string]media.StoredResource{}
	for _, value := range current.Resources {
		resources[value.Kind+":"+value.Asset.ID] = value
	}
	oldReaders, public, oldPublic := map[string]bool{}, map[string]bool{}, map[string]bool{}
	oldReferences := map[media.AccessReference]bool{}
	for _, ref := range previous.References {
		oldReferences[ref] = true
		if ref.Scope == media.AccessUser {
			oldReaders[ref.Kind+":"+ref.ID+":"+ref.SubjectID] = true
		}
		if ref.Scope == media.AccessPublic {
			oldPublic[ref.Kind+":"+ref.ID] = true
		}
	}
	for _, ref := range current.References {
		resource := resources[ref.Kind+":"+ref.ID]
		if ref.Scope == media.AccessPublic && ref.OwnerID != "" && ref.OwnerID != resource.Asset.OwnerID && !oldReaders[ref.Kind+":"+ref.ID+":"+ref.OwnerID] && !oldPublic[ref.Kind+":"+ref.ID] {
			return apperr.Forbidden("公开内容包含无权使用的私有媒体，请重新选择素材")
		}
		if ref.Scope == media.AccessPublic && resource.Asset.Status == "ready" {
			public[ref.Kind+":"+ref.ID] = true
		}
	}
	for _, ref := range current.References {
		resource := resources[ref.Kind+":"+ref.ID]
		if ref.Scope == media.AccessPublic && resource.Asset.Status != "ready" && !oldReferences[ref] {
			return apperr.Conflict("公开内容包含尚未审核通过的素材，请完成审核后再发布")
		}
		if ref.Scope != media.AccessUser || ref.SubjectID == resource.Asset.OwnerID || oldReaders[ref.Kind+":"+ref.ID+":"+ref.SubjectID] {
			continue
		}
		if ref.SourceType == "courses" || ref.SourceType == "editor_history" || ref.SourceType == "character_history" || public[ref.Kind+":"+ref.ID] {
			continue
		}
		return apperr.Forbidden("内容包含不属于当前账号的私有媒体，请重新选择素材")
	}
	return nil
}

func addHistoricalMediaAccess(ctx context.Context, tx pgx.Tx, projection *media.AccessProjection) error {
	for _, source := range []struct {
		query, kind, permission string
	}{
		{`SELECT r.id,w.owner_id,r.document FROM editor_revisions r JOIN works w ON w.id=r.work_id`, "editor_history", "works.preview"},
		{`SELECT v.id,c.owner_id,v.snapshot FROM library_character_versions v JOIN library_characters c ON c.id=v.character_id`, "character_history", "works.preview"},
		{`SELECT id,''::text,snapshot FROM card_theme_versions`, "theme_history", "ai.read"},
	} {
		rows, err := tx.Query(ctx, source.query)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, ownerID string
			var body []byte
			if err := rows.Scan(&id, &ownerID, &body); err != nil {
				rows.Close()
				return err
			}
			var value any
			if err := json.Unmarshal(body, &value); err != nil {
				rows.Close()
				return err
			}
			values := media.HistoricalMediaValues(value)
			media.AddAccessReferences(projection, values, media.AccessReference{Scope: media.AccessAdmin, Permission: source.permission, SourceType: source.kind, SourceID: id})
			if ownerID != "" {
				media.AddAccessReferences(projection, values, media.AccessReference{Scope: media.AccessUser, SubjectID: ownerID, OwnerID: ownerID, SourceType: source.kind, SourceID: id})
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
