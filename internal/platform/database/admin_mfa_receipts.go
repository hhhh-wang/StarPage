package database

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func validAdminMFACommand(value identity.AdminMFACommandReceipt) bool {
	if value.AdminID == "" || value.RequestKey == "" || len(value.Digest) != 64 || value.CreatedAt.IsZero() || value.HTTPStatus != 200 && (value.HTTPStatus < 400 || value.HTTPStatus >= 500 || value.Code == 0) {
		return false
	}
	if _, err := hex.DecodeString(value.Digest); err != nil {
		return false
	}
	return value.Operation == "begin" || value.Operation == "confirm" || value.Operation == "disable"
}

func readAdminMFACommandReceipt(ctx context.Context, tx pgx.Tx, adminID, key string) (*identity.AdminMFACommandReceipt, error) {
	var body []byte
	var hash, operation string
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT input_hash,operation,result,created_at FROM admin_mfa_command_receipts WHERE admin_id=$1 AND request_key=$2`, adminID, key).Scan(&hash, &operation, &body, &created); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var value identity.AdminMFACommandReceipt
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, err
	}
	if value.AdminID != adminID || value.RequestKey != key || value.Digest != hash || value.Operation != operation || !created.Equal(value.CreatedAt.Truncate(time.Microsecond)) || !validAdminMFACommand(value) {
		return nil, errors.New("original administrator MFA command evidence is invalid")
	}
	return &value, nil
}

func writeAdminMFACommandReceipt(ctx context.Context, tx pgx.Tx, value identity.AdminMFACommandReceipt) error {
	if !validAdminMFACommand(value) {
		return errors.New("administrator MFA command evidence is invalid")
	}
	if before, err := readAdminMFACommandReceipt(ctx, tx, value.AdminID, value.RequestKey); err != nil {
		return err
	} else if before != nil {
		if !projectionEqual(*before, value) {
			return errors.New("original administrator MFA command evidence cannot change")
		}
		return nil
	}
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_mfa_command_receipts(admin_id,request_key,input_hash,operation,result,created_at) VALUES($1,$2,$3,$4,$5::jsonb,$6)`, value.AdminID, value.RequestKey, value.Digest, value.Operation, string(body), value.CreatedAt)
	return err
}

func adminMFAReceiptError(value identity.AdminMFACommandReceipt) error {
	if value.HTTPStatus != 200 {
		return apperr.New(value.HTTPStatus, value.Code, value.Message)
	}
	return nil
}

func syncAdminMFACommandReceipts(ctx context.Context, tx pgx.Tx, current, previous adminMFAProjection, initial bool) error {
	keys := []string{}
	for _, key := range sortedIDs(current.Commands) {
		value := current.Commands[key]
		if key != value.AdminID+":"+value.RequestKey || current.Admins[value.AdminID] == nil || !validAdminMFACommand(value) {
			return errors.New("administrator MFA command compatibility evidence is invalid")
		}
		if before, ok := previous.Commands[key]; ok && !projectionEqual(before, value) {
			return errors.New("original administrator MFA command cannot change")
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, value.AdminID, ""); err != nil {
			return err
		}
		if err := writeAdminMFACommandReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key := range previous.Commands {
		if _, ok := current.Commands[key]; !ok {
			return errors.New("original administrator MFA command cannot disappear")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_mfa_command_receipts WHERE NOT(admin_id||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial administrator MFA command projection would discard SQL evidence")
		}
	}
	return nil
}
