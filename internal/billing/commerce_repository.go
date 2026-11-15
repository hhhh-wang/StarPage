package billing

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type CommerceRepository interface {
	LoadBillingOverview(context.Context, string) (*BillingOverview, error)
	LoadOrders(context.Context, string) ([]Order, error)
	LoadOrder(context.Context, string, string) (*Order, error)
	LoadInvoices(context.Context, string) ([]Invoice, error)
	LoadPlans(context.Context) ([]Plan, error)
	LoadPricing(context.Context) ([]PricingRule, error)
	LoadAdminOrders(context.Context, identity.Actor) ([]Order, error)
	LoadAdminInvoices(context.Context, identity.Actor) ([]Invoice, error)
	LoadAdminPlans(context.Context, identity.Actor) ([]Plan, error)
	LoadAdminCoupons(context.Context, identity.Actor) ([]Coupon, error)
	LoadAdminChannels(context.Context, identity.Actor) ([]Channel, error)
	LoadPricingVersions(context.Context, identity.Actor) ([]PricingVersion, error)
	LoadUserLedger(context.Context, identity.Actor, string) ([]LedgerEntry, error)
	LoadAdminLedger(context.Context, identity.Actor, string, int) (*LedgerPage, error)
	LoadAdminInvites(context.Context, identity.Actor, string) ([]Invite, error)
	LoadInviteSummary(context.Context, identity.Actor) (*InviteSummary, error)
	LoadFreeQuota(context.Context, identity.Actor) (*FreeQuota, error)
	LoadPointsReconciliation(context.Context, identity.Actor) (*ReconciliationSummary, error)
}
