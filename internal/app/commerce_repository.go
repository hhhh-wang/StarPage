package app

import (
	"context"
	"errors"
	"net/url"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) commerceRepository() billing.CommerceRepository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.commerceStore
}

func repositoryReadError(err error) error {
	if err == nil {
		return nil
	}
	var businessError *apperr.Error
	if errors.As(err, &businessError) {
		return err
	}
	return apperr.New(503, 1507, "数据暂时无法读取，请稍后重试")
}

func (s *Service) BillingOverviewContext(ctx context.Context, userID string) (*billing.BillingOverview, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadBillingOverview(ctx, userID)
		return result, repositoryReadError(err)
	}
	return s.BillingOverview(userID)
}

func (s *Service) OrdersContext(ctx context.Context, userID string) ([]billing.Order, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadOrders(ctx, userID)
		return result, repositoryReadError(err)
	}
	return s.Orders(userID), nil
}

func (s *Service) BillingOrderContext(ctx context.Context, userID, orderID string) (*billing.Order, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadOrder(ctx, userID, orderID)
		return result, repositoryReadError(err)
	}
	return s.BillingOrder(userID, orderID)
}

func (s *Service) InvoicesContext(ctx context.Context, userID string) ([]billing.Invoice, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadInvoices(ctx, userID)
		return result, repositoryReadError(err)
	}
	return s.Invoices(userID), nil
}

func (s *Service) PlansContext(ctx context.Context) ([]billing.Plan, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadPlans(ctx)
		return result, repositoryReadError(err)
	}
	return s.Plans(), nil
}

func (s *Service) PricingContext(ctx context.Context) ([]billing.PricingRule, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadPricing(ctx)
		return result, repositoryReadError(err)
	}
	return s.Pricing(), nil
}

func (s *Service) AdminOrdersContext(ctx context.Context, actor identity.Actor, status string) ([]billing.Order, error) {
	if repository := s.commerceRepository(); repository != nil {
		rows, err := repository.LoadAdminOrders(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]billing.Order, 0, len(rows))
		for _, value := range rows {
			if status == "" || status == "all" || value.Status == status {
				result = append(result, value)
			}
		}
		return result, nil
	}
	return s.AdminOrders(status), nil
}

func (s *Service) AdminInvoicesContext(ctx context.Context, actor identity.Actor) ([]billing.Invoice, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadAdminInvoices(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminInvoices(), nil
}

func (s *Service) AdminPlansContext(ctx context.Context, actor identity.Actor) ([]billing.Plan, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadAdminPlans(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminPlans(), nil
}

func (s *Service) AdminCouponsContext(ctx context.Context, actor identity.Actor) ([]billing.Coupon, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadAdminCoupons(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminCoupons(), nil
}

func (s *Service) AdminChannelsContext(ctx context.Context, actor identity.Actor) ([]billing.Channel, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadAdminChannels(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminChannels(), nil
}

func (s *Service) PricingVersionsContext(ctx context.Context, actor identity.Actor, capability string) ([]billing.PricingVersion, error) {
	if repository := s.commerceRepository(); repository != nil {
		rows, err := repository.LoadPricingVersions(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := []billing.PricingVersion{}
		for _, row := range rows {
			if capability == "" || row.Capability == capability {
				result = append(result, row)
			}
		}
		return result, nil
	}
	if err := s.RequireAdminPermission(actor, "plans.read"); err != nil {
		return nil, err
	}
	return s.PricingVersions(capability), nil
}

func (s *Service) LedgerContext(ctx context.Context, actor identity.Actor, entryType string) ([]billing.LedgerEntry, error) {
	if repository := s.commerceRepository(); repository != nil {
		rows, err := repository.LoadUserLedger(ctx, actor, entryType)
		return rows, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.Ledger(actor.UserID, entryType)
}

func (s *Service) AdminLedgerContext(ctx context.Context, actor identity.Actor, userID string, page int) (*billing.LedgerPage, error) {
	if repository := s.commerceRepository(); repository != nil {
		rows, err := repository.LoadAdminLedger(ctx, actor, userID, page)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "billing.read"); err != nil {
		return nil, err
	}
	return s.AdminLedger(userID, page)
}

func (s *Service) AdminInvitesContext(ctx context.Context, actor identity.Actor, status string) ([]billing.Invite, error) {
	if repository := s.commerceRepository(); repository != nil {
		rows, err := repository.LoadAdminInvites(ctx, actor, status)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "users.read"); err != nil {
		return nil, err
	}
	return s.AdminInvites(status), nil
}

func (s *Service) InviteSummaryContext(ctx context.Context, actor identity.Actor) (*billing.InviteSummary, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadInviteSummary(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result.Link = s.absoluteURL("/register?invite=" + url.QueryEscape(result.Code))
		return result, nil
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, err := s.inviteSummaryLocked(actor.UserID)
	return result, repositoryReadError(err)
}

func (s *Service) FreeQuotaContext(ctx context.Context, actor identity.Actor) (*billing.FreeQuota, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadFreeQuota(ctx, actor)
		return result, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.FreeQuota(actor.UserID)
}

func (s *Service) PointsReconciliationContext(ctx context.Context, actor identity.Actor) (*billing.ReconciliationSummary, error) {
	if repository := s.commerceRepository(); repository != nil {
		result, err := repository.LoadPointsReconciliation(ctx, actor)
		return result, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "billing.read"); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, err := s.reconcilePointsLocked()
	return result, repositoryReadError(err)
}
