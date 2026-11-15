package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

type accountActivityProjection struct {
	Invites         map[string]*billing.Invite `json:"invites"`
	PricingVersions []*billing.PricingVersion  `json:"pricingVersions"`
}

func syncAccountActivityTimestamps(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous accountActivityProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	previousInvites := map[string]*billing.Invite{}
	for _, value := range previous.Invites {
		if value != nil {
			previousInvites[value.ID] = value
		}
	}
	for _, key := range sortedIDs(current.Invites) {
		value := current.Invites[key]
		if value == nil || value.ID == "" {
			return errors.New("invite timestamp identity is invalid")
		}
		if !initial && projectionEqual(value, previousInvites[value.ID]) {
			continue
		}
		if err := writeActivitySourceTimestamps(ctx, tx, "invites", value.ID, map[string]any{"created_at": value.CreatedAt, "accepted_at": value.AcceptedAt, "reviewed_at": value.ReviewedAt}, initial); err != nil {
			return err
		}
	}
	previousPrices := map[string]*billing.PricingVersion{}
	for _, value := range previous.PricingVersions {
		if value != nil {
			previousPrices[value.ID] = value
		}
	}
	for _, value := range current.PricingVersions {
		if value == nil || value.ID == "" {
			return errors.New("pricing timestamp identity is invalid")
		}
		if !initial && projectionEqual(value, previousPrices[value.ID]) {
			continue
		}
		if err := writeActivitySourceTimestamps(ctx, tx, "pricing_versions", value.ID, map[string]any{"created_at": value.CreatedAt}, initial); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET account_activity_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func writeActivitySourceTimestamps(ctx context.Context, tx pgx.Tx, table, id string, fields map[string]any, initial bool) error {
	if table != "invites" && table != "pricing_versions" {
		return errors.New("unsupported account activity timestamp table")
	}
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM `+pgx.Identifier{table}.Sanitize()+` r WHERE id=$1`, id).Scan(&body); err != nil {
		return err
	}
	var row map[string]json.RawMessage
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	stored, err := readSourceTimestamps(row["source_timestamps"])
	if err != nil {
		return err
	}
	var columns map[string]any
	if err := json.Unmarshal(body, &columns); err != nil {
		return err
	}
	if err := compareProjectionFields(table, columns, fields); err != nil {
		return err
	}
	next := timestampsFromFields(fields)
	if initial {
		for column, expected := range next.Values {
			if original, exists := stored.Values[column]; exists && (original == nil && expected != nil || original != nil && (expected == nil || !original.Equal(*expected))) {
				return errors.New("original account activity timestamp conflicts with the compatibility snapshot")
			}
		}
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE `+pgx.Identifier{table}.Sanitize()+` SET source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($2::jsonb->'values')) WHERE id=$1`, id, string(encoded))
	return err
}
