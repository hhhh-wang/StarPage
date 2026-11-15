package database

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func validAdminAuthentication(value identity.StoredAdminAuthentication) bool {
	if value.Username == "" || value.Username != strings.ToLower(strings.TrimSpace(value.Username)) || value.RequestKey == "" || value.CreatedAt.IsZero() || len(value.Digest) != 64 {
		return false
	}
	if _, err := hex.DecodeString(value.Digest); err != nil {
		return false
	}
	if value.Status == 200 {
		if value.Admin == nil {
			return false
		}
		if value.Enrollment != nil {
			return value.Access == nil && value.Refresh == nil && value.Enrollment.Type == identity.AdminMFAEnrollmentToken && value.Enrollment.Subject == value.Admin.ID
		}
		return value.Access != nil && value.Refresh != nil && value.Access.Type == "admin" && value.Refresh.Type == "admin-refresh" && value.Access.Subject == value.Admin.ID && value.Refresh.Subject == value.Admin.ID && value.Access.SessionID == value.Refresh.SessionID
	}
	return value.Status >= 400 && value.Status < 500 && value.Code > 0 && value.Admin == nil && value.Access == nil && value.Refresh == nil && value.Enrollment == nil
}

func readAdminAuthenticationReceipt(ctx context.Context, tx pgx.Tx, username, key string) (*identity.StoredAdminAuthentication, error) {
	var body []byte
	var hash string
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT input_hash,result,created_at FROM admin_authentication_receipts WHERE username=$1 AND request_key=$2`, username, key).Scan(&hash, &body, &created); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var result identity.AdminAuthenticationResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	value := identity.StoredAdminAuthentication{AdminAuthenticationResult: result, Digest: hash}
	if value.Username != username || value.RequestKey != key || !created.Equal(value.CreatedAt.Truncate(time.Microsecond)) || !validAdminAuthentication(value) {
		return nil, errors.New("original administrator authentication evidence is invalid")
	}
	return &value, nil
}

func writeAdminAuthenticationReceipt(ctx context.Context, tx pgx.Tx, value identity.StoredAdminAuthentication) error {
	if !validAdminAuthentication(value) {
		return errors.New("administrator authentication evidence is invalid")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_auth_username',$1,true)`, value.Username); err != nil {
		return err
	}
	if stored, err := readAdminAuthenticationReceipt(ctx, tx, value.Username, value.RequestKey); err != nil {
		return err
	} else if stored != nil {
		if !projectionEqual(*stored, value) {
			return errors.New("original administrator authentication receipt cannot change")
		}
		return nil
	}
	body, err := json.Marshal(value.AdminAuthenticationResult)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_authentication_receipts(username,request_key,input_hash,result,created_at) VALUES($1,$2,$3,$4::jsonb,$5)`, value.Username, value.RequestKey, value.Digest, string(body), value.CreatedAt)
	return err
}

func syncAdminAuthenticationReceipts(ctx context.Context, tx pgx.Tx, current, previous adminMFAProjection, initial bool) error {
	keys := []string{}
	for _, key := range sortedIDs(current.Receipts) {
		value := current.Receipts[key]
		if key != value.Username+":"+value.RequestKey || !validAdminAuthentication(value) {
			return errors.New("administrator authentication compatibility receipt is invalid")
		}
		if before, ok := previous.Receipts[key]; ok && !projectionEqual(before, value) {
			return errors.New("original administrator authentication result cannot change")
		}
		if err := writeAdminAuthenticationReceipt(ctx, tx, value); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	for key := range previous.Receipts {
		if _, ok := current.Receipts[key]; !ok {
			return errors.New("original administrator authentication result cannot disappear")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_authentication_receipts WHERE NOT(username||':'||request_key=ANY($1::text[])))`, keys).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial administrator authentication projection would discard SQL evidence")
		}
	}
	return nil
}
