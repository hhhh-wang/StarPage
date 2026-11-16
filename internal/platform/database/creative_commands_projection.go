package database

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

func backfillCreativeCommandProjection(ctx context.Context, tx pgx.Tx, payload []byte, initial bool) error {
	if !initial {
		return nil
	}
	var current creativeProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if err := validateInitialCreativeRows(ctx, tx, current); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET creative_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
