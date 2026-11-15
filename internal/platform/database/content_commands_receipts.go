package database

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/jackc/pgx/v5"
)

type contentCommandProjection struct {
	Commands map[string]content.StoredCommand `json:"contentCommands"`
}

func contentCommandKey(kind, actorID, key string) string {
	return kind + ":" + actorID + ":" + key
}

func validContentCommand(value content.StoredCommand) bool {
	if value.RequestKey == "" || value.ActorID == "" || value.OwnerID == "" || value.ActorKind != "user" && value.ActorKind != "admin" || value.ActorKind == "user" && value.ActorID != value.OwnerID || len(value.Digest) != 64 || value.UpdatedAt.IsZero() {
		return false
	}
	_, err := hex.DecodeString(value.Digest)
	return err == nil
}

func readContentCommandReceipt(ctx context.Context, tx pgx.Tx, kind, actorID, key string) (*content.StoredCommand, error) {
	var body []byte
	var ownerID, operation, digest string
	var ids []string
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT owner_id,operation,input_hash,work_ids,result,created_at FROM content_command_receipts WHERE actor_kind=$1 AND actor_id=$2 AND request_key=$3`, kind, actorID, key).Scan(&ownerID, &operation, &digest, &ids, &body, &created); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var value content.StoredCommand
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	if !validContentCommand(value) || value.ActorKind != kind || value.ActorID != actorID || value.RequestKey != key || value.OwnerID != ownerID || value.Operation != operation || value.Digest != digest || (len(value.WorkIDs) != 0 || len(ids) != 0) && !projectionEqual(value.WorkIDs, ids) || !created.Equal(value.UpdatedAt.Truncate(time.Microsecond)) {
		return nil, errors.New("original content command evidence is invalid")
	}
	return &value, nil
}

func writeContentCommandReceipt(ctx context.Context, tx pgx.Tx, value content.StoredCommand) error {
	if !validContentCommand(value) {
		return errors.New("content command evidence is invalid")
	}
	if before, err := readContentCommandReceipt(ctx, tx, value.ActorKind, value.ActorID, value.RequestKey); err != nil {
		return err
	} else if before != nil {
		if !projectionEqual(*before, value) {
			return errors.New("original content command cannot change")
		}
		return nil
	}
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO content_command_receipts(actor_kind,actor_id,request_key,owner_id,operation,input_hash,work_ids,result,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9)`, value.ActorKind, value.ActorID, value.RequestKey, value.OwnerID, value.Operation, value.Digest, value.WorkIDs, string(body), value.UpdatedAt)
	return err
}

func syncContentCommandProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous contentCommandProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) != 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	keys := []string{}
	for _, key := range sortedIDs(current.Commands) {
		value := current.Commands[key]
		if key != contentCommandKey(value.ActorKind, value.ActorID, value.RequestKey) || !validContentCommand(value) {
			return errors.New("content command compatibility evidence is invalid")
		}
		if before, ok := previous.Commands[key]; ok && !projectionEqual(before, value) {
			return errors.New("original content command cannot change")
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.content_command_kind',$1,true),set_config('app.content_command_actor',$2,true)`, value.ActorKind, value.ActorID); err != nil {
			return err
		}
		if err := writeContentCommandReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key := range previous.Commands {
		if _, ok := current.Commands[key]; ok {
			continue
		}
		value := previous.Commands[key]
		var removedSubject bool
		var removedWork string
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM users WHERE id=$1 AND deleted_at IS NULL),COALESCE((SELECT w.id FROM unnest($2::text[]) w(id) WHERE NOT EXISTS(SELECT 1 FROM works WHERE works.id=w.id) ORDER BY w.id LIMIT 1),'')`, value.OwnerID, value.WorkIDs).Scan(&removedSubject, &removedWork); err != nil {
			return err
		}
		if !removedSubject && removedWork == "" {
			return errors.New("original content command cannot disappear")
		}
		subject := ""
		if removedSubject {
			subject = value.OwnerID
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.editor_purge_work',$1,true),set_config('app.content_purge_subject',$2,true)`, removedWork, subject); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM content_command_receipts WHERE actor_kind=$1 AND actor_id=$2 AND request_key=$3`, value.ActorKind, value.ActorID, value.RequestKey); err != nil {
			return err
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM content_command_receipts WHERE NOT(actor_kind||':'||actor_id||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial content commands would discard original SQL evidence")
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET content_command_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
