package database

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/jackc/pgx/v5"
)

func validateStoredEditorCommand(value editor.StoredCommand) error {
	options, err := editor.NormalizeCommandOptions(editor.CommandOptions{RequestKey: value.RequestKey})
	if err != nil || options.RequestKey == "" || options.RequestKey != value.RequestKey || value.OwnerID == "" || value.WorkID == "" || value.Revision < 1 || value.UpdatedAt.IsZero() || value.CommittedAt.IsZero() {
		return errors.New("editor command receipt has invalid identity or timestamp")
	}
	if body, err := hex.DecodeString(value.Digest); err != nil || len(body) != 32 {
		return errors.New("editor command input digest is invalid")
	}
	switch value.Operation {
	case editor.CommandCreateVersion:
		if value.Version == nil || value.Version.ID == "" || value.Version.WorkID != value.WorkID || value.Version.Revision != value.Revision || value.Version.Document.WorkID != value.WorkID || value.Version.Document.Revision != value.Revision || !value.Version.CreatedAt.Equal(value.CommittedAt) || !value.Version.Document.UpdatedAt.Equal(value.UpdatedAt) {
			return errors.New("editor version receipt is invalid")
		}
	case editor.CommandRestore, editor.CommandAddPage, editor.CommandDeletePage:
		if value.Document == nil || value.Document.WorkID != value.WorkID || value.Document.Revision != value.Revision || !value.Document.UpdatedAt.Equal(value.UpdatedAt) {
			return errors.New("editor document mutation receipt is invalid")
		}
		if value.Operation == editor.CommandAddPage && (value.Page == nil || value.Page.ID == "") || value.Operation == editor.CommandDeletePage && !value.Deleted {
			return errors.New("editor page mutation receipt is invalid")
		}
	default:
		return errors.New("editor command operation is invalid")
	}
	return nil
}

func insertEditorCommandReceipt(ctx context.Context, tx pgx.Tx, value editor.StoredCommand) error {
	if err := validateStoredEditorCommand(value); err != nil {
		return err
	}
	body, err := json.Marshal(value.CommandResult)
	if err != nil {
		return err
	}
	var actual []byte
	var workID, operation, digest string
	var createdAt time.Time
	err = tx.QueryRow(ctx, `SELECT work_id,operation,input_hash,result,created_at FROM editor_command_receipts WHERE owner_id=$1 AND request_key=$2`, value.OwnerID, value.RequestKey).Scan(&workID, &operation, &digest, &actual, &createdAt)
	if err == nil {
		if workID != value.WorkID || operation != value.Operation || digest != value.Digest || !jsonEqual(actual, body) || !createdAt.Equal(value.CommittedAt.Truncate(time.Microsecond)) {
			return errors.New("immutable editor command receipt differs from compatibility source")
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO editor_command_receipts(owner_id,request_key,work_id,operation,input_hash,result,created_at) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7)`, value.OwnerID, value.RequestKey, value.WorkID, value.Operation, value.Digest, string(body), value.CommittedAt)
	return err
}

func syncEditorCommandProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous editorProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	keys := []string{}
	for _, key := range sortedIDs(current.Commands) {
		value := current.Commands[key]
		work := current.Works[value.WorkID]
		if key != value.OwnerID+":"+value.RequestKey || work == nil || work.OwnerID != value.OwnerID || current.Users[value.OwnerID] == nil {
			return errors.New("editor command receipt has inconsistent compatibility ownership")
		}
		if old, exists := previous.Commands[key]; exists && !projectionEqual(old, value) {
			return errors.New("editor command original receipt cannot be modified")
		}
		if err := setOwnerContext(ctx, tx, value.OwnerID, current.Users[value.OwnerID].OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_work',$1,true)`, value.WorkID); err != nil {
			return err
		}
		if err := insertEditorCommandReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key, old := range previous.Commands {
		if _, exists := current.Commands[key]; !exists && current.Works[old.WorkID] != nil {
			return errors.New("editor command original receipt cannot be removed")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM editor_command_receipts WHERE NOT(owner_id||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial editor command projection would discard original request evidence")
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET editor_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
