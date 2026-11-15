package database

import (
	"context"
	"errors"
	"sort"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ billing.CommerceRepository = (*StateStore)(nil)

func (s *StateStore) LoadBillingOverview(ctx context.Context, ownerID string) (*billing.BillingOverview, error) {
	result := &billing.BillingOverview{}
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
			return err
		}
		if err := loadAccountInTx(ctx, tx, ownerID, &result.Account); err != nil {
			return err
		}
		rows, err := loadLedgerInTx(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if len(rows) > 12 {
			rows = rows[:12]
		}
		result.RecentLedger = rows
		var body []byte
		err = tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM subscriptions source WHERE user_id=$1 AND is_current AND status='active' AND expires_at>now()`, ownerID).Scan(&body)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		subscription, err := decodeDomainRow[billing.Subscription](body, nil)
		if err != nil {
			return err
		}
		result.Subscription = &subscription
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM plans source WHERE id=$1`, subscription.PlanID).Scan(&body); err != nil {
			return err
		}
		plan, err := decodeDomainRow[billing.Plan](body, nil)
		if err != nil {
			return err
		}
		result.Plan = &plan
		return nil
	})
	return result, err
}

func (s *StateStore) LoadOrders(ctx context.Context, ownerID string) ([]billing.Order, error) {
	var result []billing.Order
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
			return err
		}
		var err error
		result, err = queryDomainRows[billing.Order](ctx, tx, `SELECT to_jsonb(source) FROM orders source WHERE user_id=$1 ORDER BY created_at DESC,id DESC`, nil, ownerID)
		return err
	})
	return result, err
}

func (s *StateStore) LoadOrder(ctx context.Context, ownerID, orderID string) (*billing.Order, error) {
	var result billing.Order
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
			return err
		}
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM orders source WHERE user_id=$1 AND id=$2`, ownerID, orderID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("订单不存在")
		} else if err != nil {
			return err
		}
		var err error
		result, err = decodeDomainRow[billing.Order](body, nil)
		return err
	})
	return &result, err
}

func (s *StateStore) LoadInvoices(ctx context.Context, ownerID string) ([]billing.Invoice, error) {
	var result []billing.Invoice
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
			return err
		}
		var err error
		result, err = queryDomainRows[billing.Invoice](ctx, tx, `SELECT to_jsonb(source) FROM invoices source WHERE user_id=$1 ORDER BY created_at DESC,id DESC`, nil, ownerID)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPlans(ctx context.Context) ([]billing.Plan, error) {
	var result []billing.Plan
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[billing.Plan](ctx, tx, `SELECT to_jsonb(source) FROM plans source WHERE enabled ORDER BY level,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPricing(ctx context.Context) ([]billing.PricingRule, error) {
	var result []billing.PricingRule
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[billing.PricingRule](ctx, tx, `SELECT to_jsonb(source) FROM tool_pricing source WHERE enabled ORDER BY capability`, map[string]string{"updated_by": "", "updated_by_label": "updatedBy"})
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminOrders(ctx context.Context, actor identity.Actor) ([]billing.Order, error) {
	var result []billing.Order
	err := s.readPlatform(ctx, actor, "billing", "orders.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Order](ctx, tx, `SELECT to_jsonb(source) FROM orders source ORDER BY created_at DESC,id DESC`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminInvoices(ctx context.Context, actor identity.Actor) ([]billing.Invoice, error) {
	var result []billing.Invoice
	err := s.readPlatform(ctx, actor, "billing", "invoices.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Invoice](ctx, tx, `SELECT to_jsonb(source) FROM invoices source ORDER BY created_at DESC,id DESC`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminPlans(ctx context.Context, actor identity.Actor) ([]billing.Plan, error) {
	var result []billing.Plan
	err := s.readPlatform(ctx, actor, "billing", "plans.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Plan](ctx, tx, `SELECT to_jsonb(source) FROM plans source ORDER BY level,id`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminCoupons(ctx context.Context, actor identity.Actor) ([]billing.Coupon, error) {
	var result []billing.Coupon
	err := s.readPlatform(ctx, actor, "billing", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Coupon](ctx, tx, `SELECT to_jsonb(source) FROM coupons source ORDER BY created_at DESC,id DESC`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminChannels(ctx context.Context, actor identity.Actor) ([]billing.Channel, error) {
	var result []billing.Channel
	err := s.readPlatform(ctx, actor, "billing", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Channel](ctx, tx, `SELECT to_jsonb(source) FROM channels source ORDER BY created_at DESC,id DESC`, nil)
		return err
	})
	return result, err
}

func (s *StateStore) LoadPricingVersions(ctx context.Context, actor identity.Actor) ([]billing.PricingVersion, error) {
	var result []billing.PricingVersion
	err := s.readPlatform(ctx, actor, "billing", "plans.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.PricingVersion](ctx, tx, `SELECT to_jsonb(source) FROM pricing_versions source ORDER BY created_at DESC,id DESC`, nil)
		if err == nil {
			sort.Slice(result, func(i, j int) bool {
				a, b := result[i], result[j]
				return a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID > b.ID
			})
		}
		return err
	})
	return result, err
}
