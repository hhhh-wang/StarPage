package print

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type Repository interface {
	LoadPrintProducts(context.Context, string) ([]Product, error)
	LoadPrintAddresses(context.Context, string) ([]Address, error)
	LoadPrintQuote(context.Context, string, string, QuoteInput) (*Quote, error)
	LoadPrintOrders(context.Context, string, string) ([]Order, error)
	LoadPrintOrder(context.Context, string, string) (*Order, error)
	LoadAdminPrintOrders(context.Context, identity.Actor, string) ([]Order, error)
}
