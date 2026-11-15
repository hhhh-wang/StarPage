package app

import (
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type AdminLedgerPage = billing.LedgerPage

func (s *Service) validateAdminRefundLocked(order *billing.Order) error {
	for _, invoice := range s.invoices {
		if invoice.OrderID == order.ID && invoice.Status == "issued" {
			return apperr.Conflict("订单已开具发票，请先处理发票后再退款")
		}
	}
	if order.Kind == "physical_book" {
		for _, physical := range s.printOrders {
			if physical.BillingOrderID == order.ID && physical.Status != "paid" {
				return apperr.Conflict("实体书已进入生产或发货，需走售后流程")
			}
		}
	}
	return nil
}

func (s *Service) AdminLedger(userID string, page int) (*AdminLedgerPage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	account := s.accounts[userID]
	if account == nil {
		return nil, apperr.NotFound("积分账户不存在")
	}
	rows := []billing.LedgerEntry{}
	for i := len(s.ledger) - 1; i >= 0; i-- {
		if s.ledger[i].UserID == userID {
			rows = append(rows, copyValue(*s.ledger[i]))
		}
	}
	page, size, start, end := community.PageBounds(len(rows), page, 50)
	return &AdminLedgerPage{Account: copyValue(*account), Items: rows[start:end], Total: len(rows), Page: page, PageSize: size}, nil
}
