package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

type adminMFAProjection struct {
	identityProjection
	Factors     map[string]identity.AdminMFAFactor            `json:"adminMfaFactors"`
	Enrollments map[string]identity.AdminMFAEnrollment        `json:"adminMfaEnrollments"`
	Receipts    map[string]identity.StoredAdminAuthentication `json:"adminAuthReceipts"`
	Commands    map[string]identity.AdminMFACommandReceipt    `json:"adminMfaCommands"`

	AccountCommands map[string]identity.StoredAdminAccountCommand `json:"adminAccountCommands"`
}

func readAdminMFAFactor(ctx context.Context, tx pgx.Tx, id string, lock bool) (*identity.AdminMFAFactor, error) {
	query := `SELECT admin_id,ciphertext,last_counter,required,legacy_config,enrolled_at,updated_at FROM admin_mfa_factors WHERE admin_id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	var value identity.AdminMFAFactor
	if err := tx.QueryRow(ctx, query, id).Scan(&value.AdminID, &value.Ciphertext, &value.LastCounter, &value.Required, &value.LegacyConfig, &value.EnrolledAt, &value.UpdatedAt); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	value.UpdatedAt = value.UpdatedAt.UTC()
	if value.EnrolledAt != nil {
		at := value.EnrolledAt.UTC()
		value.EnrolledAt = &at
	}
	return &value, nil
}

func writeAdminMFAFactor(ctx context.Context, tx pgx.Tx, value identity.AdminMFAFactor) error {
	if value.AdminID == "" || value.LastCounter < -1 || value.LegacyConfig && (value.Ciphertext != "" || !value.Required) || value.UpdatedAt.IsZero() {
		return errors.New("administrator MFA factor is invalid")
	}
	_, err := tx.Exec(ctx, `INSERT INTO admin_mfa_factors(admin_id,ciphertext,last_counter,required,legacy_config,enrolled_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(admin_id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext,last_counter=EXCLUDED.last_counter,required=EXCLUDED.required,legacy_config=EXCLUDED.legacy_config,enrolled_at=EXCLUDED.enrolled_at,updated_at=EXCLUDED.updated_at`, value.AdminID, value.Ciphertext, value.LastCounter, value.Required, value.LegacyConfig, value.EnrolledAt, value.UpdatedAt)
	return err
}

func readAdminMFAEnrollment(ctx context.Context, tx pgx.Tx, id string, lock bool) (*identity.AdminMFAEnrollment, error) {
	query := `SELECT id,admin_id,ciphertext,token_hash,auth_version,session_version,purpose,request_key,request_hash,status,attempts,created_at,expires_at,completed_at FROM admin_mfa_enrollments WHERE id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	var value identity.AdminMFAEnrollment
	if err := tx.QueryRow(ctx, query, id).Scan(&value.ID, &value.AdminID, &value.Ciphertext, &value.TokenHash, &value.AuthVersion, &value.SessionVersion, &value.Purpose, &value.RequestKey, &value.RequestHash, &value.Status, &value.Attempts, &value.CreatedAt, &value.ExpiresAt, &value.CompletedAt); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	value.CreatedAt, value.ExpiresAt = value.CreatedAt.UTC(), value.ExpiresAt.UTC()
	if value.CompletedAt != nil {
		at := value.CompletedAt.UTC()
		value.CompletedAt = &at
	}
	return &value, nil
}

func writeAdminMFAEnrollment(ctx context.Context, tx pgx.Tx, value identity.AdminMFAEnrollment) error {
	if value.ID == "" || value.AdminID == "" || value.RequestKey == "" || len(value.TokenHash) != 64 || len(value.RequestHash) != 64 || value.CreatedAt.IsZero() || !value.ExpiresAt.After(value.CreatedAt) || value.Attempts < 0 || value.Attempts > 5 {
		return errors.New("administrator MFA enrollment is invalid")
	}
	_, err := tx.Exec(ctx, `INSERT INTO admin_mfa_enrollments(id,admin_id,ciphertext,token_hash,auth_version,session_version,purpose,request_key,request_hash,status,attempts,created_at,expires_at,completed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
 ON CONFLICT(id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext,status=EXCLUDED.status,attempts=EXCLUDED.attempts,completed_at=EXCLUDED.completed_at`, value.ID, value.AdminID, value.Ciphertext, value.TokenHash, value.AuthVersion, value.SessionVersion, value.Purpose, value.RequestKey, value.RequestHash, value.Status, value.Attempts, value.CreatedAt, value.ExpiresAt, value.CompletedAt)
	return err
}

func mfaMode(value identity.AdminMFAFactor) string {
	return identity.AdminMFAMode(value)
}

func syncAdminMFAProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous adminMFAProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	// 账号命令只在直接事务中追加回执。整站快照只能原样保留这份密文副本。
	if !projectionEqual(current.AccountCommands, previous.AccountCommands) {
		return errors.New("administrator account receipts cannot change through a compatibility snapshot")
	}
	if initial {
		var legacySecret bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_users WHERE COALESCE(two_factor_secret_ciphertext,'')<>'')`).Scan(&legacySecret); err != nil {
			return err
		}
		if legacySecret {
			return errors.New("original SQL administrator MFA ciphertext requires an explicit migration")
		}
	}
	for _, id := range sortedIDs(current.Admins) {
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, id, ""); err != nil {
			return err
		}
		admin := current.Admins[id]
		factor, exists := current.Factors[id]
		stored, err := readAdminMFAFactor(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if !exists {
			if stored != nil {
				if stored.Ciphertext != "" || previous.Factors[id].AdminID != "" {
					return errors.New("administrator MFA compatibility snapshot cannot remove original factor")
				}
				factor = *stored
			} else {
				var now time.Time
				if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
					return err
				}
				factor = identity.AdminMFAFactor{AdminID: id, LastCounter: -1, Required: admin.TwoFactor, LegacyConfig: initial && admin.TwoFactor, UpdatedAt: now.UTC()}
			}
			factor.Required = admin.TwoFactor
			factor.LegacyConfig = factor.LegacyConfig && factor.Required
		}
		if factor.AdminID != id || admin.TwoFactor != (factor.Required || factor.Ciphertext != "") {
			return errors.New("administrator MFA protection cannot be changed by profile fields")
		}
		if initial && stored != nil && !projectionEqual(*stored, factor) {
			return errors.New("initial administrator MFA projection conflicts with SQL factor")
		}
		if initial {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_mfa_transition','backfill',true)`); err != nil {
				return err
			}
		}
		if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE admin_users SET two_factor_mode=$2 WHERE id=$1`, id, mfaMode(factor)); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Enrollments) {
		value := current.Enrollments[id]
		if value.ID != id || current.Admins[value.AdminID] == nil {
			return errors.New("administrator MFA enrollment has invalid ownership")
		}
		if before, ok := previous.Enrollments[id]; ok && (before.ID != value.ID || before.AdminID != value.AdminID || before.TokenHash != value.TokenHash || before.AuthVersion != value.AuthVersion || before.SessionVersion != value.SessionVersion || before.Purpose != value.Purpose || before.RequestKey != value.RequestKey || before.RequestHash != value.RequestHash || !before.CreatedAt.Equal(value.CreatedAt) || !before.ExpiresAt.Equal(value.ExpiresAt) || before.Status != "pending" && !projectionEqual(before, value) || before.Ciphertext != value.Ciphertext && value.Status == "pending") {
			return errors.New("original administrator MFA enrollment cannot be rewritten")
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, value.AdminID, ""); err != nil {
			return err
		}
		stored, err := readAdminMFAEnrollment(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if initial && stored != nil && !projectionEqual(*stored, value) {
			return errors.New("initial administrator MFA enrollment conflicts with SQL evidence")
		}
		if err := writeAdminMFAEnrollment(ctx, tx, value); err != nil {
			return err
		}
	}
	for id := range previous.Enrollments {
		if _, ok := current.Enrollments[id]; !ok {
			return errors.New("original administrator MFA enrollment cannot disappear")
		}
	}
	if err := syncAdminAuthenticationReceipts(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if err := syncAdminMFACommandReceipts(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_mfa_factors WHERE NOT(admin_id=ANY($1::text[]))) OR EXISTS(SELECT 1 FROM admin_mfa_enrollments WHERE NOT(id=ANY($2::text[])))`, sortedIDs(current.Admins), sortedIDs(current.Enrollments)).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial administrator MFA projection would discard SQL evidence")
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET admin_mfa_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
