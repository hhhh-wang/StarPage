package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/jackc/pgx/v5"
)

func loadPublicationReceipt(ctx context.Context, tx pgx.Tx, kind, actor, key string) (*community.StoredPublicationCommand, error) {
	var result community.StoredPublicationCommand
	var body []byte
	var created time.Time
	err := tx.QueryRow(ctx, `SELECT principal_kind,actor_id,work_id,operation,input_hash,result,created_at FROM publication_command_receipts WHERE principal_kind=$1 AND actor_id=$2 AND request_key=$3`, kind, actor, key).Scan(&result.PrincipalKind, &result.ActorID, &result.WorkID, &result.Operation, &result.Digest, &body, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var value community.PublicationCommandResult
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	if value.WorkID != result.WorkID || value.Operation != result.Operation || value.RequestKey != key || !created.Equal(value.UpdatedAt.Truncate(time.Microsecond)) {
		return nil, errors.New("publication command receipt identity differs from result")
	}
	result.PublicationCommandResult = value
	return &result, nil
}

func insertPublicationReceipt(ctx context.Context, tx pgx.Tx, value community.StoredPublicationCommand) error {
	if value.WorkID == "" || value.ActorID == "" || len(value.Digest) != 64 || value.RequestKey == "" || value.UpdatedAt.IsZero() {
		return errors.New("publication command receipt is invalid")
	}
	body, err := json.Marshal(value.PublicationCommandResult)
	if err != nil {
		return err
	}
	if existing, err := loadPublicationReceipt(ctx, tx, value.PrincipalKind, value.ActorID, value.RequestKey); err != nil {
		return err
	} else if existing != nil {
		if !projectionEqual(existing, value) {
			return errors.New("original publication receipt cannot be changed")
		}
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO publication_command_receipts(principal_kind,actor_id,request_key,work_id,operation,input_hash,result,created_at) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`, value.PrincipalKind, value.ActorID, value.RequestKey, value.WorkID, value.Operation, value.Digest, string(body), value.UpdatedAt)
	return err
}

func syncPublicationCommandProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous communityProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	keys := []string{}
	for _, key := range sortedIDs(current.Commands) {
		value := current.Commands[key]
		if key != value.PrincipalKind+":"+value.ActorID+":"+value.RequestKey || current.Works[value.WorkID] == nil || value.PrincipalKind == "user" && current.Works[value.WorkID].OwnerID != value.ActorID || value.PrincipalKind == "admin" && current.Admins[value.ActorID] == nil {
			return errors.New("publication receipt has inconsistent compatibility ownership")
		}
		if original, exists := previous.Commands[key]; exists && !projectionEqual(original, value) {
			return errors.New("original publication command result cannot change")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.publication_command_actor',$1,true),set_config('app.publication_command_kind',$2,true),set_config('app.editor_command_work',$3,true)`, value.ActorID, value.PrincipalKind, value.WorkID); err != nil {
			return err
		}
		if err := insertPublicationReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key, value := range previous.Commands {
		if _, exists := current.Commands[key]; !exists && current.Works[value.WorkID] != nil {
			return errors.New("original publication command result cannot disappear")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM publication_command_receipts WHERE NOT(principal_kind||':'||actor_id||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial publication commands would discard original SQL evidence")
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET publication_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
