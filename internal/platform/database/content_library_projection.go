package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/jackc/pgx/v5"
)

func libraryCommandSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var present bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='application_state' AND column_name='library_command_projection_version')`).Scan(&present)
	return present, err
}

func requireLibraryCommandProjection(ctx context.Context, tx pgx.Tx) error {
	var version int
	if err := tx.QueryRow(ctx, `SELECT library_command_projection_version FROM application_state WHERE id=$1`, applicationStateID).Scan(&version); err != nil {
		return err
	}
	if version != 1 {
		return errors.New("library command projection is not initialized")
	}
	return nil
}

func backfillLibraryCommandProjection(ctx context.Context, tx pgx.Tx, payload []byte, initial bool) error {
	var current struct {
		Users             map[string]json.RawMessage             `json:"users"`
		Characters        map[string]*content.LibraryCharacter   `json:"characters"`
		CharacterVersions map[string][]*content.CharacterVersion `json:"characterVersions"`
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.library_command_backfill','1',true)`); err != nil {
		return err
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM library_characters WHERE NOT(id=ANY($1::text[])))`, sortedIDs(current.Characters)).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("original library snapshot omits a current SQL character")
		}
		for _, id := range sortedIDs(current.Characters) {
			character := current.Characters[id]
			if character == nil || character.ID != id || character.OwnerID == "" || len(current.Users[character.OwnerID]) == 0 {
				return errors.New("original library character ownership is invalid")
			}
			if err := setOwnerContext(ctx, tx, character.OwnerID, ""); err != nil {
				return err
			}
			if err := backfillSourceTimestamps(ctx, tx, "library_characters", "id", id, map[string]any{"created_at": character.CreatedAt, "updated_at": character.UpdatedAt}); err != nil {
				return err
			}
		}
		for _, id := range sortedIDs(current.CharacterVersions) {
			character := current.Characters[id]
			if character == nil {
				return errors.New("original library history parent is missing")
			}
			if err := setOwnerContext(ctx, tx, character.OwnerID, ""); err != nil {
				return err
			}
			seen := map[string]bool{}
			for _, version := range current.CharacterVersions[id] {
				if version == nil || version.ID == "" || seen[version.ID] || version.CharacterID != id || version.Snapshot.ID != id || version.Snapshot.OwnerID != character.OwnerID || version.Version < 1 || version.Snapshot.Version != version.Version {
					return errors.New("original library history identity is invalid")
				}
				seen[version.ID] = true
				if _, err := existingProjectionRow(ctx, tx, "library_character_versions", version.ID, map[string]any{"character_id": id, "version": version.Version, "schema_version": 1, "label": version.Label, "snapshot": version.Snapshot, "created_at": version.CreatedAt}); err != nil {
					return err
				}
				if err := backfillSourceTimestamps(ctx, tx, "library_character_versions", "id", version.ID, map[string]any{"created_at": version.CreatedAt}); err != nil {
					return err
				}
			}
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET library_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
