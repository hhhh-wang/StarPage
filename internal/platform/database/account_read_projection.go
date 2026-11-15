package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

type accountReadProjection struct {
	Users            map[string]*identity.User              `json:"users"`
	DailyGrants      map[string]time.Time                   `json:"dailyGrants"`
	DeletionRequests map[string]*identity.DeletionRequest   `json:"deletionRequests"`
	GuardianConsents map[string][]*identity.GuardianConsent `json:"guardianConsents"`
}

func syncAccountReadProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous accountReadProjection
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
	for _, userID := range sortedIDs(current.DailyGrants) {
		at := current.DailyGrants[userID]
		if current.Users[userID] == nil {
			return errors.New("daily point grant user is missing")
		}
		if !initial && at.Equal(previous.DailyGrants[userID]) {
			continue
		}
		fields := map[string]any{"user_id": userID, "granted_at": at}
		if initial {
			if _, err := existingProjectionRowByKey(ctx, tx, "daily_point_grants", "user_id", userID, fields); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "daily_point_grants", "user_id", fields); err != nil {
			return err
		}
	}
	deletionIDs := []string{}
	for _, userID := range sortedIDs(current.DeletionRequests) {
		value := current.DeletionRequests[userID]
		if value == nil || value.ID == "" || value.UserID != userID || current.Users[userID] == nil {
			return errors.New("account deletion request ownership is invalid")
		}
		deletionIDs = append(deletionIDs, value.ID)
		if !initial && projectionEqual(value, previous.DeletionRequests[userID]) {
			continue
		}
		fields := map[string]any{"id": value.ID, "user_id": userID, "status": value.Status, "reason": value.Reason, "requested_at": value.RequestedAt, "scheduled_at": value.ScheduledAt, "canceled_at": value.CanceledAt, "completed_at": value.CompletedAt}
		if initial {
			if _, err := existingProjectionRow(ctx, tx, "account_deletion_requests", value.ID, fields); err != nil {
				return err
			}
		}
		if old := previous.DeletionRequests[userID]; old != nil && old.ID == value.ID && (!old.RequestedAt.Equal(value.RequestedAt) || !old.ScheduledAt.Equal(value.ScheduledAt)) {
			return errors.New("original account deletion request time cannot be changed")
		}
		if _, err := tx.Exec(ctx, `UPDATE account_deletion_requests SET is_current=false WHERE user_id=$1 AND id<>$2 AND is_current`, userID, value.ID); err != nil {
			return err
		}
		fields["is_current"] = true
		if err := upsertDomainFields(ctx, tx, "account_deletion_requests", "id", fields); err != nil {
			return err
		}
	}
	previousConsents := map[string]*identity.GuardianConsent{}
	for _, values := range previous.GuardianConsents {
		for _, value := range values {
			if value != nil {
				previousConsents[value.ID] = value
			}
		}
	}
	consentIDs := []string{}
	for _, userID := range sortedIDs(current.GuardianConsents) {
		for _, value := range current.GuardianConsents[userID] {
			if value == nil || value.ID == "" || value.MinorUserID != userID || current.Users[userID] == nil {
				return errors.New("guardian consent ownership is invalid")
			}
			consentIDs = append(consentIDs, value.ID)
			old := previousConsents[value.ID]
			if !initial && projectionEqual(value, old) {
				continue
			}
			if old != nil && (old.MinorUserID != value.MinorUserID || !old.CreatedAt.Equal(value.CreatedAt) || !old.VerifiedAt.Equal(value.VerifiedAt) || !old.ExpiresAt.Equal(value.ExpiresAt)) {
				return errors.New("original guardian consent owner and time cannot be changed")
			}
			fields := map[string]any{"id": value.ID, "minor_user_id": userID, "guardian_name": value.GuardianName, "guardian_phone": value.GuardianPhone, "relationship": value.Relationship, "scopes": value.Scopes, "policy_version": value.PolicyVersion, "status": value.Status, "verified_at": value.VerifiedAt, "expires_at": value.ExpiresAt, "created_at": value.CreatedAt, "revoked_at": value.RevokedAt}
			if initial {
				if _, err := existingProjectionRow(ctx, tx, "guardian_consents", value.ID, fields); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "guardian_consents", "id", fields); err != nil {
				return err
			}
		}
	}
	if initial {
		var extraGrant bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM daily_point_grants WHERE NOT(user_id=ANY(COALESCE($1::text[],'{}'::text[]))))`, sortedIDs(current.DailyGrants)).Scan(&extraGrant); err != nil {
			return err
		}
		if extraGrant {
			return errors.New("daily point grant SQL records are absent from the compatibility snapshot")
		}
		for _, query := range []struct {
			sql string
			ids []string
		}{
			{`SELECT EXISTS(SELECT 1 FROM account_deletion_requests WHERE status='pending' AND NOT(id=ANY(COALESCE($1::text[],'{}'::text[]))))`, deletionIDs},
			{`SELECT EXISTS(SELECT 1 FROM guardian_consents WHERE status='active' AND expires_at>clock_timestamp() AND NOT(id=ANY(COALESCE($1::text[],'{}'::text[]))))`, consentIDs},
		} {
			var missing bool
			if err := tx.QueryRow(ctx, query.sql, query.ids).Scan(&missing); err != nil {
				return err
			}
			if missing {
				return errors.New("active account lifecycle SQL records are absent from the compatibility snapshot")
			}
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET account_read_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}
