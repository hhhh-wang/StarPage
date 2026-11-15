package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) LoadFreeQuota(ctx context.Context, actor identity.Actor) (*billing.FreeQuota, error) {
	var result *billing.FreeQuota
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		var now time.Time
		var member bool
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp(),EXISTS(SELECT 1 FROM subscriptions sub JOIN plans p ON p.id=sub.plan_id WHERE sub.user_id=$1 AND sub.is_current AND sub.status='active' AND sub.expires_at>clock_timestamp() AND p.level>0)`, actor.UserID).Scan(&now, &member); err != nil {
			return err
		}
		rows, err := queryDomainRows[struct {
			GrantedAt time.Time `json:"grantedAt"`
		}](ctx, tx, `SELECT to_jsonb(g) FROM daily_point_grants g WHERE user_id=$1`, nil, actor.UserID)
		if err != nil {
			return err
		}
		last := time.Time{}
		if len(rows) > 0 {
			last = rows[0].GrantedAt
		}
		result = billing.BuildFreeQuota(member, last, now)
		return nil
	})
	return result, err
}

func (s *StateStore) LoadPointsReconciliation(ctx context.Context, actor identity.Actor) (*billing.ReconciliationSummary, error) {
	var result *billing.ReconciliationSummary
	err := s.readPlatform(ctx, actor, "billing", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.reconciliation_read','1',true)`); err != nil {
			return err
		}
		accounts, err := queryDomainRows[billing.Account](ctx, tx, `SELECT jsonb_build_object('userId',user_id,'balance',balance,'held',held) FROM point_accounts`, nil)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT u.id,u.nickname FROM users u JOIN point_accounts a ON a.user_id=u.id`)
		if err != nil {
			return err
		}
		names := map[string]string{}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return err
			}
			names[id] = name
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		ledger, err := queryDomainRows[billing.LedgerEntry](ctx, tx, `SELECT to_jsonb(l) FROM point_ledger l ORDER BY ledger_order ASC NULLS FIRST,created_at,id`, nil)
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return err
		}
		result, err = billing.BuildReconciliation(accounts, names, ledger, now)
		return err
	})
	return result, err
}

func (s *StateStore) LoadDeletionRequest(ctx context.Context, actor identity.Actor) (*identity.DeletionRequest, error) {
	var result *identity.DeletionRequest
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM account_deletion_requests r WHERE user_id=$1 AND is_current`, actor.UserID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		value, err := decodeDomainRow[identity.DeletionRequest](body, nil)
		if err == nil {
			result = &value
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadGuardianConsent(ctx context.Context, actor identity.Actor) (*identity.GuardianConsent, error) {
	var result *identity.GuardianConsent
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(g) FROM guardian_consents g WHERE minor_user_id=$1 AND status='active' AND expires_at>clock_timestamp()`, actor.UserID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		value, err := decodeDomainRow[identity.GuardianConsent](body, nil)
		if err == nil {
			result = &value
		}
		return err
	})
	return result, err
}
