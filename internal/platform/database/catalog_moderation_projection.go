package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/jackc/pgx/v5"
)

type catalogModerationProjection struct {
	mediaProjection
	Tags       map[string]*admin.TagDefinition  `json:"tags"`
	Moderation map[string]*admin.ModerationItem `json:"moderation"`
}

func catalogModerationRows(state catalogModerationProjection) ([]configurationRow, error) {
	rows := []configurationRow{}
	for _, key := range sortedIDs(state.Tags) {
		value := state.Tags[key]
		if value == nil || value.ID == "" || value.ID != key {
			return nil, errors.New("catalog tag identity is invalid")
		}
		rows = append(rows, configurationRow{"admin_tags", value.ID, map[string]any{"id": value.ID, "name": value.Name, "category": value.Category, "color": value.Color, "enabled": value.Enabled, "sort": value.Sort, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}})
	}
	for _, key := range sortedIDs(state.Moderation) {
		value := state.Moderation[key]
		if value == nil || value.ID == "" || value.ID != key || value.AssetID == "" {
			return nil, errors.New("moderation item identity is invalid")
		}
		asset, exists := state.Assets[value.AssetID]
		if !exists || asset.OwnerID != value.OwnerID || state.Users[value.OwnerID] == nil {
			return nil, errors.New("moderation item does not belong to its current asset owner")
		}
		rows = append(rows, configurationRow{"asset_moderation_items", value.ID, map[string]any{"id": value.ID, "asset_id": value.AssetID, "owner_id": value.OwnerID, "owner_name": value.OwnerName, "kind": value.Kind, "name": value.Name, "url": value.URL, "mime_type": value.MimeType, "size_bytes": value.Size, "risk": value.Risk, "status": value.Status, "reason": value.Reason, "reviewer_name": value.ReviewerName, "reviewed_at": value.ReviewedAt, "created_at": value.CreatedAt}})
	}
	return rows, nil
}

func syncCatalogModerationProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous catalogModerationProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	rows, err := catalogModerationRows(current)
	if err != nil {
		return err
	}
	oldRows, err := catalogModerationRows(previous)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	previousFields := map[string]map[string]any{}
	for _, row := range oldRows {
		previousFields[row.table+":"+row.id] = row.fields
	}
	ids := map[string][]string{}
	wanted := map[string]bool{}
	for _, row := range rows {
		ids[row.table] = append(ids[row.table], row.id)
		wanted[row.table+":"+row.id] = true
	}
	if initial {
		for _, table := range []string{"admin_tags", "asset_moderation_items"} {
			var unmatched bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+pgx.Identifier{table}.Sanitize()+` WHERE NOT(id=ANY(COALESCE($1::text[],'{}'::text[]))))`, ids[table]).Scan(&unmatched); err != nil {
				return err
			}
			if unmatched {
				return errors.New("initial catalog contains SQL records absent from the compatibility snapshot")
			}
		}
	}
	for _, row := range rows {
		if initial {
			if _, err := existingProjectionRow(ctx, tx, row.table, row.id, row.fields); err != nil {
				return err
			}
		} else {
			if projectionEqual(row.fields, previousFields[row.table+":"+row.id]) {
				continue
			}
			if row.table == "asset_moderation_items" {
				old, next := previous.Moderation[row.id], current.Moderation[row.id]
				if old != nil && (old.AssetID != next.AssetID || old.OwnerID != next.OwnerID || !old.CreatedAt.Equal(next.CreatedAt)) {
					return errors.New("original moderation asset, owner and creation time cannot be changed")
				}
			} else if old, next := previous.Tags[row.id], current.Tags[row.id]; old != nil && !old.CreatedAt.Equal(next.CreatedAt) {
				return errors.New("original tag creation time cannot be changed")
			}
		}
		if err := upsertDomainFields(ctx, tx, row.table, "id", row.fields); err != nil {
			return err
		}
	}
	if !initial {
		for _, row := range oldRows {
			if !wanted[row.table+":"+row.id] {
				if _, err := tx.Exec(ctx, `DELETE FROM `+pgx.Identifier{row.table}.Sanitize()+` WHERE id=$1`, row.id); err != nil {
					return err
				}
			}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE application_state SET catalog_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
